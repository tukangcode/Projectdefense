#!/usr/bin/env bash
# Install / upgrade Kukar Civil Defense on a Debian/Ubuntu VPS (2C/2GB).
#
# Usage (on the VPS, from the unpacked release directory):
#   sudo bash deploy/install.sh
#
# Expects this layout at the release root:
#   kukar-defense-linux   (cross-compiled static binary)
#   migrations/           (001..018 sql)
#   web/static/           (css + js, served from disk)
#   deploy/.env.example   (template; copied to /opt/kcd/.env on first install)
set -euo pipefail

APP_DIR=/opt/kcd
APP_USER=kcd
BIN=kukar-defense-linux
SRC_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

if [[ $EUID -ne 0 ]]; then
  echo "jalankan sebagai root: sudo bash deploy/install.sh" >&2
  exit 1
fi

for required in "$BIN" migrations web/static deploy/kukar-defense.service deploy/.env.example; do
  [[ -e "$SRC_DIR/$required" ]] || { echo "Berkas rilis tidak lengkap: $required" >&2; exit 1; }
done

echo "==> membuat user sistem $APP_USER"
id -u "$APP_USER" >/dev/null 2>&1 || useradd --system --home "$APP_DIR" --shell /usr/sbin/nologin "$APP_USER"

echo "==> menyiapkan $APP_DIR"
mkdir -p "$APP_DIR"/{data/uploads,migrations,web/static,backups}
if [[ -f "$APP_DIR/data/kukar.db" ]]; then
  echo "==> backup SQLite sebelum pembaruan"
  backup="$APP_DIR/backups/kukar.db.bak-$(date +%Y%m%d-%H%M%S)"
  (umask 077; sqlite3 "$APP_DIR/data/kukar.db" ".timeout 10000" ".backup '$backup'")
fi
install -m 0755 "$SRC_DIR/$BIN" "$APP_DIR/$BIN.new"
mv -f "$APP_DIR/$BIN.new" "$APP_DIR/$BIN"
cp -r "$SRC_DIR/migrations/." "$APP_DIR/migrations/"
cp -r "$SRC_DIR/web/static/." "$APP_DIR/web/static/"

if [[ ! -f "$APP_DIR/.env" ]]; then
  echo "==> membuat .env dari template"
  install -m 0600 "$SRC_DIR/deploy/.env.example" "$APP_DIR/.env"
  SECRET="$(head -c 48 /dev/urandom | base64 | tr -d '\n=+/')"
  sed -i "s|^SESSION_SECRET=.*|SESSION_SECRET=$SECRET|" "$APP_DIR/.env"
  ADMIN_PASS="$(od -An -N24 -tx1 /dev/urandom | tr -d '[:space:]')"
  sed -i "s|^BOOTSTRAP_ADMIN_PASSWORD=.*|BOOTSTRAP_ADMIN_PASSWORD=$ADMIN_PASS|" "$APP_DIR/.env"
  echo "    SESSION_SECRET dan password admin acak dibuat di $APP_DIR/.env."
else
  echo "==> .env sudah ada — dipertahankan"
fi

chown -R "$APP_USER:$APP_USER" "$APP_DIR"
chmod 0600 "$APP_DIR/.env"

echo "==> memasang systemd unit"
install -m 0644 "$SRC_DIR/deploy/kukar-defense.service" /etc/systemd/system/kukar-defense.service
systemctl daemon-reload
systemctl enable kukar-defense
systemctl restart kukar-defense

sleep 2
if curl -fsS http://127.0.0.1:8080/healthz; then
  echo
  echo "==> OK. Service berjalan."
else
  echo "!! healthz gagal — cek: journalctl -u kukar-defense -n 50 --no-pager" >&2
  exit 1
fi

cat <<'EOF'

Langkah berikutnya:
  1. Pasang Caddy:  apt install caddy   (atau ikuti caddyserver.com/docs/install)
  2. Salin Caddyfile, ganti domain:      sudo cp deploy/Caddyfile /etc/caddy/Caddyfile
  3. Muat ulang:                          sudo systemctl reload caddy
  4. Login admin di https://DOMAIN/admin/login lalu GANTI password bootstrap.
  5. Cek SSE tidak dibuffer:              curl -N https://DOMAIN/api/events
EOF
