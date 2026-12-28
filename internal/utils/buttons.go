/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/Xcyberking/Tgmusicbot
 */

package utils

import (
	"ashokshau/tgmusic/internal/config"
	"crypto/sha256"
	"encoding/base64"
	"fmt"

	"github.com/AshokShau/gotdbot"
)

func cb(text, data string, style gotdbot.ButtonStyle) gotdbot.InlineKeyboardButton {
	return gotdbot.InlineKeyboardButton{
		Text: text,
		Type: &gotdbot.InlineKeyboardButtonTypeCallback{
			Data: []byte(data),
		},
		Style: style,
	}
}

func url(text, link string, style gotdbot.ButtonStyle) gotdbot.InlineKeyboardButton {
	return gotdbot.InlineKeyboardButton{
		Text: text,
		Type: &gotdbot.InlineKeyboardButtonTypeUrl{
			Url: link,
		},
		Style: style,
	}
}

var (
	CloseBtn    = cb("✖ "+SC("Close"), "vcplay_close", gotdbot.ButtonStyleDanger{})
	HomeBtn     = cb("🏠 "+SC("Home"), "help_back", gotdbot.ButtonStylePrimary{})
	HelpBtn     = cb("📚 "+SC("Commands"), "help_all", gotdbot.ButtonStyleSuccess{})
	UserBtn     = cb("👤 "+SC("Users"), "help_user", gotdbot.ButtonStylePrimary{})
	AdminBtn    = cb("🛡 "+SC("Admins"), "help_admin", gotdbot.ButtonStylePrimary{})
	OwnerBtn    = cb("👑 "+SC("Owner"), "help_owner", gotdbot.ButtonStylePrimary{})
	DevsBtn     = cb("👨‍💻 "+SC("Devs"), "help_devs", gotdbot.ButtonStyleDefault{})
	PlaylistBtn = cb("📃 "+SC("Playlist"), "help_playlist", gotdbot.ButtonStyleSuccess{})
	AutoplayBtn = cb("📻 "+SC("Autoplay"), "help_autoplay", gotdbot.ButtonStyleSuccess{})

	SourceCodeBtn = url("⚡ "+SC("Source Code"), "https://github.com/Xcyberking/Tgmusicbot", gotdbot.ButtonStylePrimary{})
)

func SupportKeyboard() *gotdbot.ReplyMarkupInlineKeyboard {
	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: append(supportRows(), []gotdbot.InlineKeyboardButton{CloseBtn}),
	}
}

func SupportBtn() *gotdbot.ReplyMarkupInlineKeyboard {
	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: supportRows(),
	}
}

// supportButtons is built on every call so links changed at runtime by the
// bot owner (/setgroup, /setchannel) apply immediately. Empty links are skipped.
func supportButtons() []gotdbot.InlineKeyboardButton {
	var buttons []gotdbot.InlineKeyboardButton
	if config.SupportChannel != "" {
		buttons = append(buttons, url("📢 "+SC("Updates"), config.SupportChannel, gotdbot.ButtonStylePrimary{}))
	}
	if config.SupportGroup != "" {
		buttons = append(buttons, url("💬 "+SC("Support"), config.SupportGroup, gotdbot.ButtonStyleSuccess{}))
	}
	return buttons
}

func supportRows() [][]gotdbot.InlineKeyboardButton {
	if buttons := supportButtons(); len(buttons) > 0 {
		return [][]gotdbot.InlineKeyboardButton{buttons}
	}
	return nil
}

