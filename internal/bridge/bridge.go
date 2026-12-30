// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package bridge translates public DFMPD client state to MPRIS. It never
// controls mpv directly or knows provider APIs or authentication settings.
package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"reflect"
	"sync"
	"time"

	"github.com/dfmpd/dfmpd-sdk/control"
	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const rootInterface = "org.mpris.MediaPlayer2"
const playerInterface = rootInterface + ".Player"
const objectPath = dbus.ObjectPath("/org/mpris/MediaPlayer2")

type Identity struct {
	SourceID string `json:"source_id"`
	ItemID   string `json:"item_id"`
}
type Metadata struct {
	Title   string   `json:"title"`
	Artists []string `json:"artists"`
	Album   string   `json:"album"`
}
type Current struct {
	Identity Identity `json:"identity"`
	EntryID  string   `json:"entry_id"`
	Metadata Metadata `json:"metadata"`
}
type Controls struct {
	CanPlay     bool `json:"can_play"`
	CanPause    bool `json:"can_pause"`
	CanSeek     bool `json:"can_seek"`
	CanNext     bool `json:"can_next"`
	CanPrevious bool `json:"can_previous"`
	CanVolume   bool `json:"can_volume"`
}
type State struct {
	Repeat        string    `json:"repeat"`
	Shuffle       *bool     `json:"shuffle"`
	SessionActive bool      `json:"session_active"`
	Transition    string    `json:"transition"`
	StopReason    string    `json:"stop_reason"`
	SeekRevision  uint64    `json:"seek_revision"`
	Outcome       string    `json:"outcome"`
	BootID        string    `json:"boot_id"`
	Revision      uint64    `json:"revision"`
	Generation    uint64    `json:"generation"`
	State         string    `json:"state"`
	Current       *Current  `json:"current"`
	Position      *float64  `json:"position_seconds"`
	Duration      *float64  `json:"duration_seconds"`
	Volume        *float64  `json:"volume_percent"`
	ObservedAt    time.Time `json:"observed_at"`
	Controls      Controls  `json:"controls"`
}
type Bridge struct {
	ctx                     context.Context
	socket                  string
	conn                    *dbus.Conn
	properties              *prop.Properties
	mu                      sync.Mutex
	applyMu                 sync.Mutex
	state                   State
	connected               bool
	basePosition            float64
	baseTime                time.Time
	artURL, artPath, artKey string
	artCancel               context.CancelFunc
	cacheDir                string
	name                    string
	published               bool
	artWG                   sync.WaitGroup
}

