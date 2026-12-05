# Architecture

## Current

```mermaid
flowchart LR
  B[Browser] --> N[web: Nginx + static React app]
  N -->|/api| A[api: Go]
```

The API is stateless apart from in-memory rate limits. It makes no outbound connections.

## Target

```mermaid
flowchart LR
  B[Browser] -->|HTTPS| N[Nginx]
  N --> W[Static web app]
  N -->|REST, WebSocket| A[API + auth]
  N -->|range requests| S[Streaming]
  A --> P[(PostgreSQL)]
  A -->|private network| E[Torrent engine]
  S --> E
  J[Worker] --> P
  J --> E
  E --> D[(Storage volume)]
  E <-->|egress filtered| X((Peers and trackers))
```

## Decisions

- **Modular monolith first.** API, auth, library and jobs are Go packages in one binary.
- **Engine in its own container.** It handles hostile network input, so it gets its own
  limits, volume and egress rules. It is never published to the internet.
- **HTTP range delivery first.** No transcoding until there is a measured need.
- **Redis deferred** until more than one API instance, or shared limits, require it.
- **PostgreSQL** arrives with accounts (phase 4).

| Package | Responsibility |
| --- | --- |
| `bencode` | Bounded decoder for untrusted input |
| `torrentfile` | v1 `.torrent` metadata and path safety |
| `magnet` | Magnet URI parsing |
| `netguard` | SSRF address and tracker checks |
| `ratelimit` | Per-client token bucket |
| `api` | HTTP routes |
