# Changelog

All notable changes to **Inkbin** will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.1] - 2027-01-01

### Added
- Official project homepage links (`https://mitya.su/en/inkbin` and `https://mitya.su/inkbin`) in CLI (`inkbin version`), RSS 2.0 `<generator>`, default theme `<meta name="generator">` and locale-aware footer, `theme.json`, and bilingual READMEs.
- Open-source community health files: GitHub Issue forms (`bug_report.yml`, `feature_request.yml`, `config.yml`), `PULL_REQUEST_TEMPLATE.md`, `CONTRIBUTING.md`, and `SECURITY.md`.
- Automated release notes extraction from `CHANGELOG.md` in `.github/workflows/release.yml`.

## [0.1.0] - 2027-01-01

### Added
- Lightweight plugin loader (`internal/plugins`): injects sorted `./plugins/*.head.html`, `*.footer.html`, and `*.post.html` snippets into public pages without rebuilding.
- Optional built-in Auto-HTTPS (`golang.org/x/crypto/acme/autocert`) when `--domain` / `INKBIN_DOMAIN` is set, caching Let's Encrypt certificates in `data/certs/` with graceful shutdown of both `:80` and `:443` servers.
- One-click consistent SQLite hot backup (`POST /admin/backup` via `VACUUM INTO`) exposed in `/admin/settings` with CSRF protection and temporary file cleanup.
- Automated GitHub Actions release workflow (`.github/workflows/release.yml`) cross-compiling `CGO_ENABLED=0` static binaries for Linux/macOS/Windows (`amd64`/`arm64`) with `SHA256SUMS.txt`.
- GitHub Codespaces `.devcontainer/devcontainer.json` for instant live preview.
- Bilingual (EN + RU) documentation (`README.md` / `README.ru.md`, `docs/i18n*.md`, `docs/themes*.md`, `docs/deploy*.md`) with full EN & RU screenshot galleries in `docs/assets/screenshots/`.
- Unit and integration tests for plugins injection, one-click SQLite backup integrity, and all security regressions (`B1`–`B5`, `M1`–`M5`).

### Security & Fixed
- Escaped SQLite FTS5 search snippets before injecting `<mark>` tags to prevent Stored XSS in `/search` (`B1`).
- Replaced inline JS string interpolation in admin Alpine/HTML templates with `data-*` attributes and hardened filename sanitization to prevent expression injection (`B2`, `M7`).
- Enforced setup step ordering and authenticated session checks on `POST /setup?step=2|3` (`B3`).
- Added `image.DecodeConfig` dimension and pixel-count caps (10,000px / 40 MP) prior to decoding uploads to prevent decompression-bomb OOM DoS (`B4`).
- Enforced `http.MaxBytesReader` inside `requireSessionCSRF` before form/multipart parsing (`B5`).
- Fixed out-of-range page panic on `/tag/{slug}?page=N` (`M1`), removed raw SQL/decoder errors from UI responses (`M2`), added per-IP login rate limiting and bounded Argon2id concurrency with timing equalization (`M3`), disabled directory listing on `/uploads/` and `/theme/static/` (`M4`), validated theme selection and `http`/`https` `blog_url` (`M5`), made OG cache writes atomic (`M6`), added CSP/HSTS headers, periodic expired-session cleanup, and graceful scheduler `WaitGroup` shutdown.
- Renamed Russian focus-mode button labels (`Фокус` / `Выйти из фокуса`) in `embedfs/lang/ru.json`.

## [0.0.5] - 2027-01-01

### Added
- Pure-Go media pipeline (`internal/media`, `internal/store/media.go`, `CGO_ENABLED=0`): validates magic bytes (PNG/JPEG/GIF/WebP) and size limits, resizes oversized images proportionally (`CatmullRom`), encodes to WebP (`nativewebp`, stripping EXIF/polyglots), stores in `data/uploads/YYYY/MM/<hash>.webp`, and serves via `/uploads/` with immutable cache headers.
- Admin media library (`/admin/media`, `POST /admin/media/upload`, `POST /admin/media/{id}/delete`) plus drag-and-drop, clipboard paste, and file-picker image upload directly inside the Zen editor with automatic Markdown insertion.
- Pure-Go OpenGraph PNG generator (`internal/ogimage`) using embedded SIL OFL PT Sans fonts (`embedfs/fonts/`): renders 1200×630 cards with Cyrillic/Latin word wrapping, blog branding, and date/reading-time metadata at `/og/{slug}.png` and `/og/default.png` with content-hashed disk caching in `data/og-cache/` and `ETag` `304` support.
- OpenGraph (`og:title`, `og:description`, `og:type`, `og:url`, `og:image`) and Twitter Card (`summary_large_image`) meta tags in the default theme layout.
- Unit and HTTP integration tests for media processing/validation, OG image generation/caching, and upload/OG routes.

## [0.0.4] - 2027-01-01

