# API

JSON responses. Errors look like `{"error":{"code":"…","message":"…"}}`.
There is no authentication yet; these endpoints only parse what the caller sends.

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /healthz` | – | `{"status":"ok"}` |
| `GET /api/v1/version` | – | `{"version":"…"}` |
| `POST /api/v1/inspect/magnet` | `application/json` `{"uri":"magnet:?…"}` | info hashes, name, trackers |
| `POST /api/v1/inspect/torrent` | raw body, `application/x-bittorrent` | hash, name, sizes, files, trackers |

### Accounts (only when `TORZEN_DATABASE_URL` is set)

Sessions use an `HttpOnly` cookie. `login` and `session` return `csrfToken`; send it as
`X-CSRF-Token` on `logout` and every later state-changing request.

| Method and path | Body | Success |
| --- | --- | --- |
| `POST /api/v1/auth/register` | `{email, password}` | 202 `{"status":"check_email"}` (same if the address exists) |
| `POST /api/v1/auth/verify-email` | `{token}` | 204 |
| `POST /api/v1/auth/login` | `{email, password}` | 200 `{user, csrfToken}` + cookie |
| `GET /api/v1/auth/session` | – | 200 `{user, csrfToken}` |
| `POST /api/v1/auth/logout` | – (needs CSRF header) | 204 |
| `POST /api/v1/auth/reset-request` | `{email}` | 202 always |
| `POST /api/v1/auth/reset` | `{token, password}` | 204; signs out every session |

Errors: 401 `invalid_credentials` / `unauthenticated`, 403 `csrf` / `account_suspended`,
400 `invalid_token`, 422 `invalid_email` / `weak_password`, 429 `rate_limited`.

Status codes: 400 bad body, 413 too large, 415 wrong content type, 422 invalid input,
429 rate limited, 503 parser busy.

```sh
curl -H 'Content-Type: application/x-bittorrent' --data-binary @file.torrent \
  http://127.0.0.1:8080/api/v1/inspect/torrent
```
