package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOmarchyDND(t *testing.T) {
	cases := map[string][2]bool{
		"on\n":  {true, true},
		"off\n": {false, true},
		"":      {false, false},
		"error": {false, false},
	}
	for in, want := range cases {
		on, ok := omarchyDND(in)
		if on != want[0] || ok != want[1] {
			t.Errorf("%q: got %v, %v, want %v, %v", in, on, ok, want[0], want[1])
		}
	}
}

func TestMakoDND(t *testing.T) {
	if !makoDND("default\ndo-not-disturb\n") {
		t.Error("the do-not-disturb mode is on")
	}
	if makoDND("default\n") || makoDND("") {
		t.Error("no do-not-disturb mode is off")
	}
}

// fakeShell puts an omarchy-shell script on the PATH. The script runs body.
func fakeShell(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "omarchy-shell"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// The Omarchy shell has no dndState call. Get must use isDnd.
func TestDNDShellCall(t *testing.T) {
	d := &DND{kind: "omarchy-shell"}

	fakeShell(t, `[ "$1 $2" = "notifications isDnd" ] && echo on`)
	if on, ok := d.Get(); !ok || !on {
		t.Fatalf("isDnd on: got %v, %v", on, ok)
	}
	fakeShell(t, `[ "$1 $2" = "notifications isDnd" ] && echo off`)
	if on, ok := d.Get(); !ok || on {
		t.Fatalf("isDnd off: got %v, %v", on, ok)
	}
}
