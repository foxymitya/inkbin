# PLAN.md — Архитектура и план разработки Inkbin

> **Inkbin** — минималистичный, сверхбыстрый open-source (MIT) self-hosted движок для личного блогинга на Go, собираемый в один статический бинарник без CGO.

---

## 1. Структура директорий проекта

Чистый модульный Go layout без оверинжиниринга:

```text
inkbin/
├── cmd/
│   └── inkbin/
│       └── main.go                 # Точка входа, парсинг CLI-флагов и подкоманд (serve, i18n check, version)
├── embedfs/                        # Ресурсы, вшиваемые в бинарник через go:embed
│   ├── embed.go                    # //go:embed директивы и экспорт fs.FS
│   ├── admin/                      # Шаблоны и статика админки + мастера настройки
│   │   ├── static/                 # Вендоренные htmx.min.js, alpine.min.js, admin.css, admin.js
│   │   └── templates/              # Go html/template для /setup и /admin/*
│   ├── fonts/                      # Встроенные шрифты (например, Inter / PT Sans) для OG-генератора
│   ├── lang/                       # Встроенные словари локализации
│   │   ├── en.json                 # Эталонный словарь (EN)
│   │   └── ru.json                 # Русский словарь (RU)
│   └── themes/
│       └── default/                # Дефолтная минималистичная тема (типографика в духе Эгеи)
│           ├── theme.json          # Метаданные темы (название, автор, версия)
│           ├── static/             # CSS, favicon, минимальный JS
│           └── templates/          # layout.html, index.html, post.html, page.html, tag.html, search.html, 404.html
├── internal/
│   ├── assets/                     # OverlayFS: приоритет локальных ./themes, ./lang, ./plugins над embedfs
│   ├── auth/                       # Хеширование паролей (argon2id/bcrypt), сессии, CSRF-защита
│   ├── config/                     # Конфигурация из флагов/ENV (addr, data-dir, domain, tls) + zero-config дефолты
│   ├── feeds/                      # Генерация RSS 2.0 (/rss.xml), JSON Feed 1.1 (/feed.json), sitemap.xml, robots.txt
│   ├── i18n/                       # Загрузчик словарей, хелпер перевода T(), валидатор для CLI `i18n check`
│   ├── markdown/                   # Goldmark-пайплайн: сноски/заметки на полях, врезки, подсветка кода (Chroma)
│   ├── media/                      # Drag-and-drop загрузка, валидация, ресайз и pure-Go конвертация в WebP
│   ├── ogimage/                    # Pure-Go генератор OpenGraph PNG-превью на лету + дисковый кэш
│   ├── plugins/                    # Легкий загрузчик расширений из ./plugins (хуки шаблонов, head/footer injection)
│   ├── scheduler/                  # Фоновый тикер для публикации отложенных постов (scheduled -> published)
│   ├── server/                     # HTTP-сервер, роутер (net/http), middleware, Auto-HTTPS (autocert), graceful shutdown
│   │   ├── handlers_public.go      # Лента, пост, теги, поиск, статические страницы, фиды, OG
│   │   ├── handlers_admin.go       # Дашборд, редактор, автосохранение, медиа, настройки, бэкап
│   │   ├── handlers_setup.go       # Пошаговый мастер первичной настройки
│   │   └── middleware.go           # Setup-guard, auth-guard, CSRF, logging, recovery, security headers
│   ├── store/                      # Слой работы с SQLite (modernc.org/sqlite, WAL, миграции, репозитории)
│   │   ├── db.go                   # Подключение, PRAGMA, раннер миграций, hot backup (VACUUM INTO)
│   │   ├── migrations/             # Пронумерованные SQL-файлы (001_init.sql, ...) с go:embed
│   │   ├── posts.go                # CRUD постов/страниц, пагинация, теги, FTS5-поиск
│   │   ├── users.go                # Админ и сессии
│   │   ├── settings.go             # Настройки блога (key-value)
│   │   └── media.go                # Учет загруженных изображений
│   └── typograph/                  # Серверный локалезависимый типограф (RU/EN кавычки, тире, nbsp, обход code/HTML)
├── docs/                           # Документация для пользователей и контрибьюторов (i18n, темы, деплой)
├── .github/
│   └── workflows/
│       ├── ci.yml                  # go vet, go test -race, i18n check, сборка с CGO_ENABLED=0
│       └── release.yml             # Кросс-компиляция релизов (Linux/macOS/Windows, amd64/arm64)
├── AGENTS.md                       # Правила разработки и архитектурные ограничения
├── LICENSE                         # MIT License
├── PLAN.md                         # Текущий документ
├── README.md                       # Описание проекта, быстрый старт, скриншоты
└── go.mod
```