### Added
- Vendored HTMX (`2.0.4`) and Alpine.js (`3.14.8`) directly inside `embedfs/admin/static/` (100% offline admin, zero CDN or Node build step).
- Minimalist Admin UI (`/admin/posts`): list of posts and static pages with status/kind filter tabs (`all`, `published`, `draft`, `scheduled`, `pages`), quick search, and CSRF-protected deletion.
- Distraction-free Zen Editor (`/admin/posts/new`, `/admin/posts/{id}/edit`): Alpine.js Zen mode toggle (`Esc` to exit), HTMX live Markdown + typographer preview (`POST /admin/preview`), debounced HTMX autosave (`POST /admin/posts/autosave` with OOB `#post-id` swap and `HX-Replace-Url`), tags, slug, scheduled publish date, excerpt, and pinned toggle.
- Background scheduled-post publisher (`internal/scheduler`) running cleanly under `context.Context` in `cmd/inkbin`.
- Blog settings page (`/admin/settings`) for title, description, URL, interface language, and theme selection (auto-discovered via `OverlayFS`).
- Full `admin.*` localization keys in `en.json` and `ru.json`.
- Unit and HTTP integration tests for scheduler, admin CRUD, live preview, autosave, settings, and CSRF enforcement.

## [0.0.3] - 2026-12-14

### Added
- Default typography-first theme (`embedfs/themes/default`): responsive layout with light/dark mode (`prefers-color-scheme`), pure-CSS desktop margin sidenotes (and mobile tap-to-toggle), callout styling, Chroma syntax highlighting CSS, and localized templates (`layout.html`, `index.html`, `post.html`, `page.html`, `tag.html`, `search.html`, `404.html`).
- Public blog handlers (`internal/server/handlers_public.go`): paginated home feed with pinned posts (`/?page=N`), single post (`/{slug}`) and static pages (`/about`, `/projects`), tag archive (`/tag/{slug}`), FTS5 full-text search (`/search?q=...`) with `<mark>` snippets, custom localized 404 page, and dynamic `/theme/static/` asset serving via `OverlayFS`.
- Feeds and SEO (`internal/feeds`): RSS 2.0 (`/rss.xml`), JSON Feed 1.1 (`/feed.json`), `sitemap.xml`, and `robots.txt` with weak `ETag` and `304 Not Modified` caching.
- Full `theme.*` localization keys in `en.json` and `ru.json`.
- Unit and HTTP integration tests for all public routes, feeds, ETag caching, and local `./themes/default/` overrides.

## [0.0.2] - 2026-12-14

### Added
- Locale-aware server-side typographer (`internal/typograph`): RU guillemets (`«…»`) with nested quotes (`„…“`), EN curly quotes (`“…”`, `‘…’`) and apostrophes, em/en dashes, numeric ranges, ellipsis, and non-breaking spaces after short prepositions/conjunctions while safely preserving HTML tags, attributes, URLs, and `<code>`/`<pre>`/`<kbd>` blocks.
- Extended pure-Go Markdown rendering pipeline (`internal/markdown`) powered by `goldmark` + `chroma/v2`: GFM, footnotes, pure-CSS inline sidenotes (`^[note]`), callouts/asides (`> [!NOTE|TIP|WARNING|IMPORTANT|ASIDE]`), syntax highlighting with CSS classes, plain-text extraction for FTS5, reading time estimation, and excerpt generation.
- Posts, pages, tags, and FTS5 search repository (`internal/store/posts.go`): transactional CRUD, Cyrillic-to-Latin slug transliteration with reserved-route protection, tag listing, scheduled-post publication query, and sanitized SQLite FTS5 `MATCH` search with BM25 ranking and `<mark>` snippets.
- Comprehensive table-driven unit and integration tests for `typograph`, `markdown`, and `store` FTS5 triggers.

## [0.0.1] - 2026-12-01

### Added
- Project foundation: `go.mod`, CLI entrypoint (`cmd/inkbin`) with `serve`, `i18n check`, and `version` subcommands.
- Zero-config SQLite storage (`modernc.org/sqlite`, `CGO_ENABLED=0`) in WAL mode with separate read/write pools and embedded SQL migrations (`001_init.sql`, including FTS5 `posts_fts` table and sync triggers).
- Embedded asset layer (`go:embed`) with `OverlayFS` allowing local `./themes`, `./lang`, and `./plugins` directories to override built-in assets.
- Localization (`i18n`) with built-in `en.json` and `ru.json` dictionaries and `./inkbin i18n check` validator.
- Security layer: Argon2id password hashing, SHA-256 hashed DB sessions, `HttpOnly`/`SameSite=Lax` cookies, and CSRF protection.
- HTTP server (`net/http`) with graceful shutdown, security headers, setup-guard middleware, 3-step `/setup` wizard, `/admin/login`, `/admin/logout`, `/admin` dashboard stub, and public `/` page.
- GitHub Actions CI workflow (`gofmt`, `go vet`, `go test -race`, `CGO_ENABLED=0` cross-platform build, `i18n check`).
- Unit and integration tests across `assets`, `auth`, `i18n`, `server`, and `store`.
