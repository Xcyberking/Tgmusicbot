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
	"crypto/rand"
	"fmt"
)

// Song represents a single song in a playlist.
type Song struct {
	URL      string `json:"url" bson:"url"`
	Name     string `json:"name" bson:"name"`
	TrackID  string `json:"track_id" bson:"track_id"`
	Duration int32  `json:"duration" bson:"duration"`
	Platform string `json:"platform" bson:"platform"`
}

// Playlist represents a user's playlist.
type Playlist struct {
	ID     string `bson:"_id" json:"_id"`
	Name   string `bson:"name" json:"name"`
	UserID int64  `bson:"user_id" json:"user_id"`
	Songs  []Song `bson:"songs" json:"songs"`
}

// generateUniquePlaylistID generates a unique ID for a playlist.
func generateUniquePlaylistID() string {
	b := make([]byte, 5)
	_, _ = rand.Read(b)
	return fmt.Sprintf("tgpl_%x", b)
}

// CreatePlaylist creates a new playlist for a user.
func (db *Database) CreatePlaylist(name string, userID int64) (string, error) {
	id := generateUniquePlaylistID()
	playlist := Playlist{
		ID:     id,
		Name:   name,
		UserID: userID,
		Songs:  []Song{},
	}

	doc := map[string]any{
		"_id":     playlist.ID,
		"name":    playlist.Name,
		"user_id": playlist.UserID,
		"songs":   []any{},
	}
	if err := db.saveDoc(collPlaylists, id, doc); err != nil {
		return "", err
	}
	return id, nil
}

// GetPlaylist retrieves a playlist by its ID.
func (db *Database) GetPlaylist(id string) (*Playlist, error) {
	doc, err := db.loadDoc(collPlaylists, id)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, fmt.Errorf("playlist %s not found", id)
	}

	var playlist Playlist
	if err = decodeDoc(doc, &playlist); err != nil {
		return nil, err
	}
	return &playlist, nil
}

// DeletePlaylist deletes a playlist by its ID.
func (db *Database) DeletePlaylist(id string, userID int64) error {
	doc, err := db.loadDoc(collPlaylists, id)
	if err != nil {
		return err
	}
	if doc == nil || toInt64(doc["user_id"]) != userID {
		return fmt.Errorf("playlist %s not found", id)
	}
	_, err = db.deleteDoc(collPlaylists, id)
	return err
}

func (db *Database) songExists(id string, trackID string) bool {
	playlist, err := db.GetPlaylist(id)
	if err != nil {
		return false
	}
	for _, song := range playlist.Songs {
		if song.TrackID == trackID {
			return true
		}
	}
	return false
}

// AddSongToPlaylist adds a song to a playlist.
func (db *Database) AddSongToPlaylist(id string, song Song) error {
	if db.songExists(id, song.TrackID) {
		return nil
	}

	db.mu.Lock()
	defer db.mu.Unlock()

	doc, err := db.loadDoc(collPlaylists, id)
	if err != nil {
		return err
	}
	if doc == nil {
		return fmt.Errorf("playlist %s not found", id)
	}
	doc["songs"] = append(toSlice(doc["songs"]), map[string]any{
		"url":      song.URL,
		"name":     song.Name,
		"track_id": song.TrackID,
		"duration": song.Duration,
		"platform": song.Platform,
	})
	return db.saveDoc(collPlaylists, id, doc)
}

// RemoveSongFromPlaylist removes a song from a playlist by its track ID.
func (db *Database) RemoveSongFromPlaylist(id string, trackID string) error {
	if !db.songExists(id, trackID) {
		return fmt.Errorf("track with ID %s not found in playlist", trackID)
	}

	if err := db.pullObjectField(collPlaylists, id, "songs", "track_id", trackID); err != nil {
		return fmt.Errorf("error removing song: %w", err)
	}
	return nil
}

// GetUserPlaylists retrieves all playlists for a user.
func (db *Database) GetUserPlaylists(userID int64) ([]Playlist, error) {
	docs, err := db.listDocsWith(collPlaylists, "user_id", userID)
	if err != nil {
		return nil, err
	}

	playlists := make([]Playlist, 0, len(docs))
	for _, doc := range docs {
		var playlist Playlist
		if err = decodeDoc(doc, &playlist); err != nil {
			return nil, err
		}
		playlists = append(playlists, playlist)
	}
	return playlists, nil
}

func ConvertSongsToTracks(songs []Song) []utils.GetUrlTrack {
	tracks := make([]utils.GetUrlTrack, 0, len(songs))

	for _, song := range songs {
		tracks = append(tracks, utils.GetUrlTrack{
			Url:      song.URL,
			Title:    song.Name,
			Id:       song.TrackID,
			Duration: song.Duration,
			Platform: song.Platform,
		})
	}

	return tracks
}
