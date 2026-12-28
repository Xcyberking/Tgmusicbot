/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package db

// GetLoggerStatus retrieves the logger status for a given bot.
func (db *Database) GetLoggerStatus() bool {
	if cached, ok := db.loggerCache.Get("logger"); ok {
		return cached
	}

	doc, err := db.loadDoc(collCache, "logger")
	if err != nil || doc == nil {
		return false
	}

	status := toBool(doc["status"])
	db.loggerCache.Set("logger", status)
	return status
}

// SetLoggerStatus enables or disables the logger for a bot.
func (db *Database) SetLoggerStatus(status bool) error {
	if err := db.setFields(collCache, "logger", map[string]any{"status": status}); err != nil {
		return err
	}
	db.loggerCache.Set("logger", status)
	return nil
}
