# Server database (Ent, Postgres first, MySQL-ready)

Status: ready for approval · 2026-12-08

## Intent

The server gets a real database instead of the in-memory `person.MemoryStore`. It is the
foundation for everything that follows (platform users and roles for the login, dioceses
as tenants, audit). Postgres is the preferred database, but some hosting providers only
offer MySQL, so the database must be **swappable through configuration only**: changing
the connection settings in `server/.env` switches the database, the code stays the same.

## Goals

- Persons are stored in Postgres; the API behaves exactly as today.
- Switching to MySQL needs only env changes (driver + connection URL), no code changes.
- Schema changes are versioned migrations, kept in git, applied automatically.
- A local Postgres runs as a container (Podman Desktop, compose file in the repo); a
  MySQL container is available on demand, so the MySQL path is real and tested.
- Tests cover the store against a real database.

## Non-goals (this step)

- Domain model beyond persons (diocese/tenant, units, users, roles, audit): next step,
  it needs its own design.
- Login / token validation.
- Moving existing data between Postgres and MySQL.
- Production deployment of the database.

## Anti-goals

- Database-specific SQL in application code (would break swappability).
- Postgres-only features such as row-level security; tenant filtering stays in the
  service layer, as already decided.
- Schema created by "auto-migrate" at startup without versioned files.
- Real personal data in the repo; sample data only in development.

## Constraints

- Go 1.27, minimal dependencies, tools pinned in `go.mod` (`go tool …`).
- Generated code is not committed; `go generate ./...` builds it.
- Layering: `internal/person` (domain) knows nothing about the database; the API
  layer knows nothing about the database either.
- Podman Desktop (rootful machine), compose via `podman compose`.
- Config via env with strict parsing and fail-fast on invalid values.

## Approaches considered

| Approach | Trade-off |
|---|---|
| **Ent** (chosen) | Schema as Go code, generated type-safe client; one code base for Postgres, MySQL/MariaDB and SQLite; versioned migrations per dialect from the same schema (Atlas). More dependencies, own query style. |
| Bun | Lighter, SQL-near; dialect chosen at startup. Weaker type safety, migrations per dialect by hand. |
| sqlc | Excellent type safety, but generates code per engine: MySQL would need a second set of queries. Fails the requirement. |
| GORM | Swappable, but reflection magic, runtime errors, `AutoMigrate` unsuitable for production. |

Chosen by the maintainer: **Ent**.

## Design

### Configuration (`server/.env`)

```
DATABASE_DRIVER="postgres"   # postgres | mysql
DATABASE_HOST="localhost"
DATABASE_PORT=""             # empty = 5432 / 3306
DATABASE_USER="open_diocese"
DATABASE_PASSWORD="…"
DATABASE_NAME="open_diocese"
```

- `DATABASE_DRIVER` is parsed strictly (unknown value: exit at startup). It selects the
  `database/sql` driver and the Ent dialect.
- Separate fields instead of a driver-native URL (revised by the maintainer): no
  driver-specific DSN syntax for self-hosters and no duplicated credentials. The server
  builds the Postgres URL / MySQL config itself, escaping every part. The password is
  never logged. The local containers use the same `DATABASE_*` values, including
  `DATABASE_PORT` (revised by the maintainer: no separate container ports), so only one
  of them runs at a time.
- Drivers compiled in: `github.com/jackc/pgx/v5/stdlib` (Postgres) and
  `github.com/go-sql-driver/mysql` (MySQL). Both are needed so that switching is
  configuration only.

### Packages

| Path | Content |
|---|---|
| `server/ent/schema/` | Ent schema in Go (committed). First entity: `Person` (UUID id, given name, family name, created/updated timestamps). |
| `server/ent/` (rest) | Generated Ent client (git-ignored, `go generate`). |
| `server/migrations/postgres/`, `server/migrations/mysql/` | Versioned SQL migrations per dialect, generated from the schema (committed; they are the schema history). |
| `server/internal/database/` | Opens the connection from the `DATABASE_*` settings, sets pool limits, pings with timeout, applies pending migrations of the matching dialect. |
| `server/internal/storage/` | `person.Store` implementation on top of the Ent client; maps Ent entities to `person.Person` and Ent's not-found error to `person.ErrNotFound`. |

`internal/person` keeps the `Store` interface and the domain type unchanged.
`MemoryStore` stays for API handler tests (no database needed there).

### Migrations

- Developer changes `ent/schema/*.go`, then runs a generation step that writes a new
  migration file for **each** dialect (Ent versioned migrations via Atlas, in
  golang-migrate file format).
- Atlas computes each diff against an empty "dev database" of the same dialect, so
  generating needs both containers running (Postgres and the on-demand MySQL). The
  generation step uses separate dev databases/schemas, never the data databases, and
  fails with a clear message if a container is not running.
- The server applies pending migrations at startup (golang-migrate library, embedded
  migration files), so self-hosters only start the binary. A failed migration stops
  the server.
- Migration files are committed and never edited after they are released.

### Sample data

When `APPLICATION_ENVIRONMENT=development` and the person table is empty, the server inserts
`person.SamplePersons()` at startup. Never in staging or production.

### Local database containers

- `server/compose.yaml` with two services, both with pinned image (major version plus
  digest), named volume, healthcheck, port published on `127.0.0.1` only:
  - `postgres`: starts by default (`podman compose up -d --wait`).
  - `mysql`: only on demand, by name, after stopping postgres
    (`podman compose up -d --wait mysql`), for generating MySQL migrations and
    running the store tests against MySQL.
- Credentials and port from `server/.env` (`DATABASE_*`), defaults in `.env.example`.
- Migrations are generated per database, one container at a time; a test fails while
  a migration exists for only one of them.
- Commands documented in CLAUDE.md (start, start with MySQL, reset with `down -v`).
- Separate from Zitadel's Postgres (different stack, different data).

### Tests

- Store tests (`internal/storage`) run against a real database: the `DATABASE_*` settings
  with the name from `TEST_DATABASE_NAME`; skipped with a clear message when unset. Each test
  uses a fresh schema (migrated) and cleans up.
- Locally: against the compose Postgres, and against the on-demand MySQL when it runs
  (`DATABASE_DRIVER=mysql`). A CI matrix for both is a separate roadmap item.
- API tests keep using `MemoryStore`.

## Decided by the maintainer

- Ent as database layer.
- Postgres preferred; MySQL must be possible through env changes only.
- Local Postgres as a container.
- MySQL container on demand (compose profile), so MySQL migrations and tests are real
  from the start (option A).

## Calls made in this design (open for correction)

- Scope: foundation with persons only; domain model is the next step.
- Env variables `DATABASE_DRIVER` + separate `DATABASE_*` fields (revised from `DB_URL`).
- Migrations applied automatically at server start.
- Migration files committed, generated Ent client not committed.
- Compose file in `server/`, Postgres port bound to localhost only.
- Sample data only in development and only into an empty table.
- Store tests against a real database, skipped without `TEST_DATABASE_NAME`.

## Left to the builder

- Exact pool limits and timeouts.
- Exact Postgres image tag/digest.
- How the migration generation step is wired (`go generate` directive or small
  `cmd/migrate` tool).
