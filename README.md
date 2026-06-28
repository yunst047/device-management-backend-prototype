# Device Management ERP — Backend Prototype

A Go + Gin backend for a "Device Management ERP" prototype. It manages devices,
categories, locations, users, audit logs, and network topology graphs, with
session-based authentication, Redis caching, and MinIO object storage for device
images.

> **Images are stored in MinIO (an S3-compatible bucket), never as base64 in the
> database.** The Postgres `devices.image_key` column holds only the MinIO object
> key; the binary lives in the `device-images` bucket.

---

## Architecture

Clean layered structure:

```
cmd/server/main.go        Entry point: config -> connect deps -> migrate -> seed -> serve
internal/config           Env-driven configuration struct
internal/db               pgx pool, embedded SQL migration runner, seeder
internal/models           Domain structs
internal/repository       Data-access layer (one repo per aggregate)
internal/storage          MinIO client wrapper (upload/presign/stream/remove)
internal/cache            Redis cache wrapper (get/set/invalidate-by-pattern)
internal/session          Redis-backed session manager
internal/middleware       Auth + role-based access middleware
internal/handlers         Gin HTTP handlers + router wiring
migrations/               Canonical .sql migrations (also embedded under internal/db/migrations)
```

Request flow: `handler -> repository -> pgxpool`. Cross-cutting concerns
(sessions, cache, storage) are injected into handlers.

### Tech stack

| Concern        | Choice                              |
|----------------|-------------------------------------|
| Web framework  | Gin                                 |
| Database       | PostgreSQL 18.4 (via `pgx/v5` pool) |
| Object storage | MinIO (`minio-go/v7`)               |
| Cache/Sessions | Redis (`go-redis/v9`)               |
| Passwords      | bcrypt (`golang.org/x/crypto`)      |
| IDs            | UUID v4 (`gen_random_uuid()`)       |

---

## How to run

### With Docker Compose (recommended)

```bash
docker compose up --build
```

This starts:

- `postgres` (`postgres:18.4`) on `5432`
- `redis` (`redis:7-alpine`) on `6379`
- `minio` on `9000` (S3 API) and `9001` (web console)
- `minio-init` — a one-shot job that auto-creates the `device-images` bucket
- `backend` — built from the multi-stage `Dockerfile`, on `8080`

On first start the backend runs migrations, then seeds an admin user plus sample
categories/locations/devices.

Backend base URL: `http://localhost:8080`
MinIO console: `http://localhost:9001` (user `minioadmin` / pass `minioadmin`)

### Locally (without containerized backend)

Start just the infra, then run the binary on the host:

```bash
docker compose up postgres redis minio minio-init
cp .env.example .env   # adjust if needed (hosts default to localhost)
go run ./cmd/server
```

### Build / verify

```bash
go mod tidy
go build ./...
go vet ./...
```

---

## Seeded admin credentials

| Field    | Value       |
|----------|-------------|
| Username | `admin`     |
| Password | `admin1234` |
| Role     | `admin`     |

---

## Environment variables

See `.env.example`. Summary:

| Variable                | Default                                          | Description                       |
|-------------------------|--------------------------------------------------|-----------------------------------|
| `SERVER_PORT`           | `8080`                                            | HTTP listen port                  |
| `GIN_MODE`              | `debug`                                           | `debug` or `release`              |
| `POSTGRES_HOST`         | `localhost`                                        | Postgres host                     |
| `POSTGRES_PORT`         | `5432`                                            | Postgres port                     |
| `POSTGRES_USER`         | `devmgmt`                                          | Postgres user                     |
| `POSTGRES_PASSWORD`     | `devmgmt_pass`                                     | Postgres password                 |
| `POSTGRES_DB`           | `device_management`                               | Postgres database                 |
| `POSTGRES_SSLMODE`      | `disable`                                          | Postgres sslmode                  |
| `REDIS_ADDR`            | `localhost:6379`                                  | Redis address                     |
| `REDIS_PASSWORD`        | _(empty)_                                          | Redis password                    |
| `REDIS_DB`              | `0`                                               | Redis DB index                    |
| `MINIO_ENDPOINT`        | `localhost:9000`                                  | MinIO S3 endpoint                 |
| `MINIO_ACCESS_KEY`      | `minioadmin`                                       | MinIO access key                  |
| `MINIO_SECRET_KEY`      | `minioadmin`                                       | MinIO secret key                  |
| `MINIO_USE_SSL`         | `false`                                           | Use TLS for MinIO                 |
| `MINIO_BUCKET`          | `device-images`                                   | Bucket for device images          |
| `MINIO_PUBLIC_ENDPOINT` | `localhost:9000`                                  | Public endpoint for presigned URLs|
| `SESSION_TTL_HOURS`     | `24`                                              | Session lifetime                  |
| `SESSION_COOKIE_NAME`   | `dm_session`                                       | Session cookie name               |
| `COOKIE_SECURE`         | `false`                                           | Set `Secure` flag on cookie       |
| `CORS_ALLOWED_ORIGINS`  | `http://localhost:3000,http://localhost:3001`     | Comma-separated allowed origins   |
| `CACHE_TTL_SECONDS`     | `30`                                              | Cache TTL for cached reads        |

---

## Authentication & session strategy

Session-based (NOT JWT):

1. `POST /api/auth/login` verifies the bcrypt password hash.
2. A session is created in Redis under key `session:<id>` with TTL 24h. The value
   is JSON `{ "user_id": "...", "role": "..." }`.
3. The server sets an **HttpOnly**, `SameSite=Lax` cookie named `dm_session`
   containing the session id. `Secure` is controlled by `COOKIE_SECURE`.
