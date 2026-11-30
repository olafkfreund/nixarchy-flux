package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"flux/internal/config"
	"flux/internal/desktop"
	"flux/internal/lan"
	"flux/internal/proto"
)

// testPNG returns the start of a PNG file with the byte b after it, so
// that each value makes a different image.
func testPNG(b byte) []byte {
	return append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR"), b)
}

func clipDaemon(t *testing.T, auto bool) (*Daemon, *memClipboard) {
	clip := &memClipboard{}
	return &Daemon{
		cfg:     &config.Config{AutoClipboard: auto},
		clip:    clip,
		clipDir: t.TempDir(),
		ctx:     t.Context(),
		devices: map[string]*Device{},
		logger:  log.New(io.Discard, "", 0),
	}, clip
}

func clipFiles(t *testing.T, dir string) int {
	names, err := filepath.Glob(filepath.Join(dir, "clip-*"))
	if err != nil {
		t.Fatal(err)
	}
	return len(names)
}

func TestClipImageHistory(t *testing.T) {
	d, _ := clipDaemon(t, true)
	for i := range maxClipImages + 2 {
		d.addClipLocked(ClipEntry{Text: fmt.Sprint("text ", i), Dir: "out"})
		if err := d.addClipImage(ClipEntry{Dir: "in"}, testPNG(byte(i)), "image/png"); err != nil {
			t.Fatal(err)
		}
	}
	images := 0
	for _, e := range d.clipboard {
		if e.Image != "" {
			images++
			if e.Text != "" {
				t.Errorf("image entry has text %q", e.Text)
			}
		}
	}
	if images != maxClipImages {
		t.Errorf("history has %d images, want %d", images, maxClipImages)
	}
	if n := clipFiles(t, d.clipDir); n != maxClipImages {
		t.Errorf("folder has %d images, want %d", n, maxClipImages)
	}
	if len(d.clipboard) != maxClipImages+maxClipImages+2 {
		t.Errorf("history has %d entries", len(d.clipboard))
	}

	// The same image again changes only the time of the top entry.
	top := d.clipboard[0]
	if err := d.addClipImage(ClipEntry{Dir: "in", Time: 99}, testPNG(maxClipImages+1), "image/png"); err != nil {
		t.Fatal(err)
	}
	if d.clipboard[0].Image != top.Image || d.clipboard[0].Time != 99 {
		t.Errorf("top entry %+v", d.clipboard[0])
	}
	if n := clipFiles(t, d.clipDir); n != maxClipImages {
		t.Errorf("folder has %d images after a repeat, want %d", n, maxClipImages)
	}
}

func TestClipHistoryDropsOldImages(t *testing.T) {
	d, _ := clipDaemon(t, true)
	if err := d.addClipImage(ClipEntry{Dir: "in"}, testPNG(1), "image/png"); err != nil {
		t.Fatal(err)
	}
	for i := range maxClipboard {
		d.addClipLocked(ClipEntry{Text: fmt.Sprint(i), Dir: "out"})
	}
	if len(d.clipboard) != maxClipboard {
		t.Fatalf("history has %d entries", len(d.clipboard))
	}
	if n := clipFiles(t, d.clipDir); n != 0 {
		t.Errorf("the image of a dropped entry stays on disk")
	}
}

func TestReceiveClipImage(t *testing.T) {
	d, clip := clipDaemon(t, true)
	dev := &Device{ID: "phone", Name: "Pixel 8", Paired: true}
	jpeg := []byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00")
	d.receiveClipImage(dev, &clipFetch{}, jpeg, false)
	waitIdle(t, d, &d.content.clipQ)
	if clip.mime != "image/jpeg" || !bytes.Equal(clip.image, jpeg) {
		t.Errorf("clipboard has %q as %s", clip.image, clip.mime)
	}
	if len(d.clipboard) != 1 || d.clipboard[0].Dir != "in" || d.clipboard[0].DeviceName != "Pixel 8" {
		t.Fatalf("history %+v", d.clipboard)
	}
	if filepath.Ext(d.clipboard[0].Image) != ".jpg" {
		t.Errorf("image path %s", d.clipboard[0].Image)
	}

	// Data that is not an image stays off the clipboard.
	clip.image, clip.mime = nil, ""
	d.receiveClipImage(dev, &clipFetch{}, []byte("#!/bin/sh\nrm -rf ~\n"), false)
	waitIdle(t, d, &d.content.clipQ)
	if clip.image != nil || len(d.clipboard) != 1 {
		t.Errorf("clipboard has %q, history has %d entries", clip.image, len(d.clipboard))
	}

	// Without automatic sync, the image goes only into the history.
	d.cfg.AutoClipboard = false
	d.receiveClipImage(dev, &clipFetch{}, testPNG(2), false)
	waitIdle(t, d, &d.content.clipQ)
	if clip.image != nil || len(d.clipboard) != 2 {
		t.Errorf("clipboard has %q, history has %d entries", clip.image, len(d.clipboard))
	}

	// An image that arrives after an unpair is dropped.
	d.cfg.AutoClipboard = true
	dev.Paired = false
	d.receiveClipImage(dev, &clipFetch{}, testPNG(3), false)
	waitIdle(t, d, &d.content.clipQ)
	if clip.image != nil || len(d.clipboard) != 2 {
		t.Errorf("unpaired: clipboard has %q, history has %d entries", clip.image, len(d.clipboard))
	}
}

// A text that a device copies after an image stays on the clipboard and at
// the top of the history, also when the image arrives after the text.
func TestClipTextStopsOlderImage(t *testing.T) {
	d, clip := clipDaemon(t, true)
	dev := &Device{ID: "phone", Name: "Pixel 8", Paired: true}
	ctx, cancel := context.WithCancel(context.Background())
	f := &clipFetch{cancel: cancel}
	d.content.clipImages = map[string]*clipFetch{dev.ID: f}
	d.handleClipboard(dev, proto.New(proto.TypeClipboard, map[string]any{"content": "newer text"}))
	if ctx.Err() == nil {
		t.Fatal("the text did not stop the image")
	}
	d.receiveClipImage(dev, f, testPNG(1), false)
	waitIdle(t, d, &d.content.clipQ)
	if clip.image != nil || clip.text != "newer text" {
		t.Errorf("clipboard has the text %q and the image %q", clip.text, clip.image)
	}
	if len(d.clipboard) != 1 || d.clipboard[0].Text != "newer text" {
		t.Errorf("history %+v", d.clipboard)
	}
}

// A text that a device copies while fluxd saves an older image keeps its
// job in the busy worker, and the image stays out of the history.
func TestClipTextDuringImageSave(t *testing.T) {
	d, clip := clipDaemon(t, true)
	dev := &Device{ID: "phone", Name: "Pixel 8", Paired: true}
	f := &clipFetch{cancel: func() {}}
	d.content.clipImages = map[string]*clipFetch{dev.ID: f}
	current := func() bool { return dev.Paired && !f.stale }

	// The worker runs an earlier job when the text comes.
	started, release := make(chan struct{}), make(chan struct{})
	d.runContent(&d.content.clipQ, 0, func() {
		close(started)
		<-release
	})
	<-started
	d.handleClipboard(dev, proto.New(proto.TypeClipboard, map[string]any{"content": "newer text"}))

	// These are the steps of receiveClipImage after its first check.
	if err := d.addClipImageIf(ClipEntry{Dir: "in", Device: dev.ID}, testPNG(1), "image/png", current); err != nil {
		t.Fatal(err)
	}
	if d.runContentIf(&d.content.clipQ, 0, current, func() { t.Error("the image job ran") }) {
		t.Error("the image replaced the job of the newer text")
	}
	close(release)
	waitIdle(t, d, &d.content.clipQ)
	if clip.image != nil || clip.text != "newer text" {
		t.Errorf("clipboard has the text %q and the image %q", clip.text, clip.image)
	}
	if len(d.clipboard) != 1 || d.clipboard[0].Text != "newer text" {
		t.Errorf("history %+v", d.clipboard)
	}
	if n := clipFiles(t, d.clipDir); n != 0 {
		t.Errorf("folder has %d images, want 0", n)
	}
}

