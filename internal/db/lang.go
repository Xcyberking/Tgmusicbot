/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package db

import "context"

// GetLanguage retrieves the language code for a chat.
func (db *Database) GetLanguage(chatID int64) (string, error) {
	key := toKey(chatID)
	if cached, ok := db.langCache.Get(key); ok {
		return cached, nil
	}

	doc, err := db.loadDoc(collLang, key)
	if err != nil {
		return "", err
	}
	if doc == nil {
		return "en", nil
	}

	lang, ok := doc["lang"].(string)
	if !ok || lang == "" {
		return "en", nil
	}
	db.langCache.Set(key, lang)
	return lang, nil
}

// SetLanguage sets the language code for a chat.
func (db *Database) SetLanguage(ctx context.Context, chatID int64, langCode string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := db.setFields(collLang, toKey(chatID), map[string]any{"lang": langCode}); err != nil {
		return err
	}
	db.langCache.Set(toKey(chatID), langCode)
	return nil
}
