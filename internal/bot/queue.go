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
	"ashokshau/tgmusic/internal/messaging"
	"ashokshau/tgmusic/internal/utils"
	"fmt"
	"html"
	"math"
	"strconv"
	"strings"

	td "github.com/AshokShau/gotdbot"
)

func queueHandler(c *td.Client, m *td.Message) error {
	if !adminMode(c, m) {
		return td.EndGroups
	}

	chatID := m.ChatId

	chat, err := c.GetChat(chatID)
	if err != nil {
		_, _ = m.ReplyText(c, "⚠️ "+utils.SC("Error fetching chat information."), nil)
		return nil
	}

	queue := cache.ChatCache.GetQueue(chatID)
	if len(queue) == 0 {
		_, _ = m.ReplyText(c, "📋 "+utils.SC("The queue is empty."), nil)
		return nil
	}

	if !cache.ChatCache.IsActive(chatID) {
		_, _ = m.ReplyText(c, "💤 "+utils.SC("The bot is not streaming in the video chat."), nil)
		return nil
	}

	current := queue[0]
	playedTime, _ := calls.Calls.PlayedTime(chatID)
	progress := "0:00"
	if playedTime > 0 && playedTime < math.MaxInt {
		progress = utils.SecToMin(int32(playedTime))
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("╭─────────────────────────╮\n│ 📋 <b>%s</b>\n╰─────────────────────────╯\n", utils.SC("Queue List")))
	b.WriteString(fmt.Sprintf("<i>%s</i>\n\n", html.EscapeString(chat.Title)))

	b.WriteString("<blockquote>🎧 <b>" + utils.SC("Now Playing") + ":</b>\n")
	b.WriteString(fmt.Sprintf("◈ <b>%s:</b> <code>%s</code>\n", utils.SC("Title"), html.EscapeString(utils.TruncateRunes(current.Name, 45))))
	b.WriteString(fmt.Sprintf("◈ <b>%s:</b> %s\n", utils.SC("By"), html.EscapeString(current.User)))
	b.WriteString(fmt.Sprintf("◈ <b>%s:</b> <code>%s / %s</code>\n", utils.SC("Progress"), progress, utils.SecToMin(current.Duration)))
	loopState := utils.SC("OFF")
	if current.Loop > 0 {
		loopState = fmt.Sprintf("%dx %s", current.Loop, utils.SC("ON"))
	}
	b.WriteString(fmt.Sprintf("◈ <b>%s:</b> %s</blockquote>\n", utils.SC("Loop"), loopState))

	if len(queue) > 1 {
		b.WriteString(fmt.Sprintf("\n🎶 <b>%s (%d):</b>\n<blockquote expandable>", utils.SC("Up Next"), len(queue)-1))

		for i, song := range queue[1:] {
			if i >= 14 {
				break
			}
			b.WriteString("<b>")
			b.WriteString(strconv.Itoa(i + 1))
			b.WriteString(".</b> <code>")
			b.WriteString(html.EscapeString(utils.TruncateRunes(song.Name, 42)))
			b.WriteString("</code> • <code>")
			b.WriteString(utils.SecToMin(song.Duration))
			b.WriteString("</code>\n")
		}

		if len(queue) > 15 {
			b.WriteString(fmt.Sprintf("… +%d %s\n", len(queue)-15, utils.SC("more tracks")))
		}
		b.WriteString("</blockquote>\n")
	}

	b.WriteString(fmt.Sprintf("\n◈ <b>%s:</b> <code>%d</code> %s", utils.SC("Total"), len(queue), utils.SC("tracks")))

	text := b.String()
	if len(text) > 4096 {
		text = fmt.Sprintf(
			"<b>%s — %s</b>\n\n<blockquote><b>%s:</b> <code>%s</code>\n<b>%s:</b> <code>%s / %s</code>\n<b>%s:</b> <code>%d</code></blockquote>",
			utils.SC("Queue"), html.EscapeString(chat.Title),
			utils.SC("Now Playing"), html.EscapeString(utils.TruncateRunes(current.Name, 45)),
			utils.SC("Progress"), progress, utils.SecToMin(current.Duration),
			utils.SC("Total"), len(queue),
		)
	}

	_, err = messaging.Reply(c, m, text, replyOpts)
	return err
}
