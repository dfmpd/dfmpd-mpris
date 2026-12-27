# MPRIS progress

- [x] Independent Player executable and public IPC client dependency.
- [x] Basic transport controls, state/capability publication, timeline, metadata and private Artwork cache.
- [x] Duplicate-name rejection and reconnect without mutation replay.
- [x] Real-server/real-mpv integration under private D-Bus, including race-built binaries.
- [ ] Publish only when authorized and remove development SDK replace after SDK publication.
- [ ] Optional TrackList/repeat/shuffle/UI activation remain outside current scope.
- [ ] Additional desktop/compliance-tool acceptance remains future validation.

- [x] Publish only for an active Core session; keep Pause/track transitions and release on Stop/EOF/failure/disconnect.
- [x] Keep CanControl constant; publish confirmed volume; guard seeks across daemon restarts.
- [x] Dedicated D-Bus lifecycle/ownership/volume tests and silent-subscription watchdog.
- [x] systemd user service definition; operational startup remains explicit.
