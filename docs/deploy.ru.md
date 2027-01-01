# Руководство по деплою и эксплуатации

> [🇬🇧 English](deploy.md) · **🇷🇺 Русский**

Inkbin собирается в один статический бинарник (`CGO_ENABLED=0`) без внешних системных зависимостей.

## 1. Zero-Config запуск

```bash
./inkbin serve --addr :8080 --data ./data
```

При первом запуске создаётся `./data/inkbin.db` (SQLite в режиме WAL), и браузер перенаправляется на мастер настройки `/setup`.

## 2. Встроенный Auto-HTTPS (Let's Encrypt)

Направьте `A`/`AAAA`-запись домена на сервер и запустите Inkbin с флагом `--domain` (или переменной `INKBIN_DOMAIN`):

```bash
./inkbin serve --domain blog.example.com --data /var/lib/inkbin
```

Inkbin автоматически поднимет `:80` (ACME HTTP-01 challenge + редирект на HTTPS) и `:443` (TLS 1.2+ с автоматическим выпуском и продлением сертификатов Let's Encrypt в `<data-dir>/certs/`).

## 3. Запуск как systemd-сервис (Linux)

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

## 4. За обратным прокси (Caddy / Nginx)

Если Inkbin работает за reverse proxy на `127.0.0.1:8080`, задайте переменную окружения `INKBIN_SECURE_COOKIE=1`, чтобы куки сессий выдавались с флагом `Secure`:

```caddyfile
blog.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

## 5. Резервное копирование

В любой момент откройте `/admin/settings` и нажмите **Скачать бэкап (.db)**. Inkbin выполняет консистентный hot-бэкап SQLite через `VACUUM INTO`, отдаёт файл браузеру и удаляет временную копию. Для полного бэкапа также сохраняйте директорию `<data-dir>/uploads/`.
