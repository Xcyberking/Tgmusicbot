/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package utils

import (
	"ashokshau/tgmusic/internal/config"
	"fmt"
	"html"
	"math"
	"net/http"
	neturl "net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	td "github.com/AshokShau/gotdbot"
)

// PlayerCardState describes the live playback state rendered on the Now Playing card.
type PlayerCardState struct {
	Elapsed   int
	Status    string // "playing", "paused", "muted", "resume"
	Muted     bool
	LoopCount int
	Autoplay  bool
	QueueLen  int
}

type thumbCacheEntry struct {
	url string
	exp time.Time
}

var (
	ytThumbMu    sync.RWMutex
	ytThumbCache = make(map[string]thumbCacheEntry)
	ytThumbHTTP  = &http.Client{Timeout: 2 * time.Second}

	googleThumbSizeRe = regexp.MustCompile(`=w\d+-h\d+[^?#]*`)
	ytImgPathRe       = regexp.MustCompile(`(?i)/(?:vi|vi_webp)/([A-Za-z0-9_-]{6,20})/`)
)

// ProgressBar renders a sleek progress bar for the now-playing card.
func ProgressBar(elapsed, total int) string {
	return progressBarWidth(elapsed, total, 12)
}

// CompactProgressBar renders a compact progress bar suitable for inline buttons.
func CompactProgressBar(elapsed, total int) string {
	return progressBarWidth(elapsed, total, 8)
}

func progressBarWidth(elapsed, total, width int) string {
	if width <= 0 {
		return ""
	}
	if total <= 0 {
		return strings.Repeat("─", width)
	}
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed > total {
		elapsed = total
	}

	filled := elapsed * width / total
	if filled >= width {
		filled = width - 1
	}

	var sb strings.Builder
	for i := 0; i < width; i++ {
		switch {
		case i < filled:
			sb.WriteString("━")
		case i == filled:
			sb.WriteString("◉")
		default:
			sb.WriteString("─")
		}
	}
	return sb.String()
}

// ClampElapsed keeps the displayed position inside the track bounds.
func ClampElapsed(elapsed uint64, duration int32) int {
	if elapsed > uint64(math.MaxInt32) {
		return int(math.MaxInt32)
	}
	e := int(elapsed)
	if duration > 0 && e > int(duration) {
		e = int(duration)
	}
	return e
}

// NowPlayingText renders the premium player card (backward-compatible helper).
func NowPlayingText(track *PlayerCache, elapsed int, status string) string {
	return NowPlayingTextWithState(track, PlayerCardState{
		Elapsed: elapsed,
		Status:  status,
		Muted:   status == "muted",
	})
}

// NowPlayingTextWithState renders the full premium cyber-styled Now Playing card.
func NowPlayingTextWithState(track *PlayerCache, state PlayerCardState) string {
	if track == nil {
		return "<b>" + SC("There is no active playback.") + "</b>"
	}

	badge := "🎧"
	heading := SC("Now Playing")
	statusLabel := SC("Streaming Live")

	if state.Status == "paused" {
		badge = "⏸"
		heading = SC("Paused")
		statusLabel = SC("Playback Paused")
	} else if state.Muted || state.Status == "muted" {
		badge = "🔇"
		heading = SC("Muted")
		statusLabel = SC("Audio Muted")
	} else if state.Status == "resume" {
		badge = "▶️"
		heading = SC("Now Playing")
		statusLabel = SC("Streaming Live")
	}

	elapsed := state.Elapsed
	if elapsed < 0 {
		elapsed = 0
	}
	total := int(track.Duration)
	if total < 0 {
		total = 0
	}
	if elapsed > total && total > 0 {
		elapsed = total
	}

	rawTitle := TruncateRunes(track.Name, 58)
	if rawTitle == "" {
		rawTitle = "Untitled Track"
	}
	escTitle := html.EscapeString(rawTitle)

	titleLine := "<b>" + escTitle + "</b>"
	if link := strings.TrimSpace(track.URL); strings.HasPrefix(link, "http://") || strings.HasPrefix(link, "https://") {
		titleLine = fmt.Sprintf("<a href='%s'><b>%s</b></a>", html.EscapeString(link), escTitle)
	}

	artist := strings.TrimSpace(track.Channel)
	artistLine := ""
	if artist != "" {
		artistLine = fmt.Sprintf("\n✦ <b>%s:</b> <i>%s</i>", SC("Artist"), html.EscapeString(TruncateRunes(artist, 40)))
	}

	requester := strings.TrimSpace(track.User)
	if requester == "" {
		requester = "Unknown"
	}

	modeText := "🎵 " + SC("Audio HD")
	if track.IsVideo {
		modeText = "🎬 " + SC("Video HD")
	}

	var meta strings.Builder
	fmt.Fprintf(&meta, "╭─────────────────────────╮\n")
	fmt.Fprintf(&meta, "│ %s <b>%s</b>\n", badge, heading)
	fmt.Fprintf(&meta, "╰─────────────────────────╯\n\n")
	fmt.Fprintf(&meta, "🎶 %s%s\n", titleLine, artistLine)
	fmt.Fprintf(&meta, "<code>%s</code> %s <code>%s</code>\n\n",
		SecToMin(int32(elapsed)),
		ProgressBar(elapsed, total),
		SecToMin(track.Duration),
	)
	fmt.Fprintf(&meta, "<blockquote>")
	fmt.Fprintf(&meta, "◈ <b>%s:</b> %s\n", SC("Status"), statusLabel)
	fmt.Fprintf(&meta, "◈ <b>%s:</b> %s\n", SC("Source"), PlatformLabel(track.Platform))
	fmt.Fprintf(&meta, "◈ <b>%s:</b> %s\n", SC("Format"), modeText)
	fmt.Fprintf(&meta, "◈ <b>%s:</b> %s", SC("Requested by"), html.EscapeString(TruncateRunes(requester, 28)))
	if state.LoopCount > 0 {
		fmt.Fprintf(&meta, "\n◈ <b>%s:</b> <code>%dx</code> 🔁", SC("Loop"), state.LoopCount)
	}
	if state.QueueLen > 1 {
		fmt.Fprintf(&meta, "\n◈ <b>%s:</b> <code>%d</code> %s", SC("Queue"), state.QueueLen-1, SC("Up Next"))
	}
	if state.Autoplay {
		fmt.Fprintf(&meta, "\n◈ <b>%s:</b> %s", SC("Autoplay"), "✅ "+SC("ON"))
	}
	if state.Muted && state.Status == "paused" {
		fmt.Fprintf(&meta, "\n◈ <b>%s:</b> %s", SC("Volume"), "🔇 "+SC("Muted"))
	}
	fmt.Fprintf(&meta, "</blockquote>\n")
	fmt.Fprintf(&meta, "<i>⚡ %s</i>", SC("CyberMusic • Studio Sound"))

	return meta.String()
}

