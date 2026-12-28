/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package bot

import (
	"ashokshau/tgmusic/internal/cache"
	"ashokshau/tgmusic/internal/utils"
	"fmt"

	td "github.com/AshokShau/gotdbot"
)

func autoplayHandler(c *td.Client, m *td.Message) error {
	if !adminMode(c, m) {
		return td.EndGroups
	}

	chatID := m.ChatId

	if cache.ChatCache.GetPlayingTrack(chatID) == nil {
		_, err := m.ReplyText(c, "💤 "+utils.SC("Bot is not streaming in the video chat."), nil)
		return err
	}

	state := cache.ChatCache.GetAutoplay(chatID)
	text := fmt.Sprintf(
		"╭─────────────────────────╮\n"+
			"│ 📻 <b>%s</b>\n"+
			"╰─────────────────────────╯\n\n"+
			"<blockquote>%s</blockquote>",
		utils.SC("Autoplay Control"),
		utils.SC("When enabled, recommended songs are automatically queued when the playlist ends."),
	)
	button := autoplayButton(state)

	_, err := m.ReplyText(c, text, &td.SendMessageOpts{
		ParseMode:   "HTML",
		ReplyMarkup: button,
	})
	return err
}

func autoplayCallbackHandler(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	if !adminModeCB(c, cb) {
		return nil
	}

	chatID := cb.ChatId
	if cache.ChatCache.GetPlayingTrack(chatID) == nil {
		_ = cb.Answer(c, "💤 "+utils.SC("Bot is not streaming in the video chat."), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	state := cache.ChatCache.GetAutoplay(chatID)
	newState := !state
	cache.ChatCache.SetAutoplay(chatID, newState)

	text := fmt.Sprintf(
		"╭─────────────────────────╮\n"+
			"│ 📻 <b>%s</b>\n"+
			"╰─────────────────────────╯\n\n"+
			"<blockquote>%s</blockquote>",
		utils.SC("Autoplay Control"),
		utils.SC("When enabled, recommended songs are automatically queued when the playlist ends."),
	)
	button := autoplayButton(newState)

	_, err := cb.EditMessageText(c, text, &td.EditMessageTextOpts{
		ParseMode:   "HTML",
		ReplyMarkup: button,
	})
	if err != nil {
		c.Logger.Warn("Failed to edit autoplay message", "error", err)
	}

	status := utils.SC("disabled")
	if newState {
		status = utils.SC("enabled")
	}
	_ = cb.Answer(c, fmt.Sprintf("📻 %s %s.", utils.SC("Autoplay"), status), nil)

	return nil
}

func autoplayButton(state bool) *td.ReplyMarkupInlineKeyboard {
	text := "📻 " + utils.SC("Autoplay") + ": " + utils.SC("OFF") + " ❌"
	style := td.ButtonStyle(td.ButtonStyleDanger{})
	if state {
		text = "📻 " + utils.SC("Autoplay") + ": " + utils.SC("ON") + " ✅"
		style = td.ButtonStyleSuccess{}
	}

	return &td.ReplyMarkupInlineKeyboard{
		Rows: [][]td.InlineKeyboardButton{
			{
				{
					Text:  text,
					Style: style,
					Type: &td.InlineKeyboardButtonTypeCallback{
						Data: []byte("autoplay_toggle"),
					},
				},
			},
		},
	}
}
