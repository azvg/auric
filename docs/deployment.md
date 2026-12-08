# Deployment Guide — Auric WhatsApp Bot

Auric is a single Go binary (`./auric`). It has no HTTP server and no
port to publish. It stores its WhatsApp session in its database, so the
one rule on every platform is: **back up the database, or you lose the
session and must re-pair.**

Quick links: [Pairing](#pairing-first-run) · [Environment variables](#environment-variables) ·
[Updating](#updating) · [Backups](#backups) · [Troubleshooting](#troubleshooting)

---

## 0. Before you start

You need:

- A phone number for the bot (it becomes a linked device on your WhatsApp
  account — use a spare number if you can).
- `BOT_NUMBER` — the bot's number in international format, no `+`,
  e.g. `923001234567`.
- `SUDO` — your own number, same format. Sudo users can run owner
  commands (`.update`, `.setvar`, …).

Copy `.env.example` to `.env` and set at least `BOT_NUMBER` and `SUDO`:

```sh
cp .env.example .env
```

---

## 1. Pairing (first run)

Pairing uses a code, not a QR scan:

```sh
./auric --phone-number 923001234567
```

1. The bot prints a pairing code like `ABCD-EFGH`.
2. On your phone: WhatsApp → Settings → Linked Devices → Link a Device →
   **Link with phone number instead** → enter the code.
3. The bot prints `Already logged in.` on the next start. The session is
   saved in the database — you only pair once.

Other useful flags:

```sh
./auric --list-sessions            # show all paired sessions
./auric --delete-session 923001234567   # remove one session (logout)
./auric --reset-session 923001234567    # remove it so it can re-pair
./auric --help
```

> **Multi-device note:** one bot binary = one WhatsApp account. To run
> several accounts, run several copies with separate databases
> (`DATABASE_URL`) and separate working directories.

---

## 2. Termux (Android)

One-shot installer — run inside Termux:

```sh
bash <(curl -fsSL https://raw.githubusercontent.com/ayzalee/whatsapp-bot/main/scripts/install-termux.sh)
```

Or the manual way (same steps the script does):

```sh
pkg update -y
pkg install -y golang git ffmpeg imagemagick python-yt-dlp
git clone https://github.com/ayzalee/whatsapp-bot.git ~/whatsapp-bot
cd ~/whatsapp-bot
cp .env.example .env   # edit BOT_NUMBER and SUDO
go build -ldflags "-X main.sourceDir=$(pwd)" -o auric .
./auric --phone-number 923001234567
```

If `~/whatsapp-bot` already exists, don't clone again — `cd ~/whatsapp-bot && git pull` instead.

Run it in the background:

```sh
termux-wake-lock
nohup ./auric > bot.log 2>&1 &
tail -f bot.log
```

Termux kills background apps when swiped away — `termux-wake-lock` (and
optionally Termux:Boot, to start it after a reboot) keeps the bot alive.
Stop it with `pkill -f 'whatsapp-bot/auric'`.

---

## 3. VPS — Ubuntu / Debian

One-shot installer (run as root or with sudo):

```sh
curl -fsSL https://raw.githubusercontent.com/ayzalee/whatsapp-bot/main/scripts/install-vps.sh | sudo bash
```

It installs Go 1.26+ from go.dev (distro Go is too old for this project),
git, ffmpeg, ImageMagick and yt-dlp; clones into `/opt/auric`; builds;
asks for your prefix/sudo number; walks you through pairing; then
installs and starts a systemd service (`auric.service`).

Manual equivalent:

```sh
sudo apt-get update && sudo apt-get install -y git ffmpeg imagemagick yt-dlp ca-certificates curl
# Install Go 1.26+ from https://go.dev/dl/ (do NOT use apt golang-go)
git clone https://github.com/ayzalee/whatsapp-bot.git /opt/auric
cd /opt/auric
cp .env.example .env   # edit BOT_NUMBER and SUDO
go build -ldflags "-X main.sourceDir=$(pwd)" -o auric .
./auric --phone-number 923001234567   # pair, then Ctrl+C
sudo systemctl enable --now auric    # after installing the unit below
```

The unit file (`/etc/systemd/system/auric.service`, also written by the
installer):

```ini
[Unit]
Description=Auric WhatsApp Bot
After=network-online.target
Wants=network-online.target
StartLimitIntervalSec=60
StartLimitBurst=5

[Service]
Type=simple
User=your-user
WorkingDirectory=/opt/auric
ExecStart=/opt/auric/auric
Restart=always
RestartSec=5
StandardOutput=append:/opt/auric/bot.log
StandardError=append:/opt/auric/bot.log

[Install]
WantedBy=multi-user.target
```

Manage it with:

```sh
systemctl status auric
tail -f /opt/auric/bot.log
systemctl restart auric
```

---

## 4. Docker

```sh
docker build -t auric .
docker run -d --name auric --env-file .env -v auric-data:/data auric
```

- The image is multi-stage: Go 1.26 builds the binary, then a slim
  Debian image runs it as the non-root `auric` user with ffmpeg,
  ImageMagick, yt-dlp and friends installed.
- The database lives in `/data` (`DATABASE_URL=/data/database.db` is the
  image default). The `auric-data` volume is what keeps your session —
  never delete it unless you want to log out.
- No ports: the bot has no HTTP server.
- Health: `docker inspect auric` shows the process healthcheck.

Pair on first run (the container must already exist from the `run` above):

```sh
docker exec -it auric /app/auric --phone-number 923001234567
```

Update by rebuilding — the in-app `--update` self-updater does **not**
work in Docker (no git checkout or Go toolchain in the runtime image):

```sh
docker compose pull   # not needed; the image is built locally
docker compose up -d --build
```

---

## 5. Docker Compose (recommended for a home server)

```sh
cp .env.example .env   # set BOT_NUMBER and SUDO
docker compose up -d --build
docker compose exec auric /app/auric --phone-number 923001234567
docker compose logs -f auric
```

`docker-compose.yml` runs the bot with the database on the named volume
`auric-data`. To switch to Postgres, uncomment the `postgres` service
in the file and set in `.env`:

```
DATABASE_URL=postgres://auric:auric@postgres:5432/auric
```

Tear down without losing the session: `docker compose down` (keeps the
volume). `docker compose down -v` deletes the volume — and the session.

---

## 6. Heroku

Heroku's filesystem is ephemeral, so **SQLite does not work here** — you
must use the Heroku Postgres add-on (it sets `DATABASE_URL` for you).

Deploy button / CLI:

```sh
heroku create auric-bot --stack heroku-24
heroku addons:create heroku-postgresql:mini
heroku config:set BOT_NUMBER=923001234567 SUDO=923001234567 BOT_PREFIX=. BOT_MODE=private
git push heroku main
heroku ps:scale worker=1
```

Or use the **Deploy to Heroku** button with `app.json` in this repo — it
declares the Go buildpack, the Postgres add-on, the config vars and the
worker formation.

Pair after deploy (one-off dyno):

```sh
heroku run ./auric --phone-number 923001234567
```

The `Procfile` runs a `worker:` dyno only. Do not add a `web:` dyno —
the bot has no HTTP server and Heroku would mark it crashed.

---

## 7. Railway

1. Create a project from this repo in the Railway dashboard.
2. Railway auto-detects Go (Nixpacks) using `railway.json`: it builds with
   `go build -o auric .` and starts `./auric`.
3. Set variables in the dashboard: `BOT_NUMBER`, `SUDO`, `BOT_PREFIX`,
   `BOT_MODE`, `BOT_LANG`, `TZ`.
4. **Add a Volume** (dashboard → service → Volumes, mount `/data`) and
   set `DATABASE_URL=/data/database.db` — without a volume, every deploy
   wipes the SQLite session.
   - Or add a Postgres plugin and set `DATABASE_URL` to
     `${{Postgres.DATABASE_URL}}`.

Pair once from the Railway shell (dashboard → service → Shell):

```sh
./auric --phone-number 923001234567
```

---

## 8. Render

Use the `render.yaml` blueprint: connect the repo in the Render
dashboard → New → Blueprint → pick the repo → Apply.

- It creates a **background worker** (not a web service) on the free
  plan, with a 1 GB persistent disk mounted at `/data` and
  `DATABASE_URL=/data/database.db`.
- Set `BOT_NUMBER` and `SUDO` in the dashboard (they are `sync: false`
  in the blueprint, so they are never stored in git).

Pair once from the Render shell (dashboard → service → Shell):

```sh
./auric --phone-number 923001234567
```

Every deploy keeps the session because the disk persists.

---

## 9. Environment variables

All variables (see `.env.example` for the annotated list):

| Variable | Default | Purpose |
|---|---|---|
| `DATABASE_URL` | `database.db` (SQLite) | Database. `postgres://…` switches to Postgres |
| `BOT_NUMBER` | — | Bot phone number (international format, no `+`) |
| `BOT_PREFIX` | `.` | Command prefix |
| `BOT_LANG` | `en` | Language: en, es, pt, ar, hi, fr, de, ru, tr, sw, it |
| `BOT_MODE` | `private` | `private` (sudo only) or `public` |
| `SUDO` | — | Comma-separated owner numbers |
| `READ_MSGS` | `false` | Auto-mark incoming messages read |
| `ALWAYS_ONLINE` | `false` | Keep the bot shown as online |
| `AUTO_STATUS_VIEW` | `false` | Auto-view contacts' statuses |
| `CALL_REJECT` | `false` | Auto-reject incoming calls |
| `ANTI_DELETE` | `false` | Anti-delete: resend deleted messages |
| `STATUS_VIEW_EMOJI` | `❤️,🪻,🤍,🎐,🌸,💫` | Emojis used when viewing statuses |
| `TZ` | `Asia/Karachi` | Timezone for time-based features |
| `YT_COOKIE` | — | YouTube cookies (Netscape format) for gated downloads |
| `SIGHTENGINE_USER` / `SIGHTENGINE_SECRET` | — | Sightengine API keys for the antiporn filter |
| `TG_TOKEN` | — | Telegram bot token for Telegram sticker-pack import |

These apply on first run and are stored in the settings database; the
owner can also change most of them live with the bot's `.setvar` command.

---

## 10. Updating

On VPS / Termux (git checkout + Go toolchain present):

```sh
cd /opt/auric        # or ~/whatsapp-bot on Termux
git pull
go build -ldflags "-X main.sourceDir=$(pwd)" -o auric .
systemctl restart auric   # VPS only; on Termux restart the process
```

Or from inside WhatsApp, as owner: `.update` (pulls, rebuilds, restarts).

On Docker / Compose / Railway / Render / Heroku: redeploy (rebuild the
image or push to the connected repo). The in-app `.update` / `--update`
does not work on those platforms.

Database migrations run automatically on startup — a newer binary
upgrades an older database in place.

---

## 11. Backups

Back up the database file — it contains the session, settings and bot
data:

```sh
# SQLite (stop the bot first so the copy is clean)
systemctl stop auric            # VPS
cp /opt/auric/database.db /root/auric-backup-$(date +%F).db
systemctl start auric

# Docker
docker compose stop auric
docker run --rm -v auric-data:/data -v "$PWD":/backup alpine cp /data/database.db /backup/
docker compose start auric
```

To restore: stop the bot, put the backup file back as `database.db`
(or restore the Postgres database), start the bot — no re-pairing needed.
To log out completely, delete the database (or run
`./auric --delete-session <number>`).

**Never commit `.env` or `*.db` to git** — both are gitignored. Never
share your database file: it contains your WhatsApp session.

---

## 12. Troubleshooting

| Symptom | Fix |
|---|---|
| `No session found. Run with --phone-number` | Pair first: `./auric --phone-number <number>` |
| Pairing code rejected / expired | Codes expire fast — run the command again and enter the new code within a minute |
| Bot starts then stops, logs show `database is locked` | Two bot processes share one SQLite file. Stop the other one (`pkill -f auric`, or `systemctl stop auric`) |
| `ffmpeg: executable file not found` / sticker or download commands fail | Install ffmpeg (`pkg install ffmpeg` / `apt install ffmpeg`); the Docker image already includes it |
| `yt-dlp: executable file not found` | Install yt-dlp (`pkg install python-yt-dlp` / `apt install yt-dlp` / `pip install yt-dlp`) |
| `go: go.mod requires go >= 1.26` | Your Go is too old — install Go 1.26+ from https://go.dev/dl/ (the VPS script does this for you) |
| Heroku worker crashes immediately | Check you have the Postgres add-on (SQLite cannot persist on Heroku) and that only a `worker:` dyno is scaled |
| Bot works but commands do nothing | Check `BOT_MODE`: in `private` mode only sudo users can use it. Add your number to `SUDO` |
| High memory / bot killed (Termux, small VPS) | The Go build needs ~1 GB RAM. On a small VPS, add 2 GB swap (the `scripts/install.sh` installer does this automatically) |
| `.update` fails with `source directory not found` | The binary was built without `-X main.sourceDir=...`. Rebuild with the ldflag from the install steps, or update with `git pull` manually |

Still stuck? Run the bot in the foreground (`./auric`) and read the
first error it prints — it is usually the exact cause.
