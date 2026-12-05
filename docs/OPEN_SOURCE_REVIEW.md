# Open-source review (December 2026)

Licenses as shown on the GitHub organization page and pkg.go.dev. Re-read each LICENSE
file before copying or vendoring anything. **No third-party source code has been copied.**

| Project | Role | License | Decision |
| --- | --- | --- | --- |
| webtor-io/self-hosted | All-in-one image | MIT | Architecture reference only |
| webtor-io/web-ui | Web interface (Go) | MIT | Not reused: TORZEN needs its own UI |
| webtor-io/rest-api | REST API | MIT | Reference only |
| webtor-io/torrent-web-seeder | BitTorrent client wrapper | MIT | Study for streaming |
| webtor-io/torrent-store, magnet2torrent, torrent-http-proxy | gRPC and proxy services | MIT | Not needed at this size |
| webtor-io/srt2vtt | Subtitle conversion | MIT | Candidate for phase 10 |
| webtor-io/torrent | Fork of anacrolix/torrent | MPL-2.0 | Prefer upstream |
| anacrolix/torrent | BitTorrent library | MPL-2.0 | Chosen for phase 5 |

MIT reuse requires keeping the copyright and license notice. MPL-2.0 is file-level
copyleft: changes to its files must be published under MPL-2.0.
Webtor's name and branding are not used.
