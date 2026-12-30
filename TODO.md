# MPRIS progress

- [x] Independent Player executable and public IPC client dependency.
- [x] Basic transport controls, state/capability publication, timeline, metadata and private Artwork cache.
- [x] Duplicate-name rejection and reconnect without mutation replay.
- [x] Real-server/real-mpv integration under private D-Bus, including race-built binaries.
- [x] Publish only when authorized and remove development SDK replace after SDK publication. (SDK公開済み。利用側の依存固定・独立検証も完了。)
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

## 公開SDK依存と文書再編（2026-12-30）

- [x] SDK `v0.0.0-20261230133754-df96cfdf902a` の公開を確認。利用側6モジュールからローカルreplaceを除去。
- [x] 隣接SDKなしの各利用側一時コピーでtest・race・vet・buildを確認。
- [x] 利用側の依存固定と人向け文書の再編を完了。
- 人向け文書はWebsiteで目的別に再編。厳密な型・通信契約と過去の検証記録は各リポジトリへ残す。
