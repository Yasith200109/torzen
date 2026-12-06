# Installation

Requirements: Docker Engine with the Compose plugin.

```sh
git clone https://github.com/OWNER/torzen.git && cd torzen
cp deploy/.env.example deploy/.env
# set TORZEN_DB_PASSWORD (openssl rand -hex 24) in deploy/.env
docker compose --env-file deploy/.env -f deploy/docker-compose.yml up -d --build --wait
curl http://127.0.0.1:8080/healthz
```

## Environment variables

| Variable | Default | Meaning |
| --- | --- | --- |
| `TORZEN_BIND` / `TORZEN_PORT` | `127.0.0.1` / `8080` | Published address (Compose) |
| `TORZEN_MAX_UPLOAD_BYTES` | `4194304` | Largest `.torrent` the API accepts. The web app and Nginx also cap uploads (4 MiB / 5 MiB) |
| `TORZEN_RATE_PER_SECOND` | `5` | Per-client refill rate for inspect endpoints |
| `TORZEN_RATE_BURST` | `20` | Per-client burst |
| `TORZEN_DB_PASSWORD` | – (required) | PostgreSQL password (Compose) |
| `TORZEN_DATABASE_URL` | – | Enables accounts; set by Compose |
| `TORZEN_PUBLIC_URL` | `http://localhost:8080` | Base URL in emails |
| `TORZEN_COOKIE_SECURE` | `true` | Session cookie `Secure` flag |
| `TORZEN_SMTP_ADDR`, `_USER`, `_PASSWORD`, `_FROM` | – | Email; without them emails are dropped |
| `TORZEN_DEV_MAIL_LOG` | `false` | Print emails (with links) to the log; development only |
| `TORZEN_ADMIN_PASSWORD` | – | Used by `create-admin` |
| `TORZEN_ADDR` | `:8080` | API listen address (outside Compose) |
| `TORZEN_TRUST_PROXY` | `false` | Trust `X-Real-IP`; only behind the bundled Nginx |

## Troubleshooting

- **Port in use:** change `TORZEN_PORT`.
- **`api` unhealthy:** `docker compose -f deploy/docker-compose.yml logs api`.
- **429 responses:** raise the rate limit variables.

## First administrator

```sh
docker compose -f deploy/docker-compose.yml run --rm -e TORZEN_ADMIN_PASSWORD='choose-a-long-passphrase' api create-admin you@example.com
```
