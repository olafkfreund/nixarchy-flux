package core

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"flux/internal/config"
	"flux/internal/proto"
)

const maxFileOutbox = 100

type outboxJob struct {
	ID         string `json:"id"`
	Device     string `json:"device"`
	DeviceName string `json:"deviceName"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	Hash       string `json:"hash"`
	Time       int64  `json:"time"`
	Attempts   int    `json:"attempts"`
	Next       int64  `json:"next"`
	Peer       string `json:"peer,omitempty"`
}

type outbox struct {
	mu          sync.Mutex
	dir         string
	jobs        map[string]outboxJob
	quarantined map[string]outboxJob
	preparing   int
}

const quarantineSuffix = ".quarantined"

func (d *Daemon) loadOutbox() error {
	o := &outbox{dir: filepath.Join(config.DataDir(), "outbox"), jobs: map[string]outboxJob{}, quarantined: map[string]outboxJob{}}
	if err := os.MkdirAll(o.dir, 0o700); err != nil {
		return err
	}
	if err := syncDir(config.DataDir()); err != nil {
		return err
	}
	entries, err := os.ReadDir(o.dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name, quarantined := strings.CutSuffix(e.Name(), quarantineSuffix)
		id, record := strings.CutSuffix(name, ".json")
		if !record || !transferID.MatchString(id) {
			continue
		}
		var j outboxJob
		path := filepath.Join(o.dir, e.Name())
		var b []byte
		var readErr error
		if e.Type().IsRegular() {
			b, readErr = os.ReadFile(path)
		}
		identified := readErr == nil && json.Unmarshal(b, &j) == nil && j.ID == id && j.Device != ""
		if quarantined {
			if identified {
				o.quarantined[id] = j
			}
			continue
		}
		if _, err := os.Lstat(path + quarantineSuffix); !errors.Is(err, os.ErrNotExist) {
			if err != nil {
				return err
			}
			d.logf("outbox record %s conflicts with a quarantined record", id)
			continue
		}
		// Older daemons added the extension after applying the wire limit.
		if stem, archive := strings.CutSuffix(j.Name, ".zip"); archive && safeName(stem) == stem && len(j.Name) > maxNameBytes {
			j.Name = cutName(stem, maxNameBytes-len(".zip")) + ".zip"
		}
		info, _ := os.Lstat(filepath.Join(o.dir, id+".data"))
		dev := d.devices[j.Device]
		reason := ""
		switch {
		case !identified || j.Size < 0 || j.Name != safeName(j.Name) || !transferHash.MatchString(j.Hash) || j.Attempts < 0:
			reason = "invalid record"
		case info == nil || !info.Mode().IsRegular() || info.Size() != j.Size:
			reason = "payload missing or changed"
		case dev == nil || !dev.Paired || j.Peer != "" && j.Peer != outboxPeer(dev):
			reason = "destination trust is unavailable"
		}
		if reason != "" {
			if err := os.Rename(path, path+quarantineSuffix); err != nil {
				return fmt.Errorf("quarantine outbox record %s: %w", id, err)
			}
			if identified {
				o.quarantined[id] = j
			}
			d.logf("outbox record %s quarantined: %s", id, reason)
			continue
		}
		o.jobs[j.ID] = j
		d.transfers = append(d.transfers, &Transfer{ID: j.ID, Device: j.Device, DeviceName: j.DeviceName,
			Name: j.Name, Size: j.Size, Time: j.Time, Dir: "out", State: "waiting"})
	}
	if err := syncDir(o.dir); err != nil {
		return err
	}
	for _, e := range entries {
		id, payload := strings.CutSuffix(e.Name(), ".data")
		if !payload || !transferID.MatchString(id) || !e.Type().IsRegular() {
			continue
		}
		meta := filepath.Join(o.dir, id+".json")
		_, liveErr := os.Lstat(meta)
		_, heldErr := os.Lstat(meta + quarantineSuffix)
		if errors.Is(liveErr, os.ErrNotExist) && errors.Is(heldErr, os.ErrNotExist) {
			if err := os.Remove(filepath.Join(o.dir, e.Name())); err != nil {
				d.logf("remove orphan outbox payload %s: %v", id, err)
			}
		}
	}
	sort.Slice(d.transfers, func(i, j int) bool { return d.transfers[i].Time > d.transfers[j].Time })
	d.outbox = o
	return nil
}

// The pin binds new outbox jobs to the same certificate as the connection.
func outboxPeer(dev *Device) string {
	if dev.Cert == nil {
		return ""
	}
	sum := sha256.Sum256(dev.Cert.Raw)
	return hex.EncodeToString(sum[:])
}

// queueFiles snapshots each source. A later source edit cannot change a queued transfer.
func (d *Daemon) queueFiles(dev *Device, paths []string) ([]*Transfer, error) {
	o := d.outbox
	if o == nil {
		return d.sendFilesNow(dev, paths)
	}
	if len(paths) == 0 {
		return nil, apiErr("bad_params", "Select at least one file or folder")
	}
	d.mu.Lock()
	device, deviceName, cert, peer, paired := dev.ID, dev.Name, dev.Cert, outboxPeer(dev), dev.Paired
	d.mu.Unlock()
	if !paired {
		return nil, apiErr("not_paired", "The destination is no longer paired")
	}
	o.mu.Lock()
	if len(o.jobs)+o.preparing+len(paths) > maxFileOutbox {
		o.mu.Unlock()
		return nil, apiErr("full", "The outbox holds at most %d files", maxFileOutbox)
	}
	o.preparing += len(paths)
	o.mu.Unlock()
	defer func() { o.mu.Lock(); o.preparing -= len(paths); o.mu.Unlock() }()
	var jobs []outboxJob
	committed := false
	defer func() {
		if !committed {
			for _, j := range jobs {
				os.Remove(filepath.Join(o.dir, j.ID+".data"))
				os.Remove(filepath.Join(o.dir, j.ID+".json"))
			}
		}
	}()
	for _, source := range paths {
		j := outboxJob{ID: config.NewID(6), Device: device, DeviceName: deviceName, Peer: peer, Name: safeName(filepath.Base(filepath.Clean(source))), Time: time.Now().Unix()}
		dest := filepath.Join(o.dir, j.ID+".data")
		info, err := os.Lstat(source)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() && !info.IsDir() {
			return nil, apiErr("unsupported", "Select a regular file or folder: %s", source)
		}
		f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
		hash := sha256.New()
		w := io.MultiWriter(f, hash)
		if info.IsDir() {
			j.Name = cutName(j.Name, maxNameBytes-len(".zip")) + ".zip"
			err = zipFolder(d.ctx, source, w)
		} else {
			var src *os.File
			src, err = os.Open(source)
			if err == nil {
				_, err = io.Copy(w, src)
				src.Close()
			}
		}
		if err == nil {
			err = f.Sync()
		}
		stat, statErr := f.Stat()
		closeErr := f.Close()
		if err != nil {
			return nil, err
		}
		if statErr != nil {
			return nil, statErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		j.Size, j.Hash = stat.Size(), hex.EncodeToString(hash.Sum(nil))
		jobs[len(jobs)-1] = j
		if err := saveJSON(filepath.Join(o.dir, j.ID+".json"), j); err != nil {
			return nil, err
		}
	}
	var ts []*Transfer
	o.mu.Lock()
	defer o.mu.Unlock()
	d.mu.Lock()
	if !dev.Paired || dev.Cert != cert {
		d.mu.Unlock()
		return nil, apiErr("not_paired", "The destination is no longer paired")
	}
	for _, j := range jobs {
		o.jobs[j.ID] = j
		t := &Transfer{ID: j.ID, Device: j.Device, DeviceName: j.DeviceName, Name: j.Name, Size: j.Size, Time: j.Time, Dir: "out", State: "waiting"}
		d.transfers = append([]*Transfer{t}, d.transfers...)
		ts = append(ts, t)
	}
	d.mu.Unlock()
	committed = true
	d.markDirty()
	return ts, nil
}

func (d *Daemon) clearDeviceOutbox(device string) {
	if d.outbox == nil {
		return
	}
	d.outbox.mu.Lock()
	var ids []string
	for _, jobs := range []map[string]outboxJob{d.outbox.jobs, d.outbox.quarantined} {
		for id, j := range jobs {
			if j.Device == device {
				ids = append(ids, id)
			}
		}
	}
	d.outbox.mu.Unlock()
	for _, id := range ids {
		if _, err := d.cancelOutbox(id); err != nil {
			d.logf("cancel outbox %s: %v", id, err)
		}
	}
}

func zipFolder(ctx context.Context, root string, out io.Writer) error {
	z := zip.NewWriter(out)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("cannot archive a special file or symbolic link: %s", path)
		}
		rel, err := filepath.Rel(filepath.Dir(filepath.Clean(root)), path)
		if err != nil {
			return err
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(rel)
		if info.IsDir() {
			header.Name += "/"
		} else {
			header.Method = zip.Deflate
		}
		w, err := z.CreateHeader(header)
		if err != nil || info.IsDir() {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(w, f)
		return err
	})
	closeErr := z.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func (d *Daemon) outboxLoop(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		o := d.outbox
		o.mu.Lock()
		jobs := make([]outboxJob, 0, len(o.jobs))
		for _, j := range o.jobs {
			jobs = append(jobs, j)
		}
		o.mu.Unlock()
		sort.Slice(jobs, func(i, j int) bool { return jobs[i].Time < jobs[j].Time })
		for _, j := range jobs {
			if ctx.Err() != nil {
				return
			}
			if j.Next > time.Now().Unix() {
				continue
			}
			d.sendOutbox(ctx, j)
		}
	}
}

func (d *Daemon) sendOutbox(parent context.Context, j outboxJob) {
	o := d.outbox
	o.mu.Lock()
	_, exists := o.jobs[j.ID]
	d.mu.Lock()
	dev := d.devices[j.Device]
	var t *Transfer
	for _, x := range d.transfers {
		if x.ID == j.ID {
			t = x
			break
		}
	}
	if !exists || t == nil || t.State == "canceled" || dev == nil || !dev.Paired || dev.link == nil || j.Peer != "" && j.Peer != outboxPeer(dev) {
		d.mu.Unlock()
		o.mu.Unlock()
		return
	}
	l := dev.link
	resume := dev.accepts(proto.TypeFluxTransfer)
	ctx, cancel := context.WithCancel(parent)
	t.cancel, t.State, t.Error = cancel, "active", ""
	d.mu.Unlock()
	o.mu.Unlock()
	defer cancel()
	cancelOnLinkDown(ctx, l, cancel)
	d.markDirty()
	err := func() error {
		path := filepath.Join(o.dir, j.ID+".data")
		if resume {
			return d.sendResumable(ctx, l, t, j, path)
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		p := proto.New(proto.TypeShare, map[string]any{"filename": j.Name, "open": false})
		return l.SendWithPayload(ctx, p, f, j.Size, d.progress(t))
	}()
	o.mu.Lock()
	defer o.mu.Unlock()
	if _, exists := o.jobs[j.ID]; !exists {
		return
	}
	if err == nil {
		delete(o.jobs, j.ID)
		os.Remove(filepath.Join(o.dir, j.ID+".json"))
		os.Remove(filepath.Join(o.dir, j.ID+".data"))
		d.finishTransfer(t, nil)
		return
	}
	j.Attempts++
	j.Next = time.Now().Add(time.Duration(min(300, 1<<min(j.Attempts, 8))) * time.Second).Unix()
	o.jobs[j.ID] = j
	if saveErr := saveJSON(filepath.Join(o.dir, j.ID+".json"), j); saveErr != nil {
		d.logf("save outbox: %v", saveErr)
	}
	d.mu.Lock()
	if t.State != "canceled" {
		t.State, t.Error, t.Rate = "waiting", err.Error(), 0
	}
	d.mu.Unlock()
	d.markDirty()
}

func (d *Daemon) cancelOutbox(id string) (bool, error) {
	if d.outbox == nil {
		return false, nil
	}
	o := d.outbox
	o.mu.Lock()
	defer o.mu.Unlock()
	jobs, suffix := o.jobs, ""
	if _, ok := jobs[id]; !ok {
		jobs, suffix = o.quarantined, quarantineSuffix
	}
	if _, ok := jobs[id]; !ok {
		return false, nil
	}
	if err := os.Remove(filepath.Join(o.dir, id+".json"+suffix)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return true, err
	}
	delete(jobs, id)
	d.mu.Lock()
	for _, t := range d.transfers {
		if t.ID == id {
			t.State, t.Rate = "canceled", 0
			if t.cancel != nil {
				t.cancel()
			}
			break
		}
	}
	d.mu.Unlock()
	os.Remove(filepath.Join(o.dir, id+".data"))
	d.markDirty()
	return true, nil
}

func (d *Daemon) retryTransfer(id string) error {
	if d.outbox == nil {
		return apiErr("not_found", "No queued transfer with ID %s", id)
	}
	o := d.outbox
	o.mu.Lock()
	defer o.mu.Unlock()
	j, ok := o.jobs[id]
	if !ok {
		return apiErr("not_found", "No queued transfer with ID %s", id)
	}
	j.Next = 0
	if err := saveJSON(filepath.Join(o.dir, id+".json"), j); err != nil {
		return err
	}
	o.jobs[id] = j
	return nil
}