func TestCopyClipImage(t *testing.T) {
	d, clip := clipDaemon(t, true)
	if err := d.addClipImage(ClipEntry{Dir: "in"}, testPNG(1), "image/png"); err != nil {
		t.Fatal(err)
	}
	if err := d.CopyClipImage(d.clipboard[0].Image); err != nil {
		t.Fatal(err)
	}
	if clip.mime != "image/png" || !bytes.Equal(clip.image, testPNG(1)) {
		t.Errorf("clipboard has %q as %s", clip.image, clip.mime)
	}

	// A path that is not in the history is refused.
	other := filepath.Join(t.TempDir(), "secret.png")
	if err := os.WriteFile(other, testPNG(2), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := d.CopyClipImage(other); err == nil {
		t.Error("copied a file that is not in the history")
	}
}

func TestRemoveClipImages(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"clip-a.png", "clip-b.jpg", "keep.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	removeClipImages(dir)
	if n := clipFiles(t, dir); n != 0 {
		t.Errorf("%d images stay", n)
	}
	if _, err := os.Stat(filepath.Join(dir, "keep.txt")); err != nil {
		t.Error("removed a file that is not a clipboard image")
	}
}

func TestClipPreview(t *testing.T) {
	d, clip := clipDaemon(t, true)
	long := strings.Repeat("é", maxClipPreview)
	d.addClipLocked(ClipEntry{Text: long, Dir: "out"})
	d.addClipLocked(ClipEntry{Text: "short", Dir: "out"})
	view := d.clipPreviewLocked()
	if view[0].Text != "short" || view[0].Truncated || view[0].Size != 0 {
		t.Errorf("short entry = %+v", view[0])
	}
	if !view[1].Truncated || view[1].Size != len(long) || len(view[1].Text) > maxClipPreview || !utf8.ValidString(view[1].Text) {
		t.Errorf("long entry: truncated %v, size %d, %d text bytes", view[1].Truncated, view[1].Size, len(view[1].Text))
	}
	if d.clipboard[1].Text != long {
		t.Error("the preview changed the history")
	}
	if view[0].ID == "" || view[0].ID == view[1].ID {
		t.Errorf("entry IDs %q and %q", view[0].ID, view[1].ID)
	}
	if err := d.CopyClip(view[1].ID); err != nil {
		t.Fatal(err)
	}
	if clip.text != long {
		t.Errorf("CopyClip put %d bytes on the clipboard, want %d", len(clip.text), len(long))
	}
	if err := d.CopyClip("missing"); err == nil {
		t.Error("CopyClip of a missing ID returned no error")
	}
}

// slowClipboard is a clipboard whose first Set waits for release.
type slowClipboard struct {
	memClipboard
	release chan struct{}
	started chan struct{}
	mu      sync.Mutex
	sets    []string
}

func (s *slowClipboard) Set(text string) error {
	s.mu.Lock()
	first := len(s.sets) == 0
	s.sets = append(s.sets, text)
	s.mu.Unlock()
	if first {
		close(s.started)
		<-s.release
	}
	return s.memClipboard.Set(text)
}

// TestClipboardWorkerKeepsNewest sends 3 texts while wl-copy runs. The
// clipboard ends with the newest text, and the text between is dropped.
func TestClipboardWorkerKeepsNewest(t *testing.T) {
	d, _ := clipDaemon(t, true)
	slow := &slowClipboard{release: make(chan struct{}), started: make(chan struct{})}
	d.clip = slow
	dev := &Device{ID: "phone", Name: "Pixel 8", Paired: true}
	for _, text := range []string{"A", "B", "C"} {
		d.handleClipboard(dev, proto.New(proto.TypeClipboard, map[string]any{"content": text}))
		if text == "A" {
			<-slow.started
		}
	}
	close(slow.release)
	waitIdle(t, d, &d.content.clipQ)
	if !slices.Equal(slow.sets, []string{"A", "C"}) || slow.text != "C" {
		t.Fatalf("sets %q, clipboard %q", slow.sets, slow.text)
	}
	if len(d.clipboard) != 3 || d.clipboard[0].Text != "C" {
		t.Fatalf("history %+v", d.clipboard)
	}
}

// TestClipboardWorkerChecksSwitch turns auto_clipboard off while a text
// waits. The text stays off the clipboard.
func TestClipboardWorkerChecksSwitch(t *testing.T) {
	d, _ := clipDaemon(t, true)
	slow := &slowClipboard{release: make(chan struct{}), started: make(chan struct{})}
	d.clip = slow
	dev := &Device{ID: "phone", Name: "Pixel 8", Paired: true}
	d.handleClipboard(dev, proto.New(proto.TypeClipboard, map[string]any{"content": "A"}))
	<-slow.started
	d.handleClipboard(dev, proto.New(proto.TypeClipboard, map[string]any{"content": "B"}))
	d.mu.Lock()
	d.cfg.AutoClipboard = false
	d.mu.Unlock()
	close(slow.release)
	waitIdle(t, d, &d.content.clipQ)
	if !slices.Equal(slow.sets, []string{"A"}) {
		t.Fatalf("sets %q", slow.sets)
	}
}

func TestClipboardWorkerChecksDevicePolicy(t *testing.T) {
	for _, kind := range []string{"text", "connect", "manual text", "image", "manual image", "shared text"} {
		t.Run(kind, func(t *testing.T) {
			d, clip := clipDaemon(t, true)
			dev := &Device{ID: "phone", Name: "Pixel 8", Paired: true}
			started, release := make(chan struct{}), make(chan struct{})
			d.runContent(&d.content.clipQ, 0, func() {
				close(started)
				<-release
			})
			<-started
			switch kind {
			case "text", "manual text":
				d.handleClipboard(dev, proto.New(proto.TypeClipboard, map[string]any{"content": "queued", "manual": kind == "manual text"}))
			case "connect":
				d.handleClipboard(dev, proto.New(proto.TypeClipboardConnect, map[string]any{"content": "queued", "timestamp": time.Now().UnixMilli()}))
			case "image", "manual image":
				d.receiveClipImage(dev, &clipFetch{}, testPNG(1), kind == "manual image")
			case "shared text":
				d.handleShare(dev, nil, proto.New(proto.TypeShare, map[string]any{"text": "queued"}))
			}
			d.mu.Lock()
			waiting := len(d.content.clipQ.jobs)
			d.cfg.Devices = map[string]map[string]bool{dev.ID: {"clipboard": false}}
			d.mu.Unlock()
			close(release)
			waitIdle(t, d, &d.content.clipQ)
			if waiting != 1 {
				t.Fatalf("queued %d clipboard writes, want 1", waiting)
			}
			want := ""
			if kind == "shared text" {
				want = "queued"
			}
			if clip.text != want || clip.image != nil {
				t.Fatalf("clipboard has text %q, image %q, want text %q and no image", clip.text, clip.image, want)
			}
		})
	}
}

func TestDisabledClipboardImageKeepsQueuedShare(t *testing.T) {
	d, _ := clipDaemon(t, false)
	slow := &slowClipboard{release: make(chan struct{}), started: make(chan struct{})}
	d.clip = slow
	dev := &Device{ID: "phone", Paired: true}
	d.handleShare(dev, nil, proto.New(proto.TypeShare, map[string]any{"text": "running"}))
	<-slow.started
	d.handleShare(dev, nil, proto.New(proto.TypeShare, map[string]any{"text": "queued"}))
	d.receiveClipImage(dev, &clipFetch{}, testPNG(1), false)
	close(slow.release)
	waitIdle(t, d, &d.content.clipQ)
	if slow.text != "queued" || slow.image != nil {
		t.Fatalf("clipboard has text %q and image %q, want the queued text", slow.text, slow.image)
	}
}

func TestClipHistoryTextLimit(t *testing.T) {
	d, _ := clipDaemon(t, true)
	for i := range 40 {
		d.addClipLocked(ClipEntry{Text: strings.Repeat(string(rune('a'+i%26)), 1<<20) + fmt.Sprint(i), Dir: "in"})
	}
	total := 0
	for _, e := range d.clipboard {
		total += len(e.Text)
	}
	if total > maxClipText || len(d.clipboard) == 0 || !strings.HasSuffix(d.clipboard[0].Text, "39") {
		t.Fatalf("%d entries with %d bytes", len(d.clipboard), total)
	}
}

// TestConnectClipboardText checks that a device that connects gets only
// the text that Watch reported, and no text after an image copy.
func TestConnectClipboardText(t *testing.T) {
	d, _ := clipDaemon(t, false)
	d.onLocalClipboard("normal text", desktop.BootTime())
	if d.content.lastClip != "normal text" {
		t.Fatalf("last text %q", d.content.lastClip)
	}
	d.onLocalImage(testPNG(1), "image/png", desktop.BootTime())
	if d.content.lastClip != "" {
		t.Fatalf("last text after an image %q", d.content.lastClip)
	}
}

// TestLargeLocalText checks that a local copy above maxSentText stays in
// the history, and that a device that connects gets no text.
func TestLargeLocalText(t *testing.T) {
	d, _ := clipDaemon(t, true)
	d.onLocalClipboard("small text", desktop.BootTime())
	large := strings.Repeat("a", maxSentText+1)
	d.onLocalClipboard(large, desktop.BootTime())
	if d.content.lastClip != "" {
		t.Fatalf("last text has %d bytes", len(d.content.lastClip))
	}
	if len(d.clipboard) != 2 || d.clipboard[0].Text != large {
		t.Fatalf("history has %d entries", len(d.clipboard))
	}
}

// TestLocalClipNamesItsDevices checks that a local copy names the devices
// that clipboard sync sent it to: a connected device, and not an offline
// device. A text that is too large to send names no device.
func TestLocalClipNamesItsDevices(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	onDesk, onPhone, _, phoneID := linkPair(t, ctx)
	go onPhone.Receive(func(*proto.Packet) {})

	d, _ := clipDaemon(t, true)
	d.devices[phoneID] = &Device{ID: phoneID, Name: "Pixel 8", Paired: true, link: onDesk}
	d.devices["tablet"] = &Device{ID: "tablet", Name: "Galaxy Tab", Paired: true}
	d.onLocalClipboard("yay -S flux-git", desktop.BootTime())
	if e := d.clipboard[0]; e.Device != "" || !slices.Equal(e.To, []string{phoneID}) {
		t.Fatalf("entry %+v", e)
	}
	// The same text again keeps 1 entry and adds a device that connected.
	d.devices["tablet"].link = onDesk
	d.onLocalClipboard("yay -S flux-git", desktop.BootTime())
	want := []string{phoneID, "tablet"}
	slices.Sort(want)
	if len(d.clipboard) != 1 || !slices.Equal(d.clipboard[0].To, want) {
		t.Fatalf("history %+v", d.clipboard)
	}
	d.onLocalClipboard(strings.Repeat("a", maxSentText+1), desktop.BootTime())
	if e := d.clipboard[0]; len(e.To) != 0 {
		t.Fatalf("a text that fluxd did not send names %q", e.To)
	}
}

// connectClip returns the flux.clipboard.connect packet of a device that
// copied text at the time at.
func connectClip(text string, at time.Time) *proto.Packet {
	return proto.New(proto.TypeClipboardConnect, map[string]any{"content": text, "timestamp": at.UnixMilli()})
}

// TestConnectClipboardTwoDevices checks that a device that connects with
// an older copy does not replace a newer text or image of another device,
// a newer shared text, or a newer desktop copy.
func TestConnectClipboardTwoDevices(t *testing.T) {
	d, clip := clipDaemon(t, true)
	phone := &Device{ID: "phone", Name: "Pixel 8", Paired: true}
	mac := &Device{ID: "mac", Name: "MacBook", Paired: true}
	older := time.Now().Add(-time.Minute)

	// The phone text comes after the copy on the Mac.
	d.handleClipboard(phone, proto.New(proto.TypeClipboard, map[string]any{"content": "phone text"}))
	d.handleClipboard(mac, connectClip("mac text", older))
	waitIdle(t, d, &d.content.clipQ)
	if clip.text != "phone text" {
		t.Errorf("clipboard has %q, want the phone text", clip.text)
	}
	if len(d.clipboard) != 1 || d.clipboard[0].Device != phone.ID {
		t.Fatalf("history %+v", d.clipboard)
	}

	// The phone image comes after the copy on the Mac.
	at := time.Now()
	d.receiveClipImage(phone, &clipFetch{}, testPNG(1), false)
	d.handleClipboard(mac, connectClip("mac text", at))
	waitIdle(t, d, &d.content.clipQ)
	if clip.image == nil || clip.text != "phone text" {
		t.Errorf("clipboard has the text %q and the image %q", clip.text, clip.image)
	}
	if len(d.clipboard) != 2 || d.clipboard[0].Image == "" {
		t.Fatalf("history %+v", d.clipboard)
	}

	// A shared text or a desktop copy is newer than the copy on the Mac.
	// Each case starts with a new daemon, so that no other clipboard makes
	// the copy on the Mac stale.
	for _, c := range []struct {
		name  string
		newer func(d *Daemon)
		want  string
	}{
		{"shared text", func(d *Daemon) { d.receiveText(phone, "shared text") }, "shared text"},
		{"desktop text", func(d *Daemon) { d.onLocalClipboard("desktop text", desktop.BootTime()) }, ""},
		{"desktop image", func(d *Daemon) { d.onLocalImage(testPNG(2), "image/png", desktop.BootTime()) }, ""},
	} {
		d, clip := clipDaemon(t, true)
		d.ctx = t.Context()
		c.newer(d)
		d.handleClipboard(mac, connectClip("mac text", older))
		waitIdle(t, d, &d.content.clipQ)
		if clip.text != c.want || len(d.clipboard) != 1 || d.clipboard[0].Device == mac.ID {
			t.Errorf("%s: clipboard has %q, history %+v", c.name, clip.text, d.clipboard)
		}
	}
}

// A clip that the user sends with Send on the phone goes on the clipboard
// also without automatic sync, as a shared text with a notification. A clip
// of the sync stays off the clipboard, and the clipboard switch of the
// device still applies.
func TestManualClipboard(t *testing.T) {
	d, clip := clipDaemon(t, false)
	srv := withNotifier(t, d)
	phone := &Device{ID: "phone", Name: "Pixel 8", Paired: true}
	d.handleClipboard(phone, proto.New(proto.TypeClipboard, map[string]any{"content": "synced text"}))
	waitIdle(t, d, &d.content.clipQ)
	if clip.text != "" {
		t.Fatalf("a synced clip without auto_clipboard set %q", clip.text)
	}
	d.handleClipboard(phone, proto.New(proto.TypeClipboard, map[string]any{"content": "git push origin ui-shell", "manual": true}))
	waitIdle(t, d, &d.content.clipQ)
	if clip.text != "git push origin ui-shell" {
		t.Fatalf("clipboard has %q", clip.text)
	}
	if d.clipboard[0].Source != "share" || d.clipboard[1].Source != "" {
		t.Fatalf("history %+v", d.clipboard)
	}
	waitFor(t, "the notification", func() bool {
		return slices.Contains(srv.notes(), "Clipboard from Pixel 8|git push origin ui-shell")
	})

	d.receiveClipImage(phone, &clipFetch{}, testPNG(4), true)
	waitIdle(t, d, &d.content.clipQ)
	if !bytes.Equal(clip.image, testPNG(4)) {
		t.Fatalf("the manual image is not on the clipboard")
	}
	waitFor(t, "the image notification", func() bool { return slices.Contains(srv.notes(), "Image from Pixel 8|On the clipboard") })

	// The clipboard switch of the device is off.
	d.cfg.Devices = map[string]map[string]bool{phone.ID: {"clipboard": false}}
	d.handleClipboard(phone, proto.New(proto.TypeClipboard, map[string]any{"content": "blocked", "manual": true}))
	waitIdle(t, d, &d.content.clipQ)
	if clip.text == "blocked" {
		t.Fatal("a manual clip passed the clipboard switch of the device")
	}
}

// A link from the phone opens in the browser, and a notification names the
// phone. A link that does not open shows the error.
func TestOpenLinkNotifies(t *testing.T) {
	d, _ := clipDaemon(t, false)
	srv := withNotifier(t, d)
	var opened []string
	open := openWebLink
	openWebLink = func(link string) error {
		opened = append(opened, link)
		if strings.Contains(link, "fail") {
			return errors.New("xdg-open failed")
		}
		return nil
	}
	t.Cleanup(func() { openWebLink = open })
	phone := &Device{ID: "phone", Name: "Pixel 8", Paired: true}
	d.openLink(phone, "https://omarchy.org/manual")
	d.openLink(phone, "https://example.com/fail")
	waitFor(t, "2 notifications", func() bool { return len(srv.notes()) == 2 })
	want := []string{
		"Link from Pixel 8|Opened in the browser: https://omarchy.org/manual",
		"Could not open a link from Pixel 8|https://example.com/fail\nxdg-open failed",
	}
	if got := srv.notes(); !slices.Equal(got, want) || len(opened) != 2 {
		t.Fatalf("notifications %q, opened %q", got, opened)
	}
}

// TestConnectClipboardCopyTime checks that fluxd orders the copies that
// devices send when they connect by the time of each copy.
func TestConnectClipboardCopyTime(t *testing.T) {
	d, clip := clipDaemon(t, true)
	phone := &Device{ID: "phone", Name: "Pixel 8", Paired: true}
	mac := &Device{ID: "mac", Name: "MacBook", Paired: true}
	now := time.Now()

	// The phone copied after the Mac, so the phone text wins.
	d.handleClipboard(mac, connectClip("mac text", now.Add(-2*time.Minute)))
	d.handleClipboard(phone, connectClip("phone text", now.Add(-time.Minute)))
	waitIdle(t, d, &d.content.clipQ)
	if clip.text != "phone text" || len(d.clipboard) != 2 {
		t.Fatalf("clipboard has %q, history %+v", clip.text, d.clipboard)
	}

	// The same copy again after a reconnect changes nothing.
	d.handleClipboard(mac, connectClip("mac text", now.Add(-2*time.Minute)))
	waitIdle(t, d, &d.content.clipQ)
	if clip.text != "phone text" || len(d.clipboard) != 2 || d.clipboard[0].Text != "phone text" {
		t.Fatalf("clipboard has %q, history %+v", clip.text, d.clipboard)
	}

	// A copy time after now counts as now, so a device clock that is ahead
	// does not make the next copies stale.
	d.handleClipboard(mac, connectClip("mac text from the future", now.Add(time.Hour)))
	d.handleClipboard(phone, connectClip("new phone text", time.Now().Add(time.Second)))
	waitIdle(t, d, &d.content.clipQ)
	if clip.text != "new phone text" {
		t.Errorf("clipboard has %q, want the new phone text", clip.text)
	}
}

func TestDeleteClip(t *testing.T) {
	d, _ := clipDaemon(t, true)
	d.snippetsDir = t.TempDir()

	d.addClipLocked(ClipEntry{Text: "text 1", Dir: "out"})
	textID := d.clipboard[0].ID
	if err := d.addClipImage(ClipEntry{Dir: "in"}, testPNG(1), "image/png"); err != nil {
		t.Fatal(err)
	}
	imageID := d.clipboard[0].ID

	if len(d.clipboard) != 2 || clipFiles(t, d.clipDir) != 1 {
		t.Fatalf("expected 2 entries and 1 file, got %d entries, %d files", len(d.clipboard), clipFiles(t, d.clipDir))
	}

	// Delete image entry.
	if err := d.deleteClip(imageID); err != nil {
		t.Fatalf("deleteClip image: %v", err)
	}
	if len(d.clipboard) != 1 || d.clipboard[0].ID != textID {
		t.Fatalf("expected 1 entry left, got %+v", d.clipboard)
	}
	if n := clipFiles(t, d.clipDir); n != 0 {
		t.Errorf("image file not deleted, count: %d", n)
	}

	// Delete text entry.
	if err := d.deleteClip(textID); err != nil {
		t.Fatalf("deleteClip text: %v", err)
	}
	if len(d.clipboard) != 0 {
		t.Fatalf("expected 0 entries left, got %+v", d.clipboard)
	}

	// Delete unknown ID returns not_found error.
	err := d.deleteClip("missing")
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != "not_found" {
		t.Errorf("delete missing ID: want not_found error, got %v", err)
	}

	// Delete pinned entry.
	d.addClipLocked(ClipEntry{Text: "pinned text", Dir: "out"})
	pinnedID := d.clipboard[0].ID
	if _, err := d.pinClip(pinnedID, 0); err != nil {
		t.Fatal(err)
	}
	if len(d.snippets) != 1 {
		t.Fatalf("expected 1 snippet, got %d", len(d.snippets))
	}
	if err := d.deleteClip(pinnedID); err != nil {
		t.Fatalf("deleteClip pinned: %v", err)
	}
	if len(d.clipboard) != 0 || len(d.snippets) != 0 {
		t.Fatalf("expected 0 clips and 0 snippets, got %d clips, %d snippets", len(d.clipboard), len(d.snippets))
	}
}

func TestClearClips(t *testing.T) {
	d, _ := clipDaemon(t, true)
	d.snippetsDir = t.TempDir()

	d.addClipLocked(ClipEntry{Text: "clip 1", Dir: "out"})
	id1 := d.clipboard[0].ID
	d.addClipLocked(ClipEntry{Text: "clip 2", Dir: "out"})
	if err := d.addClipImage(ClipEntry{Dir: "in"}, testPNG(1), "image/png"); err != nil {
		t.Fatal(err)
	}

	// Pin clip 1 as snippet.
	if _, err := d.pinClip(id1, 0); err != nil {
		t.Fatal(err)
	}

	if len(d.clipboard) != 3 || len(d.snippets) != 1 || clipFiles(t, d.clipDir) != 1 {
		t.Fatalf("setup failed: %d clips, %d snippets, %d files", len(d.clipboard), len(d.snippets), clipFiles(t, d.clipDir))
	}

	// Clear unpinned clipboard history only.
	if err := d.clearClips(false); err != nil {
		t.Fatalf("clearClips(false): %v", err)
	}
	if len(d.clipboard) != 0 {
		t.Errorf("expected empty clipboard, got %d entries", len(d.clipboard))
	}
	if n := clipFiles(t, d.clipDir); n != 0 {
		t.Errorf("expected 0 clip files, got %d", n)
	}
	if len(d.snippets) != 1 {
		t.Errorf("expected snippets preserved, got %d", len(d.snippets))
	}

	// Clear all including snippets.
	if err := d.clearClips(true); err != nil {
		t.Fatalf("clearClips(true): %v", err)
	}
	if len(d.snippets) != 0 {
		t.Errorf("expected empty snippets, got %d", len(d.snippets))
	}

	// Test via Call API.
	d.addClipLocked(ClipEntry{Text: "call test", Dir: "out"})
	callID := d.clipboard[0].ID
	if _, err := d.Call(t.Context(), "clipboard.delete", []byte(fmt.Sprintf(`{"id":%q}`, callID))); err != nil {
		t.Fatalf("Call clipboard.delete: %v", err)
	}
	if len(d.clipboard) != 0 {
		t.Errorf("expected empty clipboard after API delete")
	}

	d.addClipLocked(ClipEntry{Text: "call test 2", Dir: "out"})
	if _, err := d.Call(t.Context(), "clipboard.clear", []byte(`{}`)); err != nil {
		t.Fatalf("Call clipboard.clear: %v", err)
	}
	if len(d.clipboard) != 0 {
		t.Errorf("expected empty clipboard after API clear")
	}
}

func TestClipboardLimitSetting(t *testing.T) {
	d, _ := clipDaemon(t, true)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	// Default is 50.
	if d.cfg.ClipLimit() != config.DefaultClipboardLimit {
		t.Errorf("default limit %d, want %d", d.cfg.ClipLimit(), config.DefaultClipboardLimit)
	}

	// Change limit to 5.
	if err := d.setSetting("clipboardLimit", 5); err != nil {
		t.Fatalf("setSetting clipboardLimit 5: %v", err)
	}
	if d.cfg.ClipLimit() != 5 {
		t.Errorf("limit %d, want 5", d.cfg.ClipLimit())
	}

	// Add 8 entries.
	for i := range 8 {
		d.addClipLocked(ClipEntry{Text: fmt.Sprint("item ", i), Dir: "out"})
	}
	if len(d.clipboard) != 5 {
		t.Fatalf("expected 5 items kept, got %d", len(d.clipboard))
	}
	// The newest entry is "item 7".
	if d.clipboard[0].Text != "item 7" {
		t.Errorf("top item %q, want 'item 7'", d.clipboard[0].Text)
	}

	// Reduce limit to 3. It should trim immediately.
	if err := d.setSetting("clipboardLimit", 3); err != nil {
		t.Fatalf("setSetting clipboardLimit 3: %v", err)
	}
	if len(d.clipboard) != 3 {
		t.Fatalf("expected 3 items after trim, got %d", len(d.clipboard))
	}

	// Invalid limits.
	if err := d.setSetting("clipboardLimit", 0); err == nil {
		t.Errorf("limit 0 should fail")
	}
	if err := d.setSetting("clipboardLimit", 501); err == nil {
		t.Errorf("limit 501 should fail")
	}
	if err := d.setSetting("clipboardLimit", "not a number"); err == nil {
		t.Errorf("string limit should fail")
	}
}

// phoneTexts starts reading the link and returns the contents of its
// packets of type typ, in order.
func phoneTexts(l *lan.Link, typ string) <-chan string {
	out := make(chan string, 16)
	go l.Receive(func(p *proto.Packet) {
		var b struct {
			Content string `json:"content"`
		}
		if p.Type == typ && p.Decode(&b) == nil {
			out <- b.Content
		}
	})
	return out
}

// next returns the next text, or fails after 5 seconds.
func next(t *testing.T, ch <-chan string) string {
	t.Helper()
	select {
	case s := <-ch:
		return s
	case <-time.After(5 * time.Second):
		t.Fatal("no packet within 5 seconds")
		return ""
	}
}

// wait fails the test when ch does not close or send within 5 seconds.
func wait(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out: %s", what)
	}
}

