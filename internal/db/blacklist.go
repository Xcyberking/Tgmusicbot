/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package db

import "slices"

// AddBlacklistedChat adds a chat to the blacklist.
func (db *Database) AddBlacklistedChat(chatID int64) error {
	if err := db.addToSet(collCache, "bl_chats", "chat_ids", chatID); err != nil {
		return err
	}
	db.blChatsCache.Delete("bl_chats")
	return nil
}

// RemoveBlacklistedChat removes a chat from the blacklist.
func (db *Database) RemoveBlacklistedChat(chatID int64) error {
	if err := db.pullArrayValue(collCache, "bl_chats", "chat_ids", chatID); err != nil {
		return err
	}
	db.blChatsCache.Delete("bl_chats")
	return nil
}

// GetBlacklistedChats retrieves the list of blacklisted chat IDs.
func (db *Database) GetBlacklistedChats() []int64 {
	if cached, ok := db.blChatsCache.Get("bl_chats"); ok {
		return cached
	}

	doc, err := db.loadDoc(collCache, "bl_chats")
	if err != nil || doc == nil {
		return []int64{}
	}

	chats := toInt64Slice(doc["chat_ids"])
	db.blChatsCache.Set("bl_chats", chats)
	return chats
}

// IsBlacklistedChat checks if a chat is blacklisted.
func (db *Database) IsBlacklistedChat(chatID int64) bool {
	chats := db.GetBlacklistedChats()
	return slices.Contains(chats, chatID)
}

// AddBlacklistedUser adds a user to the blacklist.
func (db *Database) AddBlacklistedUser(userID int64) error {
	if err := db.addToSet(collCache, "bl_users", "user_ids", userID); err != nil {
		return err
	}
	db.blUsersCache.Delete("bl_users")
	return nil
}

// RemoveBlacklistedUser removes a user from the blacklist.
func (db *Database) RemoveBlacklistedUser(userID int64) error {
	if err := db.pullArrayValue(collCache, "bl_users", "user_ids", userID); err != nil {
		return err
	}
	db.blUsersCache.Delete("bl_users")
	return nil
}

// GetBlacklistedUsers retrieves the list of blacklisted user IDs.
func (db *Database) GetBlacklistedUsers() []int64 {
	if cached, ok := db.blUsersCache.Get("bl_users"); ok {
		return cached
	}

	doc, err := db.loadDoc(collCache, "bl_users")
	if err != nil || doc == nil {
		return []int64{}
	}

	users := toInt64Slice(doc["user_ids"])
	db.blUsersCache.Set("bl_users", users)
	return users
}

// IsBlacklistedUser checks if a user is blacklisted.
func (db *Database) IsBlacklistedUser(userID int64) bool {
	users := db.GetBlacklistedUsers()
	return slices.Contains(users, userID)
}
