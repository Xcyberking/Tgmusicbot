/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package bot

import (
	"ashokshau/tgmusic/internal/cache"
	"ashokshau/tgmusic/internal/calls"
	"ashokshau/tgmusic/internal/config"
	"ashokshau/tgmusic/internal/db"
	"ashokshau/tgmusic/internal/downloader"
	"ashokshau/tgmusic/internal/messaging"
	"ashokshau/tgmusic/internal/utils"
	"fmt"
	"html"
	"slices"
	"strings"

	td "github.com/AshokShau/gotdbot"
)

// playHandler handles the /play command.
func playHandler(c *td.Client, m *td.Message) error {
	if !playMode(c, m) {
		return td.EndGroups
	}

	return handlePlay(c, m, false, false)
}

// vPlayHandler handles the /vplay command.
func vPlayHandler(c *td.Client, m *td.Message) error {
	if !playMode(c, m) {
		return td.EndGroups
	}

	if !config.EnableVideoPlayback {
		_, _ = m.ReplyText(c, "🎥 "+utils.BoldSC("Video playback is currently disabled.")+"\n\n<blockquote>"+utils.SC("To keep music quality smooth and lag-free in voice chats, video streaming has been turned off for now.")+"</blockquote>\n\n<i>⚡ "+utils.SC("Thanks for your support")+" ❤️</i>", &td.SendMessageOpts{ParseMode: "HTML"})
		return td.EndGroups
	}
	return handlePlay(c, m, true, false)
}

// fPlayHandler handles the /fplay command.
func fPlayHandler(c *td.Client, m *td.Message) error {
	if !adminMode(c, m) {
		return td.EndGroups
	}

	return handlePlay(c, m, false, true)
}

// fVPlayHandler handles the /fvplay command.
func fVPlayHandler(c *td.Client, m *td.Message) error {
	if !adminMode(c, m) {
		return td.EndGroups
	}

	if !config.EnableVideoPlayback {
		_, _ = m.ReplyText(c, "🎥 "+utils.BoldSC("Video playback is currently disabled.")+"\n\n<blockquote>"+utils.SC("To keep music quality smooth and lag-free in voice chats, video streaming has been turned off for now.")+"</blockquote>\n\n<i>⚡ "+utils.SC("Thanks for your support")+" ❤️</i>", &td.SendMessageOpts{ParseMode: "HTML"})
		return td.EndGroups
	}
	return handlePlay(c, m, true, true)
}

