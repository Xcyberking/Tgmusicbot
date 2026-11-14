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
	"ashokshau/tgmusic/internal/db"
	"fmt"
	"html"
	"strings"

	td "github.com/AshokShau/gotdbot"
)

const maxCustomMessageLen = 700

// customMessage describes a message a group administrator can customise.
type customMessage struct {
	kind         string // db.MsgWelcome or db.MsgVC
	title        string
	setCmd       string
	toggleCmd    string
	placeholders string
}

var (
	welcomeMsg = customMessage{
		kind:         db.MsgWelcome,
		title:        "Welcome message",
		setCmd:       "setwelcome",
		toggleCmd:    "welcome",
		placeholders: "{mention} {name} {chat}",
	}
	vcMsg = customMessage{
		kind:         db.MsgVC,
		title:        "Video chat message",
		setCmd:       "setvcmsg",
		toggleCmd:    "vcmsg",
		placeholders: "{chat}",
	}
)

// chatAdminGate lets only group administrators (and the bot owner) through.
func chatAdminGate(c *td.Client, m *td.Message) bool {
	if m.IsPrivate() {
		_, _ = m.ReplyText(c, "Use this command inside a group.", nil)
		return false
	}
	if isBotOwner(m.SenderID()) {
		return true
	}
	if err := cache.SettingsAccess(c, m.ChatId, m.SenderID(), "main"); err != nil {
		_, _ = m.ReplyText(c, err.Error(), nil)
		return false
	}
	return true
}

// renderCustomMessage escapes admin text and fills in the placeholders.
func renderCustomMessage(c *td.Client, text string, chatID, userID int64) string {
	name := "there"
	if userID > 0 {
		if u, err := c.GetUser(userID); err == nil && u != nil && u.FirstName != "" {
			name = u.FirstName
		}
	}

	title := ""
	if chat, err := c.GetChat(chatID); err == nil && chat != nil {
		title = chat.Title
	}

	mention := html.EscapeString(name)
	if userID > 0 {
		mention = fmt.Sprintf("<a href=\"tg://user?id=%d\">%s</a>", userID, html.EscapeString(name))
	}

	return strings.NewReplacer(
		"{mention}", mention,
		"{name}", html.EscapeString(name),
		"{chat}", html.EscapeString(title),
	).Replace(html.EscapeString(text))
}

// customChatMessage returns the rendered custom message, or "" when it is unset or disabled.
func customChatMessage(c *td.Client, chatID, userID int64, kind string) string {
	text, enabled := db.Instance.GetChatMessage(chatID, kind)
	if !enabled || text == "" {
		return ""
	}
	return renderCustomMessage(c, text, chatID, userID)
}

// sendWelcome greets users who just joined a chat, when the admins enabled a welcome message.
func sendWelcome(c *td.Client, chatID int64, userIDs []int64) {
	sent := 0
	for _, id := range userIDs {
		if id <= 0 || id == c.Me().Id {
			continue
		}
		if sent >= 3 {
			break
		}

		text := customChatMessage(c, chatID, id, db.MsgWelcome)
		if text == "" {
			return
		}

		_, _ = c.SendMessage(chatID, text, &td.SendMessageOpts{
			ParseMode:             td.ParseModeHTML,
			DisableWebPagePreview: true,
		})
		sent++
	}
}

func (k customMessage) setHandler(c *td.Client, m *td.Message) error {
	if !chatAdminGate(c, m) {
		return td.EndGroups
	}

	text := strings.TrimSpace(Args(m))
	if text == "" && m.ReplyToMessageID() != 0 {
		if replied, err := getRepliedMessage(c, m); err == nil && replied != nil {
			text = strings.TrimSpace(replied.Text())
		}
	}

	if text == "" {
		_, _ = m.ReplyText(c, fmt.Sprintf("<b>Usage:</b> /%s [text]\nYou can also reply to a message with /%s.\n\n<b>Placeholders:</b> <code>%s</code>",
			k.setCmd, k.setCmd, html.EscapeString(k.placeholders)), &td.SendMessageOpts{ParseMode: td.ParseModeHTML})
		return td.EndGroups
	}

	if len([]rune(text)) > maxCustomMessageLen {
		_, _ = m.ReplyText(c, fmt.Sprintf("That message is too long (max %d characters).", maxCustomMessageLen), nil)
		return td.EndGroups
	}

	if err := db.Instance.SetChatMessage(m.ChatId, k.kind, text); err != nil {
		_, _ = m.ReplyText(c, "Failed to save the message. Please try again.", nil)
		return td.EndGroups
	}

	preview := renderCustomMessage(c, text, m.ChatId, m.SenderID())
	_, _ = m.ReplyText(c, fmt.Sprintf("✅ <b>%s saved and enabled.</b>\n\n<b>Preview:</b>\n%s", k.title, preview), &td.SendMessageOpts{
		ParseMode:             td.ParseModeHTML,
		DisableWebPagePreview: true,
	})
	return td.EndGroups
}

func (k customMessage) toggleHandler(c *td.Client, m *td.Message) error {
	if !chatAdminGate(c, m) {
		return td.EndGroups
	}

	chatID := m.ChatId
	text, enabled := db.Instance.GetChatMessage(chatID, k.kind)

	switch strings.ToLower(strings.TrimSpace(Args(m))) {
	case "on", "enable":
		if text == "" {
			_, _ = m.ReplyText(c, fmt.Sprintf("Set a message first with /%s [text].", k.setCmd), nil)
			return td.EndGroups
		}
		if err := db.Instance.SetChatMessageEnabled(chatID, k.kind, true); err != nil {
			_, _ = m.ReplyText(c, "Failed to update. Please try again.", nil)
			return td.EndGroups
		}
		_, _ = m.ReplyText(c, k.title+" enabled.", nil)

	case "off", "disable":
		if err := db.Instance.SetChatMessageEnabled(chatID, k.kind, false); err != nil {
			_, _ = m.ReplyText(c, "Failed to update. Please try again.", nil)
			return td.EndGroups
		}
		_, _ = m.ReplyText(c, k.title+" disabled.", nil)

	case "reset", "default", "clear":
		if err := db.Instance.ResetChatMessage(chatID, k.kind); err != nil {
			_, _ = m.ReplyText(c, "Failed to reset. Please try again.", nil)
			return td.EndGroups
		}
		_, _ = m.ReplyText(c, k.title+" reset to the default.", nil)

	case "", "show":
		status := "OFF"
		if enabled && text != "" {
			status = "ON"
		}
		body := "<i>not set (default is used)</i>"
		if text != "" {
			body = html.EscapeString(text)
		}
		_, _ = m.ReplyText(c, fmt.Sprintf("<b>%s</b>\n<b>Status:</b> %s\n\n%s\n\n<b>Commands:</b>\n/%s [text]\n/%s on|off|reset\n\n<b>Placeholders:</b> <code>%s</code>",
			k.title, status, body, k.setCmd, k.toggleCmd, html.EscapeString(k.placeholders)), &td.SendMessageOpts{
			ParseMode:             td.ParseModeHTML,
			DisableWebPagePreview: true,
		})

	default:
		_, _ = m.ReplyText(c, fmt.Sprintf("Usage: /%s [on|off|reset|show]", k.toggleCmd), nil)
	}

	return td.EndGroups
}
