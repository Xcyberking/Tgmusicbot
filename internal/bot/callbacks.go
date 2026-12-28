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
	"ashokshau/tgmusic/internal/db"
	"ashokshau/tgmusic/internal/utils"
	"fmt"
	"html"
	"strings"

	td "github.com/AshokShau/gotdbot"
)

func buildPlayerState(chatID int64, track *utils.PlayerCache, status string) utils.PlayerCardState {
	elapsed := 0
	if track != nil {
		if played, pErr := calls.Calls.PlayedTime(chatID); pErr == nil {
			elapsed = utils.ClampElapsed(played, track.Duration)
		}
	}
	if status == "" {
		status = cache.PlayerMessages.Status(chatID)
	}
	muted := cache.PlayerMessages.IsMuted(chatID) || status == "muted"
	return utils.PlayerCardState{
		Elapsed:   elapsed,
		Status:    status,
		Muted:     muted,
		LoopCount: cache.ChatCache.GetLoopCount(chatID),
		Autoplay:  cache.ChatCache.GetAutoplay(chatID),
		QueueLen:  cache.ChatCache.GetQueueLength(chatID),
	}
}

func controlModeForState(state utils.PlayerCardState) string {
	if state.Status == "paused" {
		return "pause"
	}
	if state.Muted || state.Status == "muted" {
		return "mute"
	}
	return "play"
}

