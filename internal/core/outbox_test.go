package core

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"flux/internal/config"
	"flux/internal/proto"
)

type outboxWalkContext struct {
	context.Context
	onWalk func()
}

func (c outboxWalkContext) Err() error {
	c.onWalk()
	return c.Context.Err()
}

func TestOutboxQuarantineSurvivesTrustRepair(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	start := func() *Daemon {
		t.Helper()
		d, err := New(t.Context(), log.New(io.Discard, "", 0), Options{Headless: true})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	d := start()
	cert, id, err := proto.LoadOrCreateCert(filepath.Join(home, "peer"))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.trust.Put(config.TrustedDevice{ID: id, Name: "phone", CertPEM: proto.CertPEM(cert.Leaf)}); err != nil {
		t.Fatal(err)
	}
	d = start()
	source := filepath.Join(home, strings.Repeat("文", 74))
	if err := os.Mkdir(source, 0o700); err != nil {
		t.Fatal(err)
	}
	dev := d.devices[id]
	reconnected := false
	d.ctx = outboxWalkContext{Context: d.ctx, onWalk: func() {
		// A normal reconnect parses the same pinned certificate into a new object.
		cert := *dev.Cert
		dev.Cert = &cert
		reconnected = true
	}}
	queued, err := d.SendFiles(dev, []string{source})
	if err != nil {
		t.Fatal(err)
	}
	if !reconnected {
		t.Fatal("certificate was not refreshed during the snapshot")
	}
	job := queued[0]
	if job.Name != safeName(job.Name) || !strings.HasSuffix(job.Name, ".zip") {
		t.Fatalf("archive wire name: %q (%d bytes)", job.Name, len(job.Name))
	}
	trust := filepath.Join(config.DataDir(), "devices.json")
	savedTrust, err := os.ReadFile(trust)
	if err != nil {
		t.Fatal(err)
	}
	path := func(name string) string { return filepath.Join(d.outbox.dir, name) }
	snapshot := path(job.ID + ".data")
	want, err := os.ReadFile(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	const malformed = "0123456789aa"
	const unreadable = "0123456789ab"
	const orphan = "0123456789ac"
	write(path(malformed+".json"), []byte("{"))
	if err := os.Mkdir(path(unreadable+".json"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{malformed + ".data", unreadable + ".data", orphan + ".data", "unrelated.data"} {
		write(path(name), []byte(name))
	}
	if d = start(); len(d.transfers) != 1 || d.transfers[0].ID != job.ID {
		t.Fatal("malformed records prevented loading a trusted job")
	}
	write(trust, []byte("broken"))
	for i := range 3 {
		if i == 2 {
			// Pairing the original certificate again cannot reactivate the snapshot.
			write(trust, savedTrust)
		}
		d = start()
		if len(d.outbox.jobs) != 0 || len(d.transfers) != 0 || d.retryTransfer(job.ID) == nil {
			t.Fatal("a quarantined job can be retried")
		}
		if got, err := os.ReadFile(snapshot); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("quarantined snapshot: %d bytes, %v", len(got), err)
		}
	}
	if exists(path(orphan+".data")) || !exists(path("unrelated.data")) {
		t.Fatal("startup should reclaim only recognizable orphan snapshots")
	}
	for _, id := range []string{malformed, unreadable} {
		if !exists(path(id+".data")) || !exists(path(id+".json"+quarantineSuffix)) {
			t.Fatalf("malformed record %s or its snapshot was discarded", id)
		}
	}
	if err := d.Unpair(d.devices[id]); err != nil {
		t.Fatal(err)
	}
	if exists(snapshot) || exists(path(job.ID+".json"+quarantineSuffix)) {
		t.Fatal("explicit unpair did not clear its quarantined job")
	}
}

func TestOutboxRestartAndResumableDelivery(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	onDesk, onPhone, deskID, phoneID := linkPair(t, ctx)
	dev := &Device{ID: phoneID, Name: "phone", Paired: true, Incoming: []string{proto.TypeFluxTransfer}}
	newDesk := func() *Daemon {
		d := &Daemon{ctx: ctx, cfg: &config.Config{}, devices: map[string]*Device{phoneID: dev},
			resumeReplies: map[string]chan resumeMessage{}, logger: log.New(io.Discard, "", 0)}
		if err := d.loadOutbox(); err != nil {
			t.Fatal(err)
		}
		return d
	}
	a := newDesk()
	source := filepath.Join(t.TempDir(), "sample.bin")
	want := bytes.Repeat([]byte("resume-data"), transferChunk/2)
	if err := os.WriteFile(source, want, 0o600); err != nil {
		t.Fatal(err)
	}
	ts, err := a.SendFiles(dev, []string{source})
	if err != nil || len(ts) != 1 {
		t.Fatalf("queue: %v, %v", ts, err)
	}
	if ts[0].State != "waiting" {
		t.Fatal(ts[0].State)
	}
	if err := os.WriteFile(source, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	a = newDesk()
	if len(a.transfers) != 1 {
		t.Fatal("the restart lost the outbox")
	}
	dev.link = onDesk
	peer := &Device{ID: deskID, Name: "desk", Paired: true, link: onPhone}
	downloads := t.TempDir()
	b := &Daemon{ctx: ctx, cfg: &config.Config{DownloadDir: downloads}, devices: map[string]*Device{deskID: peer},
		resumeDir: t.TempDir(), logger: log.New(io.Discard, "", 0)}
	replies := make(chan resumeMessage, 4)
	go onDesk.Receive(func(p *proto.Packet) {
		// a handles the packet first, so a reply that the test reads has
		// already reached a's sender, and a stale one cannot arrive later.
		a.handlePacket(dev, onDesk, p)
		var reply resumeMessage
		if p.Type == proto.TypeFluxTransfer && p.Decode(&reply) == nil {
			select {
			case replies <- reply:
			default:
			}
		}
	})
	go onPhone.Receive(func(p *proto.Packet) { b.handlePacket(peer, onPhone, p) })
	offerReply := func(offer resumeMessage) resumeMessage {
		b.handleResumable(peer, onPhone, proto.New(proto.TypeFluxTransfer, offer))
		select {
		case reply := <-replies:
			return reply
		case <-time.After(5 * time.Second):
			t.Fatal("resumable offer reply timed out")
			return resumeMessage{}
		}
	}
	j := a.outbox.jobs[ts[0].ID]
	// Restore a partial file left by a previous receiver process.
	offer := resumeMessage{Action: "offer", ID: j.ID, Name: j.Name, Size: j.Size, Hash: j.Hash}
	if reply := offerReply(offer); reply.Action != "offset" || reply.Offset != 0 {
		t.Fatal(reply)
	}
	key := sha256.Sum256([]byte(deskID + ":" + j.ID))
	part := filepath.Join(b.resumeDir, hex.EncodeToString(key[:]), "data")
	if err := os.WriteFile(part, want[:4096], 0o600); err != nil {
		t.Fatal(err)
	}
	resume := offerReply(offer)
	if resume.Action != "offset" || resume.Offset != 4096 {
		t.Fatalf("resume: %+v", resume)
	}
	a.sendOutbox(ctx, j)
	got, err := os.ReadFile(filepath.Join(downloads, "sample.bin"))
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("delivery: %d bytes, %v", len(got), err)
	}
	if len(a.outbox.jobs) != 0 || a.transfers[0].State != "done" {
		t.Fatal("delivery was not acknowledged")
	}
	// A lost final acknowledgement must not create a second destination.
	for len(replies) > 0 {
		<-replies
	}
	ack := offerReply(offer)
	if ack.Action != "done" {
		t.Fatalf("repeat: %+v", ack)
	}
	files, _ := os.ReadDir(downloads)
	if len(files) != 1 {
		t.Fatal("duplicate delivery")
	}
}

func TestFolderArchive(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project")
	if err := os.MkdirAll(filepath.Join(root, "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := zipFolder(context.Background(), root, &out); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"project/": true, "project/empty/": true, "project/hello.txt": true}
	for _, f := range z.File {
		if !want[f.Name] {
			t.Fatal(f.Name)
		}
		delete(want, f.Name)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
	if err := os.Symlink("/etc", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if err := zipFolder(context.Background(), root, io.Discard); err == nil {
		t.Fatal("archived a symbolic link")
	}
}
