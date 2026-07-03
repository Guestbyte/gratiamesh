# Guía de Despliegue en Producción

> Versión: GratiaMesh v2 POC

## Desarrollo local

Para desarrollo en máquina del desarrollador, usar **k3s-dev** (no docker-compose):

→ [`deploy/k3s-dev/README.md`](../deploy/k3s-dev/README.md)

## Requisitos Previos

- Docker 24+ con BuildKit habilitado
- PostgreSQL 17 con extensiones: `pgvector`, `pg_trgm`, `pgcrypto`
- 1 vCPU, 512MB RAM mínimo (1GB recomendado)
- Puerto 8080 disponible

## Primer Despliegue

### 1. Base de Datos

```bash
# Crear base de datos PostgreSQL
psql -U postgres -c "CREATE DATABASE gratia;"
psql -U postgres -d gratia -c "CREATE EXTENSION IF NOT EXISTS pgcrypto;"
psql -U postgres -d gratia -c "CREATE EXTENSION IF NOT EXISTS pg_trgm;"
psql -U postgres -d gratia -c "CREATE EXTENSION IF NOT EXISTS vector;"

# Crear schema gratia
psql -U postgres -d gratia -c "CREATE SCHEMA IF NOT EXISTS gratia;"

# Ejecutar migraciones Goose
go run github.com/pressly/goose/v3/cmd/goose@v3.24.0 \
  -dir migrations \
  postgres "postgres://user:pass@host:5432/gratia?sslmode=require" \
  up
```

### 2. Configuración de Variables de Entorno

```bash
# Obligatorias
DATABASE_URL=postgres://gratia:password@localhost:5432/gratia?sslmode=require&search_path=gratia,public
BIFROST_BASE_URL=http://localhost:8082
TIKA_BASE_URL=http://localhost:9998
JWT_SECRET=cambiar-por-secret-seguro-minimo-32-caracteres

# Opcionales
PORT=8080
GRATIA_VERSION=2.0.0
OTEL_EXPORTER_OTLP_ENDPOINT=  # vacío = sin OTel
```

> **Nota sobre DATABASE_URL**: Incluir siempre `search_path=gratia,public` para que las tablas se creen en el schema correcto.

### 3. Construir y Ejecutar Imagen Docker

Desde la raíz del repositorio:

```bash
make docker-build    # → gratiamesh:latest (distroless, ~25–40 MB)
```

Equivalente manual:

```bash
docker build -f Dockerfile -t gratiamesh:latest .
```

```bash
# Run con variables de entorno
docker run -d \
  --name gratiamesh \
  -p 8080:8080 \
  -e DATABASE_URL="postgres://..." \
  -e BIFROST_BASE_URL="http://..." \
  -e TIKA_BASE_URL="http://..." \
  -e JWT_SECRET="secret-seguro-32-chars" \
  gratiamesh:latest
```

#### Variantes de imagen (workflows / sandboxes — planificado)

| Tag | Uso | Estado |
|-----|-----|--------|
| `gratiamesh:latest` | API + UI embebida; **sin shell** (distroless) | ✅ actual |
| `gratiamesh:operator` | Deploy automático de sandboxes (docker/k8s); **no** sustituye la API en prod | ⬜ Fase 3 — ver [`WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md`](WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md) §15 |

**Reglas:** no montar `docker.sock` en el contenedor que sirve `/api/v1/*`. Sandboxes custom corren en **pods/servicios aparte**; Gratia hace proxy invoke. Fase 1 OSS: modo **register-only** (URL interna registrada a mano).

### 4. Primer Login

Al arrancar con BD vacía, el sistema crea automáticamente:

- **Email**: `root`
- **Password**: `root`
- **Role**: `admin`

Accede a `http://localhost:8080/login` e inicia sesión. **Cambia la contraseña inmediatamente** tras el primer acceso.

---

## Configuración de Bifrost

GratiaMesh requiere Bifrost OSS como gateway LLM. Bifrost usa el mismo PostgreSQL.

```bash
# Desplegar Bifrost
export BIFROST_ENCRYPTION_KEY="cambiar-por-llave-32-chars"
export BIFROST_DB_PASSWORD="password-bifrost"

docker run -d \
  --name bifrost \
  -p 8082:8080 \
  -e BIFROST_DB_PASSWORD \
  -e BIFROST_ENCRYPTION_KEY \
  maximhq/bifrost:v1.5.0
```

> Bifrost debe estar accesible desde GratiaMesh vía `BIFROST_BASE_URL`.

---

## SSL/TLS (Producción)

El binario de GratiaMesh escucha HTTP puro. En producción, usar un reverse proxy:

### Con Nginx

```nginx
server {
    listen 443 ssl http2;
    server_name gratiamesh.ejemplo.com;

    ssl_certificate /etc/letsencrypt/live/gratiamesh.ejemplo.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/gratiamesh.ejemplo.com/privkey.pem;

    location / {
        proxy_pass http://localhost:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        
        # Importante para SSE streaming
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 300s;
    }
}
```

### Con Traefik (Docker Compose)

```yaml
services:
  gratiamesh:
    image: gratia:v2.0.0
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.gratia.rule=Host(`gratiamesh.ejemplo.com`)"
      - "traefik.http.routers.gratia.tls.certresolver=letsencrypt"
    networks:
      - web
```

---

## Backup de Base de Datos

```bash
# Backup diario
pg_dump -h localhost -U gratia -d gratia \
  --schema=gratia \
  --exclude-table='gratia.agent_run_chunks' \
  --exclude-table='gratia.chat_messages' \
  | gzip > gratia-backup-$(date +%Y%m%d).sql.gz

# Restore
zcat gratia-backup-20260115.sql.gz | psql -h localhost -U gratia -d gratia
```

---

## Alta Disponibilidad (Opcional)

Para escalar horizontalmente:

1. **PostgreSQL primario/replica** con replicación streaming
2. **Múltiples instancias de GratiaMesh** detrás de un load balancer
3. **River workers** en modo `riverschema.Configure` para distribución de jobs
4. **Prometheus scraping** de cada instancia para métricas agregadas

---

## Troubleshooting Despliegue

| Síntoma | Causa Probable | Solución |
|---------|---------------|----------|
| `db_error: connection refused` | PG no accesible o credenciales mal | Verificar `DATABASE_URL`, puerto 5432 abierto |
| `404 page not found` para rutas Astro | `embed.FS` sin `all:` prefix | Confirmar `//go:embed all:web/dist` |
| Login falla con `root`/`root` | Hash placeholder en migración | Aplicar migración con hash real (ver `00001_init.sql`) |
| Bifrost devuelve 502 | Bifrost no iniciado o `BIFROST_BASE_URL` mal | Verificar `docker ps`, URL correcta |
| Métricas Prometheus vacías | Sin inicialización | Primera visita a `/metrics` puede estar vacía hasta que pase 1 segundo |
