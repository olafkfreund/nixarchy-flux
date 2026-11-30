package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestDaemonProcess(t *testing.T) {
	args := strings.Fields(os.Getenv("FLUX_TEST_DAEMON"))
	if len(args) == 0 {
		return
	}
	flag.CommandLine = flag.NewFlagSet("fluxd", flag.ExitOnError)
	os.Args = append([]string{"fluxd", "-headless"}, args...)
	main()
}

func TestDuplicateStartupAndRestart(t *testing.T) {
	root := t.TempDir()
	config := filepath.Join(root, "c")
	data := filepath.Join(root, "d")
	run := filepath.Join(root, "r")
	if err := os.Mkdir(run, 0o700); err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	udpPort := udp.LocalAddr().(*net.UDPAddr).Port
	udp.Close()
	tcp, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	tcpPort := tcp.Addr().(*net.TCPAddr).Port
	tcp.Close()
	type daemon struct {
		cmd  *exec.Cmd
		log  bytes.Buffer
		err  error
		done chan struct{}
	}
	exited := make(chan *daemon, 8)
	start := func(config, data, socket string) *daemon {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestDaemonProcess$")
		cmd.Env = append(os.Environ(),
			"HOME="+root, "XDG_CONFIG_HOME="+config, "XDG_DATA_HOME="+data, "XDG_CACHE_HOME="+filepath.Join(root, "cache"),
			"XDG_RUNTIME_DIR="+run, "FLUX_SOCKET="+socket, "FLUX_RELEASES_URL=", "INVOCATION_ID=flux-test", "SYSTEMD_EXEC_PID=",
			fmt.Sprintf("FLUX_TEST_DAEMON=-udp-port %d -tcp-port %d", udpPort, tcpPort))
		d := &daemon{cmd: cmd, done: make(chan struct{})}
		cmd.Stderr = &d.log
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go func() {
			d.err = cmd.Wait()
			close(d.done)
			exited <- d
		}()
		t.Cleanup(func() { _ = cmd.Process.Kill(); <-d.done })
		return d
	}
	waitExit := func(d *daemon) {
		t.Helper()
		select {
		case <-d.done:
		case <-time.After(5 * time.Second):
			t.Fatal("daemon did not exit")
		}
	}
	waitReady := func(socket string) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
			c, err := net.DialTimeout("unix", socket, 100*time.Millisecond)
			if err == nil {
				_ = c.SetDeadline(deadline)
				_, _ = io.WriteString(c, "{\"id\":1,\"method\":\"state\"}\n")
				buf := make([]byte, 1024)
				n, _ := c.Read(buf)
				c.Close()
				if strings.Contains(string(buf[:n]), "\"result\"") {
					return
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("daemon did not answer on", socket)
	}
	sock := filepath.Join(run, "s")
	a, b := start(config, data, sock), start(config, data, sock)
	var winner *daemon
	select {
	case lost := <-exited:
		if lost.err == nil || !strings.Contains(lost.log.String(), "already runs") {
			t.Fatalf("duplicate startup: %v\n%s", lost.err, &lost.log)
		}
		winner = a
		if lost == a {
			winner = b
		}
	case <-time.After(5 * time.Second):
		t.Fatal("concurrent startup did not reject a duplicate")
	}
	waitReady(sock)

	// A second socket must not let a duplicate repair trust or clean the outbox.
	trust := filepath.Join(data, "flux", "devices.json")
	outbox := filepath.Join(data, "flux", "outbox", "0123456789ab.data")
	for _, p := range []string{trust, outbox} {
		if err := os.WriteFile(p, []byte("left untouched"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	aliasData := filepath.Join(root, "alias")
	if err := os.Symlink(data, aliasData); err != nil {
		t.Fatal(err)
	}
	other := start(filepath.Join(root, "other-config"), aliasData, filepath.Join(run, "other"))
	waitExit(other)
	if other.err == nil || !strings.Contains(other.log.String(), "already owns") {
		t.Fatalf("duplicate state owner: %v\n%s", other.err, &other.log)
	}
	for _, p := range []string{trust, outbox} {
		if got, err := os.ReadFile(p); err != nil || string(got) != "left untouched" {
			t.Fatalf("duplicate modified %s: %q, %v", p, got, err)
		}
	}
	if err := winner.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	waitExit(winner)
	if winner.err != nil {
		t.Fatalf("daemon shutdown: %v\n%s", winner.err, &winner.log)
	}
	restarted := start(config, data, sock)
	waitReady(sock)
	if err := restarted.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	waitExit(restarted)
	if restarted.err != nil {
		t.Fatalf("daemon restart: %v\n%s", restarted.err, &restarted.log)
	}
	if _, err := os.Stat(outbox); !os.IsNotExist(err) {
		t.Fatalf("restart should clean an orphan after taking ownership: %v", err)
	}
}
