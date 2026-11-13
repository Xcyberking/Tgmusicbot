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
	"ashokshau/tgmusic/internal/utils"
	"fmt"
	"html"
	"strings"

	td "github.com/AshokShau/gotdbot"
)

func adminPanelHandler(c *td.Client, m *td.Message) error {
	if !m.IsPrivate() {
		_, _ = m.ReplyText(c, "Open the bot in private chat and send /panel.", nil)
		return td.EndGroups
	}
	if !isDev(c, m) {
		_, _ = m.ReplyText(c, "⛔ This admin panel is only available to the bot owner.", nil)
		return nil
	}
	return sendAdminPanel(c, m)
}

func sendAdminPanel(c *td.Client, m *td.Message) error {
	text := "<b>🛠 " + html.EscapeString(c.Me().FirstName) + " Admin Panel</b>\\n\\n" +
		"<b>Owner access:</b> Verified\\n" +
		"<b>Available controls</b>\\n" +
		"• <code>/stats</code> — runtime, CPU, RAM, database counts\\n" +
		"• <code>/av</code> — active voice chats\\n" +
		"• <code>/broadcast</code> — reply to a message to broadcast\\n" +
		"• <code>/logger on</code> or <code>/logger off</code> — logging\\n" +
		"• <code>/leaveAll</code> — leave all groups\\n" +
		"• <code>/clearass</code> — clear assistant assignments\\n\\n" +
		"Use these commands in this private chat. Group-only settings such as <code>/settings</code> must be used in a group."
	_, err := m.ReplyText(c, text, &td.SendMessageOpts{
		ParseMode: td.ParseModeHTML,
		ReplyMarkup: &td.ReplyMarkupInlineKeyboard{Rows: [][]td.InlineKeyboardButton{
			{{Text: "📊 Refresh Panel", Type: &td.InlineKeyboardButtonTypeCallback{Data: []byte("adminpanel_refresh")}}},
			{{Text: "✖ Close", Type: &td.InlineKeyboardButtonTypeCallback{Data: []byte("adminpanel_close")}}},
		}},
	})
	return err
}

func adminPanelCallbackHandler(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	authorized := false\n\tfor _, devID := range config.DEVS {\n\t\tif devID == cb.SenderUserId {\n\t\t\tauthorized = true\n\t\t\tbreak\n\t\t}\n\t}\n\tif !cb.IsPrivate() || !authorized {
		return cb.Answer(c, "Not authorized.", &td.CallbackAnswerOpts{ShowAlert: true})
	}
	switch cb.DataString() {
	case "adminpanel_refresh":
		_ = cb.Answer(c, "Panel refreshed.", nil)
		_, err := cb.EditMessageText(c,
			"<b>🛠 Admin Panel</b>\\n\\nOwner access verified.\\n\\n"+
				"• <code>/stats</code> — runtime and database statistics\\n"+
				"• <code>/av</code> — active voice chats\\n"+
				"• <code>/broadcast</code> — reply to a message to broadcast\\n"+
				"• <code>/logger on|off</code> — logging\\n"+
				"• <code>/leaveAll</code> — leave all groups\\n"+
				"• <code>/clearass</code> — clear assistant assignments\\n\\n"+
				"Group-only <code>/settings</code> must be used inside a group.",
			&td.EditMessageTextOpts{ParseMode: td.ParseModeHTML})
		return err
	case "adminpanel_close":
		_ = cb.Answer(c, "Closed.", nil)
		_, err := cb.EditMessageText(c, "Admin panel closed. Send /panel to open it again.", nil)
		return err
	default:
		return cb.Answer(c, "Unknown panel action.", nil)
	}
}

