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
	"strconv"

	td "github.com/AshokShau/gotdbot"
)

func seekHandler(c *td.Client, m *td.Message) error {
	if !adminMode(c, m) {
		return td.EndGroups
	}
	chatID := m.ChatId

	if !cache.ChatCache.IsActive(chatID) {
		_, err := m.ReplyText(c, "💤 "+utils.SC("The bot is not streaming in the video chat."), nil)
		return err
	}

	playingSong := cache.ChatCache.GetPlayingTrack(chatID)
	if playingSong == nil {
		_, err := m.ReplyText(c, "💤 "+utils.SC("The bot is not streaming in the video chat."), nil)
		return err
	}

	args := Args(m)
	if args == "" {
		_, _ = m.ReplyText(c, fmt.Sprintf("⏩ <b>%s:</b> <code>/seek [seconds]</code>\n◈ <b>%s:</b> <code>/seek 15</code>", utils.SC("Usage"), utils.SC("Example")), replyOpts)
		return nil
	}

	seekTime, err := strconv.Atoi(args)
	if err != nil {
		_, _ = m.ReplyText(c, "⚠️ "+utils.SC("Invalid seek time. Please enter a number of seconds."), nil)
		return nil
	}

	if seekTime < 10 {
		_, _ = m.ReplyText(c, "⚠️ "+utils.SC("Minimum seek time is 10 seconds."), nil)
		return nil
	}

	currDur, err := calls.Calls.PlayedTime(chatID)
	if err != nil {
		_, _ = m.ReplyText(c, "⚠️ "+utils.SC("Failed to fetch current stream duration."), nil)
		return nil
	}

	toSeek := int32(currDur) + int32(seekTime)
	if toSeek >= playingSong.Duration {
		_, _ = m.ReplyText(c, fmt.Sprintf("⚠️ %s <code>%s</code>.", utils.SC("Cannot seek beyond duration. Max:"), utils.SecToMin(playingSong.Duration)), replyOpts)
		return nil
	}

	if err = calls.Calls.SeekStream(c, chatID, seekTime); err != nil {
		_, _ = m.ReplyText(c, fmt.Sprintf("⚠️ %s: %s", utils.SC("Seek error"), html.EscapeString(err.Error())), replyOpts)
		return nil
	}

	_, _ = messaging.Reply(
		c, m,
		fmt.Sprintf("⏩ <b>%s</b> <code>%s</code> → <code>%s</code>\n◈ <b>%s:</b> %s",
			utils.SC("Seeked"), utils.SecToMin(int32(seekTime)), utils.SecToMin(toSeek),
			utils.SC("By"), html.EscapeString(firstName(c, m))),
		replyOpts,
	)
	return nil
}
