# CyberMusic Bot — Full Premium Update (28 Dec 2026)

## What changed in this update

1. **Stylish Small-Caps Font Theme (`internal/utils/fonts.go`)**
   - Added a clean Unicode small-caps styling engine (`utils.SC`, `utils.BoldSC`, `utils.PlatformLabel`, `utils.TruncateRunes`).
   - Styled `/start`, `/help`, `/ping`, `/queue`, `/settings`, `/stats`, `/panel`, `/privacy`, `/autoplay`, `/loop`, `/pause`, `/resume`, `/mute`, `/unmute`, `/seek`, `/skip`, `/stop`, `/remove`, `/mix`, `/auth`, playlists, logger, and Force Join cards with premium boxed headers and `<blockquote>` layouts.
   - Track titles, user names, IDs, URLs, and commands stay crisp and readable with proper HTML escaping.

2. **HD Thumbnail Upgrade (`internal/utils/nowplaying.go`, `internal/downloader/youtube_search.go`)**
   - Fixed the YouTube search bug where `thumbnails[0]` (lowest resolution) was picked instead of the highest resolution thumbnail.
   - Upgraded `lastThumbURL` to select the widest thumbnail available.
   - Added smart cached HD YouTube cover resolution (`maxresdefault.jpg` 1280×720 → `sddefault.jpg` → `hqdefault.jpg`) with a 2s timeout and 30-min cache so thumbnails render sharp with no black letterbox bars.
   - Added HTTPS normalization, Google/YouTube Music cover art upgrade (`=w1080-h1080-l90-rj`), and fallback to `START_IMG` for tracks without a thumbnail.
   - Live Now Playing card renders with `ForceLargeMedia: true` and `ShowAboveText: true` and stays synced across refreshes and button presses.

3. **Upgraded Music Player Buttons (`internal/utils/buttons.go`, `internal/bot/callbacks.go`, `internal/bot/progress.go`)**
   - Added `ControlButtonsWithState` with styled small-caps buttons and semantic colors (`Primary`, `Success`, `Danger`, `Default`):
     - Row 1: Live progress/info bar button (`🎵 1:24  ━━◉─────  3:45`) — tap for full track details alert.
     - Row 2: `[◁ -10s]` `[⏸ ᴘᴀᴜsᴇ / ▶ ʀᴇsᴜᴍᴇ]` `[+10s ▷]`
     - Row 3: `[⏭ sᴋɪᴘ]` `[🔁 ʟᴏᴏᴘ]` `[🔇 ᴍᴜᴛᴇ / 🔊 ᴜɴᴍᴜᴛᴇ]`
     - Row 4: `[📻 ᴀᴜᴛᴏ]` `[📋 ǫᴜᴇᴜᴇ]` `[💾 sᴀᴠᴇ]`
     - Row 5: `[⏹ sᴛᴏᴘ]` `[✖ ᴄʟᴏsᴇ]`
   - Added callback handlers for `play_info`, `play_loop` (cycles `0 → 1 → 3 → 5 → 0`), `play_autoplay`, and `play_queue`.
   - Upgraded `QueueMarkup` with `[▶ ᴘʟᴀʏ ɴᴏᴡ]`, `[📋 ǫᴜᴇᴜᴇ]`, and `[✖ ᴄʟᴏsᴇ]`.
   - Fixed pause/mute state syncing in `cache.PlayerMessages` so the 15s updater preserves pause & mute states.
   - Updated default saved playlist name from `TgMusic` to `CyberMusic`.

4. **Strict Force Join for Non-Owners (`internal/bot/forcejoin.go`, `internal/bot/filters.go`, `internal/config/load.go`)**
   - Only `OWNER_ID` bypasses Force Join; every other user must join the configured channel/group before playing or controlling music.
   - Enforced on both music commands (`/play`, `/vplay`, `/fplay`, `/fvplay`, `/mix`, etc.) AND inline music control buttons (`adminModeCB`, `play_info`, `play_queue`, `play_add_to_list`).
   - Fixed the fail-open bug when Telegram returns member-not-found errors (`USER_NOT_PARTICIPANT`, `PARTICIPANT_ID_INVALID`, etc.).
   - Reduced notice cooldown from 60s to 8s per `(chatID, userID)` so retries immediately show the Join prompt.
   - Added `fj_check:<userID>` support so clicking Verify accurately checks the user without prematurely clearing another user's prompt.
   - Added `/forcejoin` & `/fjoin` owner command (`@username`, `t.me/username`, `t.me/+hash`, `t.me/joinchat/hash`, `t.me/c/...`, `-100...`, or `off`) alongside `/panel → Force Join`.
   - Added optional env var support: `FORCE_JOIN_CHANNEL` and `FORCE_JOIN_LINK` in `config/load.go`, `sample.env`, and `app.json` (DB panel setting overrides env).

## Cleanup & Security Fixes
- Properly HTML-escaped dynamic chat/track/user names in `queue.go`, `logger.go`, `playback.go`, `playlist.go`, `pause.go`, `mute.go`, `loop.go`, `stop.go`, `seek.go`, `remove.go`, `start.go`, `help.go`.
- Removed hardcoded third-party Telegram links (`GuardxSupport`, `FallenProjects`) in favor of `SUPPORT_GROUP` and `SUPPORT_CHANNEL`.
- Fixed duplicate `min` suffix on queue total duration (`3:45 min` → `3:45`).

## Build

```bash
go run setup_ntgcalls.go          # or download ntgcalls.linux-x86_64-static_libs.zip manually
CGO_ENABLED=1 go build -ldflags="-w -s" -o main .
```
