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
	"errors"
	"fmt"
	"html"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	td "github.com/AshokShau/gotdbot"
)

const chatsPerPage = 8

var supportLinkRe = regexp.MustCompile(`^[+A-Za-z0-9_/-]{4,64}$`)

// btnRow is one row of inline keyboard buttons.
type btnRow = []td.InlineKeyboardButton

var (
	pendingMu    sync.Mutex
	pendingInput = make(map[int64]string) // owner user ID -> "group" | "channel"
)

// isBotOwner reports whether userID is the configured bot owner (OWNER_ID).
func isBotOwner(userID int64) bool {
	return config.OwnerId > 0 && userID == config.OwnerId
}

func panelBtn(text, data string, style td.ButtonStyle) td.InlineKeyboardButton {
	return td.InlineKeyboardButton{
		Text:  text,
		Type:  &td.InlineKeyboardButtonTypeCallback{Data: []byte(data)},
		Style: style,
	}
}

func panelKeyboard(rows ...btnRow) *td.ReplyMarkupInlineKeyboard {
	return &td.ReplyMarkupInlineKeyboard{Rows: rows}
}

func backRow() btnRow {
	return btnRow{panelBtn("⬅️ Back", "adminpanel_main", td.ButtonStyleDefault{})}
}

func panelState(on bool) string {
	if on {
		return "ON ✅"
	}
	return "OFF ❌"
}

func toggleStyle(on bool) td.ButtonStyle {
	if on {
		return td.ButtonStyleSuccess{}
	}
	return td.ButtonStyleDefault{}
}

func linkOrNotSet(link string) string {
	if link == "" {
		return "<i>not set</i>"
	}
	return html.EscapeString(link)
}

func setPending(userID int64, kind string) {
	pendingMu.Lock()
	defer pendingMu.Unlock()
	pendingInput[userID] = kind
}

func takePending(userID int64) string {
	pendingMu.Lock()
	defer pendingMu.Unlock()
	kind := pendingInput[userID]
	delete(pendingInput, userID)
	return kind
}

// ---------------------------------------------------------------------------
// Main panel
// ---------------------------------------------------------------------------

func panelText(c *td.Client) string {
	return "<b>👑 " + html.EscapeString(c.Me().FirstName) + " — Owner Panel</b>\n\n" +
		"Control everything with the buttons below.\n\n" +
		"<b>👥 Support group:</b> " + linkOrNotSet(config.SupportGroup) + "\n" +
		"<b>📢 Updates channel:</b> " + linkOrNotSet(config.SupportChannel) + "\n" +
		"<b>🎥 Video playback:</b> " + panelState(config.EnableVideoPlayback) + "\n" +
		"<b>⏱ Uptime:</b> <code>" + getFormattedDuration(time.Since(startTime)) + "</code>"
}

func panelMarkup() *td.ReplyMarkupInlineKeyboard {
	return panelKeyboard(
		btnRow{
			panelBtn("📋 Chats", "adminpanel_chats_0", td.ButtonStylePrimary{}),
			panelBtn("📊 Stats", "adminpanel_stats", td.ButtonStylePrimary{}),
		},
		btnRow{
			panelBtn("🎧 Active VCs", "adminpanel_vcs", td.ButtonStyleSuccess{}),
			panelBtn("🔗 Links", "adminpanel_links", td.ButtonStyleSuccess{}),
		},
		btnRow{
			panelBtn("📣 Broadcast", "adminpanel_broadcast", td.ButtonStyleDefault{}),
			panelBtn("⚙️ Bot Settings", "adminpanel_settings", td.ButtonStyleDefault{}),
		},
		btnRow{
			panelBtn("🤖 Assistants", "adminpanel_assist", td.ButtonStyleDefault{}),
		},
		btnRow{
			panelBtn("🔄 Refresh", "adminpanel_main", td.ButtonStylePrimary{}),
			panelBtn("✖️ Close", "adminpanel_close", td.ButtonStyleDanger{}),
		},
	)
}

func sendAdminPanel(c *td.Client, m *td.Message) error {
	_, err := m.ReplyText(c, panelText(c), &td.SendMessageOpts{
		ParseMode:   td.ParseModeHTML,
		ReplyMarkup: panelMarkup(),
	})
	return err
}

