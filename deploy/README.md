# Deploy — Komodos (Linux VPS 2C/2GB)

Target: Debian 12 / Ubuntu 22.04+, **no Docker**, single Go binary + SQLite
(`modernc.org/sqlite`, CGO off so it cross-compiles cleanly from Windows).

## 1. Build the release pack (on Windows)

Use Go as specified in go.mod. Python 3 and npm prepare the local UI once.
Alternatively unpack the CI artifact `komodos-ui` directly into `web/static/vendor/` before building.
On the VPS install `sqlite3` for backups on upgrade and `curl` for the health check.

```powershell
.\deploy\build-linux.ps1 -Version 0.6.0
```

Produces `dist\kcd-linux-amd64-0.6.0.zip` containing:

```
komodos-linux        # static binary, CGO off
migrations/                # 001..021 (run automatically at startup)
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

When upgrading a differently named systemd unit, stop and disable the old unit
before running the installer. Keep the existing `/opt/kcd/.env` and its `DB_PATH`.
The installer backs up databases under `/opt/kcd/data` with a `.db` suffix.
Back up any external database separately. Do not start two units on the same database.

```bash
scp dist/kcd-linux-amd64-0.6.0.zip root@VPS:/tmp/
ssh root@VPS
cd /tmp && unzip -o kcd-linux-amd64-0.6.0.zip -d kcd && cd kcd
sudo bash deploy/install.sh
```

`install.sh` does:

1. creates the system user `kcd`
2. lays out `/opt/kcd` (`data/uploads`, `migrations`, `web/static`, `backups`)
3. backs up an existing default database via SQLite's backup API before replacing files
4. creates a new `/opt/kcd/.env` with a random session secret and administrator password on first install
5. installs, enables and starts `komodos.service`
6. probes `http://127.0.0.1:8080/healthz`

Read the initial password locally from the protected environment file and change it
after signing in. An upgrade preserves existing credentials. Back up custom DB paths
separately. Confirm APP_URL and the contact directory before making the site public.

### Optional v0.6 device alerts

For Web Push set `WEB_PUSH_CONTACT` to a real mailto or HTTPS contact in `/opt/kcd/.env`.
Restart the service and keep the private `/opt/kcd/data/komodos.db.vapid` key alongside secure
database backups. Leave the setting empty to use the in-app inbox only. Proxy
`/komodos-sw.js` under the configured application prefix without redirects.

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

Use the SQLite backup API to include committed WAL changes while the server runs.

```bash
sqlite3 /opt/kcd/data/komodos.db ".backup '/opt/kcd/backups/komodos-$(date +%F).db'"
```

Suggested cron (02:30 daily, keep 14 days):

```cron
30 2 * * * sqlite3 /opt/kcd/data/komodos.db ".backup '/opt/kcd/backups/komodos-$(date +\%F).db'" && find /opt/kcd/backups -name 'komodos-*.db' -mtime +14 -delete
```

## 5. Upgrade

```bash
# on Windows
.\deploy\build-linux.ps1 -Version 0.4.1
# on the VPS
cd /tmp && unzip -o kcd-linux-amd64-0.4.1.zip -d kcd-new && cd kcd-new
sudo bash deploy/install.sh      # keeps .env, backs up the db, restarts
```

## Checklist before going live

- [ ] `SESSION_SECRET` random (install.sh does it)
- [ ] `BOOTSTRAP_ADMIN_PASSWORD` changed, admin password rotated after first login
- [ ] `APP_ENV=production` (makes the session cookie `Secure`)
- [ ] `APP_URL` set to the real `https://` domain
- [ ] Caddy serving HTTPS, `/api/events` streaming (no buffering)
- [ ] `data/` and `backups/` owned by `kcd`, `.env` mode `0600`
- [ ] Legacy PHP database password rotated