func SettingsKeyboard(playMode, adminMode string, cmdDelete bool, language string, autoplay bool) *gotdbot.ReplyMarkupInlineKeyboard {
	playText := "🌍 " + SC("Everyone")
	if playMode == Admins {
		playText = "🛡 " + SC("Admins Only")
	}

	deleteText := "❌ " + SC("OFF")
	if cmdDelete {
		deleteText = "✅ " + SC("ON")
	}

	adminText := "🛡 " + SC("Admins Only")
	if adminMode == Everyone {
		adminText = "🌍 " + SC("Everyone")
	}

	langText := "🌐 " + SC("English")
	if language != "en" && language != "" {
		langText = "🌐 " + SC(language)
	}

	autoplayText := "❌ " + SC("OFF")
	if autoplay {
		autoplayText = "✅ " + SC("ON")
	}

	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{
				cb("🎤 "+SC("Who Can Play"), "settings_main", gotdbot.ButtonStylePrimary{}),
				cb(playText, "settings_play", gotdbot.ButtonStyleSuccess{}),
			},
			{
				cb("🧹 "+SC("Cmd Delete"), "settings_main", gotdbot.ButtonStylePrimary{}),
				cb(deleteText, "settings_delete", gotdbot.ButtonStyleSuccess{}),
			},
			{
				cb("🎛 "+SC("Controls"), "settings_main", gotdbot.ButtonStylePrimary{}),
				cb(adminText, "settings_admin", gotdbot.ButtonStyleSuccess{}),
			},
			{
				cb("📻 "+SC("Autoplay"), "settings_main", gotdbot.ButtonStylePrimary{}),
				cb(autoplayText, "settings_autoplay", gotdbot.ButtonStyleSuccess{}),
			},
			{
				cb("🌐 "+SC("Language"), "settings_main", gotdbot.ButtonStylePrimary{}),
				cb(langText, "settings_lang", gotdbot.ButtonStyleSuccess{}),
			},
			{CloseBtn},
		},
	}
}

func HelpMenuKeyboard() *gotdbot.ReplyMarkupInlineKeyboard {
	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{UserBtn, AdminBtn},
			{OwnerBtn, PlaylistBtn},
			{AutoplayBtn, DevsBtn},
			{HomeBtn, CloseBtn},
		},
	}
}

func BackHelpMenuKeyboard() *gotdbot.ReplyMarkupInlineKeyboard {
	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{HelpBtn, HomeBtn},
			{SourceCodeBtn, CloseBtn},
		},
	}
}

// ControlButtons renders the sleek playback control keyboard (backward-compatible).
func ControlButtons(mode string) *gotdbot.ReplyMarkupInlineKeyboard {
	return ControlButtonsWithState(mode, nil, PlayerCardState{
		Status: mode,
		Muted:  mode == "mute",
	})
}