// afterGrace is the boot time of a copy made just after the grace of the
// last resume.
func afterGrace(d *Daemon) time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.resumedAt + resumeGrace + time.Millisecond
}

// A paused text copy goes nowhere: no send, no entry, no last text. It
// still updates lastClipAt. The next copy after the resume syncs.
func TestPausedText(t *testing.T) {
	onDesk, onPhone, _, phoneID := linkPair(t, t.Context())
	got := phoneTexts(onPhone, proto.TypeClipboard)
	d, _ := clipDaemon(t, true)
	d.devices[phoneID] = &Device{ID: phoneID, Name: "Pixel 8", Paired: true, link: onDesk}
	d.onLocalClipboard("before", desktop.BootTime())
	if err := d.PauseClipboard(); err != nil {
		t.Fatal(err)
	}
	if d.content.lastClip != "" {
		t.Fatalf("the pause kept the last text %q", d.content.lastClip)
	}
	local, at := d.lastLocalClip, d.lastClipAt
	d.onLocalClipboard("secret", desktop.BootTime())
	if len(d.clipboard) != 1 || d.clipboard[0].Text != "before" || d.content.lastClip != "" || !d.lastLocalClip.Equal(local) || !d.lastClipAt.After(at) {
		t.Fatalf("history %+v, last text %q", d.clipboard, d.content.lastClip)
	}
	if err := d.ResumeClipboard(false); err != nil {
		t.Fatal(err)
	}
	d.onLocalClipboard("after", afterGrace(d))
	for _, want := range []string{"before", "after"} {
		if s := next(t, got); s != want {
			t.Fatalf("the phone got %q, want %q", s, want)
		}
	}
}