### Runtime-структура рядом с бинарником `./inkbin`

```text
./
├── inkbin                          # Единый статический бинарник
├── data/                           # Создается автоматически при первом запуске
│   ├── inkbin.db                   # SQLite БД (режим WAL: + .db-wal, .db-shm)
│   ├── uploads/YYYY/MM/*.webp      # Загруженные и сконвертированные изображения
│   ├── og-cache/*.png              # Кэш сгенерированных OpenGraph-картинок
│   └── certs/                      # Кэш сертификатов Let's Encrypt (если включен Auto-HTTPS)
├── themes/                         # (Опционально) Пользовательские темы / переопределение default
├── lang/                           # (Опционально) Пользовательские или переопределенные словари
└── plugins/                        # (Опционально) Скрипты/фрагменты расширений
```

---

## 2. Схема базы данных SQLite

БД инициализируется с параметрами:
- `PRAGMA journal_mode = WAL;`
- `PRAGMA foreign_keys = ON;`
- `PRAGMA busy_timeout = 5000;`
- `PRAGMA synchronous = NORMAL;`

### Таблицы и индексы

```sql
-- 1. Настройки блога (key-value: blog_title, blog_description, blog_url, locale, theme, setup_completed, etc.)
CREATE TABLE settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL DEFAULT '',
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 2. Пользователи (администратор блога)
CREATE TABLE users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    username      TEXT NOT NULL UNIQUE,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    display_name  TEXT NOT NULL DEFAULT '',
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 3. Сессии авторизации
CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    csrf_token TEXT NOT NULL,
    expires_at DATETIME NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_sessions_user_id ON sessions(user_id);
CREATE INDEX idx_sessions_expires_at ON sessions(expires_at);

-- 4. Посты и статические страницы («О себе», «Проекты» и др.)
CREATE TABLE posts (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    slug           TEXT NOT NULL UNIQUE,
    kind           TEXT NOT NULL DEFAULT 'post' CHECK (kind IN ('post', 'page')),
    status         TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'scheduled', 'published')),
    title          TEXT NOT NULL DEFAULT '',
    excerpt        TEXT NOT NULL DEFAULT '',
    body_md        TEXT NOT NULL DEFAULT '',       -- Исходный Markdown
    body_html      TEXT NOT NULL DEFAULT '',       -- Отрендеренный HTML после Markdown + Типограф
    body_plain     TEXT NOT NULL DEFAULT '',       -- Чистый текст без разметки (для FTS5 и сниппетов)
    locale         TEXT NOT NULL DEFAULT '',       -- Переопределение локали типографа для поста (если пусто — локаль блога)
    cover_image    TEXT NOT NULL DEFAULT '',       -- Опциональная обложка
    reading_time   INTEGER NOT NULL DEFAULT 1,     -- Расчетное время чтения (в минутах)
    is_pinned      INTEGER NOT NULL DEFAULT 0,     -- Закрепленный пост вверху ленты
    author_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    published_at   DATETIME,                       -- Дата публикации (или запланированная дата для scheduled)
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_posts_feed ON posts(kind, status, is_pinned DESC, published_at DESC);
CREATE INDEX idx_posts_scheduled ON posts(status, published_at) WHERE status = 'scheduled';

-- 5. Теги и связь многие-ко-многим
CREATE TABLE tags (
    id   INTEGER PRIMARY KEY AUTOINCREMENT,
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL
);

CREATE TABLE post_tags (
    post_id INTEGER NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (post_id, tag_id)
);
CREATE INDEX idx_post_tags_tag_id ON post_tags(tag_id);

-- 6. Загруженные медиафайлы
CREATE TABLE media (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    filename      TEXT NOT NULL,                   -- Оригинальное имя файла
    storage_path  TEXT NOT NULL UNIQUE,            -- Относительный путь: 2026/12/<hash>.webp
    mime_type     TEXT NOT NULL DEFAULT 'image/webp',
    size_bytes    INTEGER NOT NULL,
    width         INTEGER NOT NULL DEFAULT 0,
    height        INTEGER NOT NULL DEFAULT 0,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_media_created_at ON media(created_at DESC);

-- 7. Полнотекстовый поиск (SQLite FTS5) — external content table для экономии места
CREATE VIRTUAL TABLE posts_fts USING fts5(
    title,
    body_plain,
    content='posts',
    content_rowid='id',
    tokenize='unicode61 remove_diacritics 2'
);

-- Триггеры синхронизации FTS5 с таблицей posts
CREATE TRIGGER posts_ai AFTER INSERT ON posts BEGIN
    INSERT INTO posts_fts(rowid, title, body_plain)
    VALUES (new.id, new.title, new.body_plain);
END;

CREATE TRIGGER posts_ad AFTER DELETE ON posts BEGIN
    INSERT INTO posts_fts(posts_fts, rowid, title, body_plain)
    VALUES ('delete', old.id, old.title, old.body_plain);
END;

CREATE TRIGGER posts_au AFTER UPDATE OF title, body_plain ON posts BEGIN
    INSERT INTO posts_fts(posts_fts, rowid, title, body_plain)
    VALUES ('delete', old.id, old.title, old.body_plain);
    INSERT INTO posts_fts(rowid, title, body_plain)
    VALUES (new.id, new.title, new.body_plain);
END;
```

