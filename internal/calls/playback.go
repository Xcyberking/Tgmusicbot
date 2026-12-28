/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package calls

import (
	"ashokshau/tgmusic/internal/cache"
	"ashokshau/tgmusic/internal/db"
	"ashokshau/tgmusic/internal/downloader"
	"ashokshau/tgmusic/internal/messaging"
	"ashokshau/tgmusic/internal/utils"
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"strings"
	"time"

	td "github.com/AshokShau/gotdbot"
)

// errorKind classifies a Telegram group call error for retry strategy.
type errorKind int

const (
	errFatal     errorKind = iota // return immediately with a user-facing message
	errRetryOnce                  // retry the same assistant once (e.g. participants race)
	errRotate                     // try a different assistant (flood/frozen/channels)
	errUnknown                    // log and return as-is
)

func classifyError(err error) errorKind {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "is closed"),
		strings.Contains(msg, "GROUPCALL_FORBIDDEN"):
		return errFatal
	case strings.Contains(msg, "GROUPCALL_INVALID"):
		return errFatal
	case strings.Contains(msg, "GROUPCALL_ADD_PARTICIPANTS_FAILED"),
		strings.Contains(msg, "Timeout while fetching data"),
		strings.Contains(msg, "INTERDC_X_CALL_ERROR"):
		return errRetryOnce
	case strings.Contains(msg, "CHANNELS_TOO_MUCH"),
		strings.Contains(msg, "FROZEN_METHOD_INVALID"),
		strings.Contains(msg, "FLOOD_WAIT_X"),
		strings.Contains(msg, "limiting join attempts"),
		strings.Contains(msg, "USER_DEACTIVATED"):
		return errRotate
	default:
		return errUnknown
	}
}

func fatalMessage(err error) error {
	msg := err.Error()
	if strings.Contains(msg, "is closed") || strings.Contains(msg, "GROUPCALL_FORBIDDEN") {
		return errors.New("<b>No active video chat found.</b>\n\nPlease start one and <b>try again</b>")
	}

	if strings.Contains(msg, "GROUPCALL_INVALID") {
		return errors.New("<b>GROUPCALL_INVALID:</b> start a video chat and try again.\n\nIf the problem persists, please report it to the developer.")
	}
	return err
}

func (c *TelegramCalls) playMediaWithAssistant(bot *td.Client, chatID int64, filePath string, video bool, ffmpegParameters string, call *AssistantAccount, index int) error {
	if chatID > 0 {
		return errors.New("private calls are not supported for media playback")
	}

	if err := c.ensureAssistantMember(bot, chatID, call, index); err != nil {
		cache.ChatCache.ClearChat(chatID)
		return err
	}

	logger.Debug("Playing media in chat", "id", chatID, "path", filePath, "index", index)

	if ffmpegParameters == "" {
		c.clearPlayedTimeOffset(chatID)
		c.mu.Lock()
		delete(c.recoverCount, chatID)
		c.mu.Unlock()
	}

	c.trackStreamStart(chatID)
	mediaDesc := getMediaDescription(filePath, video, chatID, ffmpegParameters)
	if err := c.startCallStream(context.Background(), call, chatID, mediaDesc); err != nil {
		cache.ChatCache.ClearChat(chatID)
		return err
	}

	if db.Instance.GetLoggerStatus() {
		go sendLogger(bot, chatID, cache.ChatCache.GetPlayingTrack(chatID))
	}

	return nil
}

func (c *TelegramCalls) PlayMedia(bot *td.Client, chatID int64, filePath string, video bool, ffmpegParameters ...string) error {
	ffParam := ""
	if len(ffmpegParameters) > 0 {
		ffParam = ffmpegParameters[0]
	}

	call, index, err := c.GetAccount(chatID)
	if err != nil {
		return err
	}

	err = c.playMediaWithAssistant(bot, chatID, filePath, video, ffParam, call, index)
	if err == nil {
		_ = db.Instance.SetAssistant(chatID, index)
		return nil
	}

	switch classifyError(err) {
	case errFatal:
		return fatalMessage(err)

	case errUnknown:
		logger.Error("Failed to play the media", "error", err, "index", index, "chatID", chatID)
		return fmt.Errorf("playback failed: %w", err)

	case errRetryOnce:
		err = c.playMediaWithAssistant(bot, chatID, filePath, video, ffParam, call, index)
		if err == nil {
			_ = db.Instance.SetAssistant(chatID, index)
			return nil
		}
		if classifyError(err) != errRotate {
			return fmt.Errorf("playback failed: %w", err)
		}
		fallthrough // GROUPCALL_ADD_PARTICIPANTS_FAILED can escalate to rotation

	case errRotate:
		c.evictAssistant(chatID, index, err)
	}

	return c.rotateAndPlay(bot, chatID, filePath, video, ffParam, map[int]bool{index: true}, err)
}