// ---------------------------------------------------------------------------
// Chats list and chat details
// ---------------------------------------------------------------------------

func chatInfo(c *td.Client, id int64) (title, kind string, ok bool) {
	chat, err := c.GetChat(id)
	if err != nil || chat == nil {
		return "", "", false
	}

	kind = "Group"
	if sg, isSg := chat.Type.(*td.ChatTypeSupergroup); isSg && sg.IsChannel {
		kind = "Channel"
	}
	return chat.Title, kind, true
}

func chatLink(c *td.Client, id int64) string {
	raw := strconv.FormatInt(id, 10)
	if !strings.HasPrefix(raw, "-100") {
		return ""
	}

	sgID, err := strconv.ParseInt(strings.TrimPrefix(raw, "-100"), 10, 64)
	if err != nil {
		return ""
	}

	sg, err := c.GetSupergroup(sgID)
	if err != nil || sg == nil || sg.Usernames == nil || sg.Usernames.EditableUsername == "" {
		return ""
	}
	return "https://t.me/" + sg.Usernames.EditableUsername
}

// buildChatsPage lists the chats stored in the database, chatsPerPage at a time.
func buildChatsPage(c *td.Client, page int) (string, *td.ReplyMarkupInlineKeyboard) {
	ids, err := db.Instance.GetAllChats()
	if err != nil {
		return "Failed to load chats: " + html.EscapeString(err.Error()), panelKeyboard(backRow())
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

	var numbers []td.InlineKeyboardButton
	for i, id := range ids[start:end] {
		n := start + i + 1
		title, kind, ok := chatInfo(c, id)
		if ok {
			icon := "👥"
			if kind == "Channel" {
				icon = "📢"
			}
			fmt.Fprintf(&sb, "%d. %s <b>%s</b>\n    <code>%d</code>\n", n, icon, html.EscapeString(title), id)
		} else {
			fmt.Fprintf(&sb, "%d. ⚠️ <i>unavailable</i>\n    <code>%d</code>\n", n, id)
		}
		numbers = append(numbers, panelBtn(strconv.Itoa(n), fmt.Sprintf("adminpanel_chat_%d_%d", id, page), td.ButtonStylePrimary{}))
	}

	if len(numbers) > 0 {
		sb.WriteString("\nTap a number to open that chat.")
	}

	var rows []btnRow
	for i := 0; i < len(numbers); i += 4 {
		rows = append(rows, numbers[i:min(i+4, len(numbers))])
	}

	var nav btnRow
	if page > 0 {
		nav = append(nav, panelBtn("◀️ Prev", fmt.Sprintf("adminpanel_chats_%d", page-1), td.ButtonStyleDefault{}))
	}
	if page < pages-1 {
		nav = append(nav, panelBtn("Next ▶️", fmt.Sprintf("adminpanel_chats_%d", page+1), td.ButtonStyleDefault{}))
	}
	if len(nav) > 0 {
		rows = append(rows, nav)
	}
	rows = append(rows, backRow())

	return sb.String(), panelKeyboard(rows...)
}

func buildChatDetail(c *td.Client, id int64, page int) (string, *td.ReplyMarkupInlineKeyboard) {
	list := btnRow{panelBtn("⬅️ Chats", fmt.Sprintf("adminpanel_chats_%d", page), td.ButtonStyleDefault{})}

	title, kind, ok := chatInfo(c, id)
	if !ok {
		text := fmt.Sprintf("<b>⚠️ Chat unavailable</b>\n\nThe bot can no longer reach <code>%d</code>. It may have been removed from the chat.", id)
		return text, panelKeyboard(
			btnRow{panelBtn("🗑 Remove from list", fmt.Sprintf("adminpanel_rm_%d_%d", id, page), td.ButtonStyleDanger{})},
			list,
		)
	}

	link := chatLink(c, id)
	if link == "" {
		link = "private (no public link)"
	} else {
		link = html.EscapeString(link)
	}

	text := fmt.Sprintf("<b>%s</b>\n\n<b>Type:</b> %s\n<b>ID:</b> <code>%d</code>\n<b>Link:</b> %s",
		html.EscapeString(title), kind, id, link)

	return text, panelKeyboard(
		btnRow{panelBtn("🚪 Leave chat", fmt.Sprintf("adminpanel_leaveask_%d_%d", id, page), td.ButtonStyleDanger{})},
		list,
	)
}

func parseChatCallback(data, prefix string) (int64, int) {
	parts := strings.Split(strings.TrimPrefix(data, prefix), "_")
	id, _ := strconv.ParseInt(parts[0], 10, 64)
	page := 0
	if len(parts) > 1 {
		page, _ = strconv.Atoi(parts[1])
	}
	return id, page
}

// ---------------------------------------------------------------------------
// Stats and active voice chats
// ---------------------------------------------------------------------------

func statsText() string {
	chats, _ := db.Instance.GetAllChats()

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	return fmt.Sprintf("<b>📊 Bot Stats</b>\n\n"+
		"<b>Uptime:</b> <code>%s</code>\n"+
		"<b>Chats stored:</b> <code>%d</code>\n"+
		"<b>Active voice chats:</b> <code>%d</code>\n"+
		"<b>Assistants:</b> <code>%d</code>\n"+
		"<b>Memory:</b> <code>%d MB</code>\n"+
		"<b>Goroutines:</b> <code>%d</code>\n"+
		"<b>Video playback:</b> %s\n"+
		"<b>Logger:</b> %s",
		getFormattedDuration(time.Since(startTime)),
		len(chats),
		len(cache.ChatCache.GetActiveChats()),
		len(config.SessionStrings),
		mem.Alloc/1024/1024,
		runtime.NumGoroutine(),
		panelState(config.EnableVideoPlayback),
		panelState(db.Instance.GetLoggerStatus()),
	)
}

func activeVCsText(c *td.Client) string {
	active := cache.ChatCache.GetActiveChats()
	if len(active) == 0 {
		return "<b>🎧 Active Voice Chats</b>\n\nNothing is playing right now."
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "<b>🎧 Active Voice Chats</b> — %d\n\n", len(active))
	for i, id := range active {
		if i >= 15 {
			fmt.Fprintf(&sb, "\n…and %d more", len(active)-i)
			break
		}

		title, _, ok := chatInfo(c, id)
		if !ok {
			title = strconv.FormatInt(id, 10)
		}

		playing := "—"
		if track := cache.ChatCache.GetPlayingTrack(id); track != nil {
			playing = track.Name
		}
		fmt.Fprintf(&sb, "%d. <b>%s</b>\n    🎵 %s · queue %d\n", i+1, html.EscapeString(title), html.EscapeString(playing), cache.ChatCache.GetQueueLength(id))
	}
	return sb.String()
}

// ---------------------------------------------------------------------------
// Support links
// ---------------------------------------------------------------------------

func linksText() string {
	return "<b>🔗 Support Links</b>\n\n" +
		"These appear as buttons on /start and the help menu.\n\n" +
		"<b>👥 Support group:</b> " + linkOrNotSet(config.SupportGroup) + "\n" +
		"<b>📢 Updates channel:</b> " + linkOrNotSet(config.SupportChannel)
}

func linksMarkup() *td.ReplyMarkupInlineKeyboard {
	return panelKeyboard(
		btnRow{
			panelBtn("✏️ Set Group", "adminpanel_setgroup", td.ButtonStyleSuccess{}),
			panelBtn("🗑 Remove Group", "adminpanel_rmgroup", td.ButtonStyleDanger{}),
		},
		btnRow{
			panelBtn("✏️ Set Channel", "adminpanel_setchannel", td.ButtonStyleSuccess{}),
			panelBtn("🗑 Remove Channel", "adminpanel_rmchannel", td.ButtonStyleDanger{}),
		},
		backRow(),
	)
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

// saveSupportLink persists a support link (kind is "group" or "channel") and applies it immediately.
func saveSupportLink(kind, value string) error {
	key, target := db.SettingSupportGroup, &config.SupportGroup
	if kind == "channel" {
		key, target = db.SettingSupportChannel, &config.SupportChannel
	}

	if err := db.Instance.SetBotSetting(key, value); err != nil {
		return err
	}
	*target = value
	return nil
}

func linkKindLabel(kind string) string {
	if kind == "channel" {
		return "Updates channel"
	}
	return "Support group"
}

// handleOwnerInput captures the owner's next private message after a "Set …" button was
// pressed. It reports whether the message was consumed.
func handleOwnerInput(c *td.Client, m *td.Message) bool {
	if !m.IsPrivate() || !isBotOwner(m.SenderID()) {
		return false
	}

	text := strings.TrimSpace(m.Text())
	if text == "" {
		return false
	}

	userID := m.SenderID()
	if strings.HasPrefix(text, "/") {
		if strings.EqualFold(strings.Fields(text)[0], "/cancel") && takePending(userID) != "" {
			_, _ = m.ReplyText(c, "Cancelled.", &td.SendMessageOpts{ReplyMarkup: linksMarkup()})
			return true
		}
		return false
	}

	kind := takePending(userID)
	if kind == "" {
		return false
	}

	link, err := normalizeSupportLink(text)
	if err != nil {
		setPending(userID, kind)
		_, _ = m.ReplyText(c, err.Error()+"\nTry again, or send /cancel.", nil)
		return true
	}

	if err := saveSupportLink(kind, link); err != nil {
		_, _ = m.ReplyText(c, "Failed to save: "+html.EscapeString(err.Error()), nil)
		return true
	}

	_, _ = m.ReplyText(c, "✅ "+linkKindLabel(kind)+" updated:\n"+html.EscapeString(link), &td.SendMessageOpts{
		ParseMode:   td.ParseModeHTML,
		ReplyMarkup: linksMarkup(),
	})
	return true
}

// ---------------------------------------------------------------------------
// Bot settings and assistants
// ---------------------------------------------------------------------------

func botSettingsText() string {
	return "<b>⚙️ Bot Settings</b>\n\n" +
		"<b>📝 Logger:</b> " + panelState(db.Instance.GetLoggerStatus()) + "\n" +
		"<b>🎥 Video playback:</b> " + panelState(config.EnableVideoPlayback) + "\n\n" +
		"Logger sends play logs to the log channel. Video playback allows /vplay for everyone."
}

func botSettingsMarkup() *td.ReplyMarkupInlineKeyboard {
	return panelKeyboard(
		btnRow{panelBtn("📝 Logger: "+panelState(db.Instance.GetLoggerStatus()), "adminpanel_tglogger", toggleStyle(db.Instance.GetLoggerStatus()))},
		btnRow{panelBtn("🎥 Video playback: "+panelState(config.EnableVideoPlayback), "adminpanel_tgvplay", toggleStyle(config.EnableVideoPlayback))},
		backRow(),
	)
}

func assistantsText() string {
	return fmt.Sprintf("<b>🤖 Assistants</b>\n\n<b>Configured accounts:</b> <code>%d</code>\n\n"+
		"<b>Clear assignments</b> removes the saved assistant from every chat.\n"+
		"<b>Leave all chats</b> makes every assistant leave every group.", len(config.SessionStrings))
}

func assistantsMarkup() *td.ReplyMarkupInlineKeyboard {
	return panelKeyboard(
		btnRow{
			panelBtn("🧹 Clear assignments", "adminpanel_askclear", td.ButtonStylePrimary{}),
			panelBtn("🚪 Leave all chats", "adminpanel_askleave", td.ButtonStyleDanger{}),
		},
		backRow(),
	)
}

func confirmMarkup(yesData string) *td.ReplyMarkupInlineKeyboard {
	return panelKeyboard(btnRow{
		panelBtn("✅ Yes, do it", yesData, td.ButtonStyleDanger{}),
		panelBtn("❌ Cancel", "adminpanel_assist", td.ButtonStyleDefault{}),
	})
}

// ---------------------------------------------------------------------------
// Callback handler
// ---------------------------------------------------------------------------

func adminPanelCallbackHandler(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	if !cb.IsPrivate() || !isBotOwner(cb.SenderUserId) {
		return cb.Answer(c, "Not authorized.", &td.CallbackAnswerOpts{ShowAlert: true})
	}

	answer := func(text string, alert bool) {
		_ = cb.Answer(c, text, &td.CallbackAnswerOpts{ShowAlert: alert})
	}
	show := func(text string, markup *td.ReplyMarkupInlineKeyboard) {
		_, _ = cb.EditMessageText(c, text, &td.EditMessageTextOpts{
			ParseMode:   td.ParseModeHTML,
			ReplyMarkup: markup,
		})
	}

	data := cb.DataString()
	userID := cb.SenderUserId

	switch {
	case data == "adminpanel_main" || data == "adminpanel_refresh":
		takePending(userID)
		answer("", false)
		show(panelText(c), panelMarkup())

	case data == "adminpanel_close":
		takePending(userID)
		answer("Closed.", false)
		_, _ = cb.EditMessageText(c, "Owner panel closed. Send /panel to open it again.", nil)

	case strings.HasPrefix(data, "adminpanel_chats_"):
		page, _ := strconv.Atoi(strings.TrimPrefix(data, "adminpanel_chats_"))
		answer("Loading chats...", false)
		text, markup := buildChatsPage(c, page)
		show(text, markup)

	case strings.HasPrefix(data, "adminpanel_chat_"):
		id, page := parseChatCallback(data, "adminpanel_chat_")
		answer("", false)
		text, markup := buildChatDetail(c, id, page)
		show(text, markup)

	case strings.HasPrefix(data, "adminpanel_leaveask_"):
		id, page := parseChatCallback(data, "adminpanel_leaveask_")
		title, _, _ := chatInfo(c, id)
		answer("", false)
		show(fmt.Sprintf("<b>🚪 Leave this chat?</b>\n\n<b>%s</b>\n<code>%d</code>", html.EscapeString(title), id),
			panelKeyboard(btnRow{
				panelBtn("✅ Yes, leave", fmt.Sprintf("adminpanel_leave_%d_%d", id, page), td.ButtonStyleDanger{}),
				panelBtn("❌ Cancel", fmt.Sprintf("adminpanel_chat_%d_%d", id, page), td.ButtonStyleDefault{}),
			}))

	case strings.HasPrefix(data, "adminpanel_leave_"):
		id, page := parseChatCallback(data, "adminpanel_leave_")
		if err := c.LeaveChat(id); err != nil {
			answer("Failed to leave: "+err.Error(), true)
			return nil
		}
		cache.ChatCache.ClearChat(id)
		_ = db.Instance.RemoveChat(id)
		answer("Left the chat.", false)
		text, markup := buildChatsPage(c, page)
		show(text, markup)

	case strings.HasPrefix(data, "adminpanel_rm_"):
		id, page := parseChatCallback(data, "adminpanel_rm_")
		_ = db.Instance.RemoveChat(id)
		answer("Removed from the list.", false)
		text, markup := buildChatsPage(c, page)
		show(text, markup)

	case data == "adminpanel_stats":
		answer("", false)
		show(statsText(), panelKeyboard(
			btnRow{panelBtn("🔄 Refresh", "adminpanel_stats", td.ButtonStylePrimary{})},
			backRow(),
		))

	case data == "adminpanel_vcs":
		answer("", false)
		show(activeVCsText(c), panelKeyboard(
			btnRow{panelBtn("🔄 Refresh", "adminpanel_vcs", td.ButtonStylePrimary{})},
			backRow(),
		))

	case data == "adminpanel_links" || data == "adminpanel_cancel_input":
		takePending(userID)
		answer("", false)
		show(linksText(), linksMarkup())

	case data == "adminpanel_setgroup" || data == "adminpanel_setchannel":
		kind := "group"
		if data == "adminpanel_setchannel" {
			kind = "channel"
		}
		setPending(userID, kind)
		answer("", false)
		show("<b>✏️ Set "+linkKindLabel(kind)+"</b>\n\nSend the new link now — a t.me link or @username.\nSend /cancel to abort.",
			panelKeyboard(btnRow{panelBtn("❌ Cancel", "adminpanel_cancel_input", td.ButtonStyleDanger{})}))

	case data == "adminpanel_rmgroup" || data == "adminpanel_rmchannel":
		kind := "group"
		if data == "adminpanel_rmchannel" {
			kind = "channel"
		}
		if err := saveSupportLink(kind, ""); err != nil {
			answer("Failed to save: "+err.Error(), true)
			return nil
		}
		answer(linkKindLabel(kind)+" removed.", false)
		show(linksText(), linksMarkup())

	case data == "adminpanel_settings":
		answer("", false)
		show(botSettingsText(), botSettingsMarkup())

	case data == "adminpanel_tglogger":
		if config.LoggerId == 0 {
			answer("Set LOGGER_ID first.", true)
			return nil
		}
		if err := db.Instance.SetLoggerStatus(!db.Instance.GetLoggerStatus()); err != nil {
			answer("Failed to save: "+err.Error(), true)
			return nil
		}
		answer("Logger "+panelState(db.Instance.GetLoggerStatus()), false)
		show(botSettingsText(), botSettingsMarkup())

	case data == "adminpanel_tgvplay":
		enable := !config.EnableVideoPlayback
		value := "0"
		if enable {
			value = "1"
		}
		if err := db.Instance.SetBotSetting(db.SettingVideoPlayback, value); err != nil {
			answer("Failed to save: "+err.Error(), true)
			return nil
		}
		config.EnableVideoPlayback = enable
		answer("Video playback "+panelState(enable), false)
		show(botSettingsText(), botSettingsMarkup())

	case data == "adminpanel_assist":
		answer("", false)
		show(assistantsText(), assistantsMarkup())

	case data == "adminpanel_askclear":
		answer("", false)
		show("<b>🧹 Clear assistant assignments?</b>\n\nEvery chat will pick an assistant again on its next play.", confirmMarkup("adminpanel_doclear"))

	case data == "adminpanel_askleave":
		answer("", false)
		show("<b>🚪 Leave all chats?</b>\n\nEvery assistant account will leave every group it is in.", confirmMarkup("adminpanel_doleave"))

	case data == "adminpanel_doclear":
		done, err := db.Instance.ClearAllAssistants()
		if err != nil {
			answer("Failed: "+err.Error(), true)
			return nil
		}
		answer(fmt.Sprintf("Cleared %v chats.", done), true)
		show(assistantsText(), assistantsMarkup())

	case data == "adminpanel_doleave":
		answer("Working...", false)
		left, err := calls.Calls.LeaveAll()
		if err != nil {
			show("<b>Failed to leave all chats</b>\n\n"+html.EscapeString(err.Error()), panelKeyboard(backRow()))
			return nil
		}
		show(fmt.Sprintf("<b>✅ Done</b>\n\nAssistants left %v chats.", left), panelKeyboard(backRow()))

	case data == "adminpanel_broadcast":
		answer("", false)
		show("<b>📣 Broadcast</b>\n\nSend the message you want to broadcast, then reply to it with <code>/broadcast</code>.\nUse <code>/stop_broadcast</code> to cancel a running broadcast.", panelKeyboard(backRow()))

	default:
		answer("Unknown panel action.", false)
	}

	return nil
}

// ---------------------------------------------------------------------------
// Commands
// ---------------------------------------------------------------------------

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

func setSupportLink(c *td.Client, m *td.Message, cmd, kind string) error {
	if !isBotOwner(m.SenderID()) {
		return td.EndGroups
	}

	arg := strings.TrimSpace(Args(m))
	if arg == "" {
		current := config.SupportGroup
		if kind == "channel" {
			current = config.SupportChannel
		}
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

	if err := saveSupportLink(kind, value); err != nil {
		_, _ = m.ReplyText(c, "Failed to save: "+html.EscapeString(err.Error()), nil)
		return td.EndGroups
	}

	if value == "" {
		_, _ = m.ReplyText(c, linkKindLabel(kind)+" removed.", nil)
	} else {
		_, _ = m.ReplyText(c, linkKindLabel(kind)+" set to "+html.EscapeString(value), nil)
	}
	return td.EndGroups
}

func setGroupHandler(c *td.Client, m *td.Message) error {
	return setSupportLink(c, m, "setgroup", "group")
}

func setChannelHandler(c *td.Client, m *td.Message) error {
	return setSupportLink(c, m, "setchannel", "channel")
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
