# Auric

A fast, multi-device WhatsApp bot written in Go. 160 commands, 11 languages,
one binary.

## Features

### Group
Promote, demote, kick and add members.
Welcome and goodbye messages.
Tag everyone with one command.
Warnings, mute and group settings.

### Protection
Anti-link, anti-spam and anti-word.
Anti-delete — see deleted messages.
Anti-view-once — reveal view-once photos and videos.
Anti-call, anti-fake and admin guards.

### Stickers
Make stickers from images and videos.
Import Telegram sticker packs.
Your own pack name and author.
Circle stickers and sticker to video.

### Downloads
Download songs and videos.
Instagram reels.
Android APKs.

### Games
Word chain and random word.
Tic-tac-toe.

### More
Meta AI chat.
Translate messages.
Weather, AFK, notes and filters.
Full-size profile picture.
11 languages.
Self-update with `.update now`.

## Quick start

Requirements: Go 1.26+ and Git.

```bash
git clone https://github.com/azvg/auric.git
cd auric
cp .env.example .env
go build -o auric .
./auric --phone-number 923001234567
```

Edit `.env` first — set `BOT_NUMBER`, `SUDO` and `BOT_MODE`. Then link the
device on your phone: **WhatsApp → Settings → Linked devices → Link a device
→ Link with phone number instead**, and enter the code printed by the bot.
Afterwards just run `./auric` to start it.

Send `.menu` in any chat to see all commands.

Deployment guides for Termux, VPS, Docker, Heroku, Railway and Render are in
[`docs/deployment.md`](docs/deployment.md).

## License

GNU General Public License v3.0 — see the [`LICENSE`](LICENSE) file.
