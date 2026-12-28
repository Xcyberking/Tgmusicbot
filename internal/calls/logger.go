/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package calls

import (
	"ashokshau/tgmusic/internal/config"
	"ashokshau/tgmusic/internal/utils"
	"fmt"
	"html"

	td "github.com/AshokShau/gotdbot"
)

func sendLogger(client *td.Client, chatID int64, song *utils.PlayerCache) {
	if chatID == 0 || song == nil || chatID == config.LoggerId {
		return
	}

	mode := "🎧 " + utils.SC("Audio")
	if song.IsVideo {
		mode = "🎬 " + utils.SC("Video")
	}

	text := fmt.Sprintf(
		"╭─────────────────────────╮\n"+
			"│ 📡 <b>%s</b>\n"+
			"╰─────────────────────────╯\n\n"+
			"<blockquote>◈ <b>%s:</b> <code>%d</code>\n"+
			"◈ <b>%s:</b> <a href='%s'>%s</a>\n"+
			"◈ <b>%s:</b> <code>%s</code>\n"+
			"◈ <b>%s:</b> %s\n"+
			"◈ <b>%s:</b> %s\n"+
			"◈ <b>%s:</b> %s</blockquote>",
		utils.SC("Play Log"),
		utils.SC("Chat ID"), chatID,
		utils.SC("Title"), html.EscapeString(song.URL), html.EscapeString(song.Name),
		utils.SC("Duration"), utils.SecToMin(song.Duration),
		utils.SC("Requested by"), html.EscapeString(song.User),
		utils.SC("Source"), utils.PlatformLabel(song.Platform),
		utils.SC("Mode"), mode,
	)

	_, err := client.SendMessage(config.LoggerId, text, &td.SendMessageOpts{DisableWebPagePreview: true, ParseMode: "HTML"})
	if err != nil {
		logger.Warn("Failed to send the message", "error", err)
	}
}
