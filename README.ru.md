<p align="center">
  <img src="docs/assets/logo.png" alt="Inkbin" width="280" />
</p>

<h3 align="center">Минималистичный, сверхбыстрый self-hosted движок для личного блогинга на чистом Go</h3>

<p align="center">
  <a href="README.md">🇬🇧 English</a> · <strong>🇷🇺 Русский</strong> · <a href="https://mitya.su/inkbin">Страница проекта</a>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License"></a>
  <img src="https://img.shields.io/badge/Go-CGO__ENABLED%3D0-00ADD8.svg" alt="Pure Go, No CGO">
  <img src="https://img.shields.io/badge/SQLite-WAL%20%2B%20FTS5-teal.svg" alt="SQLite WAL + FTS5">
</p>

---

**Inkbin** — open-source движок для личных блогов (в духе Эгеи и Thinkstack.blog), который собирается в **один статический бинарный файл** без CGO и внешних системных зависимостей.

### Ключевые возможности

- **Один статический бинарник (`CGO_ENABLED=0`):** pure-Go SQLite (`modernc.org/sqlite`, WAL + FTS5), статика админки, дефолтная тема, словари локализации и шрифты для OpenGraph вшиты через `go:embed`.
- **Zero-Config запуск:** `./inkbin` без конфигов сам создаёт `data/inkbin.db`, накатывает миграции и открывает 3-шаговый мастер настройки `/setup`.
- **Типографика из коробки:** серверный локалезависимый типограф (RU `«ёлочки»` и `„лапки“`, EN `“curly quotes”`, тире, неразрывные пробелы после коротких предлогов), который не трогает код, атрибуты и URL.
- **Расширенный Markdown:** заметки на полях на чистом CSS (`^[заметка]`), сноски (`[^1]`), врезки (`> [!NOTE|TIP|WARNING|IMPORTANT|ASIDE]`) и pure-Go подсветка кода Chroma.
- **Медиа и OpenGraph:** drag-and-drop и вставка картинок из буфера в редакторе с pure-Go ресайзом и конвертацией в WebP + автогенерация OG-карточек `1200×630` PNG на лету (`/og/{slug}.png`) с дисковым кэшем.
- **Минималистичная админка без SPA:** серверные Go-шаблоны + вендоренные HTMX и Alpine.js (работает полностью офлайн), Zen-редактор, живой превью, автосохранение, черновики, отложенная публикация и бэкап БД в один клик (`VACUUM INTO`).
- **Локализация (i18n):** из коробки поддерживает русский (`ru`) и английский (`en`), подхватывает кастомные словари из `./lang/` и проверяет переводы командой `./inkbin i18n check`.
- **Готов к продакшену:** опциональный Auto-HTTPS (Let's Encrypt через `--domain`), graceful shutdown, RSS 2.0 (`/rss.xml`), JSON Feed 1.1 (`/feed.json`), `sitemap.xml` и `robots.txt`.

### Скриншоты

<p align="center">
  <img src="docs/assets/screenshots/ru/post-sidenotes.png" alt="Пост Inkbin с заметками на полях, врезкой и подсветкой кода" width="820" />
</p>

| Главная лента | Режим фокуса в редакторе |
|---|---|
| ![Главная лента](docs/assets/screenshots/ru/home.png) | ![Редактор в режиме фокуса](docs/assets/screenshots/ru/editor-zen.png) |

| Мастер первичной настройки `/setup` | Автогенерируемая OpenGraph-карточка (1200×630) |
|---|---|
| ![Мастер настройки](docs/assets/screenshots/ru/setup.png) | ![OpenGraph-превью](docs/assets/screenshots/ru/og-preview.png) |

### Быстрый старт

```bash
# Сборка из исходников (pure Go, без CGO)
CGO_ENABLED=0 go build -o ./inkbin ./cmd/inkbin

# Запуск (создаст ./data/inkbin.db и откроет порт :8080)
./inkbin
```

Откройте `http://localhost:8080` в браузере и пройдите мастер первичной настройки `/setup`.

#### Флаги и подкоманды CLI

```bash
./inkbin serve --addr :8080 --data ./data        # Команда по умолчанию
./inkbin serve --domain blog.example.com         # Встроенный Auto-HTTPS (Let's Encrypt на :80/:443)
./inkbin i18n check                              # Проверка целостности словарей относительно en.json
./inkbin version                                 # Версия бинарника
```

Переменные окружения: `INKBIN_ADDR`, `INKBIN_DATA`, `INKBIN_DOMAIN`, `INKBIN_SECURE_COOKIE=1`.

### Документация

| Раздел | English | Русский |
|---|---|---|
| Локализация и добавление языков | [docs/i18n.md](docs/i18n.md) | [docs/i18n.ru.md](docs/i18n.ru.md) |
| Кастомизация тем и плагины | [docs/themes.md](docs/themes.md) | [docs/themes.ru.md](docs/themes.ru.md) |
| Деплой, Auto-HTTPS и бэкапы | [docs/deploy.md](docs/deploy.md) | [docs/deploy.ru.md](docs/deploy.ru.md) |
| Архитектура и дорожная карта | — | [PLAN.md](PLAN.md) |
| История изменений | [CHANGELOG.md](CHANGELOG.md) | — |

### Лицензия

Распространяется под лицензией [MIT](LICENSE). Copyright © 2026 Dmitry Vorotnikov (foxymitya).
