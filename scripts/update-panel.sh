#!/usr/bin/env bash
set -Eeuo pipefail

APP="/opt/darkoob-panel"
BIN="/usr/local/bin/darkoob-panel-server"
ENV_FILE="/etc/darkoob-panel/panel.env"
SERVICE="darkoob-panel"
HEALTH_URL="http://127.0.0.1:8080/healthz"
TMP="$(mktemp -d)"
BACKUP_BIN="$TMP/darkoob-panel-server.previous"
BACKUP_DIST="$TMP/dist.previous"
HAD_DIST=0
DEPLOYED=0

fail(){ echo "[خطا] $*" >&2; exit 1; }
cleanup(){ rm -rf "$TMP"; }
rollback(){
  local rc=$?
  if [[ "$DEPLOYED" -eq 1 && "$rc" -ne 0 ]]; then
    echo "[هشدار] بررسی سلامت پس از به‌روزرسانی ناموفق بود؛ نسخه قبلی بازگردانده می‌شود." >&2
    if [[ -s "$BACKUP_BIN" ]]; then install -o root -g root -m 0755 "$BACKUP_BIN" "$BIN"; fi
    if [[ "$HAD_DIST" -eq 1 && -d "$BACKUP_DIST" ]]; then rm -rf "$APP/web/dist"; cp -a "$BACKUP_DIST" "$APP/web/dist"; fi
    systemctl restart "$SERVICE" || true
  fi
  cleanup
  exit "$rc"
}
trap rollback EXIT

[[ "$(id -u)" -eq 0 ]] || fail "با sudo اجرا کنید."
[[ -d "$APP/.git" ]] || fail "مخزن نصب‌شده در $APP پیدا نشد."
git -C "$APP" diff --quiet && git -C "$APP" diff --cached --quiet || fail "تغییر محلی در فایل‌های مخزن وجود دارد؛ ابتدا آن‌ها را ذخیره یا بررسی کنید."
[[ -x "$BIN" ]] || fail "فایل اجرایی پنل پیدا نشد."
[[ -r "$ENV_FILE" ]] || fail "تنظیمات محرمانه پنل پیدا نشد؛ عملیات متوقف شد."
systemctl cat "$SERVICE.service" >/dev/null 2>&1 || fail "سرویس پنل نصب نیست."
command -v git >/dev/null || fail "git نصب نیست."
command -v go >/dev/null || fail "Go نصب نیست."
command -v node >/dev/null || fail "Node.js نصب نیست."
command -v npm >/dev/null || fail "npm نصب نیست."
command -v curl >/dev/null || fail "curl نصب نیست."
command -v openssl >/dev/null || fail "openssl نصب نیست."
if ! grep -Eq '^PANEL_ENCRYPTION_KEY=[0-9a-fA-F]{64}
  echo "[دارکوب] ایجاد کلید رمزنگاری اتصال پنل‌های سنایی..."
  printf '\nPANEL_ENCRYPTION_KEY=%s\n' "$(openssl rand -hex 32)" >> "$ENV_FILE"
  chown root:darkoob "$ENV_FILE"; chmod 0640 "$ENV_FILE"
fi

cp -a "$BIN" "$BACKUP_BIN"
if [[ -d "$APP/web/dist" ]]; then cp -a "$APP/web/dist" "$BACKUP_DIST"; HAD_DIST=1; fi

echo "[دارکوب] دریافت آخرین کد از شاخه main..."
git -C "$APP" fetch --depth 1 origin main
git -C "$APP" reset --hard FETCH_HEAD

echo "[دارکوب] اجرای تست‌ها و ساخت Backend..."
cd "$APP"
go test ./...
go vet ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$TMP/darkoob-panel-server" ./cmd/server

echo "[دارکوب] ساخت داشبورد..."
DEPLOYED=1
cd "$APP/web"
npm install --no-audit --no-fund
npm run build
[[ -s "$APP/web/dist/index.html" ]] || fail "ساخت داشبورد کامل نشد."

echo "[دارکوب] جایگزینی نسخه و راه‌اندازی مجدد..."
install -o root -g root -m 0755 "$TMP/darkoob-panel-server" "$BIN"
systemctl restart "$SERVICE"
healthy=0
for _ in $(seq 1 30); do
  if curl -fsS --max-time 3 "$HEALTH_URL" >/dev/null; then healthy=1; break; fi
  sleep 2
done
[[ "$healthy" -eq 1 ]] || { journalctl -u "$SERVICE" --no-pager -n 60 >&2; fail "API پس از به‌روزرسانی سالم نشد."; }
systemctl is-active --quiet "$SERVICE" || fail "سرویس پنل فعال نیست."

DEPLOYED=0
echo "[موفق] پنل دارکوب به‌روزرسانی شد."
echo "نسخه کد: $(git -C "$APP" rev-parse --short HEAD)"
echo "وضعیت سرویس: $(systemctl is-active "$SERVICE")"
echo "بررسی سلامت: $HEALTH_URL"
echo "تنظیمات محرمانه و دیتابیس دست‌نخورده باقی مانده‌اند."
 "$ENV_FILE"; then
  echo "[دارکوب] ایجاد کلید رمزنگاری اتصال پنل‌های سنایی..."
  printf '\nPANEL_ENCRYPTION_KEY=%s\n' "$(openssl rand -hex 32)" >> "$ENV_FILE"
  chown root:darkoob "$ENV_FILE"; chmod 0640 "$ENV_FILE"
fi

cp -a "$BIN" "$BACKUP_BIN"
if [[ -d "$APP/web/dist" ]]; then cp -a "$APP/web/dist" "$BACKUP_DIST"; HAD_DIST=1; fi

echo "[دارکوب] دریافت آخرین کد از شاخه main..."
git -C "$APP" fetch --depth 1 origin main
git -C "$APP" reset --hard FETCH_HEAD

echo "[دارکوب] اجرای تست‌ها و ساخت Backend..."
cd "$APP"
go test ./...
go vet ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$TMP/darkoob-panel-server" ./cmd/server

echo "[دارکوب] ساخت داشبورد..."
DEPLOYED=1
cd "$APP/web"
npm install --no-audit --no-fund
npm run build
[[ -s "$APP/web/dist/index.html" ]] || fail "ساخت داشبورد کامل نشد."

echo "[دارکوب] جایگزینی نسخه و راه‌اندازی مجدد..."
install -o root -g root -m 0755 "$TMP/darkoob-panel-server" "$BIN"
systemctl restart "$SERVICE"
healthy=0
for _ in $(seq 1 30); do
  if curl -fsS --max-time 3 "$HEALTH_URL" >/dev/null; then healthy=1; break; fi
  sleep 2
done
[[ "$healthy" -eq 1 ]] || { journalctl -u "$SERVICE" --no-pager -n 60 >&2; fail "API پس از به‌روزرسانی سالم نشد."; }
systemctl is-active --quiet "$SERVICE" || fail "سرویس پنل فعال نیست."

DEPLOYED=0
echo "[موفق] پنل دارکوب به‌روزرسانی شد."
echo "نسخه کد: $(git -C "$APP" rev-parse --short HEAD)"
echo "وضعیت سرویس: $(systemctl is-active "$SERVICE")"
echo "بررسی سلامت: $HEALTH_URL"
echo "تنظیمات محرمانه و دیتابیس دست‌نخورده باقی مانده‌اند."
