[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![whatsmeow](https://img.shields.io/badge/whatsmeow-Dec_2026-25D366?logo=whatsapp&logoColor=white)](https://github.com/tulir/whatsmeow)
[![Database](https://img.shields.io/badge/DB-SQLite_%2F_PostgreSQL-003B57)](https://github.com/azvg/auric)
[![Languages](https://img.shields.io/badge/i18n-11_languages-blue)](lang/)
[![License](https://img.shields.io/badge/License-GPL--3.0-blue)](LICENSE)

# Auric

**Auric** is a fast, multi-device WhatsApp bot written in Go on top of
[whatsmeow](https://github.com/tulir/whatsmeow). It runs as a single binary,
stores its data in SQLite (or PostgreSQL), and answers to **160 commands** in
11 languages — group management, protection, stickers, downloads, games and
more.

## Features

- **Group management** — promote, demote, kick, add, mute, warnings, welcome
  and goodbye messages, invite links, tagging and member tools.
- **Group protection** — anti-link, anti-spam, anti-word, anti-fake,
  anti-delete, anti-view-once, anti-call and admin guards.
- **Stickers** — create stickers from images and videos, import Telegram
  sticker packs, circle stickers, and your own pack name
  (`STICKER_PACKNAME`).
- **Downloads** — songs and videos, Instagram reels and Android APKs.
- **Games** — word chain (`.wcg`), random word (`.wrg`) and tic-tac-toe
  (`.ttt`), Levanter-style.
- **AI** — ask Meta AI anything with `.meta`.
- **Owner tools** — sudo management, private/public mode, custom prefix,
  live settings and variables (`.setvar`), full-size profile picture
  (`.fullpp`) and self-update (`.update now`).
- **11 languages** — Arabic, German, English, Spanish, French, Hindi,
  Italian, Portuguese, Russian, Swahili and Turkish (`.lang`).
- **Multi-session** — pair and manage several linked devices from one
  install.

## Quick start

Requirements: **Go 1.26+** and Git.

```bash
git clone https://github.com/azvg/auric.git
cd auric
cp .env.example .env   # edit it: set BOT_NUMBER, SUDO, BOT_MODE …
go build -o auric .
./auric --phone-number 923001234567
```

If the `auric` folder already exists, don't clone again — `cd auric && git pull` instead.

Then link the device on your phone: **WhatsApp → Settings → Linked devices →
Link a device → Link with phone number instead**, and enter the code printed
by the bot. Afterwards just run `./auric` to start it.

> **Automated install (Linux):** `bash scripts/install.sh` builds the binary
> and sets up an `auric` systemd service. See
> [`docs/deployment.md`](docs/deployment.md) for the full guide, including
> Termux, VPS, Docker, Heroku, Railway and Render.

## Popular commands

Send `.menu` in any chat for the full list. The prefix is whatever
`BOT_PREFIX` is set to (`.` by default).

| Command | What it does |
| --- | --- |
| `.menu` | Show all commands |
| `.ping` | Check the bot's response time |
| `.alive` | Bot status, uptime and command count |
| `.sticker` | Turn an image or video into a sticker (reply to it) |
| `.take` | Copy a sticker with your own pack name |
| `.vv` | Reveal a view-once photo or video (reply to it) |
| `.setvv` | Auto-reveal view-once messages |
| `.fullpp` | Set a full-size profile picture (reply to an image) |
| `.antilink on` | Delete group invite links automatically |
| `.promote @user` | Make a member a group admin |
| `.kick @user` | Remove a member from the group |
| `.tag all` | Mention everyone in the group |
| `.welcome` | Set the welcome message for new members |
| `.dl <name or url>` | Download a song or video |
| `.ig <url>` | Download an Instagram reel |
| `.apk <app>` | Download an Android app |
| `.tg <url>` | Import a Telegram sticker pack |
| `.wcg start` | Start a word chain game |
| `.ttt @user` | Start a tic-tac-toe game |
| `.meta <question>` | Ask Meta AI |
| `.trt <language>` | Translate a message (reply to it) |
| `.weather <city>` | Weather forecast |
| `.afk <reason>` | Set your AFK status |
| `.lang <code>` | Change the bot language |
| `.update now` | Update the bot to the latest version |

## All categories

| Category | Commands | What it covers |
| --- | --- | --- |
| `owner` | 49 | Sudo, settings, anti-view-once, variables, update |
| `utility` | 42 | Menu, ping, AFK, filters, notes, weather, translate |
| `group` | 36 | Group admin, protection, welcome, warnings |
| `media` | 18 | Stickers, audio/video tools, compression |
| `games` | 3 | Word chain, random word, tic-tac-toe |
| `sticker` | 3 | Circle sticker, take, sticker to video |
| `download` | 3 | Song/video, Instagram, APK |
| `misc` | 3 | Forward, QR code, save |
| `search` | 2 | Image and news search |
| `ai` | 1 | Meta AI |

## Configuration

Copy `.env.example` to `.env`. Settings in `.env` are applied on first run;
most can also be changed live with `.setvar KEY=value`.

| Variable | Default | Description |
| --- | --- | --- |
| `DATABASE_URL` | `database.db` | SQLite file, or a `postgres://…` URL for PostgreSQL |
| `BOT_NUMBER` | — | Bot phone number (country code, no `+`); used for pairing and owner detection |
| `BOT_PREFIX` | `.` | Command prefix (`.` in the examples above) |
| `SUDO` | — | Comma-separated owner/sudo numbers |
| `BOT_MODE` | `public` | `private` (sudo only) or `public` (everyone); `.env.example` sets `private` |
| `BOT_LANG` | `en` | Interface language: `ar de en es fr hi it pt ru sw tr` |
| `STICKER_PACKNAME` | `Auric,Auric` | Sticker pack name and author, as `PackName,Author` (`false` to disable) |
| `ALWAYS_ONLINE` | `false` | Keep the bot shown as online |
| `AUTO_STATUS_VIEW` | `false` | Automatically view contacts' statuses |
| `STATUS_VIEW_EMOJI` | `❤️,🪻,🤍,🎐,🌸,💫` | Emoji reactions used when viewing statuses |
| `CALL_REJECT` | `false` | Automatically reject incoming calls |
| `READ_MSGS` | `false` | Automatically mark incoming messages as read |
| `ANTI_DELETE` | `false` | Resend messages deleted by others (anti-delete) |
| `YT_COOKIE` | — | YouTube cookie for downloads that need sign-in |
| `TG_TOKEN` | — | Telegram bot token, needed for the Telegram sticker import |
| `TZ` | `Asia/Karachi` | Timezone used for time display |

## How it works

- `main.go` — CLI entry point: flags, pairing, session handling, self-update.
- `plugins/` — one file per feature; each command registers with `Register()`
  (pattern, category, permission flags) and is dispatched by prefix.
- `lang/` — one file per language plus a registry; every user-facing string
  is translated.
- `store/` — whatsmeow session storage (SQLite via `modernc.org/sqlite`, or
  PostgreSQL), with versioned SQL migrations in `store/sqlstore/upgrades/`.
- `scripts/install.sh` — automated Linux install with a systemd service.

## Development

```bash
go build ./...     # build everything
go vet ./...       # run static checks
go test ./...      # run all tests
gofmt -w .         # format (run before committing)
```

CI runs build and test on every push (`.github/workflows/go.yml`) plus CodeQL
scanning (`.github/workflows/codeql.yml`).

## Contributing

Contributions are welcome. Please:

1. Fork the repo and create a feature branch.
2. Follow the existing plugin pattern (`plugins/`) and add/update tests.
3. Run `gofmt -w .`, `go vet ./...` and `go test ./...` before opening a PR.
4. Keep user-facing strings in `lang/` — add the English text first and the
   other languages where you can.

## License

This project is licensed under the **GNU General Public License v3.0** — see
the [`LICENSE`](LICENSE) file for the full text.
