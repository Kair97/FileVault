# FileVault

> Production-grade, Dropbox-style file sharing & version control — built as a Go **microservices** system with **gRPC**, **PostgreSQL**, and a hand-crafted dark-glassmorphism frontend.

FileVault lets teams upload files, track every version, diff and revert changes, manage members and roles, lock files against simultaneous edits, and review an immutable audit trail — all behind a single REST API gateway and a polished single-page UI.

**Author:** Kairzhan

---

## Architecture

Six independent gRPC microservices sit behind one HTTP API gateway. The gateway is the only public surface: it terminates JWT auth, translates REST→gRPC, logs requests, writes the audit trail, and serves the static frontend.

```mermaid
flowchart TB
    Browser["Browser (SPA)"] -->|REST + JWT| GW["api-gateway :8080"]
    GW -->|gRPC| AUTH["auth-service :50051"]
    GW -->|gRPC| FILE["file-service :50052"]
    GW -->|gRPC| VER["version-service :50053"]
    GW -->|gRPC| TEAM["team-service :50054"]
    GW -->|gRPC| CONF["conflict-service :50055"]
    GW -->|gRPC| AUD["audit-service :50056"]
    AUTH --> PG[("PostgreSQL")]
    FILE --> PG
    VER --> PG
    TEAM --> PG
    CONF --> PG
    AUD --> PG
    FILE --> BLOB[["/storage volume<br/>(content-addressed blobs)"]]
    VER --> BLOB
```

| Service | Port | Responsibility |
|---|---|---|
| **auth-service** | 50051 | Registration, login, bcrypt hashing, JWT issue/validate |
| **file-service** | 50052 | Upload/download/list/delete, SHA-256 deduplication, versioning |
| **version-service** | 50053 | History, single-version fetch, revert, line diff |
| **team-service** | 50054 | Teams, members, roles (viewer/editor/admin) |
| **conflict-service** | 50055 | Optimistic concurrency: base-version checks + file locks |
| **audit-service** | 50056 | Append-only action logging and activity queries |
| **api-gateway** | 8080 | REST→gRPC, JWT middleware, request logging, static frontend |

