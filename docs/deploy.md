# Deployment & Operations Guide

> **🇬🇧 English** · [🇷🇺 Русский](deploy.ru.md)

Inkbin compiles to a single static binary (`CGO_ENABLED=0`) with zero external dependencies.

## 1. Zero-Config Local / VPS Run

```bash
./inkbin serve --addr :8080 --data ./data
```

On first start, Inkbin creates `./data/inkbin.db` (SQLite WAL mode) and redirects to `/setup`.

## 2. Built-in Auto-HTTPS (Let's Encrypt)

Point your domain's `A`/`AAAA` DNS record to your server and run Inkbin with `--domain` (or `INKBIN_DOMAIN`):

```bash
./inkbin serve --domain blog.example.com --data /var/lib/inkbin
```

Inkbin automatically binds `:80` (ACME HTTP-01 challenge + HTTPS redirect) and `:443` (TLS 1.2+ with automatic Let's Encrypt certificate provisioning and renewal cached in `<data-dir>/certs/`).

## 3. systemd Service (Linux)

```ini
[Unit]
Description=Inkbin Personal Blog
After=network.target

[Service]
Type=simple
User=inkbin
WorkingDirectory=/opt/inkbin
ExecStart=/opt/inkbin/inkbin serve --domain blog.example.com --data /opt/inkbin/data
Restart=on-failure
RestartSec=3
AmbientCapabilities=CAP_NET_BIND_SERVICE

[Install]
WantedBy=multi-user.target
```

## 4. Behind Caddy or Nginx (Reverse Proxy)

When running behind a reverse proxy on `127.0.0.1:8080`, set `INKBIN_SECURE_COOKIE=1` so session cookies carry the `Secure` attribute:

```caddyfile
blog.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

## 5. Backups

Click **Download backup (.db)** in `/admin/settings` at any time. Inkbin executes SQLite `VACUUM INTO` to create a consistent hot snapshot without locking readers, streams it to your browser, and cleans up the temporary file automatically. Don't forget to also back up `<data-dir>/uploads/` if you host images.
