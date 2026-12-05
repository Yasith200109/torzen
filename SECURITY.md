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

## Not yet in place

Authentication, authorization, CSRF protection, sessions, audit logs, storage quotas,
abuse reporting, TLS automation.

## Required before the engine connects to anything

Tracker filtering is a string check only. The engine must also check every resolved IP
at dial time (DNS rebinding, redirects, DHT and PEX peers) with `netguard.PublicAddr`,
and run with container egress rules blocking private and metadata ranges.
