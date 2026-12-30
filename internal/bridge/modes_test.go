// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func TestQueueModePropertiesFollowObservedState(t *testing.T) {
	bus, client := privateBus(t)
	path := filepath.Join(t.TempDir(), "ipc")
	listener, e := net.Listen("unix", path)
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() {
		for range 2 {
			conn, e := listener.Accept()
			if e != nil {
				done <- e
				return
			}
			conn.SetDeadline(time.Now().Add(5 * time.Second))
			line, e := bufio.NewReader(conn).ReadBytes('\n')
			if e != nil {
				conn.Close()
				done <- e
				return
			}
			var r struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
			}
			if e = json.Unmarshal(line, &r); e == nil && r.Method != "queue.configure" {
				t.Error("unexpected mode method", r.Method)
			}
			if e == nil {
				e = json.NewEncoder(conn).Encode(map[string]any{"jsonrpc": "2.0", "id": r.ID, "result": map[string]bool{"accepted": true}})
			}
			conn.Close()
			if e != nil {
				done <- e
				return
			}
		}
		done <- nil
	}()
	b, e := newBridge(t.Context(), bus, path, "org.mpris.MediaPlayer2.dfmpd", t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	shuffle := false
	s := State{BootID: "boot", State: "playing", SessionActive: true, Repeat: "off", Shuffle: &shuffle, ObservedAt: time.Now()}
	if e := b.apply(s, true); e != nil {
		t.Fatal(e)
	}
	obj := client.Object(b.name, objectPath)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for _, v := range []struct {
		name  string
		value any
	}{{"LoopStatus", "Track"}, {"Shuffle", true}} {
		if e := obj.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Set", 0, playerInterface, v.name, dbus.MakeVariant(v.value)).Err; e != nil {
			t.Fatal(e)
		}
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if b.properties.GetMust(playerInterface, "LoopStatus") != "None" || b.properties.GetMust(playerInterface, "Shuffle") != false {
		t.Fatal("unobserved requested mode published")
	}
	shuffle = true
	s.Repeat = "track"
	s.Shuffle = &shuffle
	if e := b.apply(s, true); e != nil {
		t.Fatal(e)
	}
	if b.properties.GetMust(playerInterface, "LoopStatus") != "Track" || b.properties.GetMust(playerInterface, "Shuffle") != true {
		t.Fatal("observed modes missing")
	}
}
