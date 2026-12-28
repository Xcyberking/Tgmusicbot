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
	"ashokshau/tgmusic/internal/calls"
	"ashokshau/tgmusic/internal/messaging"
	"ashokshau/tgmusic/internal/utils"
	"fmt"
	"html"

	td "github.com/AshokShau/gotdbot"
)

func stopHandler(c *td.Client, m *td.Message) error {
	if !adminMode(c, m) {
		return td.EndGroups
	}

	chatID := m.ChatId
	if !cache.ChatCache.IsActive(chatID) {
		_, _ = m.ReplyText(c, "💤 "+utils.SC("The bot isn't streaming in the video chat."), nil)
		return nil
	}

	cache.PlayerMessages.Delete(chatID)
	_ = calls.Calls.Stop(chatID, false)
	_, _ = messaging.Reply(c, m, fmt.Sprintf("⏹ <b>%s</b>\n◈ <b>%s:</b> %s", utils.SC("Stream Ended"), utils.SC("By"), html.EscapeString(firstName(c, m))), replyOpts)
	return nil
}