func handlePlay(c *td.Client, m *td.Message, isVideo bool, force bool) error {
	chatID := m.ChatId

	if queueLen := cache.ChatCache.GetQueueLength(chatID); queueLen > 10 {
		_, _ = m.ReplyText(c, "⚠️ "+utils.SC("Queue is full (max 10 tracks). Use /end to clear."), nil)
		return td.EndGroups
	}

	isReply := m.ReplyToMessageID() != 0
	args := Args(m)
	rMsg := m
	var err error
	if isReply {
		rMsg, err = getRepliedMessage(c, m)
		if err != nil {
			_, err = m.ReplyText(c, "Invalid reply message.", nil)
			return err
		}
	}
	url := getUrl(rMsg)
	if isReply && args == "" && url == "" {
		args = rMsg.Text()
	}

	input := coalesce(url, args)

	if strings.HasPrefix(input, "tgpl_") {
		playlist, err := db.Instance.GetPlaylist(input)
		if err != nil {
			_, err = m.ReplyText(c, "❌ Playlist not found.", nil)
			return err
		}

		tracks := db.ConvertSongsToTracks(playlist.Songs)
		if len(tracks) == 0 {
			_, err = m.ReplyText(c, "❌ Playlist is empty.", nil)
			return err
		}

		updater, err := m.ReplyText(c, "🔍 Searching playlist...", nil)
		if err != nil {
			c.Logger.Warn("failed to send message", "error", err)
			return td.EndGroups
		}

		return handleMultipleTracks(c, m, updater, tracks, chatID, isVideo, force)
	}

	if match := utils.TelegramMessageRegex.FindStringSubmatch(input); match != nil {
		rMsg, err = utils.GetMessage(c, input)
		if err != nil {
			c.Logger.Warn("failed to parse message", "error", err.Error())
			_, err = m.ReplyText(c, "Invalid Telegram link.", nil)
			return err
		}
	}

	if isValid := isValidMedia(rMsg); isValid {
		isReply = true
	}

	if url == "" && args == "" && (!isReply || !isValidMedia(rMsg)) {
		if !isVideo && !force && !isReply && !m.IsPrivate() && m.SenderID() > 0 && !cache.ChatCache.IsActive(chatID) {
			if _, adminErr := cache.GetUserAdmin(c, chatID, m.SenderID(), false); adminErr == nil {
				tracks := getProfileTracks(c, m.SenderID())
				if len(tracks) > 0 && !cache.ChatCache.IsActive(chatID) {
					updater, sendErr := m.ReplyText(c, "🔍 "+utils.SC("Loading profile songs..."), nil)
					if sendErr != nil {
						return sendErr
					}
					return handleMultipleTracks(c, m, updater, tracks, chatID, false, false)
				}
			}
		}
		_, _ = m.ReplyText(c,
			"╭─────────────────────────╮\n"+
				"│ 🎧 <b>"+utils.SC("How To Play Music")+"</b>\n"+
				"╰─────────────────────────╯\n\n"+
				"<blockquote>◈ <b>"+utils.SC("Usage")+":</b> <code>/play [song or URL]</code>\n\n"+
				"◈ <b>"+utils.SC("Supported Platforms")+":</b>\n"+
				"  • "+utils.SC("YouTube")+" • "+utils.SC("Spotify")+"\n"+
				"  • "+utils.SC("JioSaavn")+" • "+utils.SC("Apple Music")+"\n"+
				"  • "+utils.SC("SoundCloud")+" • "+utils.SC("Deezer")+"</blockquote>",
			&td.SendMessageOpts{ReplyMarkup: utils.SupportKeyboard(), ParseMode: "HTML"},
		)
		return td.EndGroups
	}

	updater, err := m.ReplyText(c, "🔍 "+utils.SC("Searching & fetching track..."), nil)
	if err != nil {
		c.Logger.Warn("failed to send message", "error", err)
		return td.EndGroups
	}

	if isReply && isValidMedia(rMsg) {
		return handleMedia(c, m, updater, rMsg, chatID, isVideo, force)
	}

	wrapper := downloader.NewDlWrapper(input)
	if url != "" {
		if !wrapper.IsValid() {
			_, _ = updater.EditText(c, "Invalid URL or unsupported platform.\n\n<b>Supported Platforms:</b>\n- YouTube\n- Spotify\n- JioSaavn\n- Apple Music", &td.EditMessageTextOpts{ReplyMarkup: utils.SupportKeyboard(), ParseMode: "HTML"})
			return td.EndGroups
		}

		trackInfo, err := wrapper.GetInfo()
		if err != nil {
			_, _ = updater.EditText(c, fmt.Sprintf("❌ Error fetching track info: %s", err.Error()), nil)
			return td.EndGroups
		}

		if trackInfo.Results == nil || len(trackInfo.Results) == 0 {
			_, _ = updater.EditText(c, "No tracks found.", nil)
			return td.EndGroups
		}

		return handleUrl(c, m, updater, trackInfo, chatID, isVideo, force)
	}

	return handleTextSearch(c, m, updater, wrapper, chatID, isVideo, force)
}

