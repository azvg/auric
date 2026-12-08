#!/usr/bin/env bash
set -euo pipefail

REPO_URL="https://github.com/ayzalee/whatsapp-bot.git"
BOT_DIR="/opt/auric"
SERVICE_NAME="auric"

info()    { printf "\033[36m[INFO]\033[0m %s\n" "$1"; }
success() { printf "\033[32m[OK]\033[0m %s\n" "$1"; }
warn()    { printf "\033[33m[WARN]\033[0m %s\n" "$1"; }
error()   { printf "\033[31m[ERROR]\033[0m %s\n" "$1" >&2; exit 1; }

if [ "$(id -u)" -ne 0 ]; then
    error "Run as root or with sudo: sudo bash $0"
fi
if [ ! -f /etc/os-release ]; then
    error "Cannot detect OS (no /etc/os-release). This installer targets Ubuntu/Debian."
fi
. /etc/os-release
case "${ID:-}" in
    ubuntu|debian|pop|linuxmint) ;;
    *) error "Unsupported distro: ${ID:-unknown}. Use Ubuntu or Debian." ;;
esac
BOT_USER="${SUDO_USER:-root}"
info "Installing for user: $BOT_USER (bot directory: $BOT_DIR)"

info "Installing system dependencies..."
export DEBIAN_FRONTEND=noninteractive
apt-get update -y
apt-get install -y --no-install-recommends \
    ca-certificates curl git ffmpeg imagemagick python3-pip xz-utils
apt-get install -y yt-dlp 2>/dev/null || \
    pip3 install -U yt-dlp --break-system-packages 2>/dev/null || \
    warn "yt-dlp could not be installed — video downloads will fail until you install it"

need_go=1
if command -v go >/dev/null 2>&1; then
    go_ver="$(go version | awk '{print $3}')"
    case "$go_ver" in
        go1.2[6-9]*|go1.[3-9][0-9]*|go[2-9].*) need_go=0 ;;
    esac
fi
if [ "$need_go" -eq 1 ]; then
    GO_VERSION="$(curl -fsSL https://go.dev/dl/?mode=json \
        | grep -o '"version":"go1\.26[^"]*"' | head -n 1 | cut -d'"' -f4)"
    GO_VERSION="${GO_VERSION:-go1.26.0}"
    info "Installing $GO_VERSION from go.dev ..."
    curl -fsSL "https://go.dev/dl/${GO_VERSION}.linux-amd64.tar.gz" -o /tmp/go.tar.gz
    rm -rf /usr/local/go
    tar -C /usr/local -xzf /tmp/go.tar.gz
    rm -f /tmp/go.tar.gz
    ln -sf /usr/local/go/bin/go /usr/local/bin/go
    success "Go installed: $(go version)"
else
    info "System Go is new enough: $(go version)"
fi

if [ -d "$BOT_DIR/.git" ]; then
    info "Repo exists — pulling latest..."
    git -C "$BOT_DIR" pull --ff-only
else
    info "Cloning Auric into $BOT_DIR ..."
    git clone --depth 1 "$REPO_URL" "$BOT_DIR"
fi
chown -R "$BOT_USER:$BOT_USER" "$BOT_DIR"

if [ ! -f "$BOT_DIR/.env" ]; then
    cp "$BOT_DIR/.env.example" "$BOT_DIR/.env"
    echo ""
    printf "  Bot prefix (default: .): "
    read -r bot_prefix
    [ -n "$bot_prefix" ] && sed -i "s|BOT_PREFIX=.*|BOT_PREFIX=$bot_prefix|" "$BOT_DIR/.env"

    printf "  Your phone number, sudo (international format, e.g. 923001234567): "
    read -r sudo_num
    [ -n "$sudo_num" ] && sed -i "s|SUDO=.*|SUDO=$sudo_num|" "$BOT_DIR/.env"
    chown "$BOT_USER:$BOT_USER" "$BOT_DIR/.env"
    success ".env created"
else
    info ".env already exists — keeping it"
fi

info "Building the bot..."
sudo -u "$BOT_USER" bash -c "cd '$BOT_DIR' && go build -ldflags '-X main.sourceDir=$BOT_DIR' -o auric ." 2>/dev/null \
    || (cd "$BOT_DIR" && go build -ldflags "-X main.sourceDir=$BOT_DIR" -o auric .)
chown "$BOT_USER:$BOT_USER" "$BOT_DIR/auric"
success "Built $BOT_DIR/auric"

echo ""
printf "  Phone number to pair (international format, e.g. 923001234567).\n"
printf "  Leave blank to pair later with: cd $BOT_DIR && ./auric --phone-number <number>\n"
printf "  Number: "
read -r phone_number

if [ -n "$phone_number" ]; then
    info "Starting the bot for pairing — enter the code in WhatsApp > Settings > Linked Devices > Link a Device > Link with phone number."
    echo "  (Press Ctrl+C once the bot shows 'Already logged in.' or after pairing.)"
    if command -v sudo >/dev/null 2>&1 && [ "$BOT_USER" != "root" ]; then
        sudo -u "$BOT_USER" bash -c "cd '$BOT_DIR' && ./auric --phone-number '$phone_number'" || true
    else
        (cd "$BOT_DIR" && ./auric --phone-number "$phone_number") || true
    fi
    echo ""
fi

info "Installing systemd service $SERVICE_NAME ..."
cat > "/etc/systemd/system/$SERVICE_NAME.service" << SVCEOF
[Unit]
Description=Auric WhatsApp Bot
After=network-online.target
Wants=network-online.target
StartLimitIntervalSec=60
StartLimitBurst=5

[Service]
Type=simple
User=$BOT_USER
WorkingDirectory=$BOT_DIR
ExecStart=$BOT_DIR/auric
Restart=always
RestartSec=5
StandardOutput=append:$BOT_DIR/bot.log
StandardError=append:$BOT_DIR/bot.log

[Install]
WantedBy=multi-user.target
SVCEOF

systemctl daemon-reload
systemctl enable "$SERVICE_NAME" >/dev/null
systemctl restart "$SERVICE_NAME"
success "Service installed and started"

echo ""
success "Install complete."
echo "  Status:  systemctl status $SERVICE_NAME"
echo "  Logs:    tail -f $BOT_DIR/bot.log"
echo "  Stop:    systemctl stop $SERVICE_NAME"
echo "  Restart: systemctl restart $SERVICE_NAME"
echo "  Update:  cd $BOT_DIR && git pull && go build -ldflags \"-X main.sourceDir=\$(pwd)\" -o auric . && systemctl restart $SERVICE_NAME"
echo "  (Or inside WhatsApp, as owner: .update)"
echo "  Back up your session: cp $BOT_DIR/database.db somewhere safe — losing it means re-pairing."
