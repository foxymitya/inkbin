<p align="center">
  <img src="docs/assets/logo.svg" alt="Inkbin" width="320" />
</p>

<h3 align="center">Минималистичный, сверхбыстрый self-hosted движок для личного блогинга на Go</h3>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License"></a>
  <img src="https://img.shields.io/badge/Go-CGO__ENABLED%3D0-00ADD8.svg" alt="Pure Go, No CGO">
  <img src="https://img.shields.io/badge/status-in%20development-teal.svg" alt="In Development">
</p>

---

**Inkbin** — open-source движок для личных блогов (в духе Эгеи и Thinkstack.blog), который собирается в **один статический бинарный файл** без CGO и внешних зависимостей.

### Ключевые возможности

- **Один бинарник (`CGO_ENABLED=0`):** встроенный SQLite (`modernc.org/sqlite`, WAL), статика, темы и словари вшиты через `go:embed`.
- **Zero-Config запуск:** `./inkbin` сам создаёт `data/inkbin.db` и открывает пошаговый мастер настройки `/setup`.
- **Типографика из коробки:** серверный локалезависимый типограф (RU `«ёлочки»`, EN `“лапки”`, тире, неразрывные пробелы), расширенный Markdown со сносками/заметками на полях, врезками и подсветкой кода.
- **Медиа и OpenGraph:** drag-and-drop загрузка картинок с pure-Go ресайзом и конвертацией в WebP + автогенерация OG-превью на лету.
- **Кастомизация без пересборки:** локальные папки `themes/`, `lang/` и `plugins/` рядом с бинарником переопределяют встроенные ресурсы.
- **Полноценный блог:** полнотекстовый поиск на SQLite FTS5, теги, страницы «О себе / Проекты», RSS 2.0, JSON Feed 1.1, `sitemap.xml`, минималистичная админка (HTML + HTMX + Alpine.js), отложенная публикация, опциональный Auto-HTTPS (Let's Encrypt) и бэкап БД в один клик.

### Документация проекта

- [PLAN.md](PLAN.md) — архитектура, схема базы данных SQLite и дорожная карта разработки.
- [AGENTS.md](AGENTS.md) — стандарты кода, архитектурные ограничения и правила локализации.

### Лицензия

Распространяется под лицензией [MIT](LICENSE). Copyright © 2026 Dmitry Vorotnikov (foxymitya).
