#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
export DEBIAN_FRONTEND=noninteractive
REPO="https://github.com/Sajadmiri1387/darkoob-panel.git"
APP="/opt/darkoob-panel"; ETC="/etc/darkoob-panel"; DB="darkoob_panel"; DBUSER="darkoob_panel"; PORT=8080
fail(){ echo "[خطا] $*" >&2; exit 1; }
ask(){ local v; read -r -p "$1" v; printf '%s' "$v"; }
[[ $(id -u) -eq 0 ]] || fail "با sudo اجرا کنید."
[[ -r /etc/os-release ]] || fail "سیستم‌عامل قابل تشخیص نیست."
. /etc/os-release
[[ "$ID" == ubuntu && ( "$VERSION_ID" == 22.04 || "$VERSION_ID" == 24.04 ) ]] || fail "فقط Ubuntu 22.04 و 24.04 پشتیبانی می‌شود."
command -v systemctl >/dev/null || fail "systemd لازم است."
if command -v caddy >/dev/null 2>&1 || [[ -s /etc/caddy/Caddyfile ]]; then fail "Caddy از قبل نصب یا پیکربندی شده است؛ برای جلوگیری از بازنویسی تنظیمات سایت‌های دیگر، ابتدا آن را بررسی کنید."; fi
[[ ! -e "$ETC/panel.env" && ! -e "$APP" ]] || fail "نصب قبلی یا مسیر موجود شناسایی شد؛ برای حفظ اطلاعات متوقف شد."
echo "=== نصب پنل مرکزی دارکوب ==="
echo "این نصب‌کننده Agent نصب نمی‌کند."
DOMAIN=""
if [[ $(ask 'دامنه دارید؟ [y/N]: ') =~ ^[Yy]$ ]]; then
  DOMAIN=$(ask 'دامنه (مثلاً panel.example.com): ')
  DOMAIN=$(printf '%s' "$DOMAIN" | tr '[:upper:]' '[:lower:]')
  [[ "$DOMAIN" =~ ^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,}$ ]] || fail "دامنه نامعتبر است."
  HOST="$DOMAIN"; SCHEME=https; SITE="$DOMAIN"
  echo "DNS دامنه باید به این سرور اشاره کند و پورت‌های 80 و 443 باز باشند."
else
  IP=$(curl -4fsS --max-time 8 https://api.ipify.org 2>/dev/null || hostname -I | awk '{print $1}')
  HOST=$(ask "IP عمومی [$IP]: ")
  [[ -n "$HOST" ]] || HOST="$IP"
  [[ "$HOST" =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ ]] || fail "IP نامعتبر است."
  SCHEME=http; SITE=":80"
  echo "هشدار: نصب با IP از HTTP بدون رمزنگاری استفاده می‌کند."
  [[ $(ask 'ادامه می‌دهید؟ [y/N]: ') =~ ^[Yy]$ ]] || fail "لغو شد."
fi
MODE=$(ask 'ساخت اطلاعات مدیر [random] یا ورود دستی [manual]؟ ')
if [[ "$MODE" == manual ]]; then
  EMAIL=$(ask 'ایمیل مدیر: ')
  [[ "$EMAIL" =~ ^[^[:space:]@]+@[^[:space:]@]+\.[^[:space:]@]+$ ]] || fail "ایمیل نامعتبر است."
  read -r -s -p 'رمز مدیر (حداقل 14 نویسه): ' PASS; echo
  [[ $(printf '%s' "$PASS" | wc -m) -ge 14 ]] || fail "رمز کوتاه است."
  read -r -s -p 'تکرار رمز: ' PASS2; echo
  [[ "$PASS" == "$PASS2" ]] || fail "رمزها یکسان نیستند."
else
  EMAIL="admin-$(openssl rand -hex 4)@darkoob.local"
  PASS=$(openssl rand -hex 24)
fi
SECRET=$(openssl rand -hex 24); API_TOKEN=$(openssl rand -hex 32); PANEL_ENCRYPTION_KEY=$(openssl rand -hex 32); DBPASS=$(openssl rand -hex 24); LOGIN="/$SECRET/login"
apt-get update -y
apt-get install -y ca-certificates curl gnupg git build-essential postgresql postgresql-contrib openssl
ARCH=$(dpkg --print-architecture)
case "$ARCH" in amd64) GOARCH=amd64;; arm64) GOARCH=arm64;; *) fail "معماری پشتیبانی نمی‌شود: $ARCH";; esac
if ! command -v go >/dev/null || ! go version | grep -q 'go1.23'; then
  curl -fsSL "https://go.dev/dl/go1.23.12.linux-$GOARCH.tar.gz" -o /tmp/go.tar.gz
  rm -rf /usr/local/go; tar -C /usr/local -xzf /tmp/go.tar.gz; rm /tmp/go.tar.gz
fi
export PATH="/usr/local/go/bin:$PATH"
if ! command -v node >/dev/null || ! node --version | grep -Eq '^v(20|22)\.'; then
  install -d -m 0755 /etc/apt/keyrings
  curl -fsSL https://deb.nodesource.com/gpgkey/nodesource-repo.gpg.key | gpg --dearmor --yes -o /etc/apt/keyrings/nodesource.gpg
  chmod 0644 /etc/apt/keyrings/nodesource.gpg
  echo "deb [arch=$ARCH signed-by=/etc/apt/keyrings/nodesource.gpg] https://deb.nodesource.com/node_20.x nodistro main" >/etc/apt/sources.list.d/nodesource.list
  apt-get update -y; apt-get install -y nodejs
