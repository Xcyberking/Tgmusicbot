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
	"ashokshau/tgmusic/internal/db"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"

	td "github.com/AshokShau/gotdbot"
)

const chatsPerPage = 10

var supportLinkRe = regexp.MustCompile(`^[+A-Za-z0-9_/-]{4,64}$`)

// isBotOwner reports whether userID is the configured bot owner (OWNER_ID).
func isBotOwner(userID int64) bool {
	return config.OwnerId > 0 && userID == config.OwnerId
}

func panelBtn(text, data string) td.InlineKeyboardButton {
	return td.InlineKeyboardButton{
		Text: text,
		Type: &td.InlineKeyboardButtonTypeCallback{Data: []byte(data)},
	}
}

func linkOrNotSet(link string) string {
	if link == "" {
		return "<i>not set</i>"
	}
	return html.EscapeString(link)
}

func panelText(c *td.Client) string {
	return "<b>🛠 " + html.EscapeString(c.Me().FirstName) + " Owner Panel</b>\n\n" +
		"<b>Owner access:</b> Verified\n" +
		"<b>Support group:</b> " + linkOrNotSet(config.SupportGroup) + "\n" +
		"<b>Updates channel:</b> " + linkOrNotSet(config.SupportChannel) + "\n\n" +
		"<b>Controls</b>\n" +
		"• <code>/chats</code> — groups and channels the bot is in\n" +
		"• <code>/setgroup [link|@username|off]</code> — support group button\n" +
		"• <code>/setchannel [link|@username|off]</code> — updates channel button\n" +
		"• <code>/stats</code> — runtime, CPU, RAM, database counts\n" +
		"• <code>/av</code> — active voice chats\n" +
		"• <code>/broadcast</code> — reply to a message to broadcast\n" +
		"• <code>/logger on|off</code> — logging\n" +
		"• <code>/leaveAll</code> — assistant leaves all groups\n" +
		"• <code>/clearass</code> — clear assistant assignments\n\n" +
		"Use these in this private chat. Per-group <code>/settings</code> must be used inside a group."
}

func panelMarkup() *td.ReplyMarkupInlineKeyboard {
	return &td.ReplyMarkupInlineKeyboard{Rows: [][]td.InlineKeyboardButton{
		{panelBtn("📋 Chats", "adminpanel_chats_0")},
		{panelBtn("🔄 Refresh", "adminpanel_refresh"), panelBtn("✖ Close", "adminpanel_close")},
	}}
}

func sendAdminPanel(c *td.Client, m *td.Message) error {
	_, err := m.ReplyText(c, panelText(c), &td.SendMessageOpts{
		ParseMode:   td.ParseModeHTML,
		ReplyMarkup: panelMarkup(),
	})
	return err
}

func adminPanelCallbackHandler(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	if !cb.IsPrivate() || !isBotOwner(cb.SenderUserId) {
		return cb.Answer(c, "Not authorized.", &td.CallbackAnswerOpts{ShowAlert: true})
	}

	data := cb.DataString()
	switch {
	case data == "adminpanel_refresh":
		_ = cb.Answer(c, "Panel refreshed.", nil)
		_, _ = cb.EditMessageText(c, panelText(c), &td.EditMessageTextOpts{
			ParseMode:   td.ParseModeHTML,
			ReplyMarkup: panelMarkup(),
		})
		return nil

	case data == "adminpanel_close":
		_ = cb.Answer(c, "Closed.", nil)
		_, err := cb.EditMessageText(c, "Owner panel closed. Send /panel to open it again.", nil)
		return err

	case strings.HasPrefix(data, "adminpanel_chats_"):
		page, _ := strconv.Atoi(strings.TrimPrefix(data, "adminpanel_chats_"))
		_ = cb.Answer(c, "Loading chats...", nil)
		text, markup := buildChatsPage(c, page)
		_, _ = cb.EditMessageText(c, text, &td.EditMessageTextOpts{
			ParseMode:   td.ParseModeHTML,
			ReplyMarkup: markup,
		})
		return nil

	default:
		return cb.Answer(c, "Unknown panel action.", nil)
	}
}

// describeChat renders one line of the chat list.
func describeChat(c *td.Client, n int, id int64) string {
	chat, err := c.GetChat(id)
	if err != nil || chat == nil {
		return fmt.Sprintf("%d. <i>unavailable (bot may have left)</i> — <code>%d</code>\n", n, id)
	}

	kind := "Group"
	if sg, ok := chat.Type.(*td.ChatTypeSupergroup); ok && sg.IsChannel {
		kind = "Channel"
	}

	return fmt.Sprintf("%d. <b>%s</b> (%s) — <code>%d</code>\n", n, html.EscapeString(chat.Title), kind, id)
}