> **Примечание по FTS5:** при поиске в публичной части выполняется `JOIN posts p ON p.id = posts_fts.rowid WHERE posts_fts MATCH ? AND p.status = 'published' AND p.kind = 'post' ORDER BY bm25(posts_fts, 5.0, 1.0)` с генерацией подсвеченных сниппетов через `snippet(posts_fts, 1, '<mark>', '</mark>', '…', 24)`.

---

## 3. Пошаговый план разработки (Roadmap)

Каждый этап строится по циклу **Разработка -> Тестирование/QA -> Стабилизация**. После завершения любого этапа проект гарантированно компилируется с `CGO_ENABLED=0` и запускается локально.

### Этап 1: Каркас, Zero-Config БД, OverlayFS, i18n и мастер настройки (`/setup`)
*Цель: `./inkbin` запускается из пустой директории, создает `data/inkbin.db`, открывает пошаговый мастер настройки на выбранном языке и создает админа.*

- [x] Инициализация `go.mod`, базовая структура каталогов, `cmd/inkbin/main.go` (флаги `--addr`, `--data`, `--domain`, подкоманды `serve`, `i18n check`, `version`).
- [x] Слой `internal/store`: подключение `modernc.org/sqlite` (WAL, PRAGMA), встроенный раннер миграций, `001_init.sql`.
- [x] Слой `internal/assets`: `embedfs` (`go:embed`) + `OverlayFS` с приоритетом локальных `themes/`, `lang/`, `plugins/`.
- [x] Слой `internal/i18n`: загрузка `en.json` и `ru.json`, хелпер для шаблонов, CLI-команда `./inkbin i18n check`.
- [x] Слой `internal/auth`: хеширование паролей (`argon2id`/`bcrypt`), сессии в SQLite, CSRF-middleware.
- [x] HTTP-сервер с graceful shutdown и setup-guard middleware (редирект на `/setup`, если `setup_completed != 1`).
- [x] Веб-интерфейс мастера настройки `/setup` (выбор языка -> создание админа -> название и URL блога) + вход/выход `/admin/login`.
- [x] **Тестирование и стабилизация:** unit-тесты для миграций, `OverlayFS`, `i18n check`, `auth` и HTTP-флоу `/setup` -> `/admin/login`; проверка `CGO_ENABLED=0 go build` и `go test -race ./...`.