// A paused image copy leaves no entry, no file, and starts no send.
func TestPausedImage(t *testing.T) {
	d, _ := clipDaemon(t, true)
	d.devices["phone"] = &Device{ID: "phone", Paired: true}
	d.onLocalClipboard("before", desktop.BootTime())
	if err := d.PauseClipboard(); err != nil {
		t.Fatal(err)
	}
	local, at := d.lastLocalClip, d.lastClipAt
	d.onLocalImage(testPNG(1), "image/png", desktop.BootTime())
	if len(d.clipboard) != 1 || clipFiles(t, d.clipDir) != 0 || d.clipSend != nil || !d.lastLocalClip.Equal(local) || !d.lastClipAt.After(at) {
		t.Fatalf("history %+v, %d files", d.clipboard, clipFiles(t, d.clipDir))
	}
}

// A record that arrives after the resume but was made before it, or in
// the grace after it, is a paused copy, over any number of cycles.
func TestLateRecordsAfterResume(t *testing.T) {
	d, _ := clipDaemon(t, true)
	before := desktop.BootTime()
	_ = d.PauseClipboard()
	paused := desktop.BootTime()
	_ = d.ResumeClipboard(false)
	for _, at := range []time.Duration{before, paused, d.resumedAt, d.resumedAt + resumeGrace} {
		d.onLocalClipboard(fmt.Sprint("late ", at), at)
		d.onLocalImage(testPNG(1), "image/png", at)
	}
	grace1 := afterGrace(d)
	time.Sleep(2 * time.Millisecond)
	_ = d.PauseClipboard()
	_ = d.ResumeClipboard(false)
	// grace1 is after cycle 1's grace but inside cycle 2's.
	for _, at := range []time.Duration{paused, grace1} {
		d.onLocalClipboard("first cycle", at)
	}
	if len(d.clipboard) != 0 || clipFiles(t, d.clipDir) != 0 || d.content.lastClip != "" {
		t.Fatalf("history %+v", d.clipboard)
	}
	d.onLocalClipboard("new", afterGrace(d))
	if len(d.clipboard) != 1 || d.clipboard[0].Text != "new" || d.content.lastClip != "new" {
		t.Fatalf("history %+v, last text %q", d.clipboard, d.content.lastClip)
	}
}

