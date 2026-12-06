# TORZEN

**Stream Without Limits** — a browser-based torrent streaming and download platform.

> Status: early development (0.1.0, unreleased). TORZEN can inspect magnet links and
> `.torrent` files. It cannot yet contact peers, download or stream.

## Quick start

```sh
docker compose -f deploy/docker-compose.yml up -d --build --wait
# open http://127.0.0.1:8080
```

## Layout

| Path | Contents |
| --- | --- |
| `backend/` | Go API |
| `frontend/` | React + TypeScript + Tailwind web app |
| `docker/`, `deploy/` | Images, Compose, Nginx |
| `torrent-engine/`, `streaming/`, `admin/` | Planned modules (design notes only) |
| `docs/` | Open-source review and roadmap |

## Documentation

[Installation](INSTALLATION.md) · [Development](DEVELOPMENT.md) · [Architecture](ARCHITECTURE.md) ·
[API](API.md) · [Security](SECURITY.md) · [Deployment](DEPLOYMENT.md) ·
[Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md) · [Roadmap](docs/ROADMAP.md)

## Acceptable use

Only use content you own or are authorized to access. An abuse-reporting workflow must
exist before any release that transfers or serves torrent content.

## License

[MIT](LICENSE). Chosen as a default; it can change before the first release.