// handleMedia handles playing media from a message.
func handleMedia(c *td.Client, m *td.Message, updater *td.Message, dlMsg *td.Message, chatId int64, isVideo bool, force bool) error {
	file, fileName := getFile(dlMsg)
	if file == nil {
		_, err := updater.EditText(c, "No valid media found in the message.", nil)
		return err
	}

	if file.Size > config.MaxFileSize {
		_, err := updater.EditText(c, fmt.Sprintf("File too large. Max size: %d MB.", config.MaxFileSize/(1024*1024)), nil)
		if err != nil {
			c.Logger.Warn("Edit message failed", "error", err)
		}
		return nil
	}

	fileId := dlMsg.RemoteFileID()
	if _track := cache.ChatCache.GetTrackIfExists(chatId, fileId); _track != nil {
		_, err := updater.EditText(c, "Track already in queue or playing.", nil)
		return err
	}

	dur := dlMsg.RemoteDuration()
	var linkURL string
	link, err := dlMsg.GetLink(c)
	if err != nil {
		c.Logger.Warn("Failed to get file link", "error", err)
	} else if link != nil {
		linkURL = link.Link
	}

	saveCache := utils.PlayerCache{
		URL: linkURL, Name: fileName, User: firstName(c, m), TrackID: fileId,
		Duration: dur, IsVideo: isVideo, Platform: utils.Telegram,
	}
	if audio, ok := dlMsg.Content.(*td.MessageAudio); ok && audio.Audio != nil {
		saveCache.Channel = audio.Audio.Performer
	}

	saveCache.Silent = messaging.SilentCommand(m)
	if queued, err := enqueueTrack(c, updater, chatId, &saveCache, force); queued {
		return err
	}

	file, err = dlMsg.Download(c, 1, &td.DownloadFileOpts{Synchronous: true})
	if err != nil {
		cache.ChatCache.RemoveCurrentSong(chatId)
		_, err = updater.EditText(c, fmt.Sprintf("Download failed: %s", err.Error()), nil)
		return err
	}

	filePath := file.Local.Path
	if dur == 0 {
		dur = utils.GetMediaDuration(filePath)
		saveCache.Duration = dur
	}

	saveCache.FilePath = filePath

	if err = calls.Calls.PlayMedia(c, chatId, saveCache.FilePath, saveCache.IsVideo); err != nil {
		cache.ChatCache.RemoveCurrentSong(chatId)
		_, err = updater.EditText(c, err.Error(), &td.EditMessageTextOpts{ParseMode: "HTML", DisableWebPagePreview: true})
		return err
	}

	return sendStartedStreaming(c, updater, &saveCache)
}

// handleTextSearch handles a text search for a song.
func handleTextSearch(c *td.Client, m *td.Message, updater *td.Message, wrapper *downloader.DlWrapper, chatId int64, isVideo bool, force bool) error {
	searchResult, err := wrapper.Search()
	if err != nil {
		_, err = updater.EditText(c, fmt.Sprintf("❌ Search failed: %s", err.Error()), nil)
		return err
	}

	if searchResult.Results == nil || len(searchResult.Results) == 0 {
		_, err = updater.EditText(c, "😕 No results found. Try a different query.", nil)
		return err
	}

	song := searchResult.Results[0]
	if _track := cache.ChatCache.GetTrackIfExists(chatId, song.Id); _track != nil {
		_, err := updater.EditText(c, "Track already in queue or playing.", nil)
		return err
	}

	return handleSingleTrack(c, m, updater, song, "", chatId, isVideo, force)
}

// handleUrl handles a URL search for a song.
func handleUrl(c *td.Client, m *td.Message, updater *td.Message, trackInfo *utils.PlatformTracks, chatId int64, isVideo bool, force bool) error {
	if len(trackInfo.Results) == 1 {
		track := trackInfo.Results[0]
		if _track := cache.ChatCache.GetTrackIfExists(chatId, track.Id); _track != nil {
			_, err := updater.EditText(c, "Track already in queue or playing.", nil)
			return err
		}
		return handleSingleTrack(c, m, updater, track, "", chatId, isVideo, force)
	}

	return handleMultipleTracks(c, m, updater, trackInfo.Results, chatId, isVideo, force)
}