// The pause clears the last text: a connect while paused and after the
// resume sends nothing until a new copy.
func TestConnectAfterPause(t *testing.T) {
	onDesk, onPhone, _, _ := linkPair(t, t.Context())
	got := phoneTexts(onPhone, proto.TypeClipboardConnect)
	d, _ := clipDaemon(t, true)
	d.onLocalClipboard("before", desktop.BootTime())
	_ = d.PauseClipboard()
	// Only the pause check may stop this send.
	d.mu.Lock()
	d.content.lastClip, d.lastLocalClip = "stale", time.Now()
	d.mu.Unlock()
	d.sendConnectClipboard(onDesk)
	d.mu.Lock()
	d.content.lastClip = ""
	d.mu.Unlock()
	_ = d.ResumeClipboard(false)
	d.sendConnectClipboard(onDesk)
	d.onLocalClipboard("after", afterGrace(d))
	d.sendConnectClipboard(onDesk)
	if s := next(t, got); s != "after" {
		t.Fatalf("the phone got %q on connect", s)
	}
}

// A pause after an image's admission leaves no entry and no file and
// starts no send, also with a resume right after it.
func TestPauseAfterImageAdmission(t *testing.T) {
	for _, resume := range []bool{false, true} {
		d, _ := clipDaemon(t, true)
		d.clipHook = func(stage string) {
			if stage == "image" {
				_ = d.PauseClipboard()
				if resume {
					_ = d.ResumeClipboard(false)
				}
			}
		}
		d.onLocalImage(testPNG(2), "image/png", desktop.BootTime())
		if len(d.clipboard) != 0 || clipFiles(t, d.clipDir) != 0 || d.clipSend != nil {
			t.Fatalf("resume %v: history %+v", resume, d.clipboard)
		}
	}
}

// A pause between 2 links of a text stops before the second.
func TestPauseBetweenTextLinks(t *testing.T) {
	desk1, phone1, _, id1 := linkPair(t, t.Context())
	desk2, phone2, _, id2 := linkPair(t, t.Context())
	got1, got2 := phoneTexts(phone1, proto.TypeClipboard), phoneTexts(phone2, proto.TypeClipboard)
	d, _ := clipDaemon(t, true)
	d.devices[id1] = &Device{ID: id1, Paired: true, link: desk1}
	d.devices[id2] = &Device{ID: id2, Paired: true, link: desk2}
	n := 0
	d.clipHook = func(stage string) {
		if stage == "text" {
			if n++; n == 2 {
				// A pause and a resume: only the generation shows the pause.
				_ = d.PauseClipboard()
				_ = d.ResumeClipboard(false)
			}
		}
	}
	d.onLocalClipboard("one link", desktop.BootTime())
	d.clipHook = nil
	d.onLocalClipboard("both", afterGrace(d))
	first := []string{next(t, got1), next(t, got2)}
	slices.Sort(first)
	if !slices.Equal(first, []string{"both", "one link"}) {
		t.Fatalf("the first texts %q", first)
	}
}

