/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package utils

import (
	"html"
	"strings"
)

var smallCapsMap = map[rune]rune{
	'a': 'ᴀ', 'b': 'ʙ', 'c': 'ᴄ', 'd': 'ᴅ', 'e': 'ᴇ',
	'f': 'ғ', 'g': 'ɢ', 'h': 'ʜ', 'i': 'ɪ', 'j': 'ᴊ',
	'k': 'ᴋ', 'l': 'ʟ', 'm': 'ᴍ', 'n': 'ɴ', 'o': 'ᴏ',
	'p': 'ᴘ', 'q': 'ǫ', 'r': 'ʀ', 's': 's', 't': 'ᴛ',
	'u': 'ᴜ', 'v': 'ᴠ', 'w': 'ᴡ', 'x': 'x', 'y': 'ʏ',
	'z': 'ᴢ',
}

// SC converts ASCII Latin letters into stylish Unicode small caps while keeping
// digits, emojis, punctuation, symbols, and non-Latin scripts untouched.
func SC(s string) string {
	if s == "" {
		return ""
	}
	var sb strings.Builder
	sb.Grow(len(s) * 2)
	for _, r := range s {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		if mapped, ok := smallCapsMap[r]; ok {
			sb.WriteRune(mapped)
		} else {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// BoldSC escapes HTML, applies small-caps styling, and wraps the result in <b>…</b>.
func BoldSC(s string) string {
	return "<b>" + SC(html.EscapeString(s)) + "</b>"
}

// PlatformLabel returns a crisp, styled label for a music platform.
func PlatformLabel(platform string) string {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "youtube":
		return "▶️ " + SC("YouTube")
	case "spotify":
		return "🟢 " + SC("Spotify")
	case "jiosaavn":
		return "🎶 " + SC("JioSaavn")
	case "apple_music":
		return "🍎 " + SC("Apple Music")
	case "soundcloud":
		return "☁️ " + SC("SoundCloud")
	case "deezer":
		return "💿 " + SC("Deezer")
	case "gaana":
		return "🎼 " + SC("Gaana")
	case "tidal":
		return "🌊 " + SC("Tidal")
	case "telegram":
		return "✈️ " + SC("Telegram")
	case "direct_link":
		return "🔗 " + SC("Direct Stream")
	case "twitch", "twitch_clip":
		return "🟣 " + SC("Twitch")
	case "kick", "kick_clip":
		return "🟩 " + SC("Kick")
	case "mxplayer":
		return "📺 " + SC("MX Player")
	default:
		if strings.TrimSpace(platform) == "" {
			return "🎵 " + SC("CyberAudio")
		}
		return "🎵 " + SC(strings.ReplaceAll(platform, "_", " "))
	}
}

// TruncateRunes trims a string to at most maxRunes runes, appending "…" when cut.
func TruncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxRunes {
		return string(r)
	}
	return string(r[:maxRunes]) + "…"
}
