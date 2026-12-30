// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"testing"
	"time"
)

func TestPositionAndTrackIdentity(t *testing.T) {
	now := time.Now()
	duration := 10.0
	s := State{BootID: "boot", Generation: 1, State: "playing", Current: &Current{}, Duration: &duration}
	if v := position(s, 2, now, now.Add(3*time.Second)); v != 5000000 {
		t.Fatal(v)
	}
	s.State = "paused"
	if v := position(s, 2, now, now.Add(3*time.Second)); v != 2000000 {
		t.Fatal(v)
	}
	s.State = "playing"
	if v := position(s, 9, now, now.Add(3*time.Second)); v != 10000000 {
		t.Fatal(v)
	}
	old := trackID(s)
	s.Generation++
	if trackID(s) == old {
		t.Fatal("repeated media reused playback identity")
	}
	s.BootID = "other"
	if trackID(s) == old {
		t.Fatal("restarted daemon reused playback identity")
	}
	metadata := trackMetadata(s, "")
	if _, ok := metadata["xesam:url"]; ok {
		t.Fatal("private delivery URL published")
	}
}
