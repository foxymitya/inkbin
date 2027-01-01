# Contributing to Inkbin

Thank you for your interest in contributing to **Inkbin**!

Project pages: [mitya.su/en/inkbin](https://mitya.su/en/inkbin) · [mitya.su/inkbin](https://mitya.su/inkbin)

## Core Architectural Rules

Before writing code, please read [AGENTS.md](AGENTS.md). In short:

1. **Strictly `CGO_ENABLED=0`:** Pure-Go dependencies only. No CGO drivers, no external binaries (`ffmpeg`, `imagemagick`, etc.).
2. **Minimalist Stack:** Standard `database/sql` with `modernc.org/sqlite` (no ORM), standard `net/http` routing, server-rendered Go `html/template` + vendored HTMX/Alpine.js (no SPA build step or external CDNs).
3. **Single Binary + `OverlayFS`:** Default assets live in `embedfs/` and are overridden at runtime by `./themes`, `./lang`, and `./plugins`.
4. **Localization Parity:** Never hardcode UI strings in templates. Add new keys to `embedfs/lang/en.json` first and translate them in `embedfs/lang/ru.json` in the same PR.

## Local Development

```bash
# Run tests with race detector
go test -race -count=1 ./...

# Check formatting & static analysis
gofmt -s -l .
go vet ./...

# Build static binary and validate localization dictionaries
CGO_ENABLED=0 go build -o ./inkbin ./cmd/inkbin
./inkbin i18n check

# Run locally (creates ./data/inkbin.db)
./inkbin serve --addr 127.0.0.1:8080
```

## Contributing Translations

See [docs/i18n.md](docs/i18n.md) ([Русская версия](docs/i18n.ru.md)) for the full localization guide.

## Pull Request Process

1. Fork the repository and create a feature branch from `main`.
2. Write unit and/or HTTP integration tests for your changes.
3. Update `CHANGELOG.md` under `[Unreleased]` for user-visible changes.
4. Open a Pull Request and ensure all GitHub Actions CI checks pass.
