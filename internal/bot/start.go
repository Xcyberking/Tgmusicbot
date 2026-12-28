/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package bot

import (
	"ashokshau/tgmusic/internal/config"
	"ashokshau/tgmusic/internal/utils"
	"fmt"
	"html"
	"runtime"
	"time"

	td "github.com/AshokShau/gotdbot"
)

func pingHandler(c *td.Client, m *td.Message) error {
	deleteCmd(c, m)

	start := time.Now()

	msg, err := m.ReplyText(c, "⚡ "+utils.SC("Pinging... please wait"), nil)
	if err != nil {
		return err
	}

	latency := time.Since(start).Milliseconds()
	uptime := getFormattedDuration(time.Since(startTime))

	response := fmt.Sprintf(
		"╭─────────────────────────╮\n"+
			"│ ⚡ <b>%s</b>\n"+
			"╰─────────────────────────╯\n\n"+
			"<blockquote>◈ <b>%s:</b> <code>%d ms</code>\n"+
			"◈ <b>%s:</b> <code>%s</code>\n"+
			"◈ <b>%s:</b> <code>%d</code></blockquote>\n\n"+
			"<i>⚡ %s</i>",
		utils.SC("System Performance"),
		utils.SC("Latency"), latency,
		utils.SC("Uptime"), uptime,
		utils.SC("Goroutines"), runtime.NumGoroutine(),
		utils.SC("CyberMusic • High Performance"),
	)

	_, err = msg.EditText(c, response, &td.EditMessageTextOpts{ParseMode: "HTML"})
	return err
}

func startHandler(c *td.Client, m *td.Message) error {
	chatID := m.ChatId
	go storeChatToDB(chatID)

	deleteCmd(c, m)

	if m.IsPrivate() {
		imageTag := ""
		if config.StartImg != "" {
			imageTag = fmt.Sprintf("<img src=\"%s\"/>\n", html.EscapeString(config.StartImg))
		}
		response := fmt.Sprintf(
			"%s"+
				"<h3>🎧 %s, %s!</h3>\n"+
				"<p><b>%s</b> — %s</p>\n\n"+
				"<p><b>%s:</b><br/>"+
				"▶️ %s  •  🟢 %s  •  🍎 %s<br/>"+
				"🎶 %s  •  ☁️ %s  •  💿 %s</p>\n\n"+
				"<p><i>%s</i></p>",
			imageTag,
			utils.SC("Welcome"),
			html.EscapeString(firstName(c, m)),
			utils.SC(c.Me().FirstName),
			utils.SC("Premium studio-grade music & video streaming for Telegram voice chats."),
			utils.SC("Supported Platforms"),
			utils.SC("YouTube"), utils.SC("Spotify"), utils.SC("Apple Music"),
			utils.SC("JioSaavn"), utils.SC("SoundCloud"), utils.SC("Deezer"),
			utils.SC("Add me to your group or tap Commands below to get started."),
		)

		richMessage := &td.InputRichMessage{
			Source: &td.RichMessageSourceHtml{
				Text: response,
			},
		}

		_, err := m.ReplyRichMessage(c, richMessage, &td.SendMessageOpts{
			ReplyMarkup: utils.AddMeMarkup(c.Me().Usernames.EditableUsername),
		})

		return err
	}

	uptime := getFormattedDuration(time.Since(startTime))
	supportLinks := ""
	if config.SupportChannel != "" {
		supportLinks += fmt.Sprintf("<tg-button type=\"url\" url=\"%s\">📢 %s</tg-button> ", html.EscapeString(config.SupportChannel), utils.SC("Updates"))
	}
	if config.SupportGroup != "" {
		supportLinks += fmt.Sprintf("<tg-button type=\"url\" url=\"%s\">💬 %s</tg-button>", html.EscapeString(config.SupportGroup), utils.SC("Support"))
	}
	htmlText := fmt.Sprintf(
		"<h3>🎧 %s %s!</h3>\n"+
			"<p><b>%s:</b> <code>%s</code></p>\n"+
			"<p><i>%s</i></p>\n\n"+
			"<p>%s</p>",
		utils.SC(c.Me().FirstName),
		utils.SC("is online"),
		utils.SC("Uptime"),
		uptime,
		utils.SC("Ready to stream crystal-clear music & video in your group voice chat. Send /play [song] to begin."),
		supportLinks,
	)

	richMessage := &td.InputRichMessage{
		Source: &td.RichMessageSourceHtml{
			Text: htmlText,
		},
	}

	_, err := m.ReplyRichMessage(c, richMessage, nil)
	return err
}