// buildChatsPage lists the chats stored in the database, chatsPerPage at a time.
func buildChatsPage(c *td.Client, page int) (string, *td.ReplyMarkupInlineKeyboard) {
	panelRow := []td.InlineKeyboardButton{panelBtn("⬅ Panel", "adminpanel_refresh")}

	ids, err := db.Instance.GetAllChats()
	if err != nil {
		return "Failed to load chats: " + html.EscapeString(err.Error()),
			&td.ReplyMarkupInlineKeyboard{Rows: [][]td.InlineKeyboardButton{panelRow}}
	}

	total := len(ids)
	pages := (total + chatsPerPage - 1) / chatsPerPage
	if pages == 0 {
		pages = 1
	}
	page = max(0, min(page, pages-1))

	start := page * chatsPerPage
	end := min(start+chatsPerPage, total)

	var sb strings.Builder
	fmt.Fprintf(&sb, "<b>📋 Chats</b> — %d total (page %d/%d)\n\n", total, page+1, pages)
	if total == 0 {
		sb.WriteString("The bot has not been added to any chat yet.")
	}
	for i, id := range ids[start:end] {
		sb.WriteString(describeChat(c, start+i+1, id))
	}

	var nav []td.InlineKeyboardButton
	if page > 0 {
		nav = append(nav, panelBtn("◀ Prev", fmt.Sprintf("adminpanel_chats_%d", page-1)))
	}
	if page < pages-1 {
		nav = append(nav, panelBtn("Next ▶", fmt.Sprintf("adminpanel_chats_%d", page+1)))
	}

	rows := [][]td.InlineKeyboardButton{}
	if len(nav) > 0 {
		rows = append(rows, nav)
	}
	rows = append(rows, panelRow)

	return sb.String(), &td.ReplyMarkupInlineKeyboard{Rows: rows}
}

// chatsHandler handles /chats [page] for the bot owner.
func chatsHandler(c *td.Client, m *td.Message) error {
	if !isBotOwner(m.SenderID()) {
		return td.EndGroups
	}
	if !m.IsPrivate() {
		_, _ = m.ReplyText(c, "Use /chats in my private chat.", nil)
		return td.EndGroups
	}

	page := 0
	if n, err := strconv.Atoi(strings.TrimSpace(Args(m))); err == nil && n > 0 {
		page = n - 1
	}

	text, markup := buildChatsPage(c, page)
	_, err := m.ReplyText(c, text, &td.SendMessageOpts{
		ParseMode:   td.ParseModeHTML,
		ReplyMarkup: markup,
	})
	return err
}

// normalizeSupportLink accepts https://t.me/x, t.me/x, @x or x and returns a full t.me link.
func normalizeSupportLink(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "https://")
	raw = strings.TrimPrefix(raw, "http://")
	raw = strings.TrimPrefix(raw, "t.me/")
	raw = strings.TrimPrefix(raw, "@")

	if !supportLinkRe.MatchString(raw) {
		return "", errors.New("invalid link; send a t.me link or @username")
	}
	return "https://t.me/" + raw, nil
}

func setSupportLink(c *td.Client, m *td.Message, cmd, label, key string, target *string) error {
	if !isBotOwner(m.SenderID()) {
		return td.EndGroups
	}

	arg := strings.TrimSpace(Args(m))
	if arg == "" {
		current := *target
		if current == "" {
			current = "not set"
		}
		_, _ = m.ReplyText(c, fmt.Sprintf("Usage: /%s [link|@username|off]\nCurrent: %s", cmd, html.EscapeString(current)), nil)
		return td.EndGroups
	}

	value := ""
	switch strings.ToLower(arg) {
	case "off", "none", "remove", "clear":
	default:
		link, err := normalizeSupportLink(arg)
		if err != nil {
			_, _ = m.ReplyText(c, err.Error(), nil)
			return td.EndGroups
		}
		value = link
	}

	if err := db.Instance.SetBotSetting(key, value); err != nil {
		_, _ = m.ReplyText(c, "Failed to save: "+html.EscapeString(err.Error()), nil)
		return td.EndGroups
	}
	*target = value

	if value == "" {
		_, _ = m.ReplyText(c, label+" removed.", nil)
	} else {
		_, _ = m.ReplyText(c, label+" set to "+html.EscapeString(value), nil)
	}
	return td.EndGroups
}

func setGroupHandler(c *td.Client, m *td.Message) error {
	return setSupportLink(c, m, "setgroup", "Support group", db.SettingSupportGroup, &config.SupportGroup)
}

func setChannelHandler(c *td.Client, m *td.Message) error {
	return setSupportLink(c, m, "setchannel", "Updates channel", db.SettingSupportChannel, &config.SupportChannel)
}

// settingsEntry routes /settings: group settings in groups, the owner panel for the bot owner in private.
func settingsEntry(c *td.Client, m *td.Message) error {
	if !m.IsPrivate() {
		return settingsHandler(c, m)
	}

	if isBotOwner(m.SenderID()) {
		return sendAdminPanel(c, m)
	}

	_, err := m.ReplyText(c, "Chat settings are per group. Open /settings inside a group where I'm an administrator.", nil)
	return err
}
