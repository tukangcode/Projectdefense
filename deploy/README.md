# Deploy — Komodos (Linux VPS 2C/2GB)

Target: Debian 12 / Ubuntu 22.04+, **no Docker**, single Go binary + SQLite
(`modernc.org/sqlite`, CGO off so it cross-compiles cleanly from Windows).

## 1. Build the release pack (on Windows)

```powershell
.\deploy\build-linux.ps1 -Version 0.4.0
```

Produces `dist\kcd-linux-amd64-0.4.0.zip` containing:

```
komodos-linux        # static binary, CGO off
migrations/                # 001..011 (run automatically at startup)
web/static/                # css + js (served from disk, not embedded)
deploy/install.sh
deploy/komodos.service
deploy/Caddyfile
deploy/.env.example
deploy/README.md
VERSION
```

ARM VPS: `.\deploy\build-linux.ps1 -Arch arm64`.

## 2. Install on the VPS

```bash
scp dist/kcd-linux-amd64-0.4.0.zip root@VPS:/tmp/
ssh root@VPS
cd /tmp && unzip -o kcd-linux-amd64-0.4.0.zip -d kcd && cd kcd
sudo ./deploy/install.sh
```

`install.sh` does:

1. creates the system user `kcd`
2. lays out `/opt/kcd` (`data/uploads`, `migrations`, `web/static`, `backups`)
3. copies `.env.example` → `/opt/kcd/.env` **and generates a random `SESSION_SECRET`**
4. backs up any existing `data/kukar.db` into `backups/`
5. installs + enables + starts `komodos.service`
6. probes `http://127.0.0.1:8080/healthz`

**Before the first start**, edit `/opt/kcd/.env` and change
`BOOTSTRAP_ADMIN_PASSWORD` — otherwise the admin account is created with the
default password.

## 3. TLS + SSE (Caddy)

```bash
apt install -y caddy
sudo cp /opt/kcd/deploy/Caddyfile /etc/caddy/Caddyfile
sudo sed -i 's/kcd.example.id/YOUR-DOMAIN.id/' /etc/caddy/Caddyfile
sudo systemctl reload caddy
```

The Caddyfile disables buffering for `/api/events` (`flush_interval -1`) so SSE
events arrive instantly. With Nginx the equivalent is:

```nginx
location /api/events {
    proxy_pass http://127.0.0.1:8080;
    proxy_buffering off;
    proxy_read_timeout 3600s;
    proxy_set_header Connection '';
    proxy_http_version 1.1;
}
```

## 4. Operations

```bash
systemctl status komodos
journalctl -u komodos -f          # logs
curl -s localhost:8080/healthz          # {"status":"ok",...}
curl -N https://DOMAIN/api/events       # SSE smoke test (Ctrl-C to stop)
```

Backups (SQLite is a single file — stop-free copy is safe with WAL):

```bash
sqlite3 /opt/kcd/data/kukar.db ".backup '/opt/kcd/backups/kukar-$(date +%F).db'"
```

Suggested cron (02:30 daily, keep 14 days):

```cron
30 2 * * * sqlite3 /opt/kcd/data/kukar.db ".backup '/opt/kcd/backups/kukar-$(date +\%F).db'" && find /opt/kcd/backups -name 'kukar-*.db' -mtime +14 -delete
```

## 5. Upgrade

```bash
# on Windows
.\deploy\build-linux.ps1 -Version 0.4.1
# on the VPS
cd /tmp && unzip -o kcd-linux-amd64-0.4.1.zip -d kcd-new && cd kcd-new
sudo ./deploy/install.sh      # keeps .env, backs up the db, restarts
```

## Checklist before going live

- [ ] `SESSION_SECRET` random (install.sh does it)
- [ ] `BOOTSTRAP_ADMIN_PASSWORD` changed, admin password rotated after first login
- [ ] `APP_ENV=production` (makes the session cookie `Secure`)
- [ ] `APP_URL` set to the real `https://` domain
- [ ] Caddy serving HTTPS, `/api/events` streaming (no buffering)
- [ ] `data/` and `backups/` owned by `kcd`, `.env` mode `0600`
- [ ] Legacy PHP database password rotated