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
	"ashokshau/tgmusic/internal/utils"
	"strings"
	"time"

	td "github.com/AshokShau/gotdbot"
)

// startPlayerMessageUpdater refreshes the live "Now Playing" card so the
// progress bar, loop badge, autoplay state, and queue count stay up to date.
func startPlayerMessageUpdater(c *td.Client) {
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			for _, ref := range cache.PlayerMessages.Snapshot() {
				if !cache.ChatCache.IsActive(ref.ChatID) {
					cache.PlayerMessages.Delete(ref.ChatID)
					continue
				}

				track := cache.ChatCache.GetPlayingTrack(ref.ChatID)
				if track == nil {
					cache.PlayerMessages.Delete(ref.ChatID)
					continue
				}

				played, err := calls.Calls.PlayedTime(ref.ChatID)
				if err != nil {
					continue
				}

				status := ref.Status
				if status != "paused" && status != "muted" {
					status = "playing"
				}
				state := utils.PlayerCardState{
					Elapsed:   utils.ClampElapsed(played, track.Duration),
					Status:    status,
					Muted:     ref.Muted || status == "muted",
					LoopCount: cache.ChatCache.GetLoopCount(ref.ChatID),
					Autoplay:  cache.ChatCache.GetAutoplay(ref.ChatID),
					QueueLen:  cache.ChatCache.GetQueueLength(ref.ChatID),
				}
				control := controlModeForState(state)

				text := utils.NowPlayingTextWithState(track, state)
				opts := &td.EditMessageTextOpts{
					ParseMode:             "HTML",
					ReplyMarkup:           utils.ControlButtonsWithState(control, track, state),
					DisableWebPagePreview: true,
				}
				utils.ApplyPlayerPreview(opts, track)
				_, err = c.EditMessageText(ref.ChatID, ref.MessageID, text, opts)
				if err != nil && !strings.Contains(strings.ToLower(err.Error()), "not modified") {
					cache.PlayerMessages.Delete(ref.ChatID)
				}
			}
		}
	}()
}
