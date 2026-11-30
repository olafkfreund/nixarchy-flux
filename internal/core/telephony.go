package core

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"flux/internal/desktop"
	"flux/internal/lan"
	"flux/internal/proto"
)

// maxCaller is the longest contact name and phone number of a call that
// fluxd shows.
const maxCaller = 256

// callMedia is the part of the desktop players that call awareness uses.
// *desktop.Media implements it. Tests use a fake.
type callMedia interface {
	Players() []desktop.Player
	Action(name, action string) error
}

// callPause remembers the players that fluxd paused across overlapping calls.
type callPause struct {
	paused []string
	lost   bool
}

// pause pauses every player that plays and remembers it. A player that
// fluxd already paused during these calls stays in the list once.
func (c *callPause) pause(m callMedia) {
	for _, pl := range m.Players() {
		if !pl.Playing || slices.Contains(c.paused, pl.Name) {
			continue
		}
		if m.Action(pl.Name, "Pause") == nil {
			c.paused = append(c.paused, pl.Name)
		}
	}
}

// resume plays the players that pause paused. A player that plays again,
// or that closed, stays as it is. The list is emptied after the last call.
func (c *callPause) resume(m callMedia) {
	names := c.paused
	c.paused = nil
	playing := map[string]bool{}
	for _, pl := range m.Players() {
		playing[pl.Name] = pl.Playing
	}
	for _, name := range names {
		if on, open := playing[name]; open && !on {
			_ = m.Action(name, "Play")
		}
	}
}

// callState is the call and desktop notification on one phone.
type callState struct {
	active bool
	notice uint32

	// link is the link that reported the call. When it drops, the call
	// state ends.
	link *lan.Link

	// ringing is true from the first ringing packet of a call to its end,
	// so that a call.ringing rule runs once for each call.
	ringing bool
}

// endCall runs on the media worker. A disconnect leaves the pause in place
// because the phone might still have an active call.
func (d *Daemon) endCall(c *callState, lost bool) {
	if !c.active {
		return
	}
	c.active = false
	d.callPause.lost = d.callPause.lost || lost
	for _, other := range d.calls {
		if other.active {
			return
		}
	}
	if !d.callPause.lost && len(d.callPause.paused) > 0 {
		d.callPause.resume(d.callPlayers)
	}
	d.callPause = callPause{}
}

// callBody is the body of a flux.telephony packet.
type callBody struct {
	CallID         string     `json:"callId"`
	Waiting        bool       `json:"waiting"`
	HandsFree      []string   `json:"handsFree"`
	Event          string     `json:"event"`
	PhoneNumber    string     `json:"phoneNumber"`
	ContactName    string     `json:"contactName"`
	IsCancel       flexString `json:"isCancel"`
	ActionsAllowed *bool      `json:"actionsAllowed"`
}

// caller returns the name to show for a call: the contact name, the
// number, or "Unknown caller".
func (b callBody) caller() string {
	if s := strings.TrimSpace(b.ContactName); s != "" {
		return s
	}
	if s := strings.TrimSpace(b.PhoneNumber); s != "" {
		return s
	}
	return "Unknown caller"
}

// handleTelephony follows the calls on a phone. While the phone rings or
// has a call, fluxd pauses the desktop players that play. When the last call
// ends, it plays only those players again. A missed call gives a desktop
// notification.
func (d *Daemon) handleTelephony(dev *Device, p *proto.Packet) {
	var b callBody
	if p.Decode(&b) != nil {
		return
	}
	b.ContactName, b.PhoneNumber = cutText(b.ContactName, maxCaller), cutText(b.PhoneNumber, maxCaller)
	d.mu.Lock()
	l, name := dev.link, dev.Name
	d.mu.Unlock()
	d.logf("%s: call %s cancel=%v", name, b.Event, b.IsCancel.bool())
	// The media calls and the notifications go over D-Bus, so they run on
	// the media worker and not in the read loop of the device.
	d.runMedia(func() { d.callEvent(dev, l, b) })
}

