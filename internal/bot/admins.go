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
	"ashokshau/tgmusic/internal/utils"
	"fmt"
	"html"
	"regexp"
	"time"

	"github.com/AshokShau/gotdbot"
)

const reloadCooldown = 2 * time.Minute

var reloadRateLimit = cache.NewCache[time.Time](reloadCooldown)

func reloadAdminCacheHandler(c *gotdbot.Client, m *gotdbot.Message) error {
	if m.IsPrivate() {
		return gotdbot.EndGroups
	}

	now := time.Now()
	reloadKey := fmt.Sprintf("reload:%d", m.ChatId)

	if lastUsed, ok := reloadRateLimit.Get(reloadKey); ok {
		if elapsed := now.Sub(lastUsed); elapsed < reloadCooldown {
			remaining := int32((reloadCooldown - elapsed).Seconds())
			_, _ = m.ReplyText(c, fmt.Sprintf("Please wait %s before using this command again.", utils.SecToMin(remaining)), nil)
			return nil
		}
	}

	reloadRateLimit.Set(reloadKey, now)

	reply, err := m.ReplyText(c, "Reloading administrator cache...", nil)
	if err != nil {
		c.Logger.Warn(
			"Failed to send reloading message",
			"chat_id", m.ChatId,
			"error", err,
		)
		return gotdbot.EndGroups
	}

	cache.ClearAdminCache(m.ChatId)
	calls.Calls.ClearChatCache(m.ChatId)

	admins, err := cache.GetAdmins(c, m.ChatId, true)
	if err != nil {
		c.Logger.Warn(
			"Failed to reload administrator cache",
			"chat_id", m.ChatId,
			"error", err,
		)
		_, _ = reply.EditText(c, "Failed to reload administrator cache.", nil)
		return gotdbot.EndGroups
	}

	c.Logger.Info("Reloaded administrator cache", "chat_id", m.ChatId, "count", len(admins))
	_, _ = reply.EditText(c, "Administrator cache reloaded successfully.", nil)
	return gotdbot.EndGroups
}

var (
	telegramLinkRE     = regexp.MustCompile(`(?i)(?:https?://)?(?:www\.)?(?:t\.me|telegram\.me)/(?:\+[A-Za-z0-9_-]+|joinchat/[A-Za-z0-9_-]+|[A-Za-z0-9_]{5,32})`)
	telegramUsernameRE = regexp.MustCompile(`@[A-Za-z0-9_]{4,32}`)
)

func extractInviteLink(input string) string {
	if link := telegramLinkRE.FindString(input); link != "" {
		return link
	}
	if username := telegramUsernameRE.FindString(input); username != "" {
		return username
	}

	return ""
}

func joinHandler(c *gotdbot.Client, m *gotdbot.Message) error {
	if m.IsPrivate() {
		_, _ = m.ReplyText(c, "This command can only be used in group chats.", nil)
		return gotdbot.EndGroups
	}

	if !adminMode(c, m) && !isDev(c, m) {
		return gotdbot.EndGroups
	}

	link := extractInviteLink(m.Args())
	reply, err := m.ReplyText(c, "Attempting to join assistant...", nil)
	if err != nil {
		c.Logger.Warn("Failed to send join message", "chat_id", m.ChatId, "error", err)
		return gotdbot.EndGroups
	}

	acc, err := calls.Calls.JoinAssistant(c, m.ChatId, link)
	if err != nil {
		_, _ = reply.EditText(c, fmt.Sprintf("Failed to join assistant:\n\n%s", err.Error()), &gotdbot.EditMessageTextOpts{
			ParseMode: "HTML",
		})
		return gotdbot.EndGroups
	}

	_, _ = reply.EditText(c, fmt.Sprintf("Assistant (<b>%s</b> | ID: <code>%d</code>) joined successfully!", html.EscapeString(acc.App.Me().FirstName), acc.App.Me().ID), &gotdbot.EditMessageTextOpts{
		ParseMode: "HTML",
	})

	return gotdbot.EndGroups
}

func privacyHandler(c *gotdbot.Client, m *gotdbot.Message) error {
	botName := utils.SC(c.Me().FirstName)
	contactLine := utils.SC("Contact the bot owner for privacy questions.")
	if config.SupportGroup != "" {
		contactLine = fmt.Sprintf("%s <a href=\"%s\">%s</a>.", utils.SC("Contact our"), html.EscapeString(config.SupportGroup), utils.SC("Support Group"))
	}

	text := fmt.Sprintf(
		"╭─────────────────────────╮\n"+
			"│ 🔒 <b>%s — %s</b>\n"+
			"╰─────────────────────────╯\n\n"+
			"<blockquote><b>1. %s</b>\n%s\n\n"+
			"<b>2. %s</b>\n%s\n\n"+
			"<b>3. %s</b>\n%s\n\n"+
			"<b>4. %s</b>\n%s\n\n"+
			"<b>5. %s</b>\n%s</blockquote>\n\n"+
			"<i>⚡ %s</i>",
		utils.SC("Privacy Policy"), botName,
		utils.SC("Data Storage"), utils.SC("We only store Telegram User ID & Chat ID needed for bot features."),
		utils.SC("Usage"), utils.SC("Used strictly for music playback, playlists & settings — never for ads."),
		utils.SC("Sharing"), utils.SC("We never sell, trade, or share your data with third parties."),
		utils.SC("Your Control"), utils.SC("You can block the bot or ask the owner to remove your stored data."),
		utils.SC("Contact"), contactLine,
		utils.SC("CyberMusic • Safe & Transparent"),
	)

	_, err := m.ReplyText(c, text, &gotdbot.SendMessageOpts{
		ParseMode:             "html",
		DisableWebPagePreview: true,
	})

	return err
}
