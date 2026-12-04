# Cyber Music Bot

A Telegram music and video streaming bot customized for **@cybermusicrobot**.

## Source
- Repository: https://github.com/Xcyberking/Tgmusicbot
- Bot: https://t.me/cybermusicrobot

## Setup
Configure the required environment variables in Render (see `render.yaml`):
- `API_ID`, `API_HASH`, `TOKEN`
- `STRING1` (and optional additional assistant sessions)
- `MONGO_URI`, `OWNER_ID`

Optional branding variables:
- `SUPPORT_CHANNEL` — your updates channel (defaults to the bot link)
- `SUPPORT_GROUP` — your own support group; leave empty to hide the Group button
- `START_IMG` — direct public URL of your own welcome image; leave empty to disable the image

See [full documentation](.github/README.md) for Render deployment, playback permission settings, environment variables, and commands.

## License
This repository retains the upstream GNU GPL-3.0 license and required upstream copyright notices. See [LICENSE](LICENSE).