// callEvent applies 1 call event of the phone dev, which came on the link
// l. Only the media worker runs it, so it uses the call state without the
// daemon lock. The event waits on the worker, so it applies only while
// dev is paired and l is its link.
func (d *Daemon) callEvent(dev *Device, l *lan.Link, b callBody) {
	d.mu.Lock()
	if !dev.Paired || dev.link != l {
		d.mu.Unlock()
		return
	}
	if d.calls == nil {
		d.calls = map[string]*callState{}
	}
	c := d.calls[dev.ID]
	if c == nil {
		c = &callState{}
		d.calls[dev.ID] = c
	}
	watch := l != nil && c.link != l
	if watch {
		c.link = l
	}
	stamp := now().Unix()
	caller := strings.TrimSpace(b.ContactName)
	switch {
	case b.IsCancel.bool():
		if dev.callOK {
			end := "hangup"
			if dev.call.State == "ringing" {
				end = "missed"
			}
			dev.lastCall = LastCallView{ID: dev.call.ID, End: end, At: stamp}
			time.AfterFunc(30*time.Second, d.markDirty)
		}
		dev.callOK = false
	case b.Event == "ringing":
		if !dev.callOK || dev.call.State != "ringing" {
			dev.call.Since = stamp
		}
		dev.call.State, dev.call.Caller, dev.call.Number = "ringing", caller, b.PhoneNumber
		dev.call.ID, dev.call.Waiting, dev.call.HandsFree = b.CallID, b.Waiting, slices.Clone(b.HandsFree)
		dev.call.ActionsAllowed = b.ActionsAllowed
		dev.callOK, dev.missedOK = true, false
	case b.Event == "talking":
		if !dev.callOK {
			dev.call.Since = stamp
		}
		if !dev.callOK || caller != "" {
			dev.call.Caller = caller
		}
		if !dev.callOK || b.PhoneNumber != "" {
			dev.call.Number = b.PhoneNumber
		}
		// An answered call keeps the name and number it rang with.
		dev.call.State = "talking"
		dev.call.ID, dev.call.Waiting, dev.call.HandsFree = b.CallID, b.Waiting, slices.Clone(b.HandsFree)
		dev.call.ActionsAllowed = b.ActionsAllowed
		dev.callOK, dev.missedOK = true, false
	case b.Event == "missedCall":
		dev.lastCall = LastCallView{ID: b.CallID, End: "missed", At: stamp}
		time.AfterFunc(30*time.Second, d.markDirty)
		dev.callOK = false
		dev.missed = MissedView{ID: b.CallID, Caller: caller, Number: b.PhoneNumber, At: stamp}
		dev.missedOK = true
		time.AfterFunc(10*time.Minute, d.markDirty)
	}
	pauseMedia, name := d.cfg.PauseMediaOnCall, dev.Name
	d.mu.Unlock()
	d.markDirty()
	if watch {
		d.endCall(c, true)
		go d.watchCallLink(dev, l)
	}

	m := d.callPlayers
	cancel := b.IsCancel.bool()
	if cancel || b.Event == "missedCall" {
		d.endCall(c, false)
		c.ringing = false
		if c.notice != 0 && d.notifier != nil {
			_ = d.notifier.Close(c.notice)
		}
		c.notice = 0
	}
	if cancel {
		return
	}
	switch b.Event {
	case "ringing", "talking":
		c.active = true
		if pauseMedia && m != nil {
			d.callPause.pause(m)
		}
		if b.Event == "talking" && c.notice != 0 && d.notifier != nil {
			// The user answered, so the ringing notification closes.
			_ = d.notifier.Close(c.notice)
			c.notice = 0
		}
		if b.Event == "ringing" {
			if !c.ringing {
				c.ringing = true
				d.emitAutomation(callAutomation("call.ringing", dev, b))
			}
			// A second ringing packet, with the number or the name, replaces
			// the first notification.
			c.notice = d.notify(desktop.Notification{
				AppName: name, Title: "Call from " + b.caller(), Body: callDetail(b, name),
				Category: "call.incoming", Urgency: 2, Timeout: -1, ReplacesID: c.notice,
			})
		}
	case "missedCall":
		d.emitAutomation(callAutomation("call.missed", dev, b))
		d.notify(desktop.Notification{
			AppName: name, Title: "Missed call from " + b.caller(), Body: callDetail(b, name),
			Category: "call.unanswered", Timeout: -1,
		})
	}
}

func (d *Daemon) watchCallLink(dev *Device, l *lan.Link) {
	<-l.Done()
	// Each watched link queues one cleanup, even when the phone-request queue is full.
	d.runContent(&d.content.mediaQ, math.MaxInt, func() { d.dropCall(dev, l) })
}

// dropCall ends the call state of the phone dev when the link l that
// reported the call drops. The phone cannot send the end of the call
// without the link. The ringing notification closes. The players that
// fluxd paused stay paused, because the call can still run, and fluxd
// forgets them, so that a later call does not play them.
func (d *Daemon) dropCall(dev *Device, l *lan.Link) {
	d.mu.Lock()
	c := d.calls[dev.ID]
	if c == nil || c.link != l {
		d.mu.Unlock()
		return
	}
	delete(d.calls, dev.ID)
	if dev.callOK {
		dev.lastCall = LastCallView{ID: dev.call.ID, End: "lost", At: now().Unix()}
		time.AfterFunc(30*time.Second, d.markDirty)
	}
	dev.callOK = false
	d.mu.Unlock()
	d.markDirty()
	d.endCall(c, true)
	if c.notice != 0 && d.notifier != nil {
		_ = d.notifier.Close(c.notice)
	}
}

// callDetail is the body of a call notification: the number when the
// title shows the name, and the phone.
func callDetail(b callBody, phone string) string {
	if strings.TrimSpace(b.ContactName) != "" && strings.TrimSpace(b.PhoneNumber) != "" {
		return b.PhoneNumber + " · " + phone
	}
	return phone
}

// SendNotification shows a notification on a device. The device shows the
// name of this computer as the app name.
func (d *Daemon) SendNotification(dev *Device, title, body string) error {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if title == "" {
		return apiErr("bad_params", "title is empty")
	}
	d.mu.Lock()
	accepts, name := dev.accepts(proto.TypeNotification), dev.Name
	d.mu.Unlock()
	if !accepts {
		return apiErr("not_supported", "%s does not show notifications from this computer. Update Flux for Android", name)
	}
	now := time.Now()
	ticker := title
	if body != "" {
		ticker = title + ": " + body
	}
	return d.send(dev, proto.New(proto.TypeNotification, map[string]any{
		"id":          "flux-" + strconv.FormatInt(now.UnixNano(), 36),
		"appName":     d.Name(),
		"title":       title,
		"text":        body,
		"ticker":      ticker,
		"isClearable": true,
		"time":        strconv.FormatInt(now.UnixMilli(), 10),
	}))
}

// callAutomation returns the automation event of kind for the call b of
// the phone dev.
func callAutomation(kind string, dev *Device, b callBody) automationEvent {
	return automationEvent{Kind: kind, Device: dev.ID, Env: map[string]string{
		"FLUX_CALLER": b.caller(), "FLUX_CALLER_NUMBER": b.PhoneNumber,
	}}
}
