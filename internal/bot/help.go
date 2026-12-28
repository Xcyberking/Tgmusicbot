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
	"strings"

	td "github.com/AshokShau/gotdbot"
)

func getHelpCategories() map[string]struct {
	Title   string
	Content string
	Markup  *td.ReplyMarkupInlineKeyboard
} {
	return map[string]struct {
		Title   string
		Content string
		Markup  *td.ReplyMarkupInlineKeyboard
	}{
		"help_user": {
			Title: "👤 " + utils.SC("User Commands"),
			Content: fmt.Sprintf(`<p>%s</p>

<details open>
  <summary>🎵 %s</summary>
  <table bordered striped>
    <tr><th>%s</th><th>%s</th></tr>
    <tr><td><code>/play [song]</code></td><td>%s</td></tr>
    <tr><td><code>/play</code></td><td>%s</td></tr>
    <tr><td><code>/mix [song]</code></td><td>%s</td></tr>
    <tr><td><code>/vplay [song]</code></td><td>%s</td></tr>
    <tr><td><code>/splay</code>, <code>/svplay</code></td><td>%s</td></tr>
    <tr><td><code>/sskip</code>, <code>/sstop</code>, <code>/spause</code></td><td>%s</td></tr>
    <tr><td><code>/fplay [song]</code></td><td>%s</td></tr>
    <tr><td><code>/fvplay [song]</code></td><td>%s</td></tr>
  </table>
</details>

<details>
  <summary>⚡ %s</summary>
  <table bordered striped>
    <tr><th>%s</th><th>%s</th></tr>
    <tr><td><code>/start</code></td><td>%s</td></tr>
    <tr><td><code>/help</code></td><td>%s</td></tr>
    <tr><td><code>/ping</code></td><td>%s</td></tr>
    <tr><td><code>/privacy</code></td><td>%s</td></tr>
    <tr><td><code>/queue</code></td><td>%s</td></tr>
  </table>
</details>`,
				utils.SC("Commands available to every member of the chat."),
				utils.SC("Playback"), utils.SC("Command"), utils.SC("Description"),
				utils.SC("Stream music from YouTube, Spotify, JioSaavn, Apple Music & more."),
				utils.SC("When idle, admins can play up to 10 tracks from their profile."),
				utils.SC("Generate a smart mix playlist of related tracks."),
				utils.SC("Stream a video in the group video chat."),
				utils.SC("Play silently with final success messages hidden."),
				utils.SC("Run playback controls silently with the s-prefix."),
				utils.SC("Force-play a track immediately, skipping the queue."),
				utils.SC("Force-play a video immediately, skipping the queue."),
				utils.SC("General"), utils.SC("Command"), utils.SC("Description"),
				utils.SC("Start the bot or check online status."),
				utils.SC("Open this interactive command guide."),
				utils.SC("Show bot latency and system uptime."),
				utils.SC("View the privacy policy."),
				utils.SC("Show the live playback queue."),
			),
			Markup: utils.BackHelpMenuKeyboard(),
		},
		"help_admin": {
			Title: "🛡 " + utils.SC("Admin Commands"),
			Content: fmt.Sprintf(`<p>%s</p>

<details open>
  <summary>🎛 %s</summary>
  <table bordered striped>
    <tr><th>%s</th><th>%s</th></tr>
    <tr><td><code>/skip</code></td><td>%s</td></tr>
    <tr><td><code>/pause</code></td><td>%s</td></tr>
    <tr><td><code>/resume</code></td><td>%s</td></tr>
    <tr><td><code>/seek [sec]</code></td><td>%s</td></tr>
    <tr><td><code>/mute</code></td><td>%s</td></tr>
    <tr><td><code>/unmute</code></td><td>%s</td></tr>
  </table>
</details>

<details>
  <summary>🔑 %s</summary>
  <table bordered striped>
    <tr><th>%s</th><th>%s</th></tr>
    <tr><td><code>/remove [no]</code></td><td>%s</td></tr>
    <tr><td><code>/loop [0-10]</code></td><td>%s</td></tr>
    <tr><td><code>/auth</code></td><td>%s</td></tr>
    <tr><td><code>/rmauth</code></td><td>%s</td></tr>
    <tr><td><code>/authlist</code></td><td>%s</td></tr>
    <tr><td><code>/join [link]</code></td><td>%s</td></tr>
    <tr><td><code>/reload</code></td><td>%s</td></tr>
  </table>
</details>`,
				utils.SC("Commands for chat administrators and authorized users."),
				utils.SC("Playback Control"), utils.SC("Command"), utils.SC("Description"),
				utils.SC("Skip the currently playing track."),
				utils.SC("Pause the active voice chat stream."),
				utils.SC("Resume paused playback."),
				utils.SC("Jump forward by the specified seconds."),
				utils.SC("Mute the voice chat audio stream."),
				utils.SC("Unmute the voice chat audio stream."),
				utils.SC("Queue & Access"), utils.SC("Command"), utils.SC("Description"),
				utils.SC("Remove tracks from the queue (e.g. 1, 1-5, 1,3)."),
				utils.SC("Repeat the current track 0 to 10 times."),
				utils.SC("Authorize a user for playback controls."),
				utils.SC("Revoke a user's authorization."),
				utils.SC("List all authorized users in the chat."),
				utils.SC("Join the assistant account to the group."),
				utils.SC("Refresh admin and invite link cache."),
			),
			Markup: utils.BackHelpMenuKeyboard(),
		},
		"help_devs": {
			Title: "👨‍💻 " + utils.SC("Developer Commands"),
			Content: fmt.Sprintf(`<p>%s</p>

<details open>
  <summary>⚙️ %s</summary>
  <table bordered striped>
    <tr><th>%s</th><th>%s</th></tr>
    <tr><td><code>/stats</code></td><td>%s</td></tr>
    <tr><td><code>/av</code></td><td>%s</td></tr>
    <tr><td><code>/clearass</code></td><td>%s</td></tr>
    <tr><td><code>/leaveall</code></td><td>%s</td></tr>
    <tr><td><code>/logger</code></td><td>%s</td></tr>
    <tr><td><code>/forcejoin</code></td><td>%s</td></tr>
  </table>
</details>`,
				utils.SC("System commands reserved for bot developers & owner."),
				utils.SC("System"), utils.SC("Command"), utils.SC("Description"),
				utils.SC("Show bot, server, and database metrics."),
				utils.SC("List all active voice & video chats."),
				utils.SC("Clear saved assistant assignments."),
				utils.SC("Disconnect assistants from all chats."),
				utils.SC("Toggle play logging to the logger chat."),
				utils.SC("Configure or disable Force Join (owner only)."),
			),
			Markup: utils.BackHelpMenuKeyboard(),
		},
		"help_owner": {
			Title: "👑 " + utils.SC("Owner & Settings"),
			Content: fmt.Sprintf(`<p>%s</p>

<details open>
  <summary>⚙️ %s</summary>
  <table bordered striped>
    <tr><th>%s</th><th>%s</th></tr>
    <tr><td><code>/settings</code></td><td>%s</td></tr>
    <tr><td><code>/panel</code></td><td>%s</td></tr>
    <tr><td><code>/forcejoin</code></td><td>%s</td></tr>
    <tr><td><code>/setgroup</code></td><td>%s</td></tr>
    <tr><td><code>/setchannel</code></td><td>%s</td></tr>
  </table>
</details>`,
				utils.SC("Configuration tools for group & bot owners."),
				utils.SC("Settings"), utils.SC("Command"), utils.SC("Description"),
				utils.SC("Manage group play mode, admin mode, auto-delete & silent mode."),
				utils.SC("Open the interactive owner control panel in PM."),
				utils.SC("Set or remove the required Force Join channel."),
				utils.SC("Update the support group button link."),
				utils.SC("Update the updates channel button link."),
			),
			Markup: utils.BackHelpMenuKeyboard(),
		},
		"help_playlist": {
			Title: "📃 " + utils.SC("Playlist Commands"),
			Content: fmt.Sprintf(`<p>%s</p>

<details open>
  <summary>🎶 %s</summary>
  <table bordered striped>
    <tr><th>%s</th><th>%s</th></tr>
    <tr><td><code>/createplaylist</code></td><td>%s</td></tr>
    <tr><td><code>/deleteplaylist</code></td><td>%s</td></tr>
    <tr><td><code>/addtoplaylist</code></td><td>%s</td></tr>
    <tr><td><code>/removefromplaylist</code></td><td>%s</td></tr>
    <tr><td><code>/playlistinfo</code></td><td>%s</td></tr>
    <tr><td><code>/myplaylists</code></td><td>%s</td></tr>
  </table>
</details>`,
				utils.SC("Create, organize, and replay your personal playlists."),
				utils.SC("Playlist Management"), utils.SC("Command"), utils.SC("Description"),
				utils.SC("Create a new personal playlist."),
				utils.SC("Delete one of your playlists."),
				utils.SC("Add a track URL to a playlist."),
				utils.SC("Remove a track from a playlist."),
				utils.SC("View songs inside a playlist."),
				utils.SC("List all of your saved playlists."),
			),
			Markup: utils.BackHelpMenuKeyboard(),
		},
		"help_autoplay": {
			Title: "📻 " + utils.SC("Autoplay Commands"),
			Content: fmt.Sprintf(`<p>%s</p>

<details open>
  <summary>✨ %s</summary>
  <table bordered striped>
    <tr><th>%s</th><th>%s</th></tr>
    <tr><td><code>/autoplay</code></td><td>%s</td></tr>
  </table>
</details>`,
				utils.SC("Never let the music stop — auto-queue matching songs when the queue ends."),
				utils.SC("Autoplay"), utils.SC("Command"), utils.SC("Description"),
				utils.SC("Toggle smart recommended autoplay on or off."),
			),
			Markup: utils.BackHelpMenuKeyboard(),
		},
	}
}