// A pause while the phone has the offer and the transfer runs cancels the
// automatic image. The phone never fetches the payload, so only the pause
// ends the send well before the 20 seconds of the payload wait.
func TestPauseDuringImageSend(t *testing.T) {
	for _, owned := range []bool{false, true} {
		t.Run(fmt.Sprint("owned=", owned), func(t *testing.T) {
			onDesk, onPhone, _, phoneID := linkPair(t, t.Context())
			d, _ := clipDaemon(t, true)
			d.devices[phoneID] = &Device{ID: phoneID, Name: "phone", Paired: true, link: onDesk, Incoming: []string{proto.TypeFluxClipboardImage}}
			offered, ended := make(chan struct{}), make(chan struct{})
			go onPhone.Receive(func(p *proto.Packet) {
				if p.Type == proto.TypeFluxClipboardImage {
					close(offered)
				}
			})
			d.clipHook = func(stage string) {
				if stage == "image-end" {
					close(ended)
				}
			}
			d.onLocalImage(testPNG(3), "image/png", desktop.BootTime())
			wait(t, offered, "the phone gets the offer")
			select {
			case <-ended:
				t.Fatal("the send ended before the pause")
			default:
			}
			if owned {
				if _, err := d.PauseClipboardOwned("job", 3600); err != nil {
					t.Fatal(err)
				}
				defer d.ResumeClipboardOwned("job")
			} else if err := d.PauseClipboard(); err != nil {
				t.Fatal(err)
			}
			wait(t, ended, "the pause ends the send")
			if d.clipSend != nil {
				t.Fatal("the send is still registered")
			}
		})
	}
}

// An old text callback held after its admission can't cancel a newer
// automatic image. The image is registered directly, so the phone's
// handling of the late text can't cancel its fetch and blur the check.
func TestOldTextKeepsNewerImage(t *testing.T) {
	onDesk, onPhone, _, phoneID := linkPair(t, t.Context())
	got := phoneTexts(onPhone, proto.TypeClipboard)
	d, _ := clipDaemon(t, true)
	d.devices[phoneID] = &Device{ID: phoneID, Paired: true, link: onDesk}
	held, release := make(chan struct{}), make(chan struct{})
	d.clipHook = func(stage string) {
		if stage == "text" {
			close(held)
			<-release
		}
	}
	done := make(chan struct{})
	go func() { d.onLocalClipboard("old text", desktop.BootTime()); close(done) }()
	wait(t, held, "the old text reaches its check")
	d.mu.Lock()
	gen := d.clipGen
	d.mu.Unlock()
	ictx, icancel, ok := d.newClipSend(true, gen)
	defer icancel()
	close(release)
	wait(t, done, "the old text ends")
	if !ok || ictx.Err() != nil {
		t.Fatal("the old text cancelled the newer image")
	}
	if s := next(t, got); s != "old text" {
		t.Fatalf("the phone got %q", s)
	}
}

// A failed image save leaves no file and no entry. The size limit makes the
// write fail after the file exists, with part of the data in it.
func TestFailedImageSave(t *testing.T) {
	signal.Ignore(syscall.SIGXFSZ)
	t.Cleanup(func() { signal.Reset(syscall.SIGXFSZ) })
	var old syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Setrlimit(syscall.RLIMIT_FSIZE, &old) })
	d, _ := clipDaemon(t, true)
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 1024, Max: old.Max}); err != nil {
		t.Skip("no file size limit:", err)
	}
	err := d.addClipImage(ClipEntry{Dir: "out"}, append(testPNG(5), make([]byte, 64<<10)...), "image/png")
	_ = syscall.Setrlimit(syscall.RLIMIT_FSIZE, &old)
	if err == nil {
		t.Fatal("the save worked past the size limit")
	}
	if len(d.clipboard) != 0 || clipFiles(t, d.clipDir) != 0 {
		t.Fatalf("history %+v, %d files", d.clipboard, clipFiles(t, d.clipDir))
	}
}

// A pause before the save writes no file at all.
func TestImageSaveNotWrittenWhenPaused(t *testing.T) {
	d, _ := clipDaemon(t, true)
	if err := d.addClipImageIf(ClipEntry{Dir: "out"}, testPNG(8), "image/png", func() bool { return false }); err != nil {
		t.Fatal(err)
	}
	if len(d.clipboard) != 0 || clipFiles(t, d.clipDir) != 0 {
		t.Fatalf("history %+v", d.clipboard)
	}
}

// Manual sends work while paused and enter the history; they never set
// the last text.
func TestManualSendWhilePaused(t *testing.T) {
	ctx := t.Context()
	onDesk, onPhone, deskID, phoneID := linkPair(t, ctx)
	a, clipA := clipDaemon(t, true)
	b, clipB := clipDaemon(t, true)
	phoneDev := &Device{ID: phoneID, Name: "phone", Paired: true, link: onDesk, Incoming: []string{proto.TypeFluxClipboardImage}}
	deskDev := &Device{ID: deskID, Name: "desk", Paired: true, link: onPhone, Incoming: []string{proto.TypeFluxClipboardImage}}
	a.devices[phoneID], b.devices[deskID] = phoneDev, deskDev
	go onDesk.Receive(func(p *proto.Packet) { a.handlePacket(phoneDev, onDesk, p) })
	go onPhone.Receive(func(p *proto.Packet) { b.handlePacket(deskDev, onPhone, p) })
	_ = a.PauseClipboard()
	if err := a.SendClipboard(phoneDev, "manual text"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the manual text", func() bool {
		clipB.mu.Lock()
		defer clipB.mu.Unlock()
		return clipB.text == "manual text"
	})
	img := append(testPNG(6), bytes.Repeat([]byte{0xef}, 100_000)...)
	_ = clipA.SetImage(img, "image/png")
	if err := a.SendClipboard(phoneDev, ""); err != nil {
		t.Fatal(err)
	}
	if got := waitImage(t, clipB); !bytes.Equal(got, img) {
		t.Fatalf("the phone got %d bytes", len(got))
	}
	if len(a.clipboard) != 2 || a.content.lastClip != "" {
		t.Fatalf("history %+v, last text %q", a.clipboard, a.content.lastClip)
	}
}

// A pause cancels only an automatic image. An automatic image replaces
// a manual one, and a stale generation registers nothing.
func TestClipSendKinds(t *testing.T) {
	d, _ := clipDaemon(t, true)
	mctx, mcancel, _ := d.newClipSend(false, 0)
	defer mcancel()
	_ = d.PauseClipboard()
	if mctx.Err() != nil {
		t.Fatal("the pause cancelled a manual image")
	}
	_ = d.ResumeClipboard(false)
	if _, _, ok := d.newClipSend(true, d.clipGen-1); ok || mctx.Err() != nil {
		t.Fatal("a stale automatic send registered or cancelled the manual one")
	}
	actx, acancel, ok := d.newClipSend(true, d.clipGen)
	defer acancel()
	if !ok || mctx.Err() == nil {
		t.Fatal("an automatic image did not replace the manual one")
	}
	_ = d.PauseClipboard()
	if actx.Err() == nil {
		t.Fatal("the pause did not cancel the automatic image")
	}
}

// Settings and SIGHUP leave the pause as it is.
func TestPauseSurvivesSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	d, _ := clipDaemon(t, true)
	_ = d.PauseClipboard()
	for _, on := range []bool{false, true} {
		if err := d.setSetting("autoClipboard", on); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Reload(); err != nil {
		t.Fatal(err)
	}
	if !d.clipPaused {
		t.Fatal("a setting or a reload ended the pause")
	}
}

// A resume while syncing opens no new grace.
func TestResumeWhileSyncing(t *testing.T) {
	d, _ := clipDaemon(t, true)
	_ = d.PauseClipboard()
	_ = d.ResumeClipboard(false)
	first := d.resumedAt
	time.Sleep(2 * time.Millisecond)
	_ = d.ResumeClipboard(false)
	if d.resumedAt != first {
		t.Fatalf("resumedAt moved from %v to %v", first, d.resumedAt)
	}
}