### Tech stack
- **Go 1.25**, **gRPC** + **protobuf** (generated via [`buf`](https://buf.build))
- **PostgreSQL 16** with `pgxpool` connection pooling
- **JWT** (HMAC-SHA256) auth
- **Vanilla** HTML/CSS/JS frontend — no frameworks
- **Docker Compose** for the whole stack; distroless runtime images

---

## Quick start

```bash
# 1. Configure environment (defaults work out of the box for local dev)
cp .env.example .env

# 2. Build & start everything (Postgres + 6 services + gateway)
docker compose up --build -d

# 3. Open the app
#    http://localhost:8080
```

The database schema in [`migrations/0001_init.sql`](migrations/0001_init.sql) is applied automatically on first Postgres startup. Uploaded blobs persist in the `storage` Docker volume; Postgres data in the `pgdata` volume.

Stop with `docker compose down` (add `-v` to wipe volumes).

### Make targets

```bash
make up        # build images and start the stack
make down      # stop the stack
make logs      # tail all logs
make proto     # regenerate Go code from .proto files (needs buf)
make build     # build all service binaries into ./bin
make test      # run all unit tests
make tools     # install buf + protoc plugins
```

---

## Local development (without Docker)

Each service is a normal Go `main` package. With a Postgres reachable via `DATABASE_URL`, run any service directly:

```bash
export DATABASE_URL='postgres://filevault:filevault_dev_pw@localhost:5432/filevault?sslmode=disable'
export JWT_SECRET='dev-secret'
go run ./auth-service        # then file-service, …, and ./api-gateway
go test ./...                # run the unit tests
```

Regenerate gRPC stubs after editing any `.proto`:

```bash
make tools   # one-time: installs buf + protoc-gen-go(-grpc)
make proto
```

---

## API reference

All routes are under `/api`. Authenticated routes require `Authorization: Bearer <jwt>`.

### Auth
| Method | Path | Body | Notes |
|---|---|---|---|
| POST | `/api/auth/register` | `{email,password,name}` | returns `{token,user}` |
| POST | `/api/auth/login` | `{email,password}` | returns `{token,user}` |
| GET | `/api/auth/me` | — | current identity |

### Files
| Method | Path | Notes |
|---|---|---|
| GET | `/api/files?q=&team=` | list visible files |
| POST | `/api/files` | multipart upload (`file`, `name`, `file_id?`, `team_id?`, `message?`) |
| GET | `/api/files/{id}` | metadata |
| DELETE | `/api/files/{id}` | delete (owner only) |
| GET | `/api/files/{id}/download?version=` | download blob (0/absent = latest) |

### Versions
| Method | Path | Notes |
|---|---|---|
| GET | `/api/files/{id}/versions` | full history |
| POST | `/api/files/{id}/revert` | `{version}` → creates a new version |
| GET | `/api/files/{id}/compare?from=&to=` | line diff |

### Conflicts / locks
| Method | Path | Notes |
|---|---|---|
| POST | `/api/files/{id}/lock` / `/unlock` | acquire / release lock |
| GET | `/api/files/{id}/conflict?base=` | optimistic conflict check |
| POST | `/api/files/{id}/resolve` | `{strategy}` clears lock |

### Teams
| Method | Path | Notes |
|---|---|---|
| GET / POST | `/api/teams` | list / create `{name}` |
| GET | `/api/teams/{id}/members` | list members |
| POST | `/api/teams/{id}/members` | invite `{email,role}` |
| PATCH | `/api/teams/{id}/members/{userId}` | `{role}` |
| DELETE | `/api/teams/{id}/members/{userId}` | remove member |
| GET | `/api/teams/{id}/files` | team files |

### Audit & stats
| Method | Path | Notes |
|---|---|---|
| GET | `/api/audit?resource_type=&resource_id=&action=&limit=` | filtered log |
| GET | `/api/audit/me?limit=` | current user's activity |
| GET | `/api/stats` | dashboard counters |

---

## How key features work

- **Deduplication** — every upload is hashed with SHA-256; the blob is stored once per unique digest under a sharded path (`storage/ab/abcdef…`). Re-uploading identical bytes is a no-op on disk and reported as `deduplicated: true`.
- **Versioning** — uploading to an existing `file_id` appends a new `file_versions` row and bumps the file's latest hash; history is never mutated. Reverting creates a *new* version that points at the old blob, preserving the full timeline.
- **Optimistic concurrency** — clients send the base version they edited; `CheckConflict` flags a conflict if a newer version exists or the file is locked by someone else. Locks are advisory rows on `files.locked_by`.
- **Audit trail** — the gateway logs every mutating action to `audit-service`; entries are append-only.

---

## Database schema

`users`, `teams`, `team_members`, `files`, `file_versions`, `permissions`, `audit_logs` — with foreign keys, enum types (`team_role`, `perm_level`), and indexes on every lookup path. See [`migrations/0001_init.sql`](migrations/0001_init.sql).

---

## Project layout

```
filevault/
├── proto/            # .proto definitions (source of truth)
├── gen/              # generated Go gRPC code (buf)
├── internal/         # shared packages: config, database, token, blobstore, textdiff, grpcserve
├── auth-service/     # ─┐
├── file-service/     #  │
├── version-service/  #  ├─ one main package + Dockerfile per service
├── team-service/     #  │
├── conflict-service/ #  │
├── audit-service/    # ─┘
├── api-gateway/      # REST→gRPC edge + static file serving
├── frontend/         # vanilla HTML/CSS/JS SPA
├── migrations/       # SQL migrations (auto-applied by Postgres)
├── docker-compose.yml
├── Makefile
└── buf.yaml / buf.gen.yaml
```

---

## Testing

```bash
go test ./...
```

Each service ships unit tests (`*_test.go`) covering validation, token handling, deduplication, diffing and conflict logic. DB-touching RPCs are validated through their pure decision logic and input validation to keep tests hermetic (no live Postgres needed).

---

## Screenshots

> Run the stack and visit `http://localhost:8080`. The UI ships a Login/Register screen, Dashboard with live stat cards and an activity feed, a drag-and-drop File Explorer, a per-file Versions timeline with diff viewer and one-click revert, Team Management with role badges and email invites, and a filterable Audit Log.

_(Add screenshots/GIFs here.)_

---

## License

MIT — built by **Kairzhan** as a final project for Tomorrow School (vetka Go course).
