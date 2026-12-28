/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/Xcyberking/Tgmusicbot
 */

package bot

import (
	"ashokshau/tgmusic/internal/config"
	"ashokshau/tgmusic/internal/db"
	"ashokshau/tgmusic/internal/utils"
	"fmt"
	"html"
	"strconv"
	"strings"
	"sync"
	"time"

	td "github.com/AshokShau/gotdbot"
)

const (
	settingForceJoin     = "force_join"
	settingForceJoinLink = "force_join_link"

	forceJoinCacheTTL   = 2 * time.Minute
	forceJoinNoticeWait = 8 * time.Second
)

type noticeKey struct {
	chatID int64
	userID int64
}

var (
	forceJoinMu      sync.RWMutex
	forceJoinMembers = make(map[int64]time.Time)
	forceJoinNotice  = make(map[noticeKey]time.Time)
)

func forceJoinChatID() int64 {
	v, ok := db.Instance.GetBotSetting(settingForceJoin)
	if ok {
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return 0
		}
		if id, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
			return id
		}
		return 0
	}

	// Fallback to optional env var when the owner has not overridden via /panel or /forcejoin.
	if env := strings.TrimSpace(config.ForceJoinChannel); env != "" {
		if id, err := strconv.ParseInt(env, 10, 64); err == nil && id < 0 {
			return id
		}
	}
	return 0
}

func resolveEnvForceJoin(c *td.Client) int64 {
	if id := forceJoinChatID(); id != 0 {
		return id
	}
	if _, ok := db.Instance.GetBotSetting(settingForceJoin); ok {
		return 0
	}

	env := strings.TrimSpace(config.ForceJoinChannel)
	if env == "" {
		return 0
	}
	if id, err := strconv.ParseInt(env, 10, 64); err == nil && id < 0 {
		return id
	}

	username := strings.TrimPrefix(trimTelegramLinkPrefix(env), "@")
	if username == "" {
		return 0
	}
	chat, err := c.SearchPublicChat(username)
	if err != nil || chat == nil || chat.Id >= 0 {
		c.Logger.Warn("failed to resolve FORCE_JOIN_CHANNEL env", "value", env, "error", err)
		return 0
	}

	link := strings.TrimSpace(config.ForceJoinLink)
	if link == "" {
		link = "https://t.me/" + username
	}
	_ = saveForceJoin(chat.Id, link)
	return chat.Id
}

func forceJoinLink() string {
	v, ok := db.Instance.GetBotSetting(settingForceJoinLink)
	if ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	if envLink := strings.TrimSpace(config.ForceJoinLink); envLink != "" {
		return envLink
	}
	env := strings.TrimSpace(config.ForceJoinChannel)
	if env != "" {
		path := trimTelegramLinkPrefix(env)
		if strings.HasPrefix(path, "+") || hasPrefixFold(path, "joinchat/") {
			if strings.HasPrefix(path, "+") {
				return "https://t.me/" + path
			}
			return "https://t.me/+" + path[len("joinchat/"):]
		}
		if username := strings.TrimPrefix(path, "@"); username != "" {
			if _, err := strconv.ParseInt(username, 10, 64); err != nil {
				return "https://t.me/" + username
			}
		}
	}
	return ""
}

// removeForceJoin clears the force-join requirement.
func removeForceJoin() error {
	if err := db.Instance.SetBotSetting(settingForceJoin, ""); err != nil {
		return err
	}
	if err := db.Instance.SetBotSetting(settingForceJoinLink, ""); err != nil {
		return err
	}
	clearForceJoinCaches()
	return nil
}

// saveForceJoin stores the channel/group users must join before playing music.
func saveForceJoin(chatID int64, link string) error {
	if err := db.Instance.SetBotSetting(settingForceJoin, strconv.FormatInt(chatID, 10)); err != nil {
		return err
	}
	if err := db.Instance.SetBotSetting(settingForceJoinLink, link); err != nil {
		return err
	}
	clearForceJoinCaches()
	return nil
}

func clearForceJoinCaches() {
	forceJoinMu.Lock()
	forceJoinMembers = make(map[int64]time.Time)
	forceJoinNotice = make(map[noticeKey]time.Time)
	forceJoinMu.Unlock()
}

func forceJoinMemberCached(userID int64) (bool, bool) {
	forceJoinMu.RLock()
	defer forceJoinMu.RUnlock()
	exp, ok := forceJoinMembers[userID]
	if !ok || time.Now().After(exp) {
		return false, false
	}
	return true, true
}