func Run(ctx context.Context, socket, name string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	conn, e := dbus.ConnectSessionBus()
	if e != nil {
		return errors.New("connect session D-Bus failed")
	}
	defer conn.Close()
	cache, e := os.MkdirTemp("", "dfmpd-mpris-art-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(cache)
	b, e := newBridge(ctx, conn, socket, name, cache)
	if e != nil {
		return e
	}
	defer func() {
		cancel()
		b.mu.Lock()
		if b.artCancel != nil {
			b.artCancel()
		}
		b.mu.Unlock()
		b.artWG.Wait()
	}()
	for {
		watchCtx, stopWatch := context.WithCancel(ctx)
		watchdog := time.AfterFunc(10*time.Second, stopWatch)
		e := control.Watch(watchCtx, socket, func(raw json.RawMessage) error {
			watchdog.Reset(10 * time.Second)
			var s State
			if json.Unmarshal(raw, &s) != nil || s.BootID == "" {
				return errors.New("invalid player state")
			}
			return b.apply(s, true)
		})
		watchdog.Stop()
		stopWatch()
		if e := b.apply(State{State: "failed"}, false); e != nil {
			return e
		}
		if errors.Is(e, errNameInUse) {
			return e
		}
		select {
		case <-ctx.Done():
			return nil
		case <-conn.Context().Done():
			return errors.New("session D-Bus disconnected")
		case <-time.After(time.Second):
		}
	}
}

var errNameInUse = errors.New("MPRIS name unavailable; another publisher may be active")

func newBridge(ctx context.Context, conn *dbus.Conn, socket, name, cache string) (*Bridge, error) {
	b := &Bridge{ctx: ctx, socket: socket, conn: conn, cacheDir: cache, name: name}
	p := func(value any, emit prop.EmitType) *prop.Prop { return &prop.Prop{Value: value, Emit: prop.EmitFalse} }
	properties, e := prop.Export(conn, objectPath, prop.Map{
		rootInterface: {"CanQuit": p(false, prop.EmitConst), "CanRaise": p(false, prop.EmitConst), "HasTrackList": p(false, prop.EmitConst), "Identity": p("DFMPD", prop.EmitConst), "DesktopEntry": p("dfmpd", prop.EmitConst), "SupportedUriSchemes": p([]string{}, prop.EmitConst), "SupportedMimeTypes": p([]string{}, prop.EmitConst)},
		playerInterface: {"LoopStatus": {Value: "None", Writable: true, Emit: prop.EmitFalse}, "Shuffle": {Value: false, Writable: true, Emit: prop.EmitFalse}, "PlaybackStatus": p("Stopped", prop.EmitTrue), "Metadata": p(map[string]dbus.Variant{}, prop.EmitTrue), "Position": p(int64(0), prop.EmitFalse), "Rate": {Value: float64(1), Writable: true, Emit: prop.EmitFalse, Callback: func(c *prop.Change) *dbus.Error {
			if c.Value.(float64) != 1 {
				return unsupported()
			}
			return nil
		}}, "MinimumRate": p(float64(1), prop.EmitConst), "MaximumRate": p(float64(1), prop.EmitConst), "Volume": {Value: float64(0), Writable: true, Emit: prop.EmitFalse, Callback: func(c *prop.Change) *dbus.Error {
			v := c.Value.(float64)
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return unsupported()
			}
			if v < 0 {
				v = 0
			}
			if v > 1 {
				v = 1
			}
			if !b.current().Controls.CanVolume {
				return unsupported()
			}
			return b.call("playback.volume", map[string]float64{"percent": v * 100})
		}}, "CanGoNext": p(false, prop.EmitTrue), "CanGoPrevious": p(false, prop.EmitTrue), "CanPlay": p(false, prop.EmitTrue), "CanPause": p(false, prop.EmitTrue), "CanSeek": p(false, prop.EmitTrue), "CanControl": p(true, prop.EmitConst)},
	})
	if e != nil {
		return nil, e
	}
	b.properties = properties
	if e := conn.Export(&root{}, objectPath, rootInterface); e != nil {
		return nil, e
	}
	methods := &player{b}
	if e := conn.ExportMethodTable(map[string]any{"Play": methods.Play, "Pause": methods.Pause, "PlayPause": methods.PlayPause, "Stop": methods.Stop, "Next": methods.Next, "Previous": methods.Previous, "Seek": methods.SeekMPRIS, "SetPosition": methods.SetPosition, "OpenUri": methods.OpenUri}, objectPath, playerInterface); e != nil {
		return nil, e
	}
	if e := conn.Export(&dynamicProperties{b, properties}, objectPath, "org.freedesktop.DBus.Properties"); e != nil {
		return nil, e
	}
	node := &introspect.Node{Interfaces: []introspect.Interface{prop.IntrospectData, {Name: rootInterface, Methods: introspect.Methods(&root{}), Properties: properties.Introspection(rootInterface)}, {Name: playerInterface, Methods: introspect.Methods(&player{b}), Properties: properties.Introspection(playerInterface), Signals: []introspect.Signal{{Name: "Seeked", Args: []introspect.Arg{{Name: "Position", Type: "x"}}}}}}}
	for i := range node.Interfaces {
		for j := range node.Interfaces[i].Methods {
			if node.Interfaces[i].Methods[j].Name == "SeekMPRIS" {
				node.Interfaces[i].Methods[j].Name = "Seek"
			}
		}
		for j := range node.Interfaces[i].Properties {
			property := &node.Interfaces[i].Properties[j]
			emit := "true"
			if node.Interfaces[i].Name == rootInterface || property.Name == "MinimumRate" || property.Name == "MaximumRate" || property.Name == "CanControl" {
				emit = "const"
			} else if property.Name == "Position" || property.Name == "Rate" {
				emit = "false"
			}
			property.Annotations = []introspect.Annotation{{Name: "org.freedesktop.DBus.Property.EmitsChangedSignal", Value: emit}}
		}
	}
	if e := conn.Export(introspect.NewIntrospectable(node), objectPath, "org.freedesktop.DBus.Introspectable"); e != nil {
		return nil, e
	}
	return b, nil
}

func shouldPublish(s State, connected bool) bool {
	return connected && s.SessionActive && s.State != "failed" && s.Outcome != "unknown"
}

