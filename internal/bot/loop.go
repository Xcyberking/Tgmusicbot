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
	"ashokshau/tgmusic/internal/messaging"
	"ashokshau/tgmusic/internal/utils"
	"fmt"
	"html"
	"strconv"

	td "github.com/AshokShau/gotdbot"
)

func loopHandler(c *td.Client, m *td.Message) error {
	if !adminMode(c, m) {
		return td.EndGroups
	}

	chatID := m.ChatId

	if !cache.ChatCache.IsActive(chatID) {
		_, err := m.ReplyText(c, "💤 "+utils.SC("There is no active playback in the video chat."), nil)
		return err
	}

	args := Args(m)
	if args == "" {
		_, err := m.ReplyText(c,
			fmt.Sprintf("🔁 <b>%s</b>\n\n<blockquote>◈ <b>%s:</b> <code>/loop [0-10]</code>\n◈ <code>0</code> — %s\n◈ <code>1-10</code> — %s</blockquote>",
				utils.SC("Loop Control"), utils.SC("Usage"), utils.SC("disable looping"), utils.SC("repeat count")),
			&td.SendMessageOpts{ParseMode: "HTML"},
		)
		return err
	}

	argsInt, err := strconv.Atoi(args)
	if err != nil {
		_, _ = m.ReplyText(c, "⚠️ "+utils.SC("Invalid loop value. Enter a number between 0 and 10."), nil)
		return nil
	}

	if argsInt < 0 || argsInt > 10 {
		_, err = m.ReplyText(c, "⚠️ "+utils.SC("Loop count must be between 0 and 10."), nil)
		return err
	}

	cache.ChatCache.SetLoopCount(chatID, argsInt)

	var action string
	if argsInt == 0 {
		action = utils.SC("Looping disabled")
	} else {
		action = fmt.Sprintf("%s <code>%dx</code>", utils.SC("Looping set to"), argsInt)
	}

	_, err = messaging.Reply(c, m, fmt.Sprintf("🔁 <b>%s</b>\n◈ <b>%s:</b> %s", action, utils.SC("By"), html.EscapeString(firstName(c, m))), replyOpts)
	return err
}
