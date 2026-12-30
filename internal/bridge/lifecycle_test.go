// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"bufio"
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func privateBus(t *testing.T) (*dbus.Conn, *dbus.Conn) {
	t.Helper()
	path, e := exec.LookPath("dbus-daemon")
	if e != nil {
		t.Skip("dbus-daemon unavailable")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cmd := exec.CommandContext(ctx, path, "--session", "--nofork", "--print-address=1")
	out, e := cmd.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { cancel(); _ = cmd.Wait() })
	ready := make(chan string, 1)
	go func() { s, _ := bufio.NewReader(out).ReadString('\n'); ready <- strings.TrimSpace(s) }()
	var address string
	select {
	case address = <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("private bus startup timeout")
	}
	a, e := dbus.Connect(address)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { a.Close() })
	b, e := dbus.Connect(address)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { b.Close() })
	return a, b
}
func owned(t *testing.T, c *dbus.Conn, name string) bool {
	t.Helper()
	var result bool
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if e := c.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0, name).Store(&result); e != nil {
		t.Fatal(e)
	}
	return result
}
func TestPublicationLifecycleOnPrivateBus(t *testing.T) {
	a, client := privateBus(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	name := "org.mpris.MediaPlayer2.dfmpd"
	b, e := newBridge(ctx, a, "missing", name, t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		cancel()
		b.mu.Lock()
		if b.artCancel != nil {
			b.artCancel()
		}
		b.mu.Unlock()
		b.artWG.Wait()
	})
	s := State{BootID: "boot", State: "idle", ObservedAt: time.Now()}
	apply := func(connected bool, want bool) {
		t.Helper()
		if e := b.apply(s, connected); e != nil {
			t.Fatal(e)
		}
		if got := owned(t, client, name); got != want {
			t.Fatalf("state=%s active=%v owned=%v want=%v", s.State, s.SessionActive, got, want)
		}
	}
	apply(true, false)
	s.State = "loading"
	s.SessionActive = true
	s.Transition = "resolving"
	apply(true, true)
	s.State = "playing"
	s.Transition = ""
	apply(true, true)
	s.State = "paused"
	apply(true, true)
	s.State = "loading"
	s.Transition = "advancing"
	apply(true, true)
	s.State = "idle"
	s.SessionActive = false
	s.StopReason = "stopped"
	apply(true, false)
	// A late artwork/metadata result must not acquire the name.
	if e := b.publication(false); e != nil {
		t.Fatal(e)
	}
	s.State = "playing"
	s.SessionActive = true
	s.StopReason = ""
	apply(true, true)
	var control dbus.Variant
	if e := client.Object(name, objectPath).Call("org.freedesktop.DBus.Properties.Get", 0, playerInterface, "CanControl").Store(&control); e != nil || control.Value() != true {
		t.Fatal(control, e)
	}
	// Another publisher must not steal or queue for the name.
	other, e := newBridge(ctx, client, "missing", name, t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	if e = other.apply(s, true); !errors.Is(e, errNameInUse) {
		t.Fatal("duplicate owner accepted", e)
	}
	s.Outcome = "unknown"
	apply(true, false)
	s.Outcome = ""
	apply(true, true)
	apply(false, false)
	s.State = "idle"
	s.SessionActive = false
	apply(true, false)
	s.State = "playing"
	s.SessionActive = true
	apply(true, true)
	s.State = "failed"
	apply(true, false)
}
func TestPublicationPolicy(t *testing.T) {
	for _, tc := range []struct {
		s               State
		connected, want bool
	}{
		{State{State: "idle"}, true, false},
		{State{State: "paused", SessionActive: true}, true, true},
		{State{State: "loading", SessionActive: true, Transition: "advancing"}, true, true},
		{State{State: "playing", SessionActive: true, Outcome: "unknown"}, true, false},
		{State{State: "failed", SessionActive: true}, true, false},
		{State{State: "playing", SessionActive: true}, false, false},
	} {
		if got := shouldPublish(tc.s, tc.connected); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}