// Called only under applyMu; objects/properties are ready before acquisition.
func (b *Bridge) publication(want bool) error {
	b.mu.Lock()
	published := b.published
	b.mu.Unlock()
	if want == published {
		return nil
	}
	if want {
		reply, e := b.conn.RequestName(b.name, dbus.NameFlagDoNotQueue)
		if e != nil || reply != dbus.RequestNameReplyPrimaryOwner {
			return errNameInUse
		}
	} else {
		if _, e := b.conn.ReleaseName(b.name); e != nil {
			return e
		}
	}
	b.mu.Lock()
	b.published = want
	b.mu.Unlock()
	return nil
}
func unsupported() *dbus.Error {
	return dbus.NewError("org.mpris.MediaPlayer2.Error.NotSupported", []any{"operation unavailable"})
}
func (b *Bridge) current() State { b.mu.Lock(); defer b.mu.Unlock(); return b.state }
func (b *Bridge) call(method string, params any) *dbus.Error {
	b.mu.Lock()
	connected := b.connected && b.published
	b.mu.Unlock()
	if !connected {
		return unsupported()
	}
	if e := control.Call(b.ctx, b.socket, method, params, nil); e != nil {
		return dbus.NewError("org.mpris.MediaPlayer2.Error.Failed", []any{"DFMPD operation failed; result may be unknown"})
	}
	return nil
}
func trackID(s State) dbus.ObjectPath {
	if s.Current == nil || s.BootID == "" {
		return dbus.ObjectPath("/org/mpris/MediaPlayer2/TrackList/NoTrack")
	}
	return dbus.ObjectPath("/org/dfmpd/track/" + s.BootID + "/g" + fmtUint(s.Generation))
}
func fmtUint(n uint64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
func position(s State, base float64, at, now time.Time) int64 {
	if s.State == "playing" {
		base += now.Sub(at).Seconds()
	}
	if base < 0 {
		base = 0
	}
	if s.Duration != nil && base > *s.Duration {
		base = *s.Duration
	}
	if base > float64(math.MaxInt64)/1e6 {
		base = float64(math.MaxInt64) / 1e6
	}
	return int64(base * 1e6)
}
func (b *Bridge) position() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return position(b.state, b.basePosition, b.baseTime, time.Now())
}
func (b *Bridge) apply(s State, connected bool) error {
	b.applyMu.Lock()
	defer b.applyMu.Unlock()
	now := time.Now()
	b.mu.Lock()
	old := b.state
	wasPublished := b.published
	b.state = s
	b.connected = connected
	b.baseTime = now
	b.basePosition = 0
	if s.Position != nil {
		b.basePosition = *s.Position
	}
	if s.State == "playing" {
		lag := now.Sub(s.ObservedAt).Seconds()
		if lag > 0 && lag < 2 {
			b.basePosition += lag
		}
	}
	key := string(trackID(s))
	if !shouldPublish(s, connected) {
		key = ""
	}
	changed := key != b.artKey
	if changed {
		if b.artCancel != nil {
			b.artCancel()
		}
		if b.artPath != "" {
			_ = os.Remove(b.artPath)
		}
		b.artURL = ""
		b.artPath = ""
		b.artKey = key
	}
	artURL := b.artURL
	if changed && shouldPublish(s, connected) && s.Current != nil {
		ctx, cancel := context.WithCancel(b.ctx)
		b.artCancel = cancel
		b.artWG.Add(1)
		go func() { defer b.artWG.Done(); b.loadArtwork(ctx, s, key) }()
	}
	b.mu.Unlock()
	status := "Stopped"
	if s.State == "playing" {
		status = "Playing"
	} else if s.State == "paused" {
		status = "Paused"
	}
	metadata := trackMetadata(s, artURL)
	values := map[string]any{"PlaybackStatus": status, "Metadata": metadata, "CanGoNext": s.Controls.CanNext, "CanGoPrevious": s.Controls.CanPrevious, "CanPlay": s.Controls.CanPlay, "CanPause": s.Controls.CanPause, "CanSeek": s.Controls.CanSeek}
	loop := "None"
	if s.Repeat == "track" {
		loop = "Track"
	} else if s.Repeat == "queue" {
		loop = "Playlist"
	}
	shuffle := s.Shuffle != nil && *s.Shuffle
	values["LoopStatus"], values["Shuffle"] = loop, shuffle
	if s.Volume != nil {
		values["Volume"] = *s.Volume / 100
	}
	changedValues := map[string]dbus.Variant{}
	for name, value := range values {
		if !reflect.DeepEqual(b.properties.GetMust(playerInterface, name), value) {
			b.properties.SetMust(playerInterface, name, value)
			changedValues[name] = dbus.MakeVariant(value)
		}
	}
	if e := b.publication(shouldPublish(s, connected)); e != nil {
		return e
	}
	if wasPublished && shouldPublish(s, connected) && len(changedValues) > 0 {
		_ = b.conn.Emit(objectPath, "org.freedesktop.DBus.Properties.PropertiesChanged", playerInterface, changedValues, []string{})
	}
	if wasPublished && shouldPublish(s, connected) && old.BootID == s.BootID && trackID(old) == trackID(s) && s.Position != nil && old.SeekRevision != s.SeekRevision {
		_ = b.conn.Emit(objectPath, playerInterface+".Seeked", int64(*s.Position*1e6))
	}
	return nil
}

type root struct{}

func (*root) Raise() *dbus.Error { return nil }
func (*root) Quit() *dbus.Error  { return unsupported() }

type player struct{ b *Bridge }

