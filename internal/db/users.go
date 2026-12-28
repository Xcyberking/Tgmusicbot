/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package db

// Users represents a user document in the database.
type Users struct {
	ID int64 `bson:"_id" json:"_id"`
}

// AddUser adds a new user to the database if they do not already exist.
func (db *Database) AddUser(userID int64) error {
	key := toKey(userID)
	if _, ok := db.userCache.Get(key); ok {
		return nil
	}

	if err := db.setFields(collUsers, key, map[string]any{}); err != nil {
		return err
	}

	db.userCache.Set(key, &Users{ID: userID})
	return nil
}

// RemoveUser removes a user from the database and cache.
func (db *Database) RemoveUser(userID int64) error {
	if _, err := db.deleteDoc(collUsers, toKey(userID)); err != nil {
		return err
	}

	db.userCache.Delete(toKey(userID))
	return nil
}

// IsUserExist checks if a user exists in the database.
func (db *Database) IsUserExist(userID int64) (bool, error) {
	key := toKey(userID)
	if _, ok := db.userCache.Get(key); ok {
		return true, nil
	}

	doc, err := db.loadDoc(collUsers, key)
	if err != nil {
		return false, err
	}
	if doc == nil {
		return false, nil
	}

	db.userCache.Set(key, &Users{ID: userID})
	return true, nil
}

// GetAllUsers retrieves a list of all user IDs from the database.
func (db *Database) GetAllUsers() ([]int64, error) {
	docs, err := db.listDocs(collUsers)
	if err != nil {
		return nil, err
	}

	users := make([]int64, 0, len(docs))
	for _, doc := range docs {
		var user Users
		if err = decodeDoc(doc, &user); err != nil {
			return nil, err
		}
		users = append(users, user.ID)
		db.userCache.Set(toKey(user.ID), &user)
	}
	return users, nil
}
