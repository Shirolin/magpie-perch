## What changed

<!-- Summarize the user-visible impact in one or two sentences. -->

## Why

<!-- Context or linked issue, e.g. Fixes #123 -->

## How it was tested

- OS / platform:
- Checks run:
  - [ ] `bun run typecheck`
  - [ ] `bun run test:plugin`
  - [ ] `gofmt -l` / `go vet` / `go test` in `helper/`
  - [ ] Fixture run or before/after screenshot (for UI changes)

## Checklist

- [ ] User-visible strings are updated in all 5 languages (`en`, `zh`, `zh-TW`, `ja`, `ko`)
- [ ] No new runtime dependencies added without prior discussion
- [ ] Tests cover the behavior change (or fixture capture covers the UI change)
