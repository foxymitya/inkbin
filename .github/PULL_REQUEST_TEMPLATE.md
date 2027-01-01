## Summary

Describe what this PR changes and why.

Closes #(issue)

## Checklist

- [ ] Code compiles with `CGO_ENABLED=0 go build ./...` (no CGO dependencies added)
- [ ] Formatted with `gofmt -s` and passes `go vet ./...`
- [ ] All tests pass with `go test -race -count=1 ./...`
- [ ] New/changed UI strings added to `embedfs/lang/en.json` and `embedfs/lang/ru.json`, and `./inkbin i18n check` passes
- [ ] No heavy ORM, external runtime binaries, or external CDN dependencies introduced in admin/default theme
- [ ] Updated `CHANGELOG.md` (`[Unreleased]`) and documentation (EN + RU) if applicable
