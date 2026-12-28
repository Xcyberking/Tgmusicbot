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

func muteHandler(c *td.Client, m *td.Message) error {
	if !adminMode(c, m) {
		return td.EndGroups
	}

	if args := Args(m); args != "" {
		return td.EndGroups
	}

	chatID := m.ChatId
	if !cache.ChatCache.IsActive(chatID) {
		_, err := m.ReplyText(c, "💤 "+utils.SC("There is no active playback in the video chat."), nil)
		return err
	}

	if _, err := calls.Calls.Mute(chatID); err != nil {
		_, err = m.ReplyText(c, fmt.Sprintf("⚠️ %s: %s", utils.SC("Failed to mute playback"), err.Error()), nil)
		return err
	}

	cache.PlayerMessages.SetMuted(chatID, true)
	status := cache.PlayerMessages.Status(chatID)
	if status != "paused" {
		status = "muted"
		cache.PlayerMessages.SetStatus(chatID, "muted")
	}
	track := cache.ChatCache.GetPlayingTrack(chatID)
	state := buildPlayerState(chatID, track, status)

	_, err := messaging.Reply(
		c, m,
		fmt.Sprintf("🔇 <b>%s</b>\n◈ <b>%s:</b> %s", utils.SC("Stream Muted"), utils.SC("By"), html.EscapeString(firstName(c, m))),
		&td.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: utils.ControlButtonsWithState(controlModeForState(state), track, state),
		},
	)
	return err
}

func unmuteHandler(c *td.Client, m *td.Message) error {
	if !adminMode(c, m) {
		return td.EndGroups
	}

	if args := Args(m); args != "" {
		return td.EndGroups
	}

	chatID := m.ChatId
	if !cache.ChatCache.IsActive(chatID) {
		_, err := m.ReplyText(c, "💤 "+utils.SC("There is no active playback in the video chat."), nil)
		return err
	}

	if _, err := calls.Calls.Unmute(chatID); err != nil {
		_, err = m.ReplyText(c, fmt.Sprintf("⚠️ %s: %s", utils.SC("Failed to unmute playback"), err.Error()), nil)
		return err
	}

	cache.PlayerMessages.SetMuted(chatID, false)
	status := cache.PlayerMessages.Status(chatID)
	if status != "paused" {
		status = "playing"
		cache.PlayerMessages.SetStatus(chatID, "playing")
	}
	track := cache.ChatCache.GetPlayingTrack(chatID)
	state := buildPlayerState(chatID, track, status)

	_, err := messaging.Reply(
		c, m,
		fmt.Sprintf("🔊 <b>%s</b>\n◈ <b>%s:</b> %s", utils.SC("Stream Unmuted"), utils.SC("By"), html.EscapeString(firstName(c, m))),
		&td.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: utils.ControlButtonsWithState(controlModeForState(state), track, state),
		},
	)
	return err
}
