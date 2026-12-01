# Changelog

All notable changes to **Inkbin** will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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
