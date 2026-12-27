# Contributing to Magpie Perch

Thanks for contributing! Bug reports, fixes, copy improvements, translations,
and cross-platform testing are all welcome.

## Before you start

- For non-trivial features or behavior changes, open an issue first so we can
  align on the approach before writing code.
- **Never** report security vulnerabilities in a public issue — see
  [SECURITY.md](SECURITY.md).
- Be respectful; this project follows the [Code of Conduct](CODE_OF_CONDUCT.md).

## Development setup

Prerequisites and first-run commands are documented in the README:
[构建与测试](README.md#构建与测试) ·
[Build & test](README.en.md#build--test).

CI runs on Windows, macOS, and Linux (see `.github/workflows/ci.yml`). Linux
requires GTK 4 and an X11 display (CI uses `xvfb-run`); macOS runs the helper
as an accessory app.

## Project layout

| Area | Path |
| --- | --- |
| Plugin entry & supervisor (Bun / TypeScript) | `index.ts`, `src/` |
| Sandboxed settings page (plain HTML / CSS / JS) | `page/` |
| Cross-platform native helper (Go + MyGo) | `helper/` |
| Plugin contract & supervisor tests | `test/plugin.test.ts` |
| Helper unit tests | `helper/*_test.go` |
| Sanitized offline fixture | `fixtures/quotas.sample.json` |

## Checks before opening a pull request

```powershell
bun install --frozen-lockfile
bun run typecheck
bun run test:plugin
cd helper; gofmt -l .; go vet -tags "mygo_nowebview,mygo_noinspector" ./...; go test -count=1 -tags "mygo_nowebview,mygo_noinspector" ./...
bun run build:helper
```

If your change affects the UI, run the helper with `--fixture` and attach a
before/after screenshot or describe the visual change (see the README for debug
flags such as `--style`, `--theme`, `--calendar-open`, `--capture-out`,
`--probe-out`, and `--auto-exit`).

## Conventions

- **Discuss new runtime dependencies first.** Both the plugin shell and the
  helper are intentionally dependency-light; explain why existing tools or
  approaches fall short before adding a package.
- **Preserve the plugin contract.** The helper reports quick actions to the
  plugin shell as `options-patch` JSON lines on stdout; the shell remains the
  single writer of `plugins.json` and syncs `config.json`. Never write plugin
  options directly from the helper.
- **Keep shutdown clean.** Helper processes must exit promptly on `stdin EOF`;
  avoid spawning long-lived child processes that could outlive Magpie.
- **Keep UI copy localized in all 5 languages.** Any user-visible string added
  to the HUD, menus, or settings page must include English (`en`), Simplified
  Chinese (`zh`), Traditional Chinese (`zh-TW`), Japanese (`ja`), and Korean
  (`ko`) (`helper/i18n_catalog.go`, `page/i18n.js`, and the `magpie` block in
  `package.json`). Automated Go and Bun tests enforce complete coverage.
- **Match surrounding code style.** Format Go with `gofmt`, keep TypeScript
  strictly typed, and avoid speculative abstractions with a single caller.
- **Add tests where they lock in behavior.** Extend existing Bun/Go tests for
  logic or contract changes; UI changes can rely on fixture-driven captures in
  `ci.yml` instead of brittle unit tests.

## Pull requests

- Keep each PR focused on a single concern and summarize the user-visible
  impact.
- Complete the PR template, including which OS / platform you tested on.
- By contributing, you agree that your contribution will be licensed under the
  [MIT License](LICENSE).
