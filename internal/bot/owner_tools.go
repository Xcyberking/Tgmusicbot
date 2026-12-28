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
	return btnRow{panelBtn("⬅ "+utils.SC("Back"), "adminpanel_main", td.ButtonStyleDefault{})}
}

func panelState(on bool) string {
	if on {
		return utils.SC("ON") + " ✅"
	}
	return utils.SC("OFF") + " ❌"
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
	fjState := panelState(forceJoinChatID() != 0)
	return "╭─────────────────────────╮\n" +
		"│ 👑 <b>" + utils.SC(c.Me().FirstName+" — Owner Panel") + "</b>\n" +
		"╰─────────────────────────╯\n\n" +
		"<blockquote>" + utils.SC("Control every bot setting, chats, links & force-join from below.") + "\n\n" +
		"◈ <b>" + utils.SC("Support Group") + ":</b> " + linkOrNotSet(config.SupportGroup) + "\n" +
		"◈ <b>" + utils.SC("Updates Channel") + ":</b> " + linkOrNotSet(config.SupportChannel) + "\n" +
		"◈ <b>" + utils.SC("Force Join") + ":</b> " + fjState + "\n" +
		"◈ <b>" + utils.SC("Video Playback") + ":</b> " + panelState(config.EnableVideoPlayback) + "\n" +
		"◈ <b>" + utils.SC("Uptime") + ":</b> <code>" + getFormattedDuration(time.Since(startTime)) + "</code></blockquote>"
}