### Этап 2: Типографика, расширенный Markdown и ядро контента
*Цель: посты рендерятся с безупречной типографикой (RU/EN), сносками/заметками на полях, врезками и подсветкой кода.*

- [ ] `internal/typograph`: серверный типограф с учетом локали (`ru`: `«ёлочки»`, `en`: `“лапки”`, длинные тире, неразрывные пробелы после коротких предлогов) и безопасным обходом тегов `<code>`, `<pre>`, `<kbd>`, URL и HTML-атрибутов.
- [ ] `internal/markdown`: пайплайн на базе `goldmark` с поддержкой:
  - заметок на полях / сносок (sidenotes / footnotes);
  - врезок (callouts / asides);
  - подсветки синтаксиса кода (`chroma` в pure Go);
  - извлечения `body_plain` (для FTS5) и расчета `reading_time`.
- [ ] Репозиторий `internal/store/posts.go`: CRUD постов и статических страниц, нормализация/валидация slug (с защитой зарезервированных путей), управление тегами, FTS5-поиск.
- [ ] **Тестирование и стабилизация:** табличные unit-тесты типографа (RU/EN, вложенные кавычки, предлоги, защита кода), тесты Markdown-рендера, тесты SQLite FTS5-поиска и триггеров синхронизации.

### Этап 3: Публичная часть, дефолтная тема и фиды
*Цель: полноценный быстрый блог для читателей с красивой типографичной темой, поиском, тегами, страницами «О себе / Проекты» и всеми фидами.*

- [ ] Дефолтная тема `embedfs/themes/default`: чистая адаптивная верстка, акцент на читаемость и заметки на полях (в духе Эгеи / Thinkstack), поддержка светлой/темной темы (CSS `prefers-color-scheme`).
- [ ] Публичные обработчики (`handlers_public.go`):
  - главная лента с пагинацией (`/?page=N`), закрепленными постами;
  - страница поста (`/{slug}`) и статические страницы (`/about`, `/projects`);
  - фильтрация по тегу (`/tag/{slug}`);
  - полнотекстовый поиск (`/search?q=...`) с подсвеченными сниппетами FTS5;
  - кастомная страница 404.
- [ ] `internal/feeds`: генерация RSS 2.0 (`/rss.xml`), JSON Feed 1.1 (`/feed.json`), `sitemap.xml` и `robots.txt` с корректными заголовками и кэшированием (`ETag`/`Last-Modified`).
- [ ] **Тестирование и стабилизация:** HTTP-интеграционные тесты всех публичных маршрутов, валидация структуры RSS/JSON Feed/Sitemap, проверка переопределения темы через внешнюю папку `./themes/default/`.

### Этап 4: Минималистичная админка, редактор и планировщик публикаций
*Цель: удобное управление блогом без SPA-тяжеловесов — чистый HTML + HTMX + Alpine.js, Zen-редактор, черновики, автосохранение и отложенная публикация.*

