/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package db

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

	doc, err := db.loadDoc(collChats, toKey(chatID))
	if err != nil || doc == nil {
		return "", false
	}

	text, _ := doc[textKey].(string)
	enabled := toBool(doc[enabledKey])
	return text, enabled
}

// SetChatMessage stores the custom message text and enables it.
func (db *Database) SetChatMessage(chatID int64, kind, text string) error {
	textKey, enabledKey := messageKeys(kind)
	if err := db.setFields(collChats, toKey(chatID), map[string]any{textKey: text, enabledKey: true}); err != nil {
		return err
	}
	db.chatCache.Delete(toKey(chatID))
	return nil
}

// SetChatMessageEnabled switches a custom message on or off without touching its text.
func (db *Database) SetChatMessageEnabled(chatID int64, kind string, enabled bool) error {
	_, enabledKey := messageKeys(kind)
	return db.setChatField(chatID, enabledKey, enabled)
}

// ResetChatMessage removes a custom message so the bot default is used again.
func (db *Database) ResetChatMessage(chatID int64, kind string) error {
	textKey, enabledKey := messageKeys(kind)
	if err := db.unsetFields(collChats, toKey(chatID), textKey, enabledKey); err != nil {
		return err
	}
	db.chatCache.Delete(toKey(chatID))
	return nil
}

// RemoveChat deletes a chat record, for example after the bot has left it.
func (db *Database) RemoveChat(chatID int64) error {
	if _, err := db.deleteDoc(collChats, toKey(chatID)); err != nil {
		return err
	}
	db.chatCache.Delete(toKey(chatID))
	return nil
}
