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

func pauseHandler(c *td.Client, m *td.Message) error {
	if !adminMode(c, m) {
		return td.EndGroups
	}

	chatID := m.ChatId

	if !cache.ChatCache.IsActive(chatID) {
		_, _ = m.ReplyText(c, "💤 "+utils.SC("There is no active playback in the video chat."), nil)
		return nil
	}

	if _, err := calls.Calls.Pause(chatID); err != nil {
		_, _ = m.ReplyText(c, fmt.Sprintf("⚠️ %s: %s", utils.SC("Failed to pause playback"), err.Error()), nil)
		return nil
	}

	cache.PlayerMessages.SetStatus(chatID, "paused")
	track := cache.ChatCache.GetPlayingTrack(chatID)
	state := buildPlayerState(chatID, track, "paused")

	_, err := messaging.Reply(
		c, m,
		fmt.Sprintf("⏸ <b>%s</b>\n◈ <b>%s:</b> %s", utils.SC("Playback Paused"), utils.SC("By"), html.EscapeString(firstName(c, m))),
		&td.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: utils.ControlButtonsWithState("pause", track, state),
		},
	)
	return err
}

func resumeHandler(c *td.Client, m *td.Message) error {
	if !adminMode(c, m) {
		return td.EndGroups
	}

	chatID := m.ChatId

	if chatID > 0 {
		_, _ = m.ReplyText(c, "⚠️ "+utils.SC("This command can only be used in a supergroup."), nil)
		return nil
	}

	if !cache.ChatCache.IsActive(chatID) {
		_, _ = m.ReplyText(c, "💤 "+utils.SC("There is no active playback in the video chat."), nil)
		return nil
	}

	if _, err := calls.Calls.Resume(chatID); err != nil {
		_, _ = m.ReplyText(c, fmt.Sprintf("⚠️ %s: %s", utils.SC("Failed to resume playback"), err.Error()), nil)
		return nil
	}

	cache.PlayerMessages.SetStatus(chatID, "playing")
	track := cache.ChatCache.GetPlayingTrack(chatID)
	state := buildPlayerState(chatID, track, "playing")

	_, err := messaging.Reply(
		c, m,
		fmt.Sprintf("▶ <b>%s</b>\n◈ <b>%s:</b> %s", utils.SC("Playback Resumed"), utils.SC("By"), html.EscapeString(firstName(c, m))),
		&td.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: utils.ControlButtonsWithState(controlModeForState(state), track, state),
		},
	)
	return err
}