// tryRecoverCurrentTrack attempts to seamlessly resume the same track from its
// last known position after a transient stream/network drop (up to maxAutoRecoveries).
func (c *TelegramCalls) tryRecoverCurrentTrack(bot *td.Client, chatID int64, track *utils.PlayerCache, resumeSec int) bool {
	if track == nil || track.FilePath == "" {
		return false
	}

	c.mu.Lock()
	if c.recovering[chatID] || c.recoverCount[chatID] >= maxAutoRecoveries {
		c.mu.Unlock()
		return false
	}
	c.recovering[chatID] = true
	c.recoverCount[chatID]++
	attempt := c.recoverCount[chatID]
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		delete(c.recovering, chatID)
		c.mu.Unlock()
	}()

	time.Sleep(1500 * time.Millisecond)

	if !cache.ChatCache.IsActive(chatID) {
		return false
	}
	current := cache.ChatCache.GetPlayingTrack(chatID)
	if current == nil || current.TrackID != track.TrackID {
		return false
	}

	ffmpegParam := ""
	if resumeSec > 2 && track.Duration > 0 && resumeSec+5 < int(track.Duration) {
		c.setPlayedTimeOffset(chatID, uint64(resumeSec))
		ffmpegParam = fmt.Sprintf("-ss %d -to %d", resumeSec, track.Duration)
	}

	acc, index, err := c.GetAccount(chatID)
	if err != nil {
		logger.Warn("[recovery] failed to get assistant", "chat_id", chatID, "attempt", attempt, "error", err)
		return false
	}

	logger.Info("[recovery] resuming dropped stream", "chat_id", chatID, "track", track.Name, "resume_sec", resumeSec, "attempt", attempt)
	if err = c.playMediaWithAssistant(bot, chatID, track.FilePath, track.IsVideo, ffmpegParam, acc, index); err != nil {
		logger.Warn("[recovery] stream resume failed", "chat_id", chatID, "attempt", attempt, "error", err)
		return false
	}
	return true
}

func (c *TelegramCalls) evictAssistant(chatID int64, index int, err error) {
	_ = db.Instance.RemoveAssistant(chatID)
	if strings.Contains(err.Error(), "CHANNELS_TOO_MUCH") {
		go func() { _, _ = c.LeaveAllForAccount(index) }()
	}
}

func (c *TelegramCalls) rotateAndPlay(bot *td.Client, chatID int64, filePath string, video bool, ffmpegParameters string, tried map[int]bool, lastErr error) error {
	for {
		call, nextIndex, err := c.nextUntried(tried)
		if err != nil {
			logger.Error("Playback failed after full rotation", "error", lastErr, "chatID", chatID)
			return fmt.Errorf("playback failed after trying all assistants: %w", lastErr)
		}
		tried[nextIndex] = true

		err = c.playMediaWithAssistant(bot, chatID, filePath, video, ffmpegParameters, call, nextIndex)
		if err == nil {
			_ = db.Instance.SetAssistant(chatID, nextIndex)
			return nil
		}
		lastErr = err

		switch classifyError(err) {
		case errRetryOnce:
			err = c.playMediaWithAssistant(bot, chatID, filePath, video, ffmpegParameters, call, nextIndex)
			if err == nil {
				_ = db.Instance.SetAssistant(chatID, nextIndex)
				return nil
			}
			lastErr = err
			if classifyError(err) == errRotate {
				c.evictAssistant(chatID, nextIndex, err)
				continue
			}
			return fmt.Errorf("playback failed: %w", lastErr)

		case errRotate:
			c.evictAssistant(chatID, nextIndex, err)
			continue

		default:
			// errFatal or errUnknown — stop rotating.
			return fmt.Errorf("playback failed: %w", lastErr)
		}
	}
}

func (c *TelegramCalls) prepareTrackDownload(bot *td.Client, song *utils.PlayerCache, reply *td.Message) error {
	if song.FilePath != "" {
		return nil
	}

	dlPath, err := downloader.DlCachedTrack(song, bot)
	if err != nil && song.IsVideo {
		// Keep the music going: if the video can't be fetched, play the audio instead.
		slog.Warn("[prepareTrackDownload] video download failed, falling back to audio", "track", song.Name, "error", err)
		_, _ = reply.EditText(bot, "⚠️ Video unavailable right now, playing audio only...", nil)
		song.IsVideo = false
		dlPath, err = downloader.DlCachedTrack(song, bot)
	}
	song.FilePath = dlPath
	if err == nil && song.FilePath == "" {
		err = errors.New("download returned no file")
	}
	if err != nil {
		_, _ = reply.EditText(bot, "⚠️ Download failed. Skipping track...", nil)
		return err
	}

	return nil
}