func (p *player) Play() *dbus.Error {
	if !p.b.current().Controls.CanPlay {
		return nil
	}
	return p.b.call("player.start", nil)
}
func (p *player) Pause() *dbus.Error {
	if !p.b.current().Controls.CanPause {
		return nil
	}
	return p.b.call("playback.pause", nil)
}
func (p *player) PlayPause() *dbus.Error {
	s := p.b.current()
	if !s.Controls.CanPlay && !s.Controls.CanPause {
		return nil
	}
	return p.b.call("player.toggle", nil)
}
func (p *player) Stop() *dbus.Error { return p.b.call("playback.stop", nil) }
func (p *player) Next() *dbus.Error {
	if !p.b.current().Controls.CanNext {
		return nil
	}
	return p.b.call("queue.next", nil)
}
func (p *player) Previous() *dbus.Error {
	if !p.b.current().Controls.CanPrevious {
		return nil
	}
	return p.b.call("queue.previous", nil)
}
func (p *player) SeekMPRIS(offset int64) *dbus.Error {
	s := p.b.current()
	if !s.Controls.CanSeek {
		return nil
	}
	if s.Duration != nil && float64(p.b.position())/1e6+float64(offset)/1e6 > *s.Duration {
		return p.Next()
	}
	return p.b.call("player.seek_relative", map[string]any{"seconds": float64(offset) / 1e6, "generation": s.Generation, "boot_id": s.BootID})
}
func (p *player) SetPosition(id dbus.ObjectPath, at int64) *dbus.Error {
	s := p.b.current()
	if !s.Controls.CanSeek || id != trackID(s) || at < 0 || s.Duration != nil && float64(at)/1e6 > *s.Duration {
		return nil
	}
	return p.b.call("player.set_position", map[string]any{"seconds": float64(at) / 1e6, "generation": s.Generation, "boot_id": s.BootID})
}
func (p *player) OpenUri(string) *dbus.Error { return unsupported() }

type dynamicProperties struct {
	b *Bridge
	p *prop.Properties
}

func (d *dynamicProperties) Get(iface, name string) (dbus.Variant, *dbus.Error) {
	if iface == playerInterface && name == "Position" {
		return dbus.MakeVariant(d.b.position()), nil
	}
	return d.p.Get(iface, name)
}
func (d *dynamicProperties) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	v, e := d.p.GetAll(iface)
	if e == nil && iface == playerInterface {
		v["Position"] = dbus.MakeVariant(d.b.position())
	}
	return v, e
}
func (d *dynamicProperties) Set(iface, name string, v dbus.Variant) *dbus.Error {
	if iface == playerInterface && name == "LoopStatus" {
		value, ok := v.Value().(string)
		mode, valid := map[string]string{"None": "off", "Track": "track", "Playlist": "queue"}[value]
		if !ok || !valid {
			return dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", []any{"valid LoopStatus required"})
		}
		if d.b.current().Repeat == "" {
			return unsupported()
		}
		return d.b.call("queue.configure", map[string]string{"repeat": mode})
	}
	if iface == playerInterface && name == "Shuffle" {
		value, ok := v.Value().(bool)
		if !ok {
			return dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", []any{"boolean Shuffle required"})
		}
		if d.b.current().Shuffle == nil {
			return unsupported()
		}
		return d.b.call("queue.configure", map[string]bool{"shuffle": value})
	}
	if iface == playerInterface && (name == "Volume" || name == "Rate") {
		value, ok := v.Value().(float64)
		if !ok || math.IsNaN(value) || math.IsInf(value, 0) {
			return dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", []any{"finite double required"})
		}
		if name == "Rate" {
			if value == 0 {
				return (&player{d.b}).Pause()
			}
			if value != 1 {
				return unsupported()
			}
			return nil
		}
		if !d.b.current().Controls.CanVolume {
			return unsupported()
		}
		value = math.Max(0, math.Min(1, value))
		// Publication follows the daemon observation, never the requested value.
		return d.b.call("playback.volume", map[string]float64{"percent": value * 100})
	}
	return d.p.Set(iface, name, v)
}

func trackMetadata(s State, artURL string) map[string]dbus.Variant {
	metadata := map[string]dbus.Variant{}
	if s.Current != nil {
		metadata["mpris:trackid"] = dbus.MakeVariant(trackID(s))
		metadata["xesam:title"] = dbus.MakeVariant(s.Current.Metadata.Title)
		metadata["xesam:artist"] = dbus.MakeVariant(s.Current.Metadata.Artists)
		metadata["xesam:album"] = dbus.MakeVariant(s.Current.Metadata.Album)
		if s.Duration != nil {
			metadata["mpris:length"] = dbus.MakeVariant(int64(*s.Duration * 1e6))
		}
		if artURL != "" {
			metadata["mpris:artUrl"] = dbus.MakeVariant(artURL)
		}
	}
	return metadata
}