// handleSingleTrack handles a single track.
func handleSingleTrack(c *td.Client, m *td.Message, updater *td.Message, song utils.GetUrlTrack, filePath string, chatId int64, isVideo bool, force bool) error {
	if song.Duration > config.SongDurationLimit {
		_, err := updater.EditText(c, fmt.Sprintf("Sorry, song exceeds max duration of %d minutes.", config.SongDurationLimit/60), nil)
		return err
	}

	saveCache := utils.PlayerCache{
		URL: song.Url, Name: song.Title, User: firstName(c, m), FilePath: filePath,
		Thumbnail: song.Thumbnail, TrackID: song.Id, Duration: song.Duration, Channel: song.Channel, Views: song.Views,
		IsVideo: isVideo, Platform: song.Platform,
	}

	saveCache.Silent = messaging.SilentCommand(m)
	if queued, err := enqueueTrack(c, updater, chatId, &saveCache, force); queued {
		return err
	}

	if saveCache.FilePath == "" {
		dlResult, err := downloader.DlCachedTrack(&saveCache, c)
		if err != nil {
			cache.ChatCache.RemoveCurrentSong(chatId)
			_, err = updater.EditText(c, fmt.Sprintf("Download failed: %s", err.Error()), nil)
			return err
		}

		saveCache.FilePath = dlResult
	}

	if err := calls.Calls.PlayMedia(c, chatId, saveCache.FilePath, saveCache.IsVideo); err != nil {
		cache.ChatCache.RemoveCurrentSong(chatId)
		_, err = updater.EditText(c, err.Error(), &td.EditMessageTextOpts{ParseMode: "HTML", DisableWebPagePreview: true})
		return err
	}

	if err := sendStartedStreaming(c, updater, &saveCache); err != nil {
		c.Logger.Warn("Edit message failed", "error", err)
		return err
	}

	return nil
}

// handleMultipleTracks handles multiple tracks.
func handleMultipleTracks(c *td.Client, m *td.Message, updater *td.Message, tracks []utils.GetUrlTrack, chatId int64, isVideo bool, force bool) error {
	if len(tracks) == 0 {
		_, err := updater.EditText(c, "No tracks found.", nil)
		return err
	}

	queueHeader := "╭─────────────────────────╮\n│ 📋 <b>" + utils.SC("Added To Queue") + "</b>\n╰─────────────────────────╯\n<blockquote expandable>\n"
	var tracksToAdd []*utils.PlayerCache
	var skippedTracks []string

	for _, track := range tracks {
		if track.Duration > config.SongDurationLimit {
			skippedTracks = append(skippedTracks, track.Title)
			continue
		}

		saveCache := &utils.PlayerCache{
			Name: track.Title, TrackID: track.Id, Duration: track.Duration,
			Thumbnail: track.Thumbnail, User: firstName(c, m), Platform: track.Platform,
			IsVideo: isVideo, URL: track.Url, Channel: track.Channel, Views: track.Views,
		}
		saveCache.Silent = messaging.SilentCommand(m)
		tracksToAdd = append(tracksToAdd, saveCache)
	}

	if len(tracksToAdd) == 0 {
		if len(skippedTracks) > 0 {
			_, err := updater.EditText(c, fmt.Sprintf("All tracks were skipped (max duration %d min).", config.SongDurationLimit/60), nil)
			return err
		}
		_, err := updater.EditText(c, "No valid tracks found.", nil)
		return err
	}

	var qLenAfter int
	var startLen int

	if force {
		qLenAfter = 0
		for _, t := range slices.Backward(tracksToAdd) {
			qLenAfter = cache.ChatCache.AddSongToFront(chatId, t)
		}
		startLen = qLenAfter - len(tracksToAdd)
		if startLen > 0 {
			_ = calls.Calls.PlayNext(c, chatId)
			_ = c.DeleteMessages(chatId, []int64{updater.Id}, &td.DeleteMessagesOpts{Revoke: true})
			return nil
		}
	} else {
		qLenAfter = cache.ChatCache.AddSongs(chatId, tracksToAdd)
		startLen = qLenAfter - len(tracksToAdd)
	}

	if startLen == 0 {
		return calls.Calls.PlayTrackWithMessage(c, updater, chatId, tracksToAdd[0])
	}

	var sb strings.Builder
	sb.WriteString(queueHeader)

	var totalDuration int32
	for i, track := range tracksToAdd {
		currentQLen := startLen + i + 1
		escTrackName := html.EscapeString(track.Name)
		fmt.Fprintf(&sb, "<b>%d.</b> %s\n└ %s: <code>%s</code>\n",
			currentQLen, escTrackName, utils.SC("Duration"), utils.SecToMin(track.Duration))
		totalDuration += track.Duration
	}

	sb.WriteString("</blockquote>")
	escRequester := html.EscapeString(firstName(c, m))
	queueSummary := fmt.Sprintf(
		"\n◈ <b>%s:</b> <code>%d</code>\n◈ <b>%s:</b> <code>%s</code>\n◈ <b>%s:</b> %s",
		utils.SC("Queue Total"), qLenAfter, utils.SC("Duration"), utils.SecToMin(totalDuration), utils.SC("Requested by"), escRequester,
	)

	sb.WriteString(queueSummary)
	if len(skippedTracks) > 0 {
		fmt.Fprintf(&sb, "\n\n⚠️ <b>%s %d %s</b> (%s).", utils.SC("Skipped"), len(skippedTracks), utils.SC("tracks"), utils.SC("exceeded duration limit"))
	}

	fullMessage := sb.String()

	if len(fullMessage) > 4096 {
		fullMessage = queueSummary
	}

	_, err := messaging.FinishProgress(c, updater, fullMessage, &td.EditMessageTextOpts{
		ParseMode:             "HTML",
		ReplyMarkup:           utils.QueueMarkup(tracksToAdd[0].TrackID),
		DisableWebPagePreview: true,
	}, messaging.SilentCommand(m))

	return err
}

