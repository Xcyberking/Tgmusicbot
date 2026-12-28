/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package db

import (
	"log/slog"
)

// GetAssistant retrieves the index of the assistant for a chat.
// Returns -1 if no assistant is assigned.
func (db *Database) GetAssistant(chatID int64) (int, error) {
	key := toKey(chatID)
	if cached, ok := db.assistantCache.Get(key); ok {
		return cached, nil
	}

	doc, err := db.loadDoc(collAssistant, key)
	if err != nil {
		return -1, err
	}
	if doc == nil {
		return -1, nil
	}

	num := toInt(doc["num"])
	db.assistantCache.Set(key, num)
	return num, nil
}

// SetAssistant sets the assistant index for a given chat.
func (db *Database) SetAssistant(chatID int64, num int) error {
	if err := db.setFields(collAssistant, toKey(chatID), map[string]any{"num": num}); err != nil {
		return err
	}
	db.assistantCache.Set(toKey(chatID), num)
	return nil
}

// RemoveAssistant removes the assistant from a chat's settings.
func (db *Database) RemoveAssistant(chatID int64) error {
	if _, err := db.deleteDoc(collAssistant, toKey(chatID)); err != nil {
		return err
	}
	db.assistantCache.Delete(toKey(chatID))
	return nil
}

// AssignAssistant attempts to set the assistant for a chat if it is not currently set.
func (db *Database) AssignAssistant(chatID int64, proposedAssistant int) (int, error) {
	db.mu.Lock()
	key := toKey(chatID)
	doc, err := db.loadDoc(collAssistant, key)
	if err != nil {
		db.mu.Unlock()
		return -1, err
	}

	if doc == nil {
		doc = map[string]any{}
	}
	current, has := doc["num"]
	if has && toInt(current) != -1 {
		db.mu.Unlock()
		db.assistantCache.Set(key, toInt(current))
		return toInt(current), nil
	}

	doc["num"] = proposedAssistant
	if err = db.saveDoc(collAssistant, key, doc); err != nil {
		db.mu.Unlock()
		return -1, err
	}
	db.mu.Unlock()

	db.assistantCache.Set(key, proposedAssistant)
	return proposedAssistant, nil
}

// ClearAllAssistants removes all assistant assignments.
func (db *Database) ClearAllAssistants() (int64, error) {
	deleted, err := db.deleteCollection(collAssistant)
	if err != nil {
		slog.Info("[DB] Error clearing assistants", "error", err)
		return 0, err
	}

	db.assistantCache.Clear()
	return deleted, nil
}
