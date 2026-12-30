<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->

# dfmpd-mpris

> 文書再編中: 初期マイルストーンの記述と後続の追記を含む。現行手順はWebsiteのガイド、詳細契約は本書の参照先を確認する。旧説明との確認済み差分はWebsiteの文書監査へ記録している。

DFMPDの独立Playerクライアント。LinuxのセッションD-BusへMPRISを公開する。
Core・mpv・Navidromeの内部実装には依存せず、公開クライアントAPIだけを使う。

## ビルドと起動

Go 1.27.2以降、セッションD-Bus、動作中のDFMPDが必要。
D-Bus実装に `github.com/godbus/dbus/v5` を使用する。
公開SDK `v0.0.0-20261230133754-df96cfdf902a` を使い、隣接SDKは不要。

```sh
GOWORK=off go build -o ./bin/dfmpd-mpris ./cmd/dfmpd-mpris
./bin/dfmpd-mpris
# または
./bin/dfmpd-mpris -socket /absolute/private/control.sock
```

既定名は `org.mpris.MediaPlayer2.dfmpd`。`-name` で別名を明示できる。
同名が既に所有されている場合は待機・横取りせず起動を拒否する。

```sh
playerctl -p dfmpd status
playerctl -p dfmpd play-pause
playerctl -p dfmpd position 30
playerctl -p dfmpd volume 0.35
```

## 対応範囲

- Play/Pause/PlayPause/Stop/Next/Previous、相対Seek・対象TrackId付きSetPosition。
- 曲名・アーティスト・アルバム・長さ・Artwork、現在位置、0〜1の音量。
- 状態購読、PropertiesChanged、Coreのシーク識別に基づくSeeked、ローカル単調時計による位置補間。
- Artworkは公開APIの不透明IDから取得し、私有一時ファイルをOSへ渡す。上流の認証URLは公開しない。
- Daemon切断時は状態・操作を無効化し、再接続時に初期状態から再同期。操作は再送しない。
- Player終了・切断でDaemonや再生を終了しない。

Rateは1倍固定。LoopStatusとShuffleは対応。TrackList、OpenUri、Raise、Quitは未対応。
未対応操作を有効と表示しない。Next/Previousの可否はCoreのcontrolsに従う。PausedはPlaybackの一時停止読み込み能力が必要。
MPRISはQuickshell等が使うLyrics・詳細情報・設定APIの代わりではない。

## 検証

`GOWORK=off` でtest/race/vet/buildを実施する。
共通ルートの `python3 tools/navidrome-e2e.py --race` は私有D-Busで実サーバー、mpv、
MPRIS、自然終了、自動送り、再接続を検証する。通常のデスクトップセッションは変更しない。
テストの音声は既定でnull出力。実音出力は明示的な `--audio` 指定時のみ。

独立Gitリポジトリ: https://github.com/dfmpd/dfmpd-mpris 。
ライセンスの適用範囲は末尾のLicense節を参照。

## 公開寿命と運用

プロセスは常駐監視できるが、有効な再生セッションがある間だけMPRISバス名を取得する。
未再生・キュー追加だけでは公開しない。読み込み・再生・Pause・自動送り中は維持し、
Stop確定・最終EOF・Playback障害・結果不明・Daemon切断で解放する。
公開を解除した後の再生開始はdfmpc/Quickshellを使用する。
10秒間状態更新がない購読も破棄し、古いPlaying表示を維持しない。
再接続は観測のみで、操作を再送しない。名前の重複時は所有者を奪わず失敗する。

MPRIS Playは停止後なら先頭、一時停止後なら同じ位置から再生する。
DFMPD Resumeは停止後の開始操作ではない。CanControlは公開中trueの固定能力。
音量の確定通知はDaemonの観測値に従い、要求値を先に公開しない。
SetPositionはboot_id/generationで古い要求を拒否する。
Next/PreviousはCoreの状態保持ナビゲーションとcontrolsに従う。

`contrib/systemd/dfmpd-mpris.service`をuser unitとして導入できる。
既定バイナリは~/.local/bin/dfmpd-mpris。Daemonとは独立に常駐し、切断後も再接続を待つ。
Coreのdocs/development-setup.mdに導入・更新・診断・ログ参照手順を記載している。

## Daemon-managed startup

Core can launch this independent Player using a `kind = "player"` registration
and a daemon `players = ["INSTANCE"]` setting. It supplies `DFMPD_SOCKET`;
an explicit `-socket` still overrides the environment. Do not also enable the
standalone user service for the same bus name. The helper stays alive while the
daemon runs, but publishes MPRIS only for an active Core playback session.

## Queue modes and managed lifecycle

LoopStatus and Shuffle are writable when the daemon exposes repeat/shuffle.
MPRIS maps None/Track/Playlist to off/track/queue and sends queue.configure;
notifications use observed daemon state, not a requested value. No TrackList or
OpenUri is added. Core can own this process via a configured Player instance and
DFMPD_SOCKET; do not enable the separate MPRIS service at the same time.
`dfmpc player restart INSTANCE` explicitly replaces a failed Player without
replaying media. Private-bus real Navidrome/mpv E2E covers loop/shuffle, managed
restart, Stop unpublish and Resume/Start semantics. Actual login and Music Presence
Discord display are manual acceptance checks, not implied by MPRIS success.

Music Presence consumes the existing Linux MPRIS interface. Stable Identity=DFMPD
and DesktopEntry=dfmpd, typed metadata and optional desktop entry are supplied.
See contrib/music-presence/README.md for setup and vendor-recognition limitations.
DFMPD does not auto-enable Discord sharing or upload artwork. A private-bus consumer
checks this contract; actual Music Presence UI/Discord display remains manual.

## License

DFMPD-authored software in this repository is licensed under the
GNU Affero General Public License, version 3 or (at your option) any later
version (`AGPL-3.0-or-later`). See [LICENSE](LICENSE) for the version 3 text.

Third-party software and materials retain their own licenses. Running an
external program does not relicense it under this repository's license.

New standalone documentation is intended to use
[CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) and must carry
an explicit license notice. This policy does not retroactively relicense
existing documentation; files without a separate notice retain this
repository's existing license. Source code and code examples remain under
`AGPL-3.0-or-later` unless explicitly stated otherwise.
