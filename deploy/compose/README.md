# Docker Compose install

One `docker-compose.yml` for **local evaluation** and **public VPS** deployments. No git clone and no Python on the host — only Docker Compose v2, `curl`, and `openssl`.

## Local (HTTP)

```bash
curl -fsSL https://raw.githubusercontent.com/Guestbyte/gratiamesh/main/deploy/compose/docker-compose.yml -o docker-compose.yml

cat << EOF > .env
JWT_SECRET=$(openssl rand -base64 32)
GRATIA_MCP_PUBLISH_KEY=$(openssl rand -hex 24)
AI_MEMORY_ROOT_TOKEN=aim_$(openssl rand -hex 24)
AI_MEMORY_TOKEN_PEPPER=$(openssl rand -base64 32)
GRATIA_COOKIE_SECURE=false
GRATIA_PUBLIC_BASE_URL=http://127.0.0.1:8080
EOF
chmod 600 .env

docker compose --profile memory up -d
```

Console: http://127.0.0.1:8080/v2/login (`root` / `root` until you change it).

## Public VPS (HTTPS)

Point DNS at the server and open ports **22**, **80**, and **443**.

```bash
curl -fsSL https://raw.githubusercontent.com/Guestbyte/gratiamesh/main/deploy/compose/docker-compose.yml -o docker-compose.yml

cat << EOF > .env
JWT_SECRET=$(openssl rand -base64 32)
GRATIA_MCP_PUBLISH_KEY=$(openssl rand -hex 24)
AI_MEMORY_ROOT_TOKEN=aim_$(openssl rand -hex 24)
AI_MEMORY_TOKEN_PEPPER=$(openssl rand -base64 32)
GRATIA_PUBLIC_HOST=vps.example.com
GRATIA_PUBLIC_BASE_URL=https://vps.example.com
GRATIA_COOKIE_SECURE=true
ACME_EMAIL=admin@example.com
EOF
chmod 600 .env

docker compose --profile memory --profile public up -d
```

After the first-run wizard changes the `root` password, add `APP_ENV=production` to `.env` and run `docker compose --profile memory --profile public up -d` again.

## Helper script

```bash
curl -fsSL https://raw.githubusercontent.com/Guestbyte/gratiamesh/main/scripts/install-compose.sh -o install-compose.sh
chmod +x install-compose.sh
./install-compose.sh up              # local: creates .env if missing
./install-compose.sh up --public     # requires .env with GRATIA_PUBLIC_HOST
./install-compose.sh down --wipe     # stop and delete volumes
```

From a checkout: `make compose-up` / `make compose-down`.

## What runs

| Service | Notes |
|---------|--------|
| Postgres, Bifrost, SeaweedFS | Dev credentials in the YAML (rotate for hardened prod) |
| api, worker | `guestbyte/gratiamesh:api` / `:worker` |
| ai-memory | Profile `memory` |
| Caddy | Profile `public` — TLS on 80/443, API on loopback only |

See [`.env.example`](.env.example) for every knob.