func helpCallbackHandler(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	data := cb.DataString()

	user, err := c.GetUser(cb.SenderUserId)
	if err != nil {
		user = &td.User{FirstName: "User", Id: cb.SenderUserId}
	}

	helpCategories := getHelpCategories()

	if strings.Contains(data, "help_all") {
		_ = cb.Answer(c, "📚 "+utils.SC("Opening command center..."), nil)
		response := fmt.Sprintf(
			"<h3>📚 %s — %s</h3>\n"+
				"<p><b>%s</b> %s</p>\n\n"+
				"<p><b>%s:</b> %s</p>\n\n"+
				"<p><i>%s</i></p>",
			utils.SC("Command Center"),
			html.EscapeString(user.FirstName),
			utils.SC(c.Me().FirstName),
			utils.SC("delivers ultra-clean music & video playback with smart queue, playlists, autoplay, and force-join protection."),
			utils.SC("Platforms"),
			utils.SC("YouTube • Spotify • Apple Music • JioSaavn • SoundCloud • Deezer"),
			utils.SC("Choose a category below to explore commands."),
		)

		richMessage := &td.InputRichMessage{
			Source: &td.RichMessageSourceHtml{
				Text: response,
			},
		}
		_, _ = c.EditRichMessage(cb.ChatId, cb.MessageId, richMessage, &td.EditRichMessageOpts{ReplyMarkup: utils.HelpMenuKeyboard()})
		return nil
	}

	if strings.Contains(data, "help_back") {
		_ = cb.Answer(c, "🏠 "+utils.SC("Returning home..."), nil)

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
			html.EscapeString(user.FirstName),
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
		_, _ = c.EditRichMessage(cb.ChatId, cb.MessageId, richMessage, &td.EditRichMessageOpts{ReplyMarkup: utils.AddMeMarkup(c.Me().Usernames.EditableUsername)})
		return nil
	}

	if category, ok := helpCategories[data]; ok {
		_ = cb.Answer(c, category.Title, nil)
		response := fmt.Sprintf("<h3>%s</h3>\n\n%s\n\n<i>%s</i>", category.Title, category.Content, utils.SC("Use the buttons below to navigate."))
		richMessage := &td.InputRichMessage{
			Source: &td.RichMessageSourceHtml{
				Text: response,
			},
		}
		_, _ = c.EditRichMessage(cb.ChatId, cb.MessageId, richMessage, &td.EditRichMessageOpts{ReplyMarkup: category.Markup})
		return nil
	}

	_ = cb.Answer(c, "⚠️ "+utils.SC("Unknown help category."), &td.CallbackAnswerOpts{ShowAlert: true})
	return nil
}
