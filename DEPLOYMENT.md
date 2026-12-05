# Deployment

This release is a development preview; do not present it as a streaming service.

1. Provision a Linux VPS with Docker. Allow inbound 22, 80 and 443 only.
2. Follow [INSTALLATION.md](INSTALLATION.md). Keep `TORZEN_BIND=127.0.0.1`.
3. Terminate TLS with a reverse proxy on the host. With Caddy (automatic certificates):

   ```
   torzen.example.com {
     reverse_proxy 127.0.0.1:8080
   }
   ```

   Behind a host proxy, the bundled Nginx sees the proxy's address, so all visitors share
   one rate limit bucket. Configure Nginx `set_real_ip_from` / `real_ip_header` for your
   proxy's address before real traffic.

## Operations

- Update: set the image tags in `deploy/.env`, then `pull` and `up -d --wait`.
- Logs: `docker compose -f deploy/docker-compose.yml logs -f` (rotated, 3 × 10 MB).
- Monitoring: probe `/healthz`. Metrics are not implemented yet.
- Backup and restore: nothing persistent exists yet. Keep a copy of `deploy/.env`.
  Database and volume procedures arrive with PostgreSQL and the engine.

GitHub Actions only builds and publishes; it never hosts the application.