func playCallbackHandler(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	data := cb.DataString()
	chatID := cb.ChatId

	// Read-only / personal actions enforce Force Join but don't require chat admin mode.
	if data == "play_info" || data == "play_queue" || data == "play_add_to_list" {
		if cb.IsPrivate() {
			return nil
		}
		if !enforceForceJoinCB(c, cb) {
			return td.EndGroups
		}
	} else {
		if !adminModeCB(c, cb) {
			return td.EndGroups
		}
	}

	user, err := c.GetUser(cb.SenderUserId)
	if err != nil {
		user = &td.User{FirstName: "Unknown", Id: cb.SenderUserId}
	}

	if !cache.ChatCache.IsActive(chatID) {
		text := "💤 " + utils.BoldSC("There is no active playback.")
		_ = cb.Answer(c, utils.SC("No active playback."), nil)
		_, _ = cb.EditMessageText(c, text, &td.EditMessageTextOpts{ReplyMarkup: utils.ControlButtons(""), ParseMode: "HTML", DisableWebPagePreview: true})
		return nil
	}

	currentTrack := cache.ChatCache.GetPlayingTrack(chatID)
	if currentTrack == nil {
		text := "💤 " + utils.BoldSC("There is no active playback.")
		_ = cb.Answer(c, utils.SC("No active playback."), nil)
		_, _ = cb.EditMessageText(c, text, &td.EditMessageTextOpts{ReplyMarkup: utils.ControlButtons(""), ParseMode: "HTML", DisableWebPagePreview: true})
		return nil
	}

	editCard := func(status string) {
		if status == "" {
			status = cache.PlayerMessages.Status(chatID)
		}
		state := buildPlayerState(chatID, currentTrack, status)
		control := controlModeForState(state)
		cache.PlayerMessages.Set(chatID, cb.MessageId, status)
		opts := &td.EditMessageTextOpts{
			ReplyMarkup:           utils.ControlButtonsWithState(control, currentTrack, state),
			ParseMode:             "HTML",
			DisableWebPagePreview: true,
		}
		utils.ApplyPlayerPreview(opts, currentTrack)
		_, _ = cb.EditMessageText(c, utils.NowPlayingTextWithState(currentTrack, state), opts)
	}

	switch {
	case data == "play_info":
		state := buildPlayerState(chatID, currentTrack, cache.PlayerMessages.Status(chatID))
		mode := "Audio HD"
		if currentTrack.IsVideo {
			mode = "Video HD"
		}
		auto := "OFF"
		if state.Autoplay {
			auto = "ON"
		}
		alert := fmt.Sprintf(
			"🎧 %s\n%s\n\n⏱ %s / %s\n📡 %s • %s\n🔁 Loop: %dx • 📻 Auto: %s\n📋 Queue: %d • 👤 %s",
			utils.SC("Now Playing"),
			utils.TruncateRunes(currentTrack.Name, 55),
			utils.SecToMin(int32(state.Elapsed)),
			utils.SecToMin(currentTrack.Duration),
			strings.ToUpper(currentTrack.Platform),
			mode,
			state.LoopCount,
			auto,
			max(0, state.QueueLen-1),
			utils.TruncateRunes(currentTrack.User, 20),
		)
		_ = cb.Answer(c, alert, &td.CallbackAnswerOpts{ShowAlert: true})
		return nil

	case data == "play_queue":
		queue := cache.ChatCache.GetQueue(chatID)
		if len(queue) <= 1 {
			_ = cb.Answer(c, "📋 "+utils.SC("No upcoming tracks in queue. Use /play to add more!"), &td.CallbackAnswerOpts{ShowAlert: true})
			return nil
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, "📋 %s (%d)\n\n", utils.SC("Up Next"), len(queue)-1)
		for i, t := range queue[1:] {
			if i >= 5 {
				fmt.Fprintf(&sb, "… +%d %s", len(queue)-1-i, utils.SC("more"))
				break
			}
			fmt.Fprintf(&sb, "%d. %s (%s)\n", i+1, utils.TruncateRunes(t.Name, 26), utils.SecToMin(t.Duration))
		}
		_ = cb.Answer(c, sb.String(), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil

	case data == "play_loop":
		curr := cache.ChatCache.GetLoopCount(chatID)
		next := 1
		switch {
		case curr == 0:
			next = 1
		case curr < 3:
			next = 3
		case curr < 5:
			next = 5
		default:
			next = 0
		}
		cache.ChatCache.SetLoopCount(chatID, next)
		if next == 0 {
			_ = cb.Answer(c, "🔁 "+utils.SC("Loop disabled"), nil)
		} else {
			_ = cb.Answer(c, fmt.Sprintf("🔁 %s: %dx", utils.SC("Loop set"), next), nil)
		}
		editCard(cache.PlayerMessages.Status(chatID))
		return nil

	case data == "play_autoplay":
		newState := !cache.ChatCache.GetAutoplay(chatID)
		cache.ChatCache.SetAutoplay(chatID, newState)
		if newState {
			_ = cb.Answer(c, "📻 "+utils.SC("Autoplay enabled"), nil)
		} else {
			_ = cb.Answer(c, "📻 "+utils.SC("Autoplay disabled"), nil)
		}
		editCard(cache.PlayerMessages.Status(chatID))
		return nil

	case strings.Contains(data, "play_back10"), strings.Contains(data, "play_forward10"):
		delta := 10
		if strings.Contains(data, "play_back10") {
			delta = -10
		}

		if err = calls.Calls.SeekStream(c, chatID, delta); err != nil {
			_ = cb.Answer(c, err.Error(), &td.CallbackAnswerOpts{ShowAlert: true})
			return nil
		}

		label := "▷ +10s"
		if delta < 0 {
			label = "◁ -10s"
		}
		_ = cb.Answer(c, label, nil)
		editCard("playing")
		return nil

	case strings.Contains(data, "play_skip"):
		if err := calls.Calls.PlayNext(c, chatID); err != nil {
			_ = cb.Answer(c, "⚠️ "+utils.SC("Unable to skip the current track."), nil)
			_, _ = cb.EditMessageText(c, "⚠️ "+utils.BoldSC("Unable to skip the current track."), &td.EditMessageTextOpts{ReplyMarkup: utils.ControlButtons(""), ParseMode: "HTML", DisableWebPagePreview: true})
			return nil
		}
		cache.PlayerMessages.Delete(chatID)
		_ = cb.Answer(c, "⏭ "+utils.SC("Track skipped."), nil)
		_ = c.DeleteMessages(chatID, []int64{cb.MessageId}, &td.DeleteMessagesOpts{Revoke: true})
		return nil

	case strings.Contains(data, "play_stop"):
		if err := calls.Calls.Stop(chatID, false); err != nil {
			_ = cb.Answer(c, "⚠️ "+utils.SC("Unable to stop playback."), nil)
			_, _ = cb.EditMessageText(c, "⚠️ "+utils.BoldSC("Unable to stop playback."), &td.EditMessageTextOpts{ReplyMarkup: utils.ControlButtons(""), ParseMode: "HTML", DisableWebPagePreview: true})
			return nil
		}

		cache.PlayerMessages.Delete(chatID)
		msg := fmt.Sprintf(
			"╭─────────────────────────╮\n"+
				"│ ⏹ <b>%s</b>\n"+
				"╰─────────────────────────╯\n\n"+
				"<blockquote>◈ <b>%s:</b> %s\n"+
				"◈ %s</blockquote>",
			utils.SC("Playback Stopped"),
			utils.SC("Stopped by"),
			html.EscapeString(user.FirstName),
			utils.SC("Send /play [song] to start streaming again."),
		)
		_ = cb.Answer(c, "⏹ "+utils.SC("Playback stopped."), nil)
		_, err := cb.EditMessageText(c, msg, &td.EditMessageTextOpts{ReplyMarkup: utils.ControlButtons(""), ParseMode: "HTML", DisableWebPagePreview: true})
		return err

	case strings.Contains(data, "play_pause"):
		if _, err = calls.Calls.Pause(chatID); err != nil {
			_ = cb.Answer(c, "⚠️ "+utils.SC("Unable to pause playback."), nil)
			_, _ = cb.EditMessageText(c, "⚠️ "+utils.BoldSC("Unable to pause playback."), &td.EditMessageTextOpts{ReplyMarkup: utils.ControlButtons(""), ParseMode: "HTML", DisableWebPagePreview: true})
			return nil
		}
		_ = cb.Answer(c, "⏸ "+utils.SC("Paused."), nil)
		editCard("paused")
		return nil

	case strings.Contains(data, "play_resume"):
		if _, err := calls.Calls.Resume(chatID); err != nil {
			_ = cb.Answer(c, "⚠️ "+utils.SC("Unable to resume playback."), nil)
			editCard("paused")
			return nil
		}
		_ = cb.Answer(c, "▶ "+utils.SC("Resumed."), nil)
		editCard("playing")
		return nil

	case strings.Contains(data, "play_mute"):
		if _, err := calls.Calls.Mute(chatID); err != nil {
			_ = cb.Answer(c, "⚠️ "+utils.SC("Unable to mute playback."), nil)
			return nil
		}
		cache.PlayerMessages.SetMuted(chatID, true)
		_ = cb.Answer(c, "🔇 "+utils.SC("Muted."), nil)
		nextStatus := cache.PlayerMessages.Status(chatID)
		if nextStatus != "paused" {
			nextStatus = "muted"
		}
		editCard(nextStatus)
		return nil

	case strings.Contains(data, "play_unmute"):
		if _, err := calls.Calls.Unmute(chatID); err != nil {
			_ = cb.Answer(c, "⚠️ "+utils.SC("Unable to unmute playback."), nil)
			return nil
		}
		cache.PlayerMessages.SetMuted(chatID, false)
		_ = cb.Answer(c, "🔊 "+utils.SC("Unmuted."), nil)
		nextStatus := cache.PlayerMessages.Status(chatID)
		if nextStatus != "paused" {
			nextStatus = "playing"
		}
		editCard(nextStatus)
		return nil

	case strings.Contains(data, "play_add_to_list"):
		playlists, err := db.Instance.GetUserPlaylists(cb.SenderUserId)
		if err != nil {
			_ = cb.Answer(c, "⚠️ "+utils.SC("Unable to fetch playlists."), nil)
			return nil
		}

		var playlistID string
		if len(playlists) == 0 {
			playlistID, err = db.Instance.CreatePlaylist("My Playlist (CyberMusic)", cb.SenderUserId)
			if err != nil {
				_ = cb.Answer(c, "⚠️ "+utils.SC("Unable to create playlist."), nil)
				return nil
			}
		} else {
			playlistID = playlists[0].ID
		}

		song := db.Song{
			URL:      currentTrack.URL,
			Name:     currentTrack.Name,
			TrackID:  currentTrack.TrackID,
			Duration: currentTrack.Duration,
			Platform: currentTrack.Platform,
		}

		err = db.Instance.AddSongToPlaylist(playlistID, song)
		if err != nil {
			_ = cb.Answer(c, "⚠️ "+utils.SC("Unable to add track to playlist."), nil)
			return nil
		}

		playlist, err := db.Instance.GetPlaylist(playlistID)
		if err != nil {
			_ = cb.Answer(c, "⚠️ "+utils.SC("Playlist not found."), nil)
			return nil
		}

		_ = cb.Answer(c, fmt.Sprintf("💾 %s \"%s\" %s \"%s\".", utils.SC("Saved"), utils.TruncateRunes(song.Name, 30), utils.SC("to"), playlist.Name), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil

	case strings.HasPrefix(data, "play_now_"):
		trackID := strings.TrimPrefix(data, "play_now_")
		if strings.HasPrefix(data, "play_now_hash_") {
			trackID = ""
			for _, track := range cache.ChatCache.GetQueue(chatID) {
				if track != nil && utils.PlayNowCallbackData(track.TrackID) == data {
					trackID = track.TrackID
					break
				}
			}
		}
		if ok := cache.ChatCache.MoveTrackToFront(chatID, trackID); !ok {
			_ = cb.Answer(c, "⚠️ "+utils.SC("Track not found in queue."), nil)
			return nil
		}

		_ = cb.Answer(c, "▶ "+utils.SC("Playing now."), nil)
		if err = calls.Calls.PlayNext(c, chatID); err != nil {
			_ = cb.Answer(c, "⚠️ "+utils.SC("Unable to play the track."), nil)
			return nil
		}

		_ = c.DeleteMessages(chatID, []int64{cb.MessageId}, &td.DeleteMessagesOpts{Revoke: true})
		return nil
	}

	editCard(cache.PlayerMessages.Status(chatID))
	return nil
}

func vcPlayHandler(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	data := cb.DataString()

	if strings.Contains(data, "vcplay_close") {
		_ = cb.Answer(c, "✖ "+utils.SC("Closing panel."), nil)
		_ = c.DeleteMessages(cb.ChatId, []int64{cb.MessageId}, &td.DeleteMessagesOpts{Revoke: true})
		return nil
	}

	c.Logger.Info("Received vcplay callback", "data", data)
	return nil
}
