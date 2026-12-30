// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"github.com/godbus/dbus/v5"
	"testing"
	"time"
)

func TestPresenceConsumerSeesTypedPublicMetadata(t *testing.T) {
	host, consumer := privateBus(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	b, e := newBridge(ctx, host, "missing", "org.mpris.MediaPlayer2.dfmpd", t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	duration := 60.0
	position := 2.0
	s := State{BootID: "boot", Generation: 1, State: "playing", SessionActive: true, Current: &Current{Metadata: Metadata{Title: "fixture", Artists: []string{"one", "two"}, Album: "album"}}, Duration: &duration, Position: &position, ObservedAt: time.Now()}
	if e = b.apply(s, true); e != nil {
		t.Fatal(e)
	}
	object := consumer.Object(b.name, objectPath)
	for _, property := range []struct{ name, want string }{{"Identity", "DFMPD"}, {"DesktopEntry", "dfmpd"}} {
		value, e := object.GetProperty(rootInterface + "." + property.name)
		if e != nil || value.Value() != property.want {
			t.Fatal("player identity unavailable", e)
		}
	}
	raw, e := object.GetProperty(playerInterface + ".Metadata")
	if e != nil {
		t.Fatal(e)
	}
	values, ok := raw.Value().(map[string]dbus.Variant)
	if !ok {
		t.Fatal("metadata type")
	}
	if _, ok := values["mpris:trackid"].Value().(dbus.ObjectPath); !ok {
		t.Fatal("trackid type")
	}
	if _, ok := values["mpris:length"].Value().(int64); !ok {
		t.Fatal("duration type")
	}
	if _, ok := values["xesam:artist"].Value().([]string); !ok {
		t.Fatal("artist type")
	}
	if _, ok := values["xesam:url"]; ok {
		t.Fatal("private playback URL published")
	}
	s.State = "idle"
	s.SessionActive = false
	if e = b.apply(s, true); e != nil {
		t.Fatal(e)
	}
	if owned(t, consumer, b.name) {
		t.Fatal("stopped Presence input remained public")
	}
}
