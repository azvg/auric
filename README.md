[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![whatsmeow](https://img.shields.io/badge/whatsmeow-Dec_2026-25D366?logo=whatsapp&logoColor=white)](https://github.com/tulir/whatsmeow)
[![Database](https://img.shields.io/badge/DB-SQLite_%2F_PostgreSQL-003B57)](https://github.com/ayzalee/whatsapp-bot)
[![Languages](https://img.shields.io/badge/i18n-11_languages-blue)](lang/)

**Auric** is a feature-rich, multi-device WhatsApp bot written in Go on top of
[whatsmeow](https://github.com/tulir/whatsmeow). It runs as a single binary,
stores its data in SQLite (or PostgreSQL), and answers to **85 commands** in
8 categories, in 11 languages.

## Features

- **Group management** — promote, demote, kick, mute, warnings, welcome messages,
  group creation, invite links, member info and group settings.
- **Group protection** — anti-link, anti-word, anti-spam, anti-status, anti-call,
  anti-porn, anti-delete, anti-mod (demote/promote guard) and auto-read.
- **Media & downloads** — stickers (including Telegram sticker packs), image/video
  download, Instagram download, compression, thumbnails and media tools.
- **Utility** — AFK status, filters (auto-replies), notes via message dump, ping,
  user lookup, JID tools, URL tools and chat commands.
- **Owner tools** — sudo management, mode switching, command enable/disable,
  broadcast/send, settings, self-update and external plugins.
- **Multi-language** — full interface in Arabic, German, English, Spanish, French,
  Hindi, Italian, Portuguese, Russian, Swahili and Turkish (`.lang`).
- **Multi-session** — pair and manage several linked devices from one install
  (`--list-sessions`, `--delete-session`, `--reset-session`).
- **Always-on options** — stay online, auto-view statuses (with custom reaction
  emoji), auto-reject calls and auto-read messages.

## Quick start

Requirements: **Go 1.26+** and Git.

```bash
git clone https://github.com/ayzalee/whatsapp-bot.git
cd whatsapp-bot
cp .env.example .env   # edit it: set BOT_NUMBER, SUDO, BOT_MODE …
go build -o auric .
./auric --phone-number 923001234567
```

If the `whatsapp-bot` folder already exists, don't clone again — `cd whatsapp-bot && git pull` instead.

Then link the device on your phone: **WhatsApp → Settings → Linked devices →
Link a device → Link with phone number instead**, and enter the code printed
by the bot. Afterwards just run `./auric` to start it.

> **Automated install (Linux):** `bash scripts/install.sh` builds the binary and
> sets up a `auric` systemd service. See `docs/deployment.md` for the full
> guide.

## Deployment

Auric runs anywhere Go runs. Detailed guides for **Termux, VPS, Docker,
Heroku, Railway and Render** live in [`docs/deployment.md`](docs/deployment.md).

## Configuration

Copy `.env.example` to `.env`. Settings in `.env` are applied on first run;
most can also be changed live with bot commands (see `.menu` → settings).

| Variable | Default | Description |
| --- | --- | --- |
| `DATABASE_URL` | `database.db` | SQLite file, or a `postgres://…` URL for PostgreSQL |
| `BOT_NUMBER` | — | Bot phone number (country code, no `+`); used for pairing and owner detection |
| `BOT_PREFIX` | `.` | Command prefix (`.` in the examples below) |
| `SUDO` | — | Comma-separated owner/sudo numbers |
| `BOT_MODE` | `private` | `private` (sudo only) or `public` (everyone); code default without config is `public` |
| `BOT_LANG` | `en` | Interface language: `ar de en es fr hi it pt ru sw tr` |
| `ALWAYS_ONLINE` | `false` | Keep the bot shown as online |
| `AUTO_STATUS_VIEW` | `false` | Automatically view contacts' statuses |
| `STATUS_VIEW_EMOJI` | `❤️,🪻,🤍,🎐,🌸,💫` | Emoji reactions used when viewing statuses |
| `CALL_REJECT` | `false` | Automatically reject incoming calls |
| `READ_MSGS` | `false` | Automatically mark incoming messages as read |
| `ANTI_DELETE` | `false` | Resend messages deleted by others (anti-delete) |
| `YT_COOKIE` | — | YouTube cookie for downloads that need sign-in |
| `TG_TOKEN` | — | Telegram bot token, needed for the Telegram sticker import |
| `SIGHTENGINE_USER` / `SIGHTENGINE_SECRET` | — | Sightengine credentials, needed for the anti-porn filter |
| `TZ` | `Asia/Karachi` | Timezone used for time display |

## Commands

Send `.menu` in any chat for the full list, or `.group`, `.utility`, … to see
one category. The prefix is whatever `BOT_PREFIX` is set to (`.` by default).

| Category | Commands | What it covers |
| --- | --- | --- |
| `group` | 25 | Group admin, warnings, welcome, member tools |
| `utility` | 20 | Menu, ping, AFK, filters, pins, stars, info tools |
| `settings` | 18 | Prefix, sudo, mode, language, bans, toggles |
| `media` | 9 | Stickers, downloads, compression, media tools |
| `owner` | 8 | Broadcast, send, update, plugin and env management |
| `tools` | 2 | Extra helper commands |
| `download` | 2 | Media downloaders |
| `ai` | 1 | AI-powered command |

A few examples: `.ping`, `.menu`, `.lang`, `.sticker` (reply to an image),
`.promote @user`, `.antilink on`, `.afk busy`, `.tr` (translate, reply to a
message).

## How it works

- `main.go` — CLI entry point: flags, pairing, session handling, self-update.
- `plugins/` — one file per feature; each command registers with `Register()`
  (pattern, aliases, category, permission flags) and is dispatched by prefix.
- `lang/` — one file per language plus a registry; every user-facing string is
  translated.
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

This repository has **no license file yet**, which means it is unlicensed by
default (all rights reserved). A license should be added before the project is
distributed or reused — if you are the maintainer, consider adding an
MIT or MPL-2.0 `LICENSE` file.