// youtubeVideoID extracts the video id from a YouTube watch/short/embed/live link.
func youtubeVideoID(link string) string {
	link = strings.TrimSpace(link)
	if link == "" {
		return ""
	}
	u, err := neturl.Parse(link)
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Host)
	switch {
	case strings.Contains(host, "youtu.be"):
		id := strings.Trim(u.Path, "/")
		if i := strings.Index(id, "/"); i > 0 {
			id = id[:i]
		}
		return id
	case strings.Contains(host, "youtube.com"):
		if v := u.Query().Get("v"); v != "" {
			return v
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 2 && (parts[0] == "shorts" || parts[0] == "embed" || parts[0] == "live") {
			return parts[1]
		}
	}
	return ""
}

// extractYTThumbID extracts the video ID from an i.ytimg.com thumbnail URL.
func extractYTThumbID(thumbURL string) string {
	lower := strings.ToLower(thumbURL)
	if !strings.Contains(lower, "ytimg.com/") && !strings.Contains(lower, "img.youtube.com/") {
		return ""
	}
	if m := ytImgPathRe.FindStringSubmatch(thumbURL); len(m) == 2 {
		return m[1]
	}
	return ""
}

// normalizeThumbURL upgrades protocol-relative or HTTP image links and boosts
// low-res Google/YouTube Music album art sizes to HD square covers.
func normalizeThumbURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "//") {
		s = "https:" + s
	} else if strings.HasPrefix(s, "http://") {
		s = "https://" + strings.TrimPrefix(s, "http://")
	}
	if !strings.HasPrefix(s, "https://") {
		return ""
	}
	if strings.Contains(strings.ToLower(s), "googleusercontent.com/") && googleThumbSizeRe.MatchString(s) {
		s = googleThumbSizeRe.ReplaceAllString(s, "=w1080-h1080-l90-rj")
	}
	return s
}

// resolveYTThumb picks the sharpest available YouTube cover art without black
// letterbox bars, preferring maxresdefault (1280x720) -> sddefault -> hqdefault.
func resolveYTThumb(videoID string) string {
	if videoID == "" {
		return ""
	}

	ytThumbMu.RLock()
	entry, hit := ytThumbCache[videoID]
	ytThumbMu.RUnlock()
	if hit && time.Now().Before(entry.exp) {
		return entry.url
	}

	fallback := "https://i.ytimg.com/vi/" + videoID + "/hqdefault.jpg"
	candidates := []string{
		"https://i.ytimg.com/vi/" + videoID + "/maxresdefault.jpg",
		"https://i.ytimg.com/vi/" + videoID + "/sddefault.jpg",
		fallback,
	}

	chosen := fallback
	for _, candidate := range candidates {
		req, err := http.NewRequest(http.MethodHead, candidate, nil)
		if err != nil {
			continue
		}
		resp, err := ytThumbHTTP.Do(req)
		if err != nil {
			// Offline or network blip: don't stall playback on retries.
			break
		}
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			chosen = candidate
			break
		}
	}

	ytThumbMu.Lock()
	if len(ytThumbCache) > 2000 {
		ytThumbCache = make(map[string]thumbCacheEntry)
	}
	ytThumbCache[videoID] = thumbCacheEntry{url: chosen, exp: time.Now().Add(30 * time.Minute)}
	ytThumbMu.Unlock()
	return chosen
}

// PlayerPreviewURL returns the highest-quality image URL shown as the now-playing thumbnail.
func PlayerPreviewURL(track *PlayerCache) string {
	if track == nil {
		return ""
	}

	if thumb := normalizeThumbURL(track.Thumbnail); thumb != "" {
		if id := extractYTThumbID(thumb); id != "" {
			return resolveYTThumb(id)
		}
		return thumb
	}

	if id := youtubeVideoID(track.URL); id != "" {
		return resolveYTThumb(id)
	}

	if fallbackImg := normalizeThumbURL(config.StartImg); fallbackImg != "" {
		return fallbackImg
	}

	if link := normalizeThumbURL(track.URL); link != "" {
		return link
	}

	return ""
}

// ApplyPlayerPreview enables a large HD thumbnail preview above the now-playing card.
func ApplyPlayerPreview(opts *td.EditMessageTextOpts, track *PlayerCache) {
	if opts == nil {
		return
	}
	link := PlayerPreviewURL(track)
	if link == "" {
		opts.DisableWebPagePreview = true
		opts.Url = ""
		return
	}
	opts.DisableWebPagePreview = false
	opts.Url = link
	opts.ForceLargeMedia = true
	opts.ShowAboveText = true
}
