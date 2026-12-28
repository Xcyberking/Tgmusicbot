/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package calls

import (
	"ashokshau/tgmusic/internal/cache"
	"ashokshau/tgmusic/internal/config"
	"ashokshau/tgmusic/ntgcalls"
	"context"
	"sync"
	"time"

	td "github.com/AshokShau/gotdbot"
	l "github.com/AshokShau/gotdbot/logger"
)

var logger *l.Logger

const (
	connectWaitTimeout  = 20 * time.Second
	streamEndGuardDelay = 1500 * time.Millisecond
	maxAutoRecoveries   = 2
)

type TelegramCalls struct {
	mu                 sync.RWMutex
	accounts           []*AssistantAccount
	statusCache        *cache.Cache[td.ChatMemberStatus]
	inviteCache        *cache.Cache[string]
	streamEndCallbacks []func(chatID int64, t ntgcalls.StreamType, d ntgcalls.StreamDevice)
	timeOffsets        map[int64]uint64
	streamStartedAt    map[int64]time.Time
	streamGen          map[int64]uint64
	recoverCount       map[int64]int
	recovering         map[int64]bool
	botClient          *td.Client
}

var (
	instance *TelegramCalls
	once     sync.Once
)

func getCalls() *TelegramCalls {
	once.Do(func() {
		instance = &TelegramCalls{
			accounts:        make([]*AssistantAccount, 0),
			statusCache:     cache.NewCache[td.ChatMemberStatus](2 * time.Hour),
			inviteCache:     cache.NewCache[string](2 * time.Hour),
			timeOffsets:     make(map[int64]uint64),
			streamStartedAt: make(map[int64]time.Time),
			streamGen:       make(map[int64]uint64),
			recoverCount:    make(map[int64]int),
			recovering:      make(map[int64]bool),
		}
	})
	return instance
}

var Calls = getCalls()

func (c *TelegramCalls) trackStreamStart(chatID int64) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.streamStartedAt[chatID] = time.Now()
	c.streamGen[chatID]++
	return c.streamGen[chatID]
}

func (c *TelegramCalls) clearStreamTracking(chatID int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.streamStartedAt, chatID)
	delete(c.recoverCount, chatID)
	delete(c.recovering, chatID)
	c.streamGen[chatID]++
}

func (c *TelegramCalls) isRecovering(chatID int64) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.recovering[chatID]
}

func (c *TelegramCalls) shouldIgnoreStreamEnd(chatID int64) bool {
	c.mu.RLock()
	startedAt := c.streamStartedAt[chatID]
	c.mu.RUnlock()
	return !startedAt.IsZero() && time.Since(startedAt) < streamEndGuardDelay
}

func (c *TelegramCalls) OnStreamEnd(callback func(chatID int64, t ntgcalls.StreamType, d ntgcalls.StreamDevice)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.streamEndCallbacks = append(c.streamEndCallbacks, callback)
}

func (c *TelegramCalls) RegisterHandlers(client *td.Client) {
	logger = client.Logger
	c.mu.Lock()
	c.botClient = client
	c.mu.Unlock()

	c.startAutoLeave(context.Background(), client)

	c.mu.RLock()
	accounts := c.accounts
	c.mu.RUnlock()

	c.OnStreamEnd(func(chatID int64, t ntgcalls.StreamType, d ntgcalls.StreamDevice) {
		if t != ntgcalls.AudioStream || d != ntgcalls.MicrophoneStream {
			return
		}
		if !cache.ChatCache.IsActive(chatID) || c.isRecovering(chatID) {
			return
		}
		if c.shouldIgnoreStreamEnd(chatID) {
			logger.Info("[OnStreamEnd] Ignoring stale stream-end right after track switch/seek", "chat_id", chatID)
			return
		}

		logger.Info("[OnStreamEnd] Stream ended", "chat_id", chatID, "type", t, "device", d)

		// Auto-resume if a track cut off unexpectedly before its real end.
		if track := cache.ChatCache.GetPlayingTrack(chatID); track != nil && track.Duration > 30 {
			played, pErr := c.PlayedTime(chatID)
			if pErr == nil && played > 2 && int(played)+15 < int(track.Duration) {
				if c.tryRecoverCurrentTrack(client, chatID, track, int(played)) {
					return
				}
			}
		}

		c.mu.Lock()
		delete(c.recoverCount, chatID)
		c.mu.Unlock()

		if err := c.PlayNext(client, chatID); err != nil {
			logger.Warn("[OnStreamEnd] Failed to play the song", "error", err)
		}
	})

	for _, acc := range accounts {
		if _, err := acc.App.SendMessage(client.Me().Usernames.EditableUsername, "/start"); err != nil {
			acc.App.Log.Warnf("failed to start bot: %v", err)
		}

		if _, err := acc.App.SendMessage(config.LoggerId, "Userbot started."); err != nil {
			acc.App.Log.Warnf("Failed to send message: (%d) %v", config.LoggerId, err)
		}
	}
}
