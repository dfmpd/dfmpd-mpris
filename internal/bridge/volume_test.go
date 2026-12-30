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

func TestVolumeConfirmed(t *testing.T) {
	a, client := privateBus(t)
	path := filepath.Join(t.TempDir(), "ipc")
	listener, e := net.Listen("unix", path)
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	requests := make(chan map[string]json.RawMessage, 1)
	served := make(chan error, 1)
	go func() {
		conn, e := listener.Accept()
		if e != nil {
			served <- e
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		line, e := bufio.NewReader(conn).ReadBytes('\n')
		if e != nil {
			served <- e
			return
		}
		var request map[string]json.RawMessage
		if e = json.Unmarshal(line, &request); e != nil {
			served <- e
			return
		}
		requests <- request
		served <- json.NewEncoder(conn).Encode(map[string]any{"jsonrpc": "2.0", "id": request["id"], "result": map[string]bool{"accepted": true}})
	}()
	b, e := newBridge(t.Context(), a, path, "org.mpris.MediaPlayer2.dfmpd", t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	volume := 0.0
	s := State{BootID: "boot", State: "playing", SessionActive: true, Volume: &volume, Controls: Controls{CanVolume: true}, ObservedAt: time.Now()}
	if e = b.apply(s, true); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if e = client.Object(b.name, objectPath).CallWithContext(ctx, "org.freedesktop.DBus.Properties.Set", 0, playerInterface, "Volume", dbus.MakeVariant(.25)).Err; e != nil {
		t.Fatal(e)
	}
	if e = <-served; e != nil {
		t.Fatal(e)
	}
	r := <-requests
	var method string
	json.Unmarshal(r["method"], &method)
	if method != "playback.volume" {
		t.Fatal(method)
	}
	if got := b.properties.GetMust(playerInterface, "Volume"); got != 0.0 {
		t.Fatal("request was published as confirmed volume", got)
	}
	volume = 24
	s.Volume = &volume
	if e = b.apply(s, true); e != nil {
		t.Fatal(e)
	}
	if got := b.properties.GetMust(playerInterface, "Volume"); got != .24 {
		t.Fatal("observed volume not published", got)
	}
}
