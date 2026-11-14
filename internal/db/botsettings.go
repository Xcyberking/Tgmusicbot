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

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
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
	ctx, cancel := db.ctx()
	defer cancel()

	var doc struct {
		Value string `bson:"value"`
	}
	if err := db.cacheDB.FindOne(ctx, bson.M{"_id": "setting_" + key}).Decode(&doc); err != nil {
		return "", false
	}
	return doc.Value, true
}

// SetBotSetting saves a bot-wide setting. An empty value clears it.
func (db *Database) SetBotSetting(key, value string) error {
	ctx, cancel := db.ctx()
	defer cancel()

	_, err := db.cacheDB.UpdateOne(ctx,
		bson.M{"_id": "setting_" + key},
		bson.M{"$set": bson.M{"value": value}},
		options.UpdateOne().SetUpsert(true),
	)
	return err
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
}