func cacheForceJoinMember(userID int64) {
	forceJoinMu.Lock()
	defer forceJoinMu.Unlock()
	if len(forceJoinMembers) > 5000 {
		forceJoinMembers = make(map[int64]time.Time)
	}
	forceJoinMembers[userID] = time.Now().Add(forceJoinCacheTTL)
}

func isNotMemberError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "user_not_participant") ||
		strings.Contains(msg, "participant_id_invalid") ||
		strings.Contains(msg, "participant not found") ||
		strings.Contains(msg, "not a member") ||
		strings.Contains(msg, "user is not a member") ||
		strings.Contains(msg, "member not found")
}

// isForceJoinMember reports whether userID has joined the required channel.
// Strictly bypasses ONLY the configured bot owner (OWNER_ID).
func isForceJoinMember(c *td.Client, userID int64) bool {
	if userID <= 0 {
		return true
	}
	if config.OwnerId > 0 && userID == config.OwnerId {
		return true
	}

	chatID := resolveEnvForceJoin(c)
	if chatID == 0 {
		return true
	}

	if ok, hit := forceJoinMemberCached(userID); hit {
		return ok
	}

	member, err := c.GetChatMember(chatID, &td.MessageSenderUser{UserId: userID})
	if err != nil {
		if isNotMemberError(err) {
			return false
		}
		// Only fail open on unexpected bot/chat access failures so chats aren't deadlocked.
		c.Logger.Warn("force join lookup failed", "chat_id", chatID, "user_id", userID, "error", err)
		return true
	}

	ok := false
	switch st := member.Status.(type) {
	case *td.ChatMemberStatusMember,
		*td.ChatMemberStatusAdministrator,
		*td.ChatMemberStatusCreator:
		ok = true
	case *td.ChatMemberStatusRestricted:
		ok = st.IsMember
	}

	if ok {
		cacheForceJoinMember(userID)
	}
	return ok
}

func forceJoinKeyboard(targetUserID int64) *td.ReplyMarkupInlineKeyboard {
	rows := [][]td.InlineKeyboardButton{}
	if link := forceJoinLink(); link != "" {
		rows = append(rows, []td.InlineKeyboardButton{
			{
				Text:  "📢 " + utils.SC("Join Required Channel"),
				Type:  &td.InlineKeyboardButtonTypeUrl{Url: link},
				Style: td.ButtonStylePrimary{},
			},
		})
	}
	checkData := "fj_check"
	if targetUserID > 0 {
		checkData = fmt.Sprintf("fj_check:%d", targetUserID)
	}
	rows = append(rows, []td.InlineKeyboardButton{
		{
			Text:  "✅ " + utils.SC("I Joined — Verify"),
			Type:  &td.InlineKeyboardButtonTypeCallback{Data: []byte(checkData)},
			Style: td.ButtonStyleSuccess{},
		},
	})
	return &td.ReplyMarkupInlineKeyboard{Rows: rows}
}

func forceJoinPromptText(c *td.Client, userName string) string {
	channelName := utils.SC("Our Official Channel")
	if title := forceJoinTitle(c); title != "" {
		channelName = html.EscapeString(title)
	}

	greeting := utils.SC("Hey there")
	if strings.TrimSpace(userName) != "" {
		greeting = html.EscapeString(utils.TruncateRunes(userName, 28))
	}

	return fmt.Sprintf(
		"╭─────────────────────────╮\n"+
			"│ 🔒 <b>%s</b>\n"+
			"╰─────────────────────────╯\n\n"+
			"<blockquote>👋 %s, %s!\n\n"+
			"◈ %s <b>%s</b> %s\n"+
			"◈ %s</blockquote>\n\n"+
			"<i>⚡ %s</i>",
		utils.SC("Force Join Required"),
		utils.SC("Hello"),
		greeting,
		utils.SC("To play music, please join"),
		channelName,
		utils.SC("first."),
		utils.SC("After joining, tap the Verify button below and try /play again."),
		utils.SC("CyberMusic • Access Gate"),
	)
}

