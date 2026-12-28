/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package db

import (
	"ashokshau/tgmusic/internal/utils"
	"log/slog"
)

// Chats represents a chat document in the database.
type Chats struct {
	ID                int64  `bson:"_id" json:"_id"`
	PlayType          int    `bson:"play_type" json:"play_type"`
	AdminPlay         *bool  `bson:"admin_play" json:"admin_play"`
	AdminMode         string `bson:"admin_mode" json:"admin_mode"`
	CmdDelete         bool   `bson:"cmd_delete" json:"cmd_delete"`
	AutoDelete        bool   `bson:"auto_delete" json:"auto_delete"`
	AutoDeleteMinutes int    `bson:"auto_delete_minutes" json:"auto_delete_minutes"`
	SilentMode        bool   `bson:"silent_mode" json:"silent_mode"`
}

// getChat retrieves a chat's data from the cache or database.
func (db *Database) getChat(chatID int64) (*Chats, error) {
	key := toKey(chatID)
	if cached, ok := db.chatCache.Get(key); ok {
		return cached, nil
	}

	doc, err := db.loadDoc(collChats, key)
	if err != nil {
		slog.Info("[DB] An error occurred while getting the chat", "error", err)
		return nil, err
	}
	if doc == nil {
		return nil, nil
	}

	var chat Chats
	if err = decodeDoc(doc, &chat); err != nil {
		slog.Info("[DB] An error occurred while decoding the chat", "error", err)
		return nil, err
	}
	chat.ID = chatID

	db.chatCache.Set(key, &chat)
	return &chat, nil
}

// AddChat adds a new chat to the database if it does not already exist.
// New chats default to admin-only playback; admins can switch to public mode.
func (db *Database) AddChat(chatID int64) error {
	chat, _ := db.getChat(chatID)
	if chat != nil {
		return nil // Chat already exists.
	}

	if err := db.setFields(collChats, toKey(chatID), map[string]any{"admin_play": true}); err != nil {
		return err
	}
	slog.Info("[DB] A new chat has been added", "id", chatID)
	db.chatCache.Delete(toKey(chatID))
	return nil
}

// setChatField stores a single field for a chat, creating the record when needed.
func (db *Database) setChatField(chatID int64, field string, value any) error {
	if err := db.setFields(collChats, toKey(chatID), map[string]any{field: value}); err != nil {
		return err
	}
	db.chatCache.Delete(toKey(chatID))
	return nil
}

func (db *Database) GetPlayType(chatID int64) int {
	chat, _ := db.getChat(chatID)
	if chat == nil {
		return 0
	}
	return chat.PlayType
}

func (db *Database) SetPlayType(chatID int64, playType int) error {
	return db.setChatField(chatID, "play_type", playType)
}

func (db *Database) GetPlayMode(chatID int64) bool {
	chat, _ := db.getChat(chatID)
	// Missing records and legacy records without admin_play default to Admin Only.
	if chat == nil || chat.AdminPlay == nil {
		return true
	}
	return *chat.AdminPlay
}

func (db *Database) SetPlayMode(chatID int64, adminPlay bool) error {
	return db.setChatField(chatID, "admin_play", adminPlay)
}

func (db *Database) GetAdminMode(chatID int64) string {
	chat, _ := db.getChat(chatID)
	// Playback controls and admin commands default to administrators only.
	if chat == nil || chat.AdminMode == "" {
		return utils.Admins
	}
	return chat.AdminMode
}

func (db *Database) SetAdminMode(chatID int64, adminMode string) error {
	return db.setChatField(chatID, "admin_mode", adminMode)
}

func (db *Database) GetCmdDelete(chatID int64) bool {
	chat, _ := db.getChat(chatID)
	if chat == nil {
		return false
	}
	return chat.CmdDelete
}

func (db *Database) SetCmdDelete(chatID int64, cmdDelete bool) error {
	return db.setChatField(chatID, "cmd_delete", cmdDelete)
}

func (db *Database) GetAllChats() ([]int64, error) {
	docs, err := db.listDocs(collChats)
	if err != nil {
		return nil, err
	}

	chats := make([]int64, 0, len(docs))
	for _, doc := range docs {
		var chat Chats
		if err = decodeDoc(doc, &chat); err != nil {
			return nil, err
		}
		chats = append(chats, chat.ID)
		db.chatCache.Set(toKey(chat.ID), &chat)
	}
	return chats, nil
}
