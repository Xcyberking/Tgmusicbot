/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package db

import (
	"ashokshau/tgmusic/internal/config"
	"strings"
)

// Keys for owner-editable bot settings stored in the database.
const (
	SettingSupportGroup   = "support_group"
	SettingSupportChannel = "support_channel"
	SettingVideoPlayback  = "video_playback"
)

// GetBotSetting returns a bot-wide setting saved by the owner.
// The second value is false when the setting was never saved.
func (db *Database) GetBotSetting(key string) (string, bool) {
	doc, err := db.loadDoc(collCache, botSettingsKey+key)
	if err != nil || doc == nil {
		return "", false
	}
	value, ok := doc["value"].(string)
	if !ok {
		return "", false
	}
	return value, true
}

// SetBotSetting saves a bot-wide setting. An empty value clears it.
func (db *Database) SetBotSetting(key, value string) error {
	return db.setFields(collCache, botSettingsKey+key, map[string]any{"value": value})
}

// LoadBotSettings applies owner-saved settings over the environment defaults.
func (db *Database) LoadBotSettings() {
	if v, ok := db.GetBotSetting(SettingSupportGroup); ok {
		config.SupportGroup = v
	}
	if v, ok := db.GetBotSetting(SettingSupportChannel); ok {
		config.SupportChannel = v
	}
	if v, ok := db.GetBotSetting(SettingVideoPlayback); ok {
		config.EnableVideoPlayback = v == "1"
	}

	// One-time migration: the owner asked for /vplay to be enabled by default.
	// It is applied once so the panel toggle keeps working afterwards.
	if _, done := db.GetBotSetting("vplay_migration_v1"); !done {
		if strings.EqualFold(strings.TrimSpace(config.EnableVideoPlaybackEnv), "true") {
			config.EnableVideoPlayback = true
			_ = db.SetBotSetting(SettingVideoPlayback, "1")
		}
		_ = db.SetBotSetting("vplay_migration_v1", "1")
	}
}