func activeVcHandler(c *td.Client, m *td.Message) error {
	if !isDev(c, m) {
		return td.EndGroups
	}

	activeChats := cache.ChatCache.GetActiveChats()

	var sb strings.Builder
	sb.WriteString("<h3>🎵 Active Voice Chats</h3>")

	if len(activeChats) == 0 {
		sb.WriteString("<blockquote><b>🔇 No Active Chats:</b> There are currently no active voice or video chats.</blockquote>")
	} else {
		sb.WriteString(fmt.Sprintf("<p>There are currently <b>%d</b> active voice/video chat(s) running.</p>", len(activeChats)))
		sb.WriteString("<details>")
		sb.WriteString("<summary><b>📊 Click to Show Active Chats</b></summary>")
		sb.WriteString("<br>")
		sb.WriteString("<table bordered striped>")
		sb.WriteString("<tr>")
		sb.WriteString("<th align='center'><b>#</b></th>")
		sb.WriteString("<th align='center'><b>Chat ID</b></th>")
		sb.WriteString("<th align='center'><b>Queue</b></th>")
		sb.WriteString("<th align='left'><b>Now Playing Track Info</b></th>")
		sb.WriteString("</tr>")

		for i, chatID := range activeChats {
			queueLength := cache.ChatCache.GetQueueLength(chatID)
			currentSong := cache.ChatCache.GetPlayingTrack(chatID)

			var trackLink string
			if currentSong != nil {
				trackName := html.EscapeString(currentSong.Name)
				trackURL := html.EscapeString(currentSong.URL)
				if trackURL == "" {
					trackURL = "https://t.me/FallenProjects"
				}
				durStr := utils.SecToMin(currentSong.Duration)
				trackLink = fmt.Sprintf("<a href='%s'>%s</a> (%s)", trackURL, trackName, durStr)
			} else {
				trackLink = "<i>🔇 No song playing.</i>"
			}

			sb.WriteString("<tr>")
			sb.WriteString(fmt.Sprintf("<td align='center'>%d</td>", i+1))
			sb.WriteString(fmt.Sprintf("<td align='center'><code>%d</code></td>", chatID))
			sb.WriteString(fmt.Sprintf("<td align='center'>%d</td>", queueLength))
			sb.WriteString(fmt.Sprintf("<td align='left'>%s</td>", trackLink))
			sb.WriteString("</tr>")
		}
		sb.WriteString("</table>")
		sb.WriteString("</details>")
		sb.WriteString("<br>")
	}

	richMessage := &td.InputRichMessage{Source: &td.RichMessageSourceHtml{Text: sb.String()}}
	_, err := m.ReplyRichMessage(c, richMessage, nil)
	return err
}

// Handles the /clearass command to remove all assistant assignments
func clearAssistantsHandler(c *td.Client, m *td.Message) error {
	if !isDev(c, m) {
		return td.EndGroups
	}

	done, err := db.Instance.ClearAllAssistants()
	if err != nil {
		_, _ = m.ReplyText(c, fmt.Sprintf("failed to clear assistants: %s", err.Error()), nil)
		return td.EndGroups
	}

	_, err = m.ReplyText(c, fmt.Sprintf("Removed assistant from %d chats", done), nil)
	return err
}

func leaveAllHandler(c *td.Client, m *td.Message) error {
	if !isDev(c, m) {
		return td.EndGroups
	}

	reply, err := m.ReplyText(c, "Assistant is leaving all chats...", nil)
	if err != nil {
		return err
	}

	leftCount, err := calls.Calls.LeaveAll()
	if err != nil {
		_, _ = reply.EditText(c, fmt.Sprintf("Failed to leave all chats: %s", err.Error()), nil)
		return err
	}

	_, err = reply.EditText(c, fmt.Sprintf("Assistant's Left %d chats", leftCount), nil)
	return err
}

func loggerHandler(c *td.Client, m *td.Message) error {
	if !isDev(c, m) {
		return td.EndGroups
	}

	if config.LoggerId == 0 {
		_, _ = m.ReplyText(c, "Please set LOGGER_ID in .env first.", nil)
		return td.EndGroups
	}

	loggerStatus := db.Instance.GetLoggerStatus()
	args := strings.ToLower(Args(m))
	if len(args) == 0 {
		_, _ = m.ReplyText(c, fmt.Sprintf("Usage: /logger [enable|disable|on|off]\nCurrent status: %t", loggerStatus), nil)
		return td.EndGroups
	}

	switch args {
	case "enable", "on":
		_ = db.Instance.SetLoggerStatus(true)
		_, _ = m.ReplyText(c, "Logger Enabled", nil)
	case "disable", "off":
		_ = db.Instance.SetLoggerStatus(false)
		_, _ = m.ReplyText(c, "Logger disabled", nil)
	default:
		_, _ = m.ReplyText(c, "Invalid argument. Use 'enable', 'disable', 'on', or 'off'.", nil)
	}

	return td.EndGroups
}
