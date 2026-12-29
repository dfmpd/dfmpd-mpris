# MPRIS progress

- [x] Independent Player executable and public IPC client dependency.
- [x] Basic transport controls, state/capability publication, timeline, metadata and private Artwork cache.
- [x] Duplicate-name rejection and reconnect without mutation replay.
- [x] Real-server/real-mpv integration under private D-Bus, including race-built binaries.
- [ ] Publish only when authorized and remove development SDK replace after SDK publication.
- [ ] Optional TrackList/UI activation remain outside current scope; repeat/shuffle are implemented below.
- [ ] Additional desktop/compliance-tool acceptance remains future validation.

- [x] Publish only for an active Core session; keep Pause/track transitions and release on Stop/EOF/failure/disconnect.
- [x] Keep CanControl constant; publish confirmed volume; guard seeks across daemon restarts.
- [x] Dedicated D-Bus lifecycle/ownership/volume tests and silent-subscription watchdog.
- [x] systemd user service definition; operational startup remains explicit.
- [x] Accept DFMPD_SOCKET for Core-managed launch; explicit -socket overrides it. Real-server/race/private-D-Bus/null-audio E2E passed through the managed route.

## Daily-use modes

- [x] Writable observed LoopStatus/Shuffle backed by generic Core Queue modes.
- [x] Explicit daemon-managed Player restart without media replay (real private-bus E2E).
- [ ] Normal desktop login and optional Music Presence display acceptance.

- [x] Stable desktop identity/entry and typed MPRIS input contract for Music Presence.
- [x] Dedicated consumer test for identity, metadata types, no stream URL and Stop unpublish.
- [ ] Music Presence vendor/UI recognition and explicit Discord sharing acceptance remain external/manual.
