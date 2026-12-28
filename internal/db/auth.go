/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package db

import (
	"ashokshau/tgmusic/internal/cache"
	"slices"
)

// AddAuthUser adds a user to the list of authorized users for a chat.
func (db *Database) AddAuthUser(chatID, userID int64) error {
	if err := db.addToSet(collAuth, toKey(chatID), "user_ids", userID); err != nil {
		return err
	}
	db.authCache.Delete(toKey(chatID))
	return nil
}

// RemoveAuthUser removes a user from the list of authorized users for a chat.
func (db *Database) RemoveAuthUser(chatID, userID int64) error {
	if err := db.pullArrayValue(collAuth, toKey(chatID), "user_ids", userID); err != nil {
		return err
	}
	db.authCache.Delete(toKey(chatID))
	return nil
}

// GetAuthUsers retrieves a list of all authorized users for a chat.
func (db *Database) GetAuthUsers(chatID int64) []int64 {
	key := toKey(chatID)
	if cached, ok := db.authCache.Get(key); ok {
		return cached
	}

	doc, err := db.loadDoc(collAuth, key)
	if err != nil || doc == nil {
		return []int64{}
	}

	users := toInt64Slice(doc["user_ids"])
	db.authCache.Set(key, users)
	return users
}

// IsAuthUser checks if a specific user is in the list of authorized users for a chat.
func (db *Database) IsAuthUser(chatID, userID int64) bool {
	admins, err := cache.GetChatAdminIDs(chatID)
	if err != nil || admins == nil {
		admins = []int64{}
	}

	if slices.Contains(admins, userID) {
		return true
	}

	users := db.GetAuthUsers(chatID)
	return slices.Contains(users, userID)
}

// IsAdmin checks if a specific user is an administrator in a chat.
func (db *Database) IsAdmin(chatID, userID int64) bool {
	admins, err := cache.GetChatAdminIDs(chatID)
	if err != nil || admins == nil {
		admins = []int64{}
	}
	return slices.Contains(admins, userID)
}