// The marker keeps the pause over a restart, and a failed write or
// removal gives not_saved with the pause in memory as asked.
func TestClipPauseMarker(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flux", "clipboard-paused")
	d, _ := clipDaemon(t, true)
	d.loadClipPause(path)
	if d.clipPaused {
		t.Fatal("paused without a marker")
	}
	if err := d.PauseClipboard(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("marker %v %v", fi, err)
	}
	e, _ := clipDaemon(t, true)
	e.loadClipPause(path)
	if !e.clipPaused {
		t.Fatal("a restart resumed")
	}
	if err := d.ResumeClipboard(false); err != nil {
		t.Fatal(err)
	}
	if err := d.ResumeClipboard(false); err != nil {
		t.Fatal("a second resume:", err)
	}
	// A marker that can't be read fails closed.
	f, _ := clipDaemon(t, true)
	plain := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(plain, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f.loadClipPause(filepath.Join(plain, "marker")) // ENOTDIR
	if !f.clipPaused {
		t.Fatal("an unreadable marker did not pause")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the marker stays: %v", err)
	}

	ro := t.TempDir()
	d.clipPauseFile = filepath.Join(ro, "clipboard-paused")
	if err := os.Chmod(ro, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(ro, 0o700) })
	if err := d.PauseClipboard(); errCode(err) != "not_saved" || !d.clipPaused {
		t.Fatalf("pause in a read-only folder: %v, paused %v", err, d.clipPaused)
	}
	_ = os.Chmod(ro, 0o700)
	_ = d.ResumeClipboard(false)
	_ = d.PauseClipboard()
	_ = os.Chmod(ro, 0o500)
	if err := d.ResumeClipboard(false); errCode(err) != "not_saved" || d.clipPaused {
		t.Fatalf("resume in a read-only folder: %v, paused %v", err, d.clipPaused)
	}
}

// Concurrent calls end with the marker matching the pause.
func TestClipPauseRace(t *testing.T) {
	d, _ := clipDaemon(t, true)
	d.clipPauseFile = filepath.Join(t.TempDir(), "clipboard-paused")
	var wg sync.WaitGroup
	for i := range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i%2 == 0 {
				_ = d.PauseClipboard()
			} else {
				_ = d.ResumeClipboard(false)
			}
		}()
	}
	wg.Wait()
	_, err := os.Stat(d.clipPauseFile)
	if (err == nil) != d.clipPaused {
		t.Fatalf("marker %v, paused %v", err, d.clipPaused)
	}
}

// A daemon without a marker path (headless) pauses in memory only.
func TestClipPauseHeadless(t *testing.T) {
	d, _ := clipDaemon(t, true)
	if d.clipPauseFile != "" {
		t.Fatal("a marker path")
	}
	if err := d.PauseClipboard(); err != nil || !d.clipPaused {
		t.Fatal(err)
	}
	if err := d.ResumeClipboard(false); err != nil || d.clipPaused {
		t.Fatal(err)
	}
}

// auto_clipboard off, by a setting or by a reload, cancels an automatic
// image send and leaves a manual one.
func TestSettingsCancelOnlyAutoImage(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	off := map[string]func(d *Daemon) error{
		"setting": func(d *Daemon) error { return d.setSetting("autoClipboard", false) },
		"reload":  func(d *Daemon) error { return d.Reload() },
	}
	for _, via := range []string{"setting", "reload"} {
		d, _ := clipDaemon(t, true)
		if via == "reload" {
			// config.toml holds auto_clipboard off from the first round.
			d.cfg.AutoClipboard = true
		}
		actx, acancel, _ := d.newClipSend(true, d.clipGen)
		defer acancel()
		if err := off[via](d); err != nil {
			t.Fatal(err)
		}
		if actx.Err() == nil {
			t.Fatalf("%s: the automatic image goes on", via)
		}
		d.cfg.AutoClipboard = true
		mctx, mcancel, _ := d.newClipSend(false, 0)
		defer mcancel()
		if err := off[via](d); err != nil {
			t.Fatal(err)
		}
		if mctx.Err() != nil {
			t.Fatalf("%s: the manual image was cancelled", via)
		}
	}
}

// After a paused local copy, an old clipboard.connect from a phone is stale,
// and a fresh clipboard packet from the phone still lands.
func TestPausedCopyKeepsStaleRule(t *testing.T) {
	d, clip := clipDaemon(t, true)
	dev := &Device{ID: "phone", Name: "Pixel 8", Paired: true}
	d.devices[dev.ID] = dev
	_ = d.PauseClipboard()
	old := time.Now().Add(-time.Second).UnixMilli()
	d.onLocalClipboard("private", desktop.BootTime())
	d.handleClipboard(dev, proto.New(proto.TypeClipboardConnect, map[string]any{"content": "old phone text", "timestamp": old}))
	if len(d.clipboard) != 0 {
		t.Fatalf("a stale connect clip entered the history: %+v", d.clipboard)
	}
	d.handleClipboard(dev, proto.New(proto.TypeClipboard, map[string]any{"content": "fresh"}))
	waitFor(t, "the fresh phone text", func() bool {
		clip.mu.Lock()
		defer clip.mu.Unlock()
		return clip.text == "fresh"
	})
	if len(d.clipboard) != 1 || d.clipboard[0].Text != "fresh" {
		t.Fatalf("history %+v", d.clipboard)
	}
}

// The state shows the pause outside the settings.
func TestSnapshotClipboardPaused(t *testing.T) {
	d := testDaemon()
	for _, want := range []bool{true, false} {
		if want {
			_ = d.PauseClipboard()
		} else {
			_ = d.ResumeClipboard(false)
		}
		var s struct {
			Paused *bool `json:"clipboardPaused"`
			Pauses []struct {
				Owner   string
				Expires *int64
			} `json:"clipboardPauses"`
			Settings map[string]any `json:"settings"`
		}
		if err := json.Unmarshal(d.Snapshot(), &s); err != nil {
			t.Fatal(err)
		}
		if s.Paused == nil || *s.Paused != want || s.Settings["clipboardPaused"] != nil || (len(s.Pauses) == 1) != want {
			t.Fatalf("state %+v", s)
		}
	}
}

// clipboardPauses is always an array: owned pauses sorted, then the plain one.
func TestSnapshotClipboardPauses(t *testing.T) {
	testPauseUnit(t)
	pauseUnit = time.Second
	d := testDaemon()
	if !strings.Contains(string(d.Snapshot()), `"clipboardPauses":[]`) {
		t.Fatalf("not an empty array: %s", d.Snapshot())
	}
	defer d.ResumeClipboard(true)
	_, _ = d.PauseClipboardOwned("b", 100)
	_, _ = d.PauseClipboardOwned("a", 100)
	_ = d.PauseClipboard()
	var s struct {
		Pauses []struct {
			Owner   string
			Expires *int64
		} `json:"clipboardPauses"`
	}
	if err := json.Unmarshal(d.Snapshot(), &s); err != nil || len(s.Pauses) != 3 {
		t.Fatalf("%v %+v", err, s)
	}
	if s.Pauses[0].Owner != "a" || s.Pauses[1].Owner != "b" || s.Pauses[0].Expires == nil || s.Pauses[2].Owner != "" || s.Pauses[2].Expires != nil {
		t.Fatalf("%+v", s.Pauses)
	}
}

// The owned methods, their bounds, and the plain methods refusing owner/expires.
func TestCallClipboardPauseOwned(t *testing.T) {
	d := testDaemon()
	call := func(method, raw string) (any, error) {
		return d.Call(context.Background(), method, json.RawMessage(raw))
	}
	defer d.ResumeClipboard(true)
	res, err := call("clipboard.pauseOwned", `{"owner":"job","expires":60}`)
	if m, _ := res.(map[string]any); err != nil || m["expires"].(int64) < time.Now().Unix()+55 || !d.clipPaused {
		t.Fatalf("%v %v", res, err)
	}
	d.mu.Lock()
	ps, until := d.clipPausesLocked(), d.clipOwned["job"].until.Unix()
	d.mu.Unlock()
	if len(ps) != 1 || ps[0]["expires"] != until {
		t.Fatalf("snapshot expiry %v, want %d", ps, until)
	}
	for _, raw := range []string{`{"owner":"job","expires":0}`, `{"owner":"job","expires":-1}`, `{"owner":"job"}`,
		`{"owner":"job","expires":3601}`, `{"owner":"job","expires":null}`, `{"expires":5}`, `{"owner":"","expires":5}`} {
		if _, err := call("clipboard.pauseOwned", raw); errCode(err) != "bad_params" {
			t.Errorf("%s: %v", raw, err)
		}
	}
	if _, err := call("clipboard.resumeOwned", `{}`); errCode(err) != "bad_params" {
		t.Errorf("resumeOwned without owner: %v", err)
	}
	for _, m := range []string{"clipboard.pause", "clipboard.resume"} {
		for _, raw := range []string{`{"owner":"x"}`, `{"expires":0}`, `{"owner":null}`} {
			if _, err := call(m, raw); errCode(err) != "bad_params" {
				t.Errorf("%s %s: %v", m, raw, err)
			}
		}
	}
	if _, err := call("clipboard.resume", `{}`); err != nil || !d.clipPaused {
		t.Fatalf("resume without force ended the owned pause: %v", err)
	}
	if _, err := call("clipboard.resume", `{"force":true}`); err != nil || d.clipPaused {
		t.Fatalf("force: %v", err)
	}
	_, _ = call("clipboard.pauseOwned", `{"owner":"job","expires":60}`)
	if _, err := call("clipboard.resumeOwned", `{"owner":"job"}`); err != nil || d.clipPaused {
		t.Fatalf("resumeOwned: %v", err)
	}
}

