# Development

Requirements: Go 1.24 or newer (CI uses the current stable release), Node.js 22 or newer.

```sh
# optional: TORZEN_TEST_DATABASE_URL=postgres://… enables the PostgreSQL store test
cd backend && go test -race ./... && go run ./cmd/torzen-api
cd frontend && npm install && npm run dev   # http://127.0.0.1:5173, proxies /api to :8080
```

Frontend checks: `npm run lint`, `npm run typecheck`, `npm test`, `npm run build`.

`frontend/package-lock.json` is committed; CI installs with `npm ci`. Refresh it with `npm install` after changing dependencies.

## Branches and releases

`main` is releasable, `develop` is integration, work happens on `feature/*` through pull
requests. Tags `vMAJOR.MINOR.PATCH` publish images to GHCR and create a GitHub release.

## Dependency choices

| Dependency | Why |
| --- | --- |
| Go standard library only | Current features need nothing else |
| React 19, TypeScript 6 | Required stack |
| Tailwind CSS 4 (CLI) | Styling without a bundler plugin |
| esbuild | One small build script; revisit Vite if routing and HMR needs grow |
| `node:test` + `tsx` | Minimal test tooling |
| anacrolix/torrent (planned, MPL-2.0) | Maintained Go BitTorrent library with streaming readers |
