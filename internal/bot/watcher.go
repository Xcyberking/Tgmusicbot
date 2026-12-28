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
	"ashokshau/tgmusic/internal/utils"

	"fmt"
	"time"

	td "github.com/AshokShau/gotdbot"
)

func handleVoiceChatMessage(c *td.Client, update *td.UpdateNewMessage) error {
	m := update.Message
	chatID := m.ChatId

	if m.IsPrivate() && handleOwnerInput(c, m) {
		return td.EndGroups
	}

	if m.IsGroup() {
		text := fmt.Sprintf(
			"This chat (%d) is not a supergroup yet.\n<b>⚠️ Please convert this chat to a supergroup and add me as admin.</b>\n\nIf you don't know how to convert, use this guide:\n🔗 https://te.legra.ph/How-to-Convert-a-Group-to-a-Supergroup-01-02\n\nIf you have any questions, join our support group:",
			chatID,
		)

		_, _ = c.SendMessage(chatID, text, &td.SendMessageOpts{
			ReplyMarkup:           utils.AddMeMarkup(c.Me().Usernames.EditableUsername),
			DisableWebPagePreview: true,
			ParseMode:             "HTML",
		})

		time.Sleep(1 * time.Second)
		_ = c.LeaveChat(chatID)
		return nil
	}

	go storeChatToDB(chatID)

	if m.Content == nil {
		return nil
	}

	var message string
	switch content := m.Content.(type) {
	case *td.MessageVideoChatStarted:
		cache.ChatCache.ClearChat(chatID)
		cache.PlayerMessages.Delete(chatID)
		message = "🎙 <b>" + utils.SC("Video Chat Started!") + "</b>\n◈ " + utils.SC("Use /play [song name] to start streaming.")
		if custom := customChatMessage(c, chatID, 0, db.MsgVC); custom != "" {
			message = custom
		}
	case *td.MessageVideoChatEnded:
		cache.ChatCache.ClearChat(chatID)
		cache.PlayerMessages.Delete(chatID)
		message = "🎧 <b>" + utils.SC("Video Chat Ended!") + "</b>\n◈ " + utils.SC("All queues have been cleared.")
	case *td.MessageChatAddMembers:
		go sendWelcome(c, chatID, content.MemberUserIds)
		return nil
	case *td.MessageChatJoinByLink, *td.MessageChatJoinByRequest:
		go sendWelcome(c, chatID, []int64{m.SenderID()})
		return nil
	default:
		return nil
	}

	_, _ = c.SendMessage(chatID, message, &td.SendMessageOpts{ParseMode: td.ParseModeHTML})
	return td.EndGroups
}