// The IPC methods take no parameters and act on the computer.
func TestCallClipboardPause(t *testing.T) {
	d := testDaemon()
	if _, err := d.Call(context.Background(), "clipboard.pause", nil); err != nil || !d.clipPaused {
		t.Fatal(err)
	}
	if _, err := d.Call(context.Background(), "clipboard.resume", nil); err != nil || d.clipPaused {
		t.Fatal(err)
	}
}

func testPauseUnit(t *testing.T) {
	t.Helper()
	old := pauseUnit
	pauseUnit = time.Millisecond
	t.Cleanup(func() { pauseUnit = old })
}

func TestOwnedPauseExpiryAndMarker(t *testing.T) {
	testPauseUnit(t)
	d, _ := clipDaemon(t, true)
	path := filepath.Join(t.TempDir(), "clipboard-paused")
	d.loadClipPause(path)
	// 200 ms: long enough that the unlocked reads before waitFor run before expiry.
	if _, err := d.PauseClipboardOwned("job", 200); err != nil || !d.clipPaused {
		t.Fatalf("owned pause: %v, paused %v", err, d.clipPaused)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("owned pause wrote a marker: %v", err)
	}
	waitFor(t, "owned pause expiry", func() bool {
		d.mu.Lock()
		defer d.mu.Unlock()
		return !d.clipPaused && len(d.clipOwned) == 0
	})
	if d.resumedAt == 0 {
		t.Fatal("expiry did not start the resume grace")
	}
	if err := d.PauseClipboard(); err != nil {
		t.Fatal(err)
	}
	if _, err := d.PauseClipboardOwned("job", 3000); err != nil { // no expiry before the resumes below
		t.Fatal(err)
	}
	fresh, _ := clipDaemon(t, true)
	fresh.loadClipPause(path)
	if !fresh.clipPlain || len(fresh.clipOwned) != 0 || !fresh.clipPaused {
		t.Fatal("restart did not restore only the plain pause")
	}
	if err := d.ResumeClipboard(false); err != nil || !d.clipPaused || d.clipPlain {
		t.Fatalf("plain resume ended owned pause: %v", err)
	}
	d.ResumeClipboardOwned("job")
	if d.clipPaused {
		t.Fatal("owned resume kept the last pause")
	}
}

func TestOwnedPauseLastEndAndForce(t *testing.T) {
	// Real one-second unit: nothing here waits for an expiry, so no timer fires mid-test.
	d, _ := clipDaemon(t, true)
	if err := d.PauseClipboard(); err != nil {
		t.Fatal(err)
	}
	for _, owner := range []string{"a", "b"} {
		if _, err := d.PauseClipboardOwned(owner, 200); err != nil {
			t.Fatal(err)
		}
	}
	d.ResumeClipboardOwned("a")
	if !d.clipPaused || d.resumedAt != 0 {
		t.Fatal("first owner ended the pause or moved the grace")
	}
	if err := d.ResumeClipboard(false); err != nil || !d.clipPaused || d.resumedAt != 0 {
		t.Fatalf("plain resume ended an owner: %v", err)
	}
	d.ResumeClipboardOwned("missing")
	if !d.clipPaused || d.resumedAt != 0 {
		t.Fatal("unknown owner changed the pause")
	}
	d.ResumeClipboardOwned("b")
	if d.clipPaused || d.resumedAt == 0 {
		t.Fatal("last owner did not end the pause")
	}
	grace := d.resumedAt
	d.ResumeClipboardOwned("b")
	if d.resumedAt != grace {
		t.Fatal("second resume moved the grace")
	}
	for _, owner := range []string{"a", "b"} {
		if _, err := d.PauseClipboardOwned(owner, 200); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.ResumeClipboard(true); err != nil || d.clipPaused || len(d.clipOwned) != 0 {
		t.Fatalf("force resume left an owner: %v", err)
	}
}

func TestOwnedPauseRenewalAndStaleTimer(t *testing.T) {
	// Real one-second unit: no timer fires mid-test, so the unlocked map reads are safe.
	d, _ := clipDaemon(t, true)
	first, err := d.PauseClipboardOwned("job", 100)
	if err != nil {
		t.Fatal(err)
	}
	seq := d.clipOwned["job"].seq
	second, err := d.PauseClipboardOwned("job", 200)
	if err != nil || !second.After(first) {
		t.Fatalf("renewal did not replace expiry: %v, %v <= %v", err, second, first)
	}
	d.expireOwned("job", seq)
	if !d.clipPaused || d.clipOwned["job"].seq == seq {
		t.Fatal("stale timer ended renewed pause")
	}
	if _, err := d.PauseClipboardOwned("job", pauseCapSecs); err != nil {
		t.Fatal(err)
	}
	e := d.clipOwned["job"]
	if !e.until.Equal(e.first.Add(time.Duration(pauseCapSecs) * pauseUnit)) {
		t.Fatal("renewal exceeded the total owner cap")
	}
	seq = e.seq
	d.ResumeClipboardOwned("job")
	d.expireOwned("job", seq)
	if d.clipPaused {
		t.Fatal("resumed timer changed pause state")
	}
	if _, err := d.PauseClipboardOwned("job", 100); err != nil {
		t.Fatal(err)
	}
	d.expireOwned("job", seq)
	if !d.clipPaused {
		t.Fatal("old timer ended a new pause")
	}
	d.ResumeClipboardOwned("job")
}

func TestOwnedPauseOwnerLimit(t *testing.T) {
	testPauseUnit(t)
	d, _ := clipDaemon(t, true)
	defer d.ResumeClipboard(true)
	for i := range 8 {
		if _, err := d.PauseClipboardOwned(fmt.Sprint(i), 1000); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.PauseClipboardOwned("ninth", 1000); errCode(err) != "too_many" {
		t.Fatalf("ninth owner: %v", err)
	}
	if _, err := d.PauseClipboardOwned("0", 1000); err != nil {
		t.Fatalf("renewal at limit: %v", err)
	}
}

func TestOwnerFromRaw(t *testing.T) {
	for _, raw := range []json.RawMessage{
		nil, []byte(`""`), []byte(`"` + strings.Repeat("a", 65) + `"`),
		{'"', 0xff, '"'}, []byte(`"\ud800"`), []byte(`"\n"`),
		[]byte(`"�"`), []byte(`null`),
	} {
		if _, err := ownerFromRaw(raw); errCode(err) != "bad_params" {
			t.Errorf("%q: %v", raw, err)
		}
	}
	if owner, err := ownerFromRaw([]byte(`"nixi:42"`)); err != nil || owner != "nixi:42" {
		t.Fatalf("valid owner %q: %v", owner, err)
	}
}

func TestOwnedPauseClearsAndStopsAutoSend(t *testing.T) {
	testPauseUnit(t)
	d, _ := clipDaemon(t, true)
	d.content.lastClip = "before"
	ctx, cancel, ok := d.newClipSend(true, d.clipGen)
	defer cancel()
	if !ok {
		t.Fatal("automatic image did not start")
	}
	if _, err := d.PauseClipboardOwned("job", 100); err != nil {
		t.Fatal(err)
	}
	if d.content.lastClip != "" || ctx.Err() == nil || d.clipSend != nil {
		t.Fatal("owned pause kept text or automatic image send")
	}
	d.ResumeClipboardOwned("job")
}