- [ ] Вендоринг и вшивание HTMX и Alpine.js в `embedfs/admin/static/`.
- [ ] Список постов и страниц в админке (`/admin/posts`) с фильтрацией по статусу (`draft`, `scheduled`, `published`) и поиском.
- [ ] Distraction-free редактор (Zen mode):
  - живой предпросмотр Markdown + типографа через HTMX-эндпоинт;
  - автосохранение черновика (debounced HTMX POST);
  - управление тегами, slug, статусом и датой отложенной публикации;
  - редактирование статических страниц («О себе / Проекты»).
- [ ] `internal/scheduler`: фоновый воркер, переводящий `scheduled`-посты в `published` по наступлению `published_at` с корректным завершением по `context.Context`.
- [ ] Страница настроек блога (`/admin/settings`): название, описание, URL, язык, тема.
- [ ] **Тестирование и стабилизация:** тесты auth/CSRF на всех эндпоинтах админки, тесты автосохранения и планировщика публикаций, сквозная QA-проверка UX редактора.

### Этап 5: Медиа (Drag-and-Drop + WebP) и OpenGraph-генератор
*Цель: полноценная работа с картинками в редакторе и красивые автогенерируемые превью для соцсетей и Telegram.*

- [ ] `internal/media`: прием multipart-загрузок (PNG/JPEG/WebP/GIF), проверка магических байтов и лимита размера, ресайз с сохранением пропорций, pure-Go конвертация в WebP (без CGO), сохранение в `data/uploads/YYYY/MM/<hash>.webp` и запись в таблицу `media`.
- [ ] Интеграция drag-and-drop и paste-загрузки изображений прямо в редактор админки (автоматическая вставка Markdown-ссылки) + минимальная медиатека.
- [ ] `internal/ogimage`: pure-Go генератор PNG-карточек (1200×630) по маршруту `/og/{slug}.png` с встроенным шрифтом из `embedfs/fonts/`, переносом длинных заголовков, датой/брендом блога и дисковым кэшем в `data/og-cache/` (с инвалидацией при обновлении поста).
- [ ] Прокидывание мета-тегов `og:title`, `og:description`, `og:image`, `twitter:card` в шаблоны темы.
- [ ] **Тестирование и стабилизация:** тесты декодирования/ресайза/WebP-кодирования (включая битые файлы и превышение лимита), тесты генерации и кэширования OG-картинок, проверка отсутствия CGO.

### Этап 6: Расширения, Auto-HTTPS, бэкап, CI/CD и релиз v0.1.0
*Цель: production-ready эксплуатация в один клик, автоматический HTTPS, бэкапы и воспроизводимая сборка релизов.*

- [ ] `internal/plugins`: простая система расширений из папки `./plugins/` (инъекция HTML/JS/CSS в `<head>` и `<footer>`, например, для аналитики, комментариев или кастомных виджетов).
- [ ] Встроенный опциональный Auto-HTTPS (Let's Encrypt через `golang.org/x/crypto/acme/autocert` при передаче `--domain` / `INKBIN_DOMAIN`, хранение сертификатов в `data/certs/`).
- [ ] Бэкап БД в один клик из админки (`/admin/backup`): консистентный hot backup через `VACUUM INTO` во временный файл с потоковой отдачей и автоматической очисткой.
- [ ] `.github/workflows/ci.yml` (проверка `gofmt`, `go vet`, `go test -race`, `./inkbin i18n check`, сборка с `CGO_ENABLED=0`) и `.github/workflows/release.yml` (кросс-компиляция статических бинарников под Linux/macOS/Windows amd64/arm64 + контрольные суммы).
- [ ] Документация: `README.md`, `docs/i18n.md` (гайд для контрибьюторов по добавлению новых языков), `docs/themes.md`, `docs/deploy.md` (systemd, Docker/scratch, Caddy/Nginx или встроенный Auto-HTTPS).
- [ ] **Финальное тестирование и стабилизация:** сквозной E2E-прогон (чистый запуск -> setup -> создание поста с картинкой и сноской -> поиск -> RSS/JSON Feed -> OG-картинка -> бэкап), проверка кросс-компиляции всех целевых платформ.
