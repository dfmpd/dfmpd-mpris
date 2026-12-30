// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"bytes"
	"context"
	"github.com/dfmpd/dfmpd-sdk/artwork"
	"github.com/dfmpd/dfmpd-sdk/control"
	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/godbus/dbus/v5"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"os"
)

func (b *Bridge) loadArtwork(ctx context.Context, s State, key string) {
	ref := media.Reference{InstanceID: s.Current.Identity.SourceID, Kind: "track", ID: s.Current.Identity.ItemID}
	var listing artwork.Listing
	if e := control.Call(ctx, b.socket, "media.artwork", map[string]any{"subject": ref}, &listing); e != nil || len(listing.Items) == 0 {
		return
	}
	var data []byte
	var total int64
	var mime string
	for {
		var chunk artwork.Chunk
		p := map[string]any{"instance_id": ref.InstanceID, "id": listing.Items[0].ID, "offset": len(data), "limit": artwork.MaxChunk}
		if e := control.Call(ctx, b.socket, "artwork.read", p, &chunk); e != nil {
			return
		}
		if chunk.Offset != int64(len(data)) || chunk.ID != listing.Items[0].ID || total != 0 && (chunk.Total != total || chunk.MIME != mime) {
			return
		}
		total = chunk.Total
		mime = chunk.MIME
		data = append(data, chunk.Data...)
		if int64(len(data)) == total {
			break
		}
		if len(data) > artwork.MaxImage || len(chunk.Data) == 0 {
			return
		}
	}
	config, _, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 || int64(config.Width)*int64(config.Height) > 32*1024*1024 {
		return
	}
	f, e := os.CreateTemp(b.cacheDir, "cover-")
	if e != nil {
		return
	}
	path := f.Name()
	if _, e := f.Write(data); e != nil {
		f.Close()
		os.Remove(path)
		return
	}
	if e := f.Close(); e != nil {
		os.Remove(path)
		return
	}
	b.mu.Lock()
	if b.artKey != key || ctx.Err() != nil || !b.connected {
		b.mu.Unlock()
		os.Remove(path)
		return
	}
	b.artPath = path
	b.artURL = (&url.URL{Scheme: "file", Path: path}).String()
	b.mu.Unlock()
	b.applyMu.Lock()
	defer b.applyMu.Unlock()
	b.mu.Lock()
	if b.artKey != key || ctx.Err() != nil || !b.published {
		b.mu.Unlock()
		return
	}
	metadata := trackMetadata(b.state, b.artURL)
	b.mu.Unlock()
	b.properties.SetMust(playerInterface, "Metadata", metadata)
	_ = b.conn.Emit(objectPath, "org.freedesktop.DBus.Properties.PropertiesChanged", playerInterface, map[string]dbus.Variant{"Metadata": dbus.MakeVariant(metadata)}, []string{})
}
