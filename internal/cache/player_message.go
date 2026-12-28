/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/Xcyberking/Tgmusicbot
 */

package cache

import "sync"

// PlayerRef points at the live "Now Playing" message of a chat.
type PlayerRef struct {
	ChatID    int64
	MessageID int64
	Status    string
	Muted     bool
}

type playerMessageStore struct {
	mu     sync.RWMutex
	msgIDs map[int64]int64
	status map[int64]string
	muted  map[int64]bool
}

var PlayerMessages = &playerMessageStore{
	msgIDs: make(map[int64]int64),
	status: make(map[int64]string),
	muted:  make(map[int64]bool),
}

// Set stores the player message of a chat together with its playback status.
func (s *playerMessageStore) Set(chatID, messageID int64, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.msgIDs[chatID] = messageID
	s.status[chatID] = status
	if status == "muted" {
		s.muted[chatID] = true
	}
}

// SetStatus updates the playback status shown on the player card.
func (s *playerMessageStore) SetStatus(chatID int64, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status[chatID] = status
	if status == "muted" {
		s.muted[chatID] = true
	}
}

// SetMuted updates whether the chat stream is currently muted.
func (s *playerMessageStore) SetMuted(chatID int64, muted bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.muted[chatID] = muted
}

// IsMuted reports whether the chat stream is currently muted.
func (s *playerMessageStore) IsMuted(chatID int64) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.muted[chatID]
}

// Status returns the last known playback status of a chat.
func (s *playerMessageStore) Status(chatID int64) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if st, ok := s.status[chatID]; ok && st != "" {
		return st
	}
	return "playing"
}

// Delete forgets the player message of a chat.
func (s *playerMessageStore) Delete(chatID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.msgIDs, chatID)
	delete(s.status, chatID)
	delete(s.muted, chatID)
}

// Snapshot returns every registered player message.
func (s *playerMessageStore) Snapshot() []PlayerRef {
	s.mu.RLock()
	defer s.mu.RUnlock()

	refs := make([]PlayerRef, 0, len(s.msgIDs))
	for chatID, msgID := range s.msgIDs {
		status := s.status[chatID]
		if status == "" {
			status = "playing"
		}
		refs = append(refs, PlayerRef{
			ChatID:    chatID,
			MessageID: msgID,
			Status:    status,
			Muted:     s.muted[chatID],
		})
	}
	return refs
}