fi
echo "[دارکوب] دریافت کد و ساخت برنامه..."
git clone --depth 1 "$REPO" "$APP"
cd "$APP"; go mod download
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /usr/local/bin/darkoob-panel-server ./cmd/server
cd "$APP/web"; npm install --no-audit --no-fund; npm run build
[[ -s dist/index.html ]] || fail "ساخت رابط وب ناموفق بود."
systemctl enable --now postgresql
if su - postgres -c "psql -tAc \"SELECT 1 FROM pg_roles WHERE rolname='$DBUSER'\"" | grep -q 1; then fail "نقش دیتابیس از قبل وجود دارد؛ نصب برای حفظ اطلاعات قبلی متوقف شد."; fi
if su - postgres -c "psql -tAc \"SELECT 1 FROM pg_database WHERE datname='$DB'\"" | grep -q 1; then fail "پایگاه داده از قبل وجود دارد؛ نصب برای حفظ اطلاعات قبلی متوقف شد."; fi
su - postgres -c "psql -v ON_ERROR_STOP=1 -c \"CREATE ROLE $DBUSER LOGIN PASSWORD '$DBPASS';\""
su - postgres -c "createdb -O '$DBUSER' '$DB'"
id darkoob >/dev/null 2>&1 || useradd --system --home /var/lib/darkoob-panel --create-home --shell /usr/sbin/nologin darkoob
install -d -o root -g darkoob -m 0750 "$ETC"
systemd_quote(){ local value="$1"; value="${value//\\/\\\\}"; value="${value//\"/\\\"}"; printf '"%s"' "$value"; }
cat >"$ETC/panel.env" <<EOF
HTTP_ADDR=127.0.0.1:$PORT
API_TOKEN=$API_TOKEN
PANEL_ENCRYPTION_KEY=$PANEL_ENCRYPTION_KEY
DATABASE_URL=postgres://$DBUSER:$DBPASS@127.0.0.1:5432/$DB?sslmode=disable
OWNER_EMAIL=$(systemd_quote "$EMAIL")
OWNER_PASSWORD=$(systemd_quote "$PASS")
COOKIE_SECURE=$([[ "$SCHEME" == https ]] && echo true || echo false)
CORS_ORIGIN=$SCHEME://$HOST
EOF
chown root:darkoob "$ETC/panel.env"; chmod 0640 "$ETC/panel.env"
chown -R root:root "$APP"; find "$APP" -type d -exec chmod 0755 {} \;; find "$APP" -type f -exec chmod 0644 {} \;
cat >/etc/systemd/system/darkoob-panel.service <<'UNIT'
[Unit]
Description=Darkoob Panel Control Plane
Wants=network-online.target postgresql.service
After=network-online.target postgresql.service
[Service]
Type=simple
User=darkoob
Group=darkoob
EnvironmentFile=/etc/darkoob-panel/panel.env
ExecStart=/usr/local/bin/darkoob-panel-server
Restart=always
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/lib/darkoob-panel
[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload; systemctl enable --now darkoob-panel
install -d -m 0755 /etc/apt/keyrings
curl -1sLf https://dl.cloudsmith.io/public/caddy/stable/gpg.key | gpg --dearmor --yes -o /etc/apt/keyrings/caddy-stable-archive-keyring.gpg
curl -1sLf https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt -o /etc/apt/sources.list.d/caddy-stable.list
apt-get update -y; apt-get install -y caddy
cat >/etc/caddy/Caddyfile <<EOF
$SITE {
  encode zstd gzip
  @login path $LOGIN
  handle @login {
    root * $APP/web/dist
    rewrite * /index.html
    file_server
  }
  @icon path /$SECRET/darkoob-mark.svg
  handle @icon {
    root * $APP/web/dist
    rewrite * /darkoob-mark.svg
    file_server
  }
  handle /assets/* {
    root * $APP/web/dist
    file_server
  }
  handle /api/* { reverse_proxy 127.0.0.1:$PORT }
  handle /healthz { reverse_proxy 127.0.0.1:$PORT }
  handle { respond "Not Found" 404 }
}
EOF
caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
systemctl enable --now caddy; systemctl reload caddy || systemctl restart caddy
if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q 'Status: active'; then
  ufw allow 80/tcp >/dev/null || true
  [[ "$SCHEME" != https ]] || ufw allow 443/tcp >/dev/null || true
fi
for n in $(seq 1 30); do curl -fsS "http://127.0.0.1:$PORT/healthz" >/dev/null && break || sleep 2; done
curl -fsS "http://127.0.0.1:$PORT/healthz" >/dev/null || { journalctl -u darkoob-panel --no-pager -n 40; fail "API اجرا نشد."; }
URL="$SCHEME://$HOST$LOGIN"
cat >/root/darkoob-panel-credentials.txt <<EOF
Darkoob Panel
URL: $URL
Username: $EMAIL
Password: $PASS
Secret login path: $LOGIN
EOF
chmod 0600 /root/darkoob-panel-credentials.txt
echo; echo "=== نصب پنل دارکوب تمام شد ==="
echo "آدرس ورود:  $URL"; echo "نام کاربری: $EMAIL"; echo "رمز عبور:   $PASS"
echo "اطلاعات ورود محرمانه: /root/darkoob-panel-credentials.txt (مجوز 600)"
echo "وضعیت: systemctl status darkoob-panel caddy"
echo "مسیر اختصاصی ورود جایگزین رمز عبور نیست؛ آن را محرمانه نگه دارید."
if [[ "$SCHEME" == http ]]; then echo "هشدار: HTTP رمزنگاری نشده است؛ برای استفاده عمومی دامنه و HTTPS تنظیم کنید."; else echo "Caddy صدور گواهی را انجام می‌دهد؛ DNS و پورت‌های 80/443 باید صحیح باشند."; fi
