# Security

Report vulnerabilities privately through GitHub's "Report a vulnerability" button
(enable it under Settings → Security). Do not open a public issue.

## In place

- Bounded bencode decoding (depth, item count, lengths); fuzz tests.
- Path traversal, separator, control and bidirectional-character rejection in torrent paths.
- Static SSRF filtering of tracker URLs; web seeds and peer hints are ignored.
- Upload, body, header, timeout and concurrency limits; per-client rate limiting.
- Non-root, read-only containers with no capabilities; CSP and related headers.
- `govulncheck` and `npm audit` in CI.

- Accounts: argon2id passwords, hashed session and one-time tokens, derived CSRF tokens,
  per-IP and per-account login limits, enumeration-safe responses, sessions revoked on reset.

## Known limits of accounts

- Reset requests for unknown addresses skip sending mail, so response time can differ slightly.
- Rate limits are in memory, per API instance.
- Email verification does not yet gate anything; later features must check `emailVerified`.
- No account deletion, session list or admin endpoints yet.

## Not yet in place

Role-based authorization for admin routes, audit-log viewing, storage quotas, abuse
reporting, TLS automation.

## Required before the engine connects to anything

Tracker filtering is a string check only. The engine must also check every resolved IP
at dial time (DNS rebinding, redirects, DHT and PEX peers) with `netguard.PublicAddr`,
and run with container egress rules blocking private and metadata ranges.