// enforceForceJoin blocks non-owner music commands until the user joins the required channel.
// It reports true when the user is allowed to continue.
func enforceForceJoin(c *td.Client, m *td.Message) bool {
	if m == nil || m.IsPrivate() {
		return true
	}
	userID := m.SenderID()
	if userID <= 0 || (config.OwnerId > 0 && userID == config.OwnerId) {
		return true
	}
	if resolveEnvForceJoin(c) == 0 {
		return true
	}
	if isForceJoinMember(c, userID) {
		return true
	}

	key := noticeKey{chatID: m.ChatId, userID: userID}
	forceJoinMu.Lock()
	last := forceJoinNotice[key]
	skip := time.Since(last) < forceJoinNoticeWait
	if !skip {
		forceJoinNotice[key] = time.Now()
		if len(forceJoinNotice) > 5000 {
			forceJoinNotice = make(map[noticeKey]time.Time)
		}
	}
	forceJoinMu.Unlock()
	if skip {
		return false
	}

	_, _ = m.ReplyText(c, forceJoinPromptText(c, firstName(c, m)), &td.SendMessageOpts{
		ParseMode:             td.ParseModeHTML,
		ReplyMarkup:           forceJoinKeyboard(userID),
		DisableWebPagePreview: true,
	})
	return false
}

// enforceForceJoinCB blocks non-owner inline music button clicks until the user joins.
func enforceForceJoinCB(c *td.Client, cb *td.UpdateNewCallbackQuery) bool {
	if cb == nil || cb.IsPrivate() {
		return true
	}
	userID := cb.SenderUserId
	if userID <= 0 || (config.OwnerId > 0 && userID == config.OwnerId) {
		return true
	}
	if resolveEnvForceJoin(c) == 0 {
		return true
	}
	if isForceJoinMember(c, userID) {
		return true
	}

	msg := "🔒 " + utils.SC("Join our channel first to play or control music!")
	if title := forceJoinTitle(c); title != "" {
		msg = fmt.Sprintf("🔒 %s %s %s", utils.SC("Please join"), title, utils.SC("first to use music controls!"))
	}
	_ = cb.Answer(c, msg, &td.CallbackAnswerOpts{ShowAlert: true})

	key := noticeKey{chatID: cb.ChatId, userID: userID}
	forceJoinMu.Lock()
	last := forceJoinNotice[key]
	skip := time.Since(last) < forceJoinNoticeWait
	if !skip {
		forceJoinNotice[key] = time.Now()
		if len(forceJoinNotice) > 5000 {
			forceJoinNotice = make(map[noticeKey]time.Time)
		}
	}
	forceJoinMu.Unlock()

	if !skip {
		userName := ""
		if u, err := c.GetUser(userID); err == nil && u != nil {
			userName = u.FirstName
		}
		_, _ = c.SendMessage(cb.ChatId, forceJoinPromptText(c, userName), &td.SendMessageOpts{
			ParseMode:             td.ParseModeHTML,
			ReplyMarkup:           forceJoinKeyboard(userID),
			DisableWebPagePreview: true,
		})
	}
	return false
}

func forceJoinTitle(c *td.Client) string {
	chatID := forceJoinChatID()
	if chatID == 0 {
		return ""
	}
	if chat, err := c.GetChat(chatID); err == nil && chat != nil {
		return chat.Title
	}
	return ""
}

func forceJoinCallbackHandler(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	data := cb.DataString()
	if !strings.HasPrefix(data, "fj_") {
		return td.EndGroups
	}

	var targetUserID int64
	if strings.HasPrefix(data, "fj_check:") {
		if parsed, err := strconv.ParseInt(strings.TrimPrefix(data, "fj_check:"), 10, 64); err == nil {
			targetUserID = parsed
		}
	}

	userID := cb.SenderUserId
	if isForceJoinMember(c, userID) {
		forceJoinMu.Lock()
		delete(forceJoinNotice, noticeKey{chatID: cb.ChatId, userID: userID})
		forceJoinMu.Unlock()

		_ = cb.Answer(c, "✅ "+utils.SC("Verified! You can play music now."), nil)
		if cb.MessageId != 0 && (targetUserID == 0 || targetUserID == userID) {
			verified := fmt.Sprintf(
				"╭─────────────────────────╮\n"+
					"│ ✅ <b>%s</b>\n"+
					"╰─────────────────────────╯\n\n"+
					"<blockquote>🎵 %s\n"+
					"◈ %s</blockquote>",
				utils.SC("Access Verified"),
				utils.SC("Thanks for joining!"),
				utils.SC("Send /play [song name] now to enjoy music."),
			)
			_, _ = c.EditMessageText(cb.ChatId, cb.MessageId, verified, &td.EditMessageTextOpts{
				ParseMode:             td.ParseModeHTML,
				DisableWebPagePreview: true,
			})
		}
		return nil
	}

	_ = cb.Answer(c, "❌ "+utils.SC("You haven't joined the channel yet! Join first and try again."), &td.CallbackAnswerOpts{ShowAlert: true})
	return nil
}
