# Self-hosting Ondorio

Run your own server and keep your outcome data on your machine. The public server (https://ondorio.com) stays the default for everyone; nothing here changes it.

A self-hosted server has the same API, MCP endpoint, result pages and admin view. It never contacts ondorio.com and sends no telemetry.

## 1. Run it

```bash
git clone https://github.com/OSP-Solutions/ondorio
cd ondorio
docker compose up --build -d
```

The server listens on `http://localhost:8080` (bound to 127.0.0.1). Data lives in the `ondorio-data` Docker volume. The image is built from your clone; there is no separate published image, so `git pull` plus `docker compose up --build -d` is the upgrade.

Check it:

```bash
curl -fsS localhost:8080/healthz
scripts/selfhost-check.sh        # builds a throwaway copy and exercises the main flow
```

## 2. Point your client at it

```bash
npx ondorio config set api http://localhost:8080
```

MCP clients that talk to the server directly add it by hand, for example `claude mcp add --transport http ondorio http://localhost:8080/mcp`. The Claude plugin and the directory connector always use the public server.

Switch back any time: `npx ondorio config unset api`.

## 3. Settings

Copy `.env.example` to `.env`; every line is optional.

| Variable | Default | Meaning |
|---|---|---|
| `ONDORIO_ORIGIN` | `http://localhost:8080` | Address people use to reach the server. Used in links, the sitemap and cards. |
| `ONDORIO_PORT` | `8080` | Host port (compose binds it to 127.0.0.1). |
| `ONDORIO_MIN_N` | `1` | Reports an answer needs. Answers always state their sample size. |
| `ONDORIO_INDEX_MIN_N` | `3` | Reports a result page needs before search engines may index it. |
| `ONDORIO_ADMIN_TOKEN` | generated | Password for `/admin`. Empty: created on first start and printed once in `docker compose logs`. |
| `ONDORIO_TRUST_PROXY` | `false` | `true` only behind a reverse proxy that sets `X-Forwarded-For`. |
| `ONDORIO_ANON_LIVE_PER_HOUR` | `120` | Anonymous live cards per address bucket per hour. |
| `ONDORIO_ANON_IMPORT_PER_DAY` | `1000` | Anonymous imported cards per address bucket per day (separate from the live limit). |

`ONDORIO_PUBLIC=false` is already set in the compose file: no analytics, whatever else is configured.

## 4. Identity and scope

By default the client sends anonymous cards. On your own server that is usually fine because every card is yours anyway. To group cards or ask "only my data" on a shared server, create the optional key: `npx ondorio key setup`, then `npx ondorio config set scope me`.

## 5. Sharing it with a team

Put a TLS reverse proxy (Caddy, nginx, Traefik) in front, set `ONDORIO_ORIGIN` to the public address and `ONDORIO_TRUST_PROXY=true`, and change the compose `ports` line if the proxy is on another host. Do not expose port 8080 directly.

## 6. Backup and restore

```bash
docker run --rm -v ondorio_ondorio-data:/d -v "$PWD":/b alpine tar czf /b/ondorio-$(date +%F).tgz -C /d .
```

Restore by extracting the archive into the volume while the container is stopped. Keep `signing.key` in the backup: clients pin it, and a new key makes them refuse the server until they delete `~/.config/ondorio/server-key.json`.

## Not covered

This is a single-server setup (SQLite). There is no upstream sync with the public server and no hosted image. Report problems or ask questions via the repository issues or hello@ondorio.com.
