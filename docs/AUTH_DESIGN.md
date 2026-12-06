# Accounts and sessions: design (phase 4)

**Status: backend implemented; web UI not started.**

- **Passwords:** argon2id (`golang.org/x/crypto`, BSD-3). Stored as PHC strings so
  parameters can be raised later. Minimum length 10, no composition rules; max 128.
- **Sessions:** server-side, opaque 256-bit random token in an `HttpOnly`, `Secure`,
  `SameSite=Lax` cookie. Only its SHA-256 is stored. 30-day absolute expiry, refreshed
  `last_seen_at`. Logout and "log out everywhere" delete rows.
- **CSRF:** per-session token derived as HMAC-SHA256 of the session token (nothing extra stored), returned by `/api/v1/auth/session`, sent in
  `X-CSRF-Token` on every state-changing request, compared in constant time.
- **Email verification and password reset:** single-use hashed tokens, 1 hour (reset) and
  24 hours (verify). Needs an SMTP server; until configured, links are only logged in
  development. Reset and login responses never reveal whether an email exists.
- **Brute force:** per-IP and per-email rate limits on login and reset; the existing
  token bucket moves to Redis only if more than one API instance is run.
- **Roles:** `user` and `admin`, checked server-side on every `/api/v1/admin/*` route.
  The first admin is created by a CLI command, never by registration.
- **Suspension:** `status = 'suspended'` is checked on every request, and its sessions
  are deleted.
- **Deletion:** soft-delete, then purge job removes user data and files; audit rows stay
  with `user_id` nulled.
- **Migrations:** plain SQL files embedded in the binary, applied in order at start-up under an advisory lock.
- **OAuth:** deferred; the schema will gain an `identities` table when added.

## Test plan
Schema constraints (SQL test), hashing round-trip and parameter upgrade, session
create/expire/revoke, CSRF rejection, rate limiting, suspension, role checks on every
admin route, enumeration-safe responses.