// ControlButtonsWithState renders the full premium music player keyboard with live
// timeline indicator, loop/autoplay toggles, queue preview, save, mute, and stop.
func ControlButtonsWithState(mode string, track *PlayerCache, state PlayerCardState) *gotdbot.ReplyMarkupInlineKeyboard {
	closeBtn := cb("✖ "+SC("Close"), "vcplay_close", gotdbot.ButtonStyleDanger{})
	if mode == "" {
		return &gotdbot.ReplyMarkupInlineKeyboard{
			Rows: [][]gotdbot.InlineKeyboardButton{
				{closeBtn},
			},
		}
	}

	isPaused := mode == "pause" || state.Status == "paused"
	isMuted := mode == "mute" || state.Muted || state.Status == "muted"

	back10 := cb("◁ -10s", "play_back10", gotdbot.ButtonStylePrimary{})
	forward10 := cb("+10s ▷", "play_forward10", gotdbot.ButtonStylePrimary{})

	midBtn := cb("⏸ "+SC("Pause"), "play_pause", gotdbot.ButtonStyleSuccess{})
	if isPaused {
		midBtn = cb("▶ "+SC("Resume"), "play_resume", gotdbot.ButtonStyleSuccess{})
	}

	skipBtn := cb("⏭ "+SC("Skip"), "play_skip", gotdbot.ButtonStylePrimary{})

	loopLabel := "🔁 " + SC("Loop")
	loopStyle := gotdbot.ButtonStyle(gotdbot.ButtonStyleDefault{})
	if state.LoopCount > 0 {
		loopLabel = fmt.Sprintf("🔁 %s: %d", SC("Loop"), state.LoopCount)
		loopStyle = gotdbot.ButtonStyleSuccess{}
	}
	loopBtn := cb(loopLabel, "play_loop", loopStyle)

	audioBtn := cb("🔇 "+SC("Mute"), "play_mute", gotdbot.ButtonStyleDefault{})
	if isMuted {
		audioBtn = cb("🔊 "+SC("Unmute"), "play_unmute", gotdbot.ButtonStylePrimary{})
	}

	autoLabel := "📻 " + SC("Auto")
	autoStyle := gotdbot.ButtonStyle(gotdbot.ButtonStyleDefault{})
	if state.Autoplay {
		autoLabel = "📻 " + SC("Auto") + " ✓"
		autoStyle = gotdbot.ButtonStyleSuccess{}
	}
	autoBtn := cb(autoLabel, "play_autoplay", autoStyle)

	queueLabel := "📋 " + SC("Queue")
	if state.QueueLen > 1 {
		queueLabel = fmt.Sprintf("📋 %s (%d)", SC("Queue"), state.QueueLen-1)
	}
	queueBtn := cb(queueLabel, "play_queue", gotdbot.ButtonStylePrimary{})
	saveBtn := cb("💾 "+SC("Save"), "play_add_to_list", gotdbot.ButtonStyleSuccess{})
	stopBtn := cb("⏹ "+SC("Stop"), "play_stop", gotdbot.ButtonStyleDanger{})

	rows := [][]gotdbot.InlineKeyboardButton{}
	if track != nil {
		barLabel := fmt.Sprintf("🎵 %s  %s  %s",
			SecToMin(int32(state.Elapsed)),
			CompactProgressBar(state.Elapsed, int(track.Duration)),
			SecToMin(track.Duration),
		)
		rows = append(rows, []gotdbot.InlineKeyboardButton{
			cb(barLabel, "play_info", gotdbot.ButtonStyleDefault{}),
		})
	}

	rows = append(rows,
		[]gotdbot.InlineKeyboardButton{back10, midBtn, forward10},
		[]gotdbot.InlineKeyboardButton{skipBtn, loopBtn, audioBtn},
		[]gotdbot.InlineKeyboardButton{autoBtn, queueBtn, saveBtn},
		[]gotdbot.InlineKeyboardButton{stopBtn, closeBtn},
	)

	return &gotdbot.ReplyMarkupInlineKeyboard{Rows: rows}
}

func AddMeMarkup(username string) *gotdbot.ReplyMarkupInlineKeyboard {
	addMeBtn := url(
		"➕ "+SC("Add me to your group"),
		fmt.Sprintf("https://t.me/%s?startgroup=true", username),
		gotdbot.ButtonStylePrimary{},
	)

	rows := [][]gotdbot.InlineKeyboardButton{
		{addMeBtn},
		{HelpBtn},
	}
	rows = append(rows, supportRows()...)
	rows = append(rows, []gotdbot.InlineKeyboardButton{SourceCodeBtn})

	return &gotdbot.ReplyMarkupInlineKeyboard{Rows: rows}
}

func PlayNowButton(trackID string) gotdbot.InlineKeyboardButton {
	return cb("▶ "+SC("Play Now"), PlayNowCallbackData(trackID), gotdbot.ButtonStyleSuccess{})
}

func QueueMarkup(trackID string) *gotdbot.ReplyMarkupInlineKeyboard {
	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{PlayNowButton(trackID), cb("📋 "+SC("Queue"), "play_queue", gotdbot.ButtonStylePrimary{})},
			{CloseBtn},
		},
	}
}

// PlayNowCallbackData keeps Telegram remote file IDs within the 64-byte callback
// limit without changing the original IDs needed for downloading queued files.
func PlayNowCallbackData(trackID string) string {
	data := "play_now_" + trackID
	if len(data) <= 64 {
		return data
	}
	hash := sha256.Sum256([]byte(trackID))
	return "play_now_hash_" + base64.RawURLEncoding.EncodeToString(hash[:])
}
