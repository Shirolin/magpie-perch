# Security Policy

## Supported versions

Only the latest published release of `magpie-perch` receives security fixes.

## Reporting a vulnerability

Please do **not** open a public issue for security problems. Use GitHub's
private vulnerability reporting instead:

1. Open the repository's **Security** tab.
2. Select **Report a vulnerability** (GitHub Security Advisories).

Please include the affected version, operating system, reproduction steps, and
expected impact. Reports are handled on a best-effort basis without a formal
SLA.

## Scope

In scope:

- The plugin shell (`index.ts`, `src/`) and sandboxed settings page (`page/`),
  including how they read from and write to Magpie's directories.
- The native helper (`helper/`) and its IPC channel with the plugin shell.
- The platform helper download path: release resolution, per-version caching,
  and verification against `SHA256SUMS`.

Out of scope:

- Vulnerabilities in Magpie itself or upstream provider APIs — please report
  those directly to the respective project or vendor.
- Local attackers who already have write access to the user's state directory.

## Built-in security guarantees

- **Minimal network surface**: runtime traffic is limited to `127.0.0.1`
  (Magpie's local gateway); the only outbound request is downloading a missing
  non-Windows helper binary from this repository's GitHub Releases and
  verifying `SHA256SUMS`.
- **Zero credentials**: no emails, API keys, or login tokens are read or
  stored. See [数据来源与隐私安全](README.md#数据来源与隐私安全) /
  [Data & privacy](README.en.md#data--privacy) for the full state directory
  layout.
- **No install scripts**: the npm package ships without `postinstall` or other
  lifecycle scripts.
