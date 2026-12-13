## WhatsApp MD Bot (Auric)

A fast, feature-rich WhatsApp bot written in Go on top of
[whatsmeow](https://github.com/tulir/whatsmeow) — group moderation, stickers,
downloads, games, anti-view-once and more, in 11 languages. It runs as a
single binary with SQLite or PostgreSQL storage.

## Features

- **Multi-Session** – pair and manage several linked devices from one install.
- **Group Moderation** – anti-link, anti-spam, anti-word, warnings,
  welcome/goodbye, promote/demote/kick and tagging.
- **Anti-View-Once** – automatically reveal view-once photos and videos
  (`.setvv`), or reveal one on demand (`.vv`).
- **Anti-Delete** – resend messages deleted by others.
- **Stickers** – create stickers from images and videos, import Telegram
  sticker packs, custom pack name (`STICKER_PACKNAME`).
- **Downloads** – songs and videos, Instagram reels and Android APKs.
- **Games** – word chain (`.wcg`), random word (`.wrg`) and tic-tac-toe
  (`.ttt`).
- **Plugin System** – one file per feature in `plugins/`, easy to extend.
- **Owner Tools** – sudo management, private/public mode, live settings and
  variables (`.setvar`), full-size profile picture (`.fullpp`).
- **Self-Update** – update to the latest version from chat with
  `.update now`.
- **Easy Deployment** – VPS, PC, Termux, Docker, Heroku, Railway or Render.

## Supported Languages

Set your preferred language with `BOT_LANG` in `.env`, or with `.lang` in
chat.

| Code | Language |
| --- | --- |
| `en` | English |
| `ar` | Arabic |
| `de` | German |
| `es` | Spanish |
| `fr` | French |
| `hi` | Hindi |
| `it` | Italian |
| `pt` | Portuguese |
| `ru` | Russian |
| `sw` | Swahili |
| `tr` | Turkish |

## Setup

### 1. VPS or PC

Requirements: **Go 1.26+** and Git.

**Clone & build:**

```bash
git clone https://github.com/azvg/auric.git
cd auric
cp .env.example .env
go build -o auric .
```

**Configure `.env`:**

```env
BOT_NUMBER=923001234567
SUDO=923001234567
BOT_PREFIX=.
BOT_LANG=en
BOT_MODE=private
STICKER_PACKNAME=Auric,Auric
```

**Run:**

```bash
./auric --phone-number 923001234567
```

Then link the device on your phone: **WhatsApp → Settings → Linked devices →
Link a device → Link with phone number instead**, and enter the code printed
by the bot. Afterwards just run `./auric` to start it. Send `.menu` in any
chat to see all 160 commands.

### 2. Automated install (Linux)

```bash
bash scripts/install.sh
```

This builds the binary and sets up an `auric` systemd service.

### 3. Termux, Docker, Heroku, Railway, Render

Step-by-step guides for every platform are in
[`docs/deployment.md`](docs/deployment.md).

## Credits

- **tulir** – [whatsmeow](https://github.com/tulir/whatsmeow), the WhatsApp
  library Auric is built on.

## License

GNU General Public License v3.0 — see the [`LICENSE`](LICENSE) file.
