<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->

# Music Presence on Linux

DFMPD uses its normal MPRIS Player, not a second Discord/credential plugin.
Music Presence's Linux media input is MPRIS; its player registry and application
release may determine whether a new player name is immediately recognized.
Sources: https://github.com/ungive/discord-music-presence/blob/master/documentation/support-template.md
and https://github.com/music-presence/media-players.

1. Enable Core's configured MPRIS Player (or the separate MPRIS service, never both).
2. Optionally install contrib/dfmpd.desktop into ~/.local/share/applications/.
   Ensure dfmpc is in PATH. DesktopEntry=dfmpd and Identity=DFMPD are stable;
   this entry starts the selected track and does not claim a GUI or Raise action.
3. Run Music Presence in your normal desktop session and start DFMPD playback.
4. Select DFMPD in its player menu and explicitly choose whether to share activity.
   Do not register mpv as a separate player for the same playback.
5. Pause retains the MPRIS session. Stop removes the name and its current metadata.

The MPRIS adapter publishes typed title/artist/album/length/position and a local
cover file when available. It never publishes the Source stream URL, headers,
account password or private resource URL. Discord cannot directly read a local
file URI; Music Presence's own cover service/proxy/settings control remote cover
sharing. DFMPD does not upload artwork or enable that setting.

Private-bus consumer tests and real Navidrome E2E verify this input contract,
including DesktopEntry, state changes and Stop unpublish. They do not establish
Discord activity, vendor allowlisting or a particular Music Presence release's
UI recognition. If not recognized, use its documented Help -> Submit detected
media players workflow; review diagnostic content before submitting. No issue,
Discord sharing, service auto-start or normal Music Presence config is changed
by DFMPD setup/tests.