func (c *TelegramCalls) PlayNext(bot *td.Client, chatID int64, quiet ...bool) error {
	loop := cache.ChatCache.GetLoopCount(chatID)
	if loop > 0 {
		cache.ChatCache.SetLoopCount(chatID, loop-1)
		if currentsSong := cache.ChatCache.GetPlayingTrack(chatID); currentsSong != nil {
			return c.playTrack(bot, chatID, currentsSong, quiet...)
		}
	}

	finishedTrack := cache.ChatCache.RemoveCurrentSong(chatID)
	if nextSong := cache.ChatCache.GetPlayingTrack(chatID); nextSong != nil {
		return c.playTrack(bot, chatID, nextSong, quiet...)
	}

	lastTrack := cache.ChatCache.GetLastAutoplayTrackID(chatID)
	silent := len(quiet) > 0 && quiet[0]
	if finishedTrack != nil {
		silent = silent || finishedTrack.Silent
		if finishedTrack.Platform == utils.Telegram || finishedTrack.Platform == utils.DirectLink {
			lastTrack = strings.TrimSpace(finishedTrack.Name + " " + finishedTrack.Channel)
		}
	}
	if lastTrack != "" && cache.ChatCache.GetAutoplay(chatID) {
		return c.handleAutoplay(bot, chatID, lastTrack, silent, finishedTrack != nil && finishedTrack.IsVideo)
	}

	return c.handleNoSong(bot, chatID, silent)
}

func (c *TelegramCalls) handleNoSong(bot *td.Client, chatID int64, quiet ...bool) error {
	_ = c.Stop(chatID, false)
	_, _ = messaging.Send(bot, chatID, "🎵 <b>"+utils.SC("Queue finished.")+"</b> "+utils.SC("Add more tracks with /play."), &td.SendMessageOpts{ParseMode: "HTML"}, len(quiet) > 0 && quiet[0])
	return nil
}

func (c *TelegramCalls) playTrack(bot *td.Client, chatID int64, song *utils.PlayerCache, quiet ...bool) error {
	reply, err := bot.SendMessage(chatID, fmt.Sprintf("⚡ %s <i>%s</i>...", utils.SC("Preparing"), html.EscapeString(utils.TruncateRunes(song.Name, 45))), &td.SendMessageOpts{ParseMode: "HTML"})
	if err != nil {
		slog.Info("[playTrack] Failed to send message", "error", err)
		return err
	}

	return c.PlayTrackWithMessage(bot, reply, chatID, song, quiet...)
}

// PlayTrackWithMessage starts the queued track using an existing progress message.
func (c *TelegramCalls) PlayTrackWithMessage(bot *td.Client, reply *td.Message, chatID int64, song *utils.PlayerCache, quiet ...bool) error {
	if err := c.prepareTrackDownload(bot, song, reply); err != nil {
		return c.PlayNext(bot, chatID, quiet...)
	}

	if err := c.PlayMedia(bot, chatID, song.FilePath, song.IsVideo); err != nil {
		_, _ = reply.EditText(bot, err.Error(), &td.EditMessageTextOpts{ParseMode: "HTML", DisableWebPagePreview: true})
		return nil
	}

	if song.Duration == 0 {
		song.Duration = utils.GetMediaDuration(song.FilePath)
	}

	state := utils.PlayerCardState{
		Elapsed:   0,
		Status:    "playing",
		Muted:     false,
		LoopCount: cache.ChatCache.GetLoopCount(chatID),
		Autoplay:  cache.ChatCache.GetAutoplay(chatID),
		QueueLen:  cache.ChatCache.GetQueueLength(chatID),
	}
	text := utils.NowPlayingTextWithState(song, state)

	opts := &td.EditMessageTextOpts{
		ReplyMarkup:           utils.ControlButtonsWithState("play", song, state),
		ParseMode:             "HTML",
		DisableWebPagePreview: true,
	}
	utils.ApplyPlayerPreview(opts, song)

	msg, err := messaging.FinishProgress(bot, reply, text, opts, song.Silent || (len(quiet) > 0 && quiet[0]))

	if err != nil {
		slog.Info("[playTrack] Failed to edit message", "error", err)
		return nil
	}

	if msg != nil && msg.Id != 0 {
		cache.PlayerMessages.SetMuted(chatID, false)
		cache.PlayerMessages.Set(chatID, msg.Id, "playing")
	}

	return nil
}
