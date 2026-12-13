## WhatsApp MD Bot (Auric)

Auric is a fast WhatsApp bot written in Go using whatsmeow. It has group
moderation stickers downloads games anti view once and a lot more in 11
languages. It runs as a single binary with SQLite or PostgreSQL storage.

## Features

- **Multi-Session** – run several WhatsApp accounts from one install
- **Group Moderation** – anti link anti spam anti word warnings welcome and goodbye
- **Anti View Once** – automatically reveal view once photos and videos
- **Anti Delete** – resend messages deleted by others
- **Stickers** – make stickers from images and videos and import Telegram packs
- **Downloads** – songs videos Instagram reels and Android APKs
- **Games** – word chain random word and tic tac toe
- **Plugin System** – one file per feature so it is easy to extend
- **Owner Tools** – sudo mode prefix live settings and full size profile picture
- **Self Update** – update the bot from chat with `.update now`
- **Easy Deployment** – VPS PC Termux Docker Heroku Railway or Render

## Supported Languages

Set your language with `BOT_LANG` in `.env` or with `.lang` in chat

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

You need Go 1.26+ and Git

Clone and build

```bash
git clone https://github.com/azvg/auric.git
cd auric
cp .env.example .env
go build -o auric .
```

Set up your `.env`

```env
BOT_NUMBER=923001234567
SUDO=923001234567
BOT_PREFIX=.
BOT_LANG=en
BOT_MODE=private
STICKER_PACKNAME=Auric,Auric
```

Run it

```bash
./auric --phone-number 923001234567
```

Now link the device from your phone. Go to WhatsApp Settings then Linked
devices then Link a device then Link with phone number instead and enter the
code the bot prints. After that just run `./auric` to start it. Send `.menu`
in any chat to see all 160 commands.

### 2. Automated install (Linux)

```bash
bash scripts/install.sh
```

This builds the bot and sets up a systemd service for it.

### 3. Termux Docker Heroku Railway Render

Guides for every platform are in [`docs/deployment.md`](docs/deployment.md)

## Credits

- **tulir** for [whatsmeow](https://github.com/tulir/whatsmeow) the library Auric is built on

## License

GNU General Public License v3.0 — see the [`LICENSE`](LICENSE) file