func panelMarkup() *td.ReplyMarkupInlineKeyboard {
	return panelKeyboard(
		btnRow{
			panelBtn("📋 "+utils.SC("Chats"), "adminpanel_chats_0", td.ButtonStylePrimary{}),
			panelBtn("📊 "+utils.SC("Stats"), "adminpanel_stats", td.ButtonStylePrimary{}),
		},
		btnRow{
			panelBtn("🎧 "+utils.SC("Active VCs"), "adminpanel_vcs", td.ButtonStyleSuccess{}),
			panelBtn("🔗 "+utils.SC("Links"), "adminpanel_links", td.ButtonStyleSuccess{}),
		},
		btnRow{
			panelBtn("📣 "+utils.SC("Broadcast"), "adminpanel_broadcast", td.ButtonStyleDefault{}),
			panelBtn("⚙️ "+utils.SC("Settings"), "adminpanel_settings", td.ButtonStyleDefault{}),
		},
		btnRow{
			panelBtn("🔒 "+utils.SC("Force Join"), "adminpanel_fj", td.ButtonStyleDanger{}),
			panelBtn("🤖 "+utils.SC("Assistants"), "adminpanel_assist", td.ButtonStyleDefault{}),
		},
		btnRow{
			panelBtn("🔄 "+utils.SC("Refresh"), "adminpanel_main", td.ButtonStylePrimary{}),
			panelBtn("✖ "+utils.SC("Close"), "adminpanel_close", td.ButtonStyleDanger{}),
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

	groups, channels := 0, 0
	if total > 0 && total <= 300 {
		for _, id := range ids {
			if _, kind, ok := chatInfo(c, id); ok {
				if kind == "Channel" {
					channels++
				} else {
					groups++
				}
			}
		}
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "╭─────────────────────────╮\n│ 📋 <b>%s</b> — %d\n╰─────────────────────────╯\n👥 %s: %d  ·  📢 %s: %d\n%s %d/%d\n\n", utils.SC("Chats"), total, utils.SC("Groups"), groups, utils.SC("Channels"), channels, utils.SC("Page"), page+1, pages)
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

	return fmt.Sprintf("╭─────────────────────────╮\n"+
		"│ 📊 <b>%s</b>\n"+
		"╰─────────────────────────╯\n\n"+
		"<blockquote>◈ <b>%s:</b> <code>%s</code>\n"+
		"◈ <b>%s:</b> <code>%d</code>\n"+
		"◈ <b>%s:</b> <code>%d</code>\n"+
		"◈ <b>%s:</b> <code>%d</code>\n"+
		"◈ <b>%s:</b> <code>%d MB</code>\n"+
		"◈ <b>%s:</b> <code>%d</code>\n"+
		"◈ <b>%s:</b> %s\n"+
		"◈ <b>%s:</b> %s\n"+
		"◈ <b>%s:</b> %s</blockquote>",
		utils.SC("Bot Stats"),
		utils.SC("Uptime"), getFormattedDuration(time.Since(startTime)),
		utils.SC("Chats Stored"), len(chats),
		utils.SC("Active Voice Chats"), len(cache.ChatCache.GetActiveChats()),
		utils.SC("Assistants"), len(config.SessionStrings),
		utils.SC("Memory"), mem.Alloc/1024/1024,
		utils.SC("Goroutines"), runtime.NumGoroutine(),
		utils.SC("Video Playback"), panelState(config.EnableVideoPlayback),
		utils.SC("Force Join"), panelState(forceJoinChatID() != 0),
		utils.SC("Logger"), panelState(db.Instance.GetLoggerStatus()),
	)
}

func activeVCsText(c *td.Client) string {
	active := cache.ChatCache.GetActiveChats()
	if len(active) == 0 {
		return "<b>🎧 " + utils.SC("Active Voice Chats") + "</b>\n\n<blockquote>" + utils.SC("Nothing is playing right now.") + "</blockquote>"
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "<b>🎧 %s</b> — <code>%d</code>\n\n", utils.SC("Active Voice Chats"), len(active))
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
	return "╭─────────────────────────╮\n" +
		"│ 🔗 <b>" + utils.SC("Support Links") + "</b>\n" +
		"╰─────────────────────────╯\n\n" +
		"<blockquote>" + utils.SC("Shown as buttons on /start & help menus.") + "\n\n" +
		"◈ <b>" + utils.SC("Support Group") + ":</b> " + linkOrNotSet(config.SupportGroup) + "\n" +
		"◈ <b>" + utils.SC("Updates Channel") + ":</b> " + linkOrNotSet(config.SupportChannel) + "</blockquote>"
}

func linksMarkup() *td.ReplyMarkupInlineKeyboard {
	return panelKeyboard(
		btnRow{
			panelBtn("✏️ "+utils.SC("Set Group"), "adminpanel_setgroup", td.ButtonStyleSuccess{}),
			panelBtn("🗑 "+utils.SC("Remove Group"), "adminpanel_rmgroup", td.ButtonStyleDanger{}),
		},
		btnRow{
			panelBtn("✏️ "+utils.SC("Set Channel"), "adminpanel_setchannel", td.ButtonStyleSuccess{}),
			panelBtn("🗑 "+utils.SC("Remove Channel"), "adminpanel_rmchannel", td.ButtonStyleDanger{}),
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

	if kind == "forcejoin" {
		return saveForceJoinFromInput(c, m, userID, text)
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

// trimTelegramLinkPrefix strips protocol and t.me host parts from a Telegram link.
func trimTelegramLinkPrefix(raw string) string {
	s := strings.TrimSpace(raw)
	for _, p := range []string{"https://", "http://"} {
		if len(s) > len(p) && strings.EqualFold(s[:len(p)], p) {
			s = s[len(p):]
			break
		}
	}
	for _, p := range []string{"www.t.me/", "www.telegram.me/", "t.me/", "telegram.me/"} {
		if len(s) > len(p) && strings.EqualFold(s[:len(p)], p) {
			s = s[len(p):]
			break
		}
	}
	return s
}

// hasPrefixFold reports whether s starts with prefix, ignoring case.
func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// forceJoinRetry asks the owner to send the link again.
func forceJoinRetry(c *td.Client, m *td.Message, userID int64, msg string) bool {
	setPending(userID, "forcejoin")
	_, _ = m.ReplyText(c, msg+"\nTry again, or send /cancel.", nil)
	return true
}

// saveForceJoinFromInput resolves the owner's public or private group/channel link,
// username or numeric ID and stores it.
func saveForceJoinFromInput(c *td.Client, m *td.Message, userID int64, text string) bool {
	raw := strings.TrimSpace(text)
	path := trimTelegramLinkPrefix(raw)

	var chatID int64
	link := ""

	switch {
	case strings.HasPrefix(path, "+"), hasPrefixFold(path, "joinchat/"):
		// Private invite link: t.me/+hash or t.me/joinchat/hash
		if strings.HasPrefix(path, "+") {
			link = "https://t.me/" + path
		} else {
			link = "https://t.me/+" + path[len("joinchat/"):]
		}
		info, err := c.CheckChatInviteLink(link)
		if err != nil || info == nil || info.ChatId == 0 {
			return forceJoinRetry(c, m, userID, "Could not read that private invite link. Add the bot to that group/channel (as admin) first, then send the link again.")
		}
		chatID = info.ChatId

	case hasPrefixFold(path, "c/"):
		// Private message link: t.me/c/<internal id>/<message id>
		parts := strings.Split(path, "/")
		if len(parts) < 2 {
			return forceJoinRetry(c, m, userID, "That link is not valid. Send a group/channel link or ID.")
		}
		internal, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || internal <= 0 {
			return forceJoinRetry(c, m, userID, "That link is not valid. Send a group/channel link or ID.")
		}
		chatID = -1000000000000 - internal
		if chat, cErr := c.GetChat(chatID); cErr != nil || chat == nil || chat.Id == 0 {
			return forceJoinRetry(c, m, userID, "Could not find that chat. Add the bot to it (as admin) first.")
		}

	default:
		username := strings.TrimPrefix(path, "@")
		if id, err := strconv.ParseInt(username, 10, 64); err == nil && id != 0 {
			chatID = id
			if chat, cErr := c.GetChat(chatID); cErr == nil && chat != nil {
				if sg, ok := chat.Type.(*td.ChatTypeSupergroup); ok {
					if full, sErr := c.GetSupergroup(sg.SupergroupId); sErr == nil && full != nil && full.Usernames != nil && full.Usernames.EditableUsername != "" {
						link = "https://t.me/" + full.Usernames.EditableUsername
					}
				}
			}
		} else {
			chat, err := c.SearchPublicChat(username)
			if err != nil || chat == nil || chat.Id == 0 {
				return forceJoinRetry(c, m, userID, "Could not find that chat. Send a public link (@username or t.me/username), a private invite link (t.me/+...) or the chat ID.")
			}
			chatID = chat.Id
			link = "https://t.me/" + username
		}
	}

	if chatID > 0 {
		return forceJoinRetry(c, m, userID, "That is a user, not a channel or group. Send a group/channel link or ID.")
	}

	// Make sure the bot can actually see the chat and check members.
	if chat, err := c.GetChat(chatID); err != nil || chat == nil || chat.Id == 0 {
		return forceJoinRetry(c, m, userID, "The bot cannot access that chat. Add the bot to the group/channel as admin, then try again.")
	}

	if link == "" {
		// No public username and no link was sent: create an invite link so users have a Join button.
		if inv, err := c.CreateChatInviteLink(chatID, &td.CreateChatInviteLinkOpts{Name: "Force Join"}); err == nil && inv != nil && inv.InviteLink != "" {
			link = inv.InviteLink
		}
	}
	if link == "" {
		return forceJoinRetry(c, m, userID, "Could not create an invite link for this chat. Make the bot an admin with invite permission, or send the chat's invite link.")
	}

	if err := saveForceJoin(chatID, link); err != nil {
		_, _ = m.ReplyText(c, "Failed to save: "+html.EscapeString(err.Error()), nil)
		return true
	}

	title := ""
	if chat, err := c.GetChat(chatID); err == nil && chat != nil {
		title = chat.Title
	}
	msg := "✅ Force join enabled for:\n" + html.EscapeString(link)
	if title != "" {
		msg = "✅ Force join enabled for <b>" + html.EscapeString(title) + "</b>:\n" + html.EscapeString(link)
	}
	_, _ = m.ReplyText(c, msg, &td.SendMessageOpts{
		ParseMode:   td.ParseModeHTML,
		ReplyMarkup: forceJoinMarkup(),
	})
	return true
}

// ---------------------------------------------------------------------------
// Bot settings and assistants
// ---------------------------------------------------------------------------

func forceJoinText(c *td.Client) string {
	chatID := forceJoinChatID()
	if chatID == 0 {
		return "╭─────────────────────────╮\n" +
			"│ 🔒 <b>" + utils.SC("Force Join Protection") + "</b>\n" +
			"╰─────────────────────────╯\n\n" +
			"<blockquote>◈ <b>" + utils.SC("Status") + ":</b> " + panelState(false) + "\n\n" +
			utils.SC("When enabled, everyone except the Bot Owner (OWNER_ID) must join the selected channel/group before playing or controlling music.") + "\n\n" +
			"◈ " + utils.SC("Tap Set Channel or send /forcejoin with:") + "\n" +
			"  • <code>@username</code> / <code>t.me/username</code>\n" +
			"  • <code>t.me/+hash</code> / <code>t.me/joinchat/hash</code>\n" +
			"  • <code>-1001234567890</code></blockquote>\n\n" +
			"<i>⚠️ " + utils.SC("For private chats, add the bot as admin first.") + "</i>"
	}

	title := forceJoinTitle(c)
	if title == "" {
		title = strconv.FormatInt(chatID, 10)
	}
	link := forceJoinLink()
	if link == "" {
		link = "<i>not set</i>"
	} else {
		link = html.EscapeString(link)
	}

	return fmt.Sprintf(
		"╭─────────────────────────╮\n"+
			"│ 🔒 <b>%s</b>\n"+
			"╰─────────────────────────╯\n\n"+
			"<blockquote>◈ <b>%s:</b> %s\n"+
			"◈ <b>%s:</b> %s\n"+
			"◈ <b>%s:</b> <code>%d</code>\n"+
			"◈ <b>%s:</b> %s\n"+
			"◈ <b>%s:</b> %s</blockquote>\n\n"+
			"<i>⚡ %s</i>",
		utils.SC("Force Join Protection"),
		utils.SC("Status"), panelState(true),
		utils.SC("Channel"), html.EscapeString(title),
		utils.SC("Chat ID"), chatID,
		utils.SC("Invite Link"), link,
		utils.SC("Bypass"), utils.SC("Bot Owner Only (OWNER_ID)"),
		utils.SC("All other users must join before playing music."),
	)
}

func forceJoinMarkup() *td.ReplyMarkupInlineKeyboard {
	rows := []btnRow{}
	if forceJoinChatID() == 0 {
		rows = append(rows, btnRow{
			panelBtn("📢 "+utils.SC("Set Channel"), "adminpanel_fjset", td.ButtonStyleSuccess{}),
		})
	} else {
		rows = append(rows, btnRow{
			panelBtn("🔄 "+utils.SC("Change Channel"), "adminpanel_fjset", td.ButtonStylePrimary{}),
			panelBtn("🗑 "+utils.SC("Disable"), "adminpanel_fjclear", td.ButtonStyleDanger{}),
		})
	}
	rows = append(rows, backRow())
	return panelKeyboard(rows...)
}

func botSettingsText() string {
	return "╭─────────────────────────╮\n" +
		"│ ⚙️ <b>" + utils.SC("Bot Settings") + "</b>\n" +
		"╰─────────────────────────╯\n\n" +
		"<blockquote>◈ <b>" + utils.SC("Logger") + ":</b> " + panelState(db.Instance.GetLoggerStatus()) + "\n" +
		"◈ <b>" + utils.SC("Video Playback") + ":</b> " + panelState(config.EnableVideoPlayback) + "\n\n" +
		utils.SC("Logger sends play logs to LOGGER_ID. Video playback enables /vplay for everyone.") + "</blockquote>"
}

func botSettingsMarkup() *td.ReplyMarkupInlineKeyboard {
	return panelKeyboard(
		btnRow{panelBtn("📝 "+utils.SC("Logger")+": "+panelState(db.Instance.GetLoggerStatus()), "adminpanel_tglogger", toggleStyle(db.Instance.GetLoggerStatus()))},
		btnRow{panelBtn("🎥 "+utils.SC("Video Playback")+": "+panelState(config.EnableVideoPlayback), "adminpanel_tgvplay", toggleStyle(config.EnableVideoPlayback))},
		backRow(),
	)
}

func assistantsText() string {
	return fmt.Sprintf("╭─────────────────────────╮\n"+
		"│ 🤖 <b>%s</b>\n"+
		"╰─────────────────────────╯\n\n"+
		"<blockquote>◈ <b>%s:</b> <code>%d</code>\n\n"+
		"◈ <b>%s</b> — %s\n"+
		"◈ <b>%s</b> — %s</blockquote>",
		utils.SC("Assistants"),
		utils.SC("Configured Accounts"), len(config.SessionStrings),
		utils.SC("Clear Assignments"), utils.SC("removes saved assistant from every chat."),
		utils.SC("Leave All Chats"), utils.SC("disconnects every assistant from all groups."))
}

func assistantsMarkup() *td.ReplyMarkupInlineKeyboard {
	return panelKeyboard(
		btnRow{
			panelBtn("🧹 "+utils.SC("Clear Assignments"), "adminpanel_askclear", td.ButtonStylePrimary{}),
			panelBtn("🚪 "+utils.SC("Leave All"), "adminpanel_askleave", td.ButtonStyleDanger{}),
		},
		backRow(),
	)
}

func confirmMarkup(yesData string) *td.ReplyMarkupInlineKeyboard {
	return panelKeyboard(btnRow{
		panelBtn("✅ "+utils.SC("Confirm"), yesData, td.ButtonStyleDanger{}),
		panelBtn("❌ "+utils.SC("Cancel"), "adminpanel_assist", td.ButtonStyleDefault{}),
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

	case data == "adminpanel_fj":
		takePending(userID)
		answer("", false)
		show(forceJoinText(c), forceJoinMarkup())

	case data == "adminpanel_fjset":
		setPending(userID, "forcejoin")
		answer("", false)
		show("<b>📢 Set Force Join Group / Channel</b>\n\nSend any of these:\n• Public link — <code>@username</code> or <code>t.me/username</code>\n• Private invite link — <code>t.me/+...</code> or <code>t.me/joinchat/...</code>\n• Chat ID — <code>-1001234567890</code>\n\nPrivate chats: add the bot to that group/channel as admin first.\n\nSend /cancel to abort.",
			panelKeyboard(btnRow{panelBtn("❌ Cancel", "adminpanel_fj", td.ButtonStyleDanger{})}))

	case data == "adminpanel_fjclear":
		if err := removeForceJoin(); err != nil {
			answer("Failed to save: "+err.Error(), true)
			return nil
		}
		answer("Force join disabled.", false)
		show(forceJoinText(c), forceJoinMarkup())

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

// forceJoinCmdHandler handles /forcejoin [link|@username|chatID|off] for the bot owner.
func forceJoinCmdHandler(c *td.Client, m *td.Message) error {
	if !isBotOwner(m.SenderID()) {
		return td.EndGroups
	}
	if !m.IsPrivate() {
		_, _ = m.ReplyText(c, "🔒 "+utils.SC("Use /forcejoin in my private chat."), nil)
		return td.EndGroups
	}

	arg := strings.TrimSpace(Args(m))
	if arg == "" {
		_, err := m.ReplyText(c, forceJoinText(c), &td.SendMessageOpts{
			ParseMode:             td.ParseModeHTML,
			ReplyMarkup:           forceJoinMarkup(),
			DisableWebPagePreview: true,
		})
		return err
	}

	switch strings.ToLower(arg) {
	case "off", "none", "clear", "disable", "remove":
		if err := removeForceJoin(); err != nil {
			_, _ = m.ReplyText(c, "Failed to disable: "+html.EscapeString(err.Error()), nil)
			return td.EndGroups
		}
		_, _ = m.ReplyText(c, "✅ "+utils.SC("Force Join disabled."), &td.SendMessageOpts{
			ParseMode:   td.ParseModeHTML,
			ReplyMarkup: forceJoinMarkup(),
		})
		return td.EndGroups
	}

	saveForceJoinFromInput(c, m, m.SenderID(), arg)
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
