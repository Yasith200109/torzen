# API

JSON responses. Errors look like `{"error":{"code":"…","message":"…"}}`.
There is no authentication yet; these endpoints only parse what the caller sends.

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /healthz` | – | `{"status":"ok"}` |
| `GET /api/v1/version` | – | `{"version":"…"}` |
| `POST /api/v1/inspect/magnet` | `application/json` `{"uri":"magnet:?…"}` | info hashes, name, trackers |
| `POST /api/v1/inspect/torrent` | raw body, `application/x-bittorrent` | hash, name, sizes, files, trackers |

Status codes: 400 bad body, 413 too large, 415 wrong content type, 422 invalid input,
429 rate limited, 503 parser busy.

```sh
curl -H 'Content-Type: application/x-bittorrent' --data-binary @file.torrent \
  http://127.0.0.1:8080/api/v1/inspect/torrent
```
