/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package db

import (
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Kinds of custom chat messages a group administrator can configure.
const (
	MsgWelcome = "welcome"
	MsgVC      = "vc"
)

func messageKeys(kind string) (textKey, enabledKey string) {
	return kind + "_msg_text", kind + "_msg_enabled"
}

// GetChatMessage returns the custom message text and whether it is enabled for a chat.
func (db *Database) GetChatMessage(chatID int64, kind string) (string, bool) {
	textKey, enabledKey := messageKeys(kind)

	ctx, cancel := db.ctx()
	defer cancel()

	var doc bson.M
	if err := db.chatDB.FindOne(ctx, bson.M{"_id": chatID}).Decode(&doc); err != nil {
		return "", false
	}

	text, _ := doc[textKey].(string)
	enabled, _ := doc[enabledKey].(bool)
	return text, enabled
}

// SetChatMessage stores the custom message text and enables it.
func (db *Database) SetChatMessage(chatID int64, kind, text string) error {
	textKey, enabledKey := messageKeys(kind)

	ctx, cancel := db.ctx()
	defer cancel()

	_, err := db.chatDB.UpdateOne(ctx,
		bson.M{"_id": chatID},
		bson.M{"$set": bson.M{textKey: text, enabledKey: true}},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

// SetChatMessageEnabled switches a custom message on or off without touching its text.
func (db *Database) SetChatMessageEnabled(chatID int64, kind string, enabled bool) error {
	_, enabledKey := messageKeys(kind)

	ctx, cancel := db.ctx()
	defer cancel()

	_, err := db.chatDB.UpdateOne(ctx,
		bson.M{"_id": chatID},
		bson.M{"$set": bson.M{enabledKey: enabled}},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

// ResetChatMessage removes a custom message so the bot default is used again.
func (db *Database) ResetChatMessage(chatID int64, kind string) error {
	textKey, enabledKey := messageKeys(kind)

	ctx, cancel := db.ctx()
	defer cancel()

	_, err := db.chatDB.UpdateOne(ctx,
		bson.M{"_id": chatID},
		bson.M{"$unset": bson.M{textKey: "", enabledKey: ""}},
	)
	return err
}

// RemoveChat deletes a chat record, for example after the bot has left it.
func (db *Database) RemoveChat(chatID int64) error {
	ctx, cancel := db.ctx()
	defer cancel()

	_, err := db.chatDB.DeleteOne(ctx, bson.M{"_id": chatID})
	if err == nil {
		db.chatCache.Delete(toKey(chatID))
	}
	return err
}
