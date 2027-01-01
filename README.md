<p align="center">
  <img src="docs/assets/logo.png" alt="Inkbin" width="280" />
</p>

<h3 align="center">Minimalist, ultra-fast self-hosted personal blogging engine in pure Go</h3>

<p align="center">
  <strong>🇬🇧 English</strong> · <a href="README.ru.md">🇷🇺 Русский</a> · <a href="https://mitya.su/en/inkbin">Project Page</a>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License"></a>
  <img src="https://img.shields.io/badge/Go-CGO__ENABLED%3D0-00ADD8.svg" alt="Pure Go, No CGO">
  <img src="https://img.shields.io/badge/SQLite-WAL%20%2B%20FTS5-teal.svg" alt="SQLite WAL + FTS5">
</p>

---

**Inkbin** is an open-source self-hosted personal blogging engine (inspired by Ægea and Thinkstack.blog) compiled into a **single static binary** with zero CGO and zero external runtime dependencies.

### Key Features

- **Single Static Binary (`CGO_ENABLED=0`):** pure-Go SQLite (`modernc.org/sqlite`, WAL mode + FTS5), admin UI, default theme, locales, and OpenGraph fonts are embedded via `go:embed`.
- **Zero-Config Setup:** run `./inkbin` with no config files — it creates `data/inkbin.db`, runs migrations, and opens a 3-step browser setup wizard at `/setup`.
- **Editorial Typography:** locale-aware server-side typographer (EN `“curly quotes”`, RU `«guillemets»`, dashes, non-breaking spaces) that safely skips code blocks, attributes, and URLs.
- **Extended Markdown:** pure-CSS margin sidenotes (`^[note]`), footnotes (`[^1]`), callouts (`> [!NOTE|TIP|WARNING|IMPORTANT|ASIDE]`), and pure-Go Chroma syntax highlighting.
- **Media & OpenGraph:** drag-and-drop / paste image upload in the editor with pure-Go resizing and WebP conversion + on-the-fly 1200×630 OpenGraph PNG card generation (`/og/{slug}.png`) with disk cache.
- **Minimalist Admin (No SPA Bloat):** server-rendered HTML + vendored HTMX & Alpine.js (works 100% offline), distraction-free Zen editor, live preview, debounced autosave, drafts, scheduled publishing, and one-click SQLite hot backups (`VACUUM INTO`).
- **Built-in Localization (i18n):** ships with English (`en`) and Russian (`ru`) out of the box, supports custom locales via `./lang/`, and includes `./inkbin i18n check`.
- **Production-Ready:** optional Auto-HTTPS via Let's Encrypt (`--domain`), graceful shutdown, RSS 2.0 (`/rss.xml`), JSON Feed 1.1 (`/feed.json`), `sitemap.xml`, and `robots.txt`.

### Screenshots

<p align="center">
  <img src="docs/assets/screenshots/en/post-sidenotes.png" alt="Inkbin post with margin sidenotes, callouts, and syntax highlighting" width="820" />
</p>

| Home feed | Distraction-free Zen editor |
|---|---|
| ![Home feed](docs/assets/screenshots/en/home.png) | ![Zen editor](docs/assets/screenshots/en/editor-zen.png) |

| Zero-Config setup wizard | Auto-generated OpenGraph card (1200×630) |
|---|---|
| ![Setup wizard](docs/assets/screenshots/en/setup.png) | ![OpenGraph preview](docs/assets/screenshots/en/og-preview.png) |

### Quick Start

```bash
# Build from source (pure Go, no CGO required)
CGO_ENABLED=0 go build -o ./inkbin ./cmd/inkbin

# Run (creates ./data/inkbin.db and listens on :8080)
./inkbin
```

Open `http://localhost:8080` in your browser to complete the `/setup` wizard.

#### CLI Flags & Subcommands

```bash
./inkbin serve --addr :8080 --data ./data        # Default command
./inkbin serve --domain blog.example.com         # Enable Auto-HTTPS (Let's Encrypt on :80/:443)
./inkbin i18n check                              # Validate all localization dictionaries against en.json
./inkbin version                                 # Print binary version
```

Environment variables: `INKBIN_ADDR`, `INKBIN_DATA`, `INKBIN_DOMAIN`, `INKBIN_SECURE_COOKIE=1`.

### Documentation

| Guide | English | Русский |
|---|---|---|
| Localization & adding languages | [docs/i18n.md](docs/i18n.md) | [docs/i18n.ru.md](docs/i18n.ru.md) |
| Themes & plugins customization | [docs/themes.md](docs/themes.md) | [docs/themes.ru.md](docs/themes.ru.md) |
| Deployment, Auto-HTTPS & backups | [docs/deploy.md](docs/deploy.md) | [docs/deploy.ru.md](docs/deploy.ru.md) |
| Architecture & Roadmap | — | [PLAN.md](PLAN.md) |
| Changelog | [CHANGELOG.md](CHANGELOG.md) | — |

### License

Distributed under the [MIT License](LICENSE). Copyright © 2026 Dmitry Vorotnikov (foxymitya).