func enqueueTrack(c *td.Client, updater *td.Message, chatId int64, saveCache *utils.PlayerCache, force bool) (bool, error) {
	var qLen int
	if force {
		qLen = cache.ChatCache.AddSongToFront(chatId, saveCache)
	} else {
		qLen = cache.ChatCache.AddSong(chatId, saveCache)
	}

	if qLen > 1 {
		if force {
			_ = calls.Calls.PlayNext(c, chatId)
			_ = c.DeleteMessages(chatId, []int64{updater.Id}, &td.DeleteMessagesOpts{Revoke: true})
			return true, nil
		}
		escURL := html.EscapeString(saveCache.URL)
		escName := html.EscapeString(saveCache.Name)
		escUser := html.EscapeString(saveCache.User)
		queueInfo := fmt.Sprintf(
			"╭─────────────────────────╮\n"+
				"│ 📋 <b>%s #%d</b>\n"+
				"╰─────────────────────────╯\n\n"+
				"<blockquote>🎶 <b>%s:</b> <a href='%s'>%s</a>\n"+
				"◈ <b>%s:</b> <code>%s</code>\n"+
				"◈ <b>%s:</b> %s\n"+
				"◈ <b>%s:</b> %s</blockquote>",
			utils.SC("Added To Queue"), qLen,
			utils.SC("Title"), escURL, escName,
			utils.SC("Duration"), utils.SecToMin(saveCache.Duration),
			utils.SC("Source"), utils.PlatformLabel(saveCache.Platform),
			utils.SC("Requested by"), escUser,
		)

		opts := &td.EditMessageTextOpts{
			ReplyMarkup:           utils.QueueMarkup(saveCache.TrackID),
			ParseMode:             "HTML",
			DisableWebPagePreview: true,
		}
		utils.ApplyPlayerPreview(opts, saveCache)
		_, err := messaging.FinishProgress(c, updater, queueInfo, opts, saveCache.Silent)
		return true, err
	}

	return false, nil
}

func sendStartedStreaming(c *td.Client, updater *td.Message, saveCache *utils.PlayerCache) error {
	state := utils.PlayerCardState{
		Elapsed:   0,
		Status:    "playing",
		Muted:     false,
		LoopCount: cache.ChatCache.GetLoopCount(updater.ChatId),
		Autoplay:  cache.ChatCache.GetAutoplay(updater.ChatId),
		QueueLen:  cache.ChatCache.GetQueueLength(updater.ChatId),
	}
	nowPlaying := utils.NowPlayingTextWithState(saveCache, state)

	opts := &td.EditMessageTextOpts{
		ParseMode:             "HTML",
		ReplyMarkup:           utils.ControlButtonsWithState("play", saveCache, state),
		DisableWebPagePreview: true,
	}
	utils.ApplyPlayerPreview(opts, saveCache)

	msg, err := messaging.FinishProgress(c, updater, nowPlaying, opts, saveCache.Silent)

	if err == nil && msg != nil && msg.Id != 0 {
		cache.PlayerMessages.SetMuted(updater.ChatId, false)
		cache.PlayerMessages.Set(updater.ChatId, msg.Id, "playing")
	}

	return err
}
