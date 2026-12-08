#!/usr/bin/env bash
set -euo pipefail

REPO_URL="https://github.com/ayzalee/whatsapp-bot.git"
BOT_DIR="$HOME/whatsapp-bot"

info()    { printf "\033[36m[INFO]\033[0m %s\n" "$1"; }
success() { printf "\033[32m[OK]\033[0m %s\n" "$1"; }
warn()    { printf "\033[33m[WARN]\033[0m %s\n" "$1"; }

if [ -z "${TERMUX_VERSION:-}" ] && [ ! -d "/data/data/com.termux" ]; then
    warn "This script is for Termux on Android. It does not look like Termux here."
    printf "Continue anyway? [y/N] "
    read -r ans
    [ "$ans" = "y" ] || [ "$ans" = "Y" ] || exit 1
fi

info "Updating Termux packages..."
pkg update -y
info "Installing Go, git, ffmpeg, ImageMagick and yt-dlp..."
pkg install -y golang git ffmpeg imagemagick python-yt-dlp

if [ -d "$BOT_DIR/.git" ]; then
    info "Repo exists — pulling latest..."
    git -C "$BOT_DIR" pull --ff-only
else
    info "Cloning Auric into $BOT_DIR ..."
    git clone --depth 1 "$REPO_URL" "$BOT_DIR"
fi

if [ ! -f "$BOT_DIR/.env" ]; then
    cp "$BOT_DIR/.env.example" "$BOT_DIR/.env"
    echo ""
    printf "  Bot prefix (default: .): "
    read -r bot_prefix
    [ -n "$bot_prefix" ] && sed -i "s|BOT_PREFIX=.*|BOT_PREFIX=$bot_prefix|" "$BOT_DIR/.env"

    printf "  Your phone number, sudo (international format, e.g. 923001234567): "
    read -r sudo_num
    [ -n "$sudo_num" ] && sed -i "s|SUDO=.*|SUDO=$sudo_num|" "$BOT_DIR/.env"
    success ".env created"
else
    info ".env already exists — keeping it"
fi

info "Building the bot (this takes a few minutes on a phone)..."
cd "$BOT_DIR"
go build -ldflags "-X main.sourceDir=$(pwd)" -o auric .
success "Built ./auric"

echo ""
printf "  Phone number to pair (international format, e.g. 923001234567).\n"
printf "  Leave blank to pair later with: ./auric --phone-number <number>\n"
printf "  Number: "
read -r phone_number

if [ -n "$phone_number" ]; then
    info "Starting the bot for pairing — enter the code in WhatsApp > Settings > Linked Devices > Link a Device > Link with phone number."
    ./auric --phone-number "$phone_number"
    echo ""
fi

echo ""
success "Install complete."
echo "  Keep Termux alive:   termux-wake-lock"
echo "  Start the bot:       cd $BOT_DIR && nohup ./auric > bot.log 2>&1 &"
echo "  Watch the logs:      tail -f $BOT_DIR/bot.log"
echo "  Stop the bot:        pkill -f 'whatsapp-bot/auric'"
echo "  Update the bot:      cd $BOT_DIR && git pull && go build -ldflags \"-X main.sourceDir=\$(pwd)\" -o auric . && pkill -f 'whatsapp-bot/auric' && nohup ./auric > bot.log 2>&1 &"
echo "  (Or inside WhatsApp, as owner: .update)"