4. The auth middleware reads the cookie, looks up the Redis session, loads the
   user from Postgres, and stores it in the Gin context.
5. Role middleware (`RequireRole`) gates admin/staff-only routes.
6. `POST /api/auth/logout` deletes the Redis session and clears the cookie.

CORS is configured with `AllowCredentials: true` and the configured origins so
browser frontends on ports 3000/3001 can send the cookie.

---

## Caching strategy

Redis is used as a read-through cache for hot endpoints with a short TTL
(`CACHE_TTL_SECONDS`, default 30s):

- `GET /api/devices` — cached per filter/page combination under
  `cache:devices:list:...`.
- `GET /api/dashboard/stats` — cached under `cache:dashboard:stats`.

A response served from cache includes header `X-Cache: HIT` (otherwise `MISS`).

**Invalidation:** any device mutation (`create`, `update`, `delete`,
`image upload`) deletes all keys matching `cache:devices:*` **and**
`cache:dashboard:*` (SCAN + DEL), so subsequent reads recompute fresh data.
This keeps the cache simple and always-consistent for the prototype, at the cost
of dropping the whole device/dashboard cache namespace on each write.

---

## Image storage strategy

- Upload: `POST /api/devices/:id/image` (multipart, field `file`) streams the
  file into the `device-images` MinIO bucket under key
  `devices/<device-id>/<unix-ts>-<filename>`. Only that **object key** is stored
  in `devices.image_key`.
- Retrieve: `GET /api/devices/:id/image` issues a 15-minute presigned GET URL and
  responds with an HTTP 307 redirect to it.
- Delete: removing a device best-effort deletes its object from the bucket.

---

## API reference

All endpoints are under `/api`. Responses use `{"data": ...}` on success and
`{"error": "..."}` on failure. Authenticated routes require the `dm_session`
cookie. Mutations require role `admin` or `staff`; `register` requires `admin`.

| Method | Path                       | Auth        | Description                                         |
|--------|----------------------------|-------------|-----------------------------------------------------|
| GET    | `/healthz`                 | none        | Liveness                                            |
| GET    | `/api/health`              | none        | Liveness                                            |
| POST   | `/api/auth/login`          | none        | Login `{username,password}`; sets session cookie    |
| POST   | `/api/auth/logout`         | session     | Logout; clears session                              |
| GET    | `/api/auth/me`             | session     | Current user                                        |
| POST   | `/api/auth/register`       | admin       | Create user `{username,email,password,role}`        |
| GET    | `/api/devices`             | session     | List devices; `?status=&category_id=&q=&page=&page_size=` |
| POST   | `/api/devices`             | admin/staff | Create device                                       |
| GET    | `/api/devices/:id`         | session     | Get device                                          |
| PUT    | `/api/devices/:id`         | admin/staff | Update device                                       |
| DELETE | `/api/devices/:id`         | admin/staff | Delete device                                       |
| POST   | `/api/devices/:id/image`   | admin/staff | Upload image (multipart `file`) -> MinIO            |
| GET    | `/api/devices/:id/image`   | session     | Redirect to presigned image URL                     |
| GET    | `/api/categories`          | session     | List categories                                     |
| POST   | `/api/categories`          | admin/staff | Create category                                     |
| GET    | `/api/locations`           | session     | List locations                                      |
| POST   | `/api/locations`           | admin/staff | Create location                                     |
| GET    | `/api/dashboard/stats`     | session     | Counts by status, totals, by category, recent logs  |
| GET    | `/api/topologies`          | session     | List topologies                                     |
| POST   | `/api/topologies`          | admin/staff | Create topology (`graph` JSONB: nodes + edges)      |
| GET    | `/api/topologies/:id`      | session     | Get topology                                        |
| PUT    | `/api/topologies/:id`      | admin/staff | Update topology                                     |
| DELETE | `/api/topologies/:id`      | admin/staff | Delete topology                                     |

### Example: login + list devices

```bash
# Login (store cookie jar)
curl -i -c cookies.txt -X POST http://localhost:8080/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin1234"}'

# Use the cookie
curl -b cookies.txt http://localhost:8080/api/devices
curl -b cookies.txt http://localhost:8080/api/dashboard/stats
```

### Data model

- **users**: id, username (unique), email, password_hash, role (`admin|staff|viewer`), created_at, updated_at
- **categories**: id, name (unique), description, created_at
- **locations**: id, name, building, floor, created_at
- **devices**: id, name, serial_number (unique), category_id (fk), location_id (fk, nullable), assigned_to (fk users, nullable), status (`active|inactive|maintenance|retired`), image_key (MinIO key, nullable), description, created_at, updated_at
- **device_logs**: id, device_id (fk), user_id (fk, nullable), action, note, created_at
- **topologies**: id, name, description, graph (JSONB nodes+edges), created_at, updated_at

Device create/update/delete/image-upload append `device_logs` entries.

---

## Migrations

SQL migrations live in `migrations/` (canonical copies) and are embedded into the
binary under `internal/db/migrations` via `embed.FS`. On startup they are applied
in lexical order inside transactions and tracked in a `schema_migrations` table,
so each migration runs exactly once.

> When adding a migration, place the `.sql` file in **both** `migrations/` and
> `internal/db/migrations/` (the embedded copy is what actually runs).

---

## Notes

- This is a prototype: secrets are committed defaults; set real values via env in
  any non-local environment, and enable `COOKIE_SECURE=true` behind HTTPS.
- The backend retries connecting to Postgres / Redis / MinIO on startup to
  tolerate slow-starting containers.
