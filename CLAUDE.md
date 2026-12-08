# CLAUDE.md

Project knowledge for Claude Code (and humans) working in this repository.

## Working agreement

- The maintainer writes the code. Claude designs, explains, gives small illustrative
  examples and reviews. Do not implement features unless explicitly asked for a
  specific piece; write plans as guides for a human to follow.
- Architecture is still evolving. Present trade-offs with a clear recommendation, but
  do not push to "freeze" decisions; revisiting a choice is fine.
- Communicate with the maintainer in German. Code, identifiers, comments and docs in English.
- The repository was restarted from scratch in Nov 2026 (commit `303cdf0`). Ignore the
  old SvelteKit code in git history; it is not a reference for the new design.

## What this is

open-diocese is a self-hostable, open-source church registry ("kirchliches Meldewesen")
for patriarchates, dioceses and their churches. The product name may change
(e.g. "Pachomius"), so keep it in one place: `APP_NAME` in the env files, with the
fallback `appinfo.DefaultName` (`internal/appinfo/` in each module). License: see `LICENSE`.

## Repository layout

Single repo, one Go module per subproject (no Go workspace).

| Path | Purpose |
|---|---|
| `server/` | Go JSON API (`github.com/mbadres/open-diocese/server`). Owns the OpenAPI contract and the domain. |
| `web-client/` | Go HTML frontend with templ (`github.com/mbadres/open-diocese/web-client`). Talks to the server **only** via the JSON API. |
| `identity-provider/` | Docker/Podman Compose stack for Zitadel (Traefik, Postgres, Zitadel API + Login v2). |
| `mobile-client/` | Empty placeholder. |

### server

- `openapi/openapi.yaml` — **the API contract** (OpenAPI 3.0.3, base path `/api/v1`).
  Embedded via `openapi/openapi.go`.
- `internal/api/` — HTTP layer. `api.gen.go` is generated (oapi-codegen, std `net/http`
  strict server). `server.go` implements `StrictServerInterface`; handlers stay thin and
  map domain types to API types. `router.go` mounts everything under `BasePath`
  (`/api/v1`); a test enforces it matches `servers[0].url` in the spec. Every response
  gets `nosniff`, `Cache-Control: no-store`, `Referrer-Policy: no-referrer` and a
  `default-src 'none'` CSP; the docs page sets its own CSP.
- `internal/person/` — domain package for persons. No HTTP knowledge. `Store` interface;
  `MemoryStore` + `SamplePersons()` stand in until a database layer exists.
- `internal/docs/` — serves the spec and a vendored Scalar API reference at `/api/docs/`
  with a strict CSP (no external resources at runtime). `scalar.js` is a pinned, vendored
  copy; its version and sha256 are documented in `docs.go`.
- `cmd/server/main.go` — wiring. Config via env: `PORT` (default 8080),
  `API_DOCS_ENABLED` (default true, parsed strictly), plus the app info below.

### web-client

- `internal/apiclient/` — generated client (`client.gen.go`) from
  `../server/openapi/openapi.yaml`. Never edit by hand; change the spec and regenerate.
- `internal/backend/` — adapts the generated client to the interfaces the pages need.
  The only package that knows the API's wire types.
- `internal/pages/` — templ pages and handlers. Own view models (`pages.Person`) and
  interfaces (`PersonsService`), independent of wire types. `*_templ.go` files are generated.
  `HomePage` is static on purpose so it renders when the API is down.
- `assets/` — embeds the built CSS/JS (`output.css`, `js/`) and the hand-written,
  committed files in `assets/static/` (e.g. `theme.js`, dark mode) and serves them under
  `/assets/`. Own JS lives in files, never inline, so a strict CSP stays possible. Only embedded files are served (no directory listings). Use
  `assets.StylesheetURL` / `assets.ThemeScriptURL` (content-hashed `?v=`, cached
  immutable); other requests
  revalidate via ETag. `ASSETS_DIR` (development only) serves the same files from disk,
  uncached.
- `components/`, `utils/` — shadcn-templ components, copied in via
  `go tool shadcn-templ add <name>` (config: `components.json`, theme:
  `assets/css/globals.css`). Owned code; review the diff after `add`.
- `internal/pages` gets the app info via `Register`; templates read it with `app(ctx)`
  (title, header, footer). The footer shows version and environment except in
  `production` (no release fingerprinting).
- `internal/security/` — middleware wrapping the whole web-client: strict CSP (`'self'`
  only, no inline scripts/styles/handlers), nosniff, `X-Frame-Options`, `Referrer-Policy`,
  COOP/CORP, `Permissions-Policy`, and `Cache-Control: no-store` by default (pages hold
  personal data; assets override it). HSTS is left to the TLS-terminating reverse proxy.
  `TestPagesAreCSPCompatible` (pages) fails if a page renders something the CSP blocks.
- `cmd/web-client/main.go` — wiring. Env: `PORT` (default 8081), `API_URL`
  (default `http://localhost:8080/api/v1`, must include the base path). HTTP client has
  a 10 s timeout.

## Commands

Go 1.27. Code generators are pinned as Go tools in `go.mod` (`go tool …`). The only
global install is the Tailwind CSS v4 standalone CLI (`tailwindcss` on `PATH`), needed
by `go generate` in `web-client/`.

Generated files are **not committed** (see `.gitignore`): run `go generate ./...` after
checkout and before every build.

```sh
# server
cd server
go generate ./...        # regenerate internal/api/api.gen.go from the spec
go test ./...
go run ./cmd/server      # http://localhost:8080/api/docs/

# web-client
cd web-client
go generate ./...        # apiclient, templ (*_templ.go), JS bundle, output.css
go test ./...
go run ./cmd/web-client  # http://localhost:8081/
./dev.sh                 # live reload via templ proxy: http://localhost:7331/
```

`web-client/dev.sh` (VS Code task "Dev (web-client)") runs `go generate`, then watches
with templ (`--watch --proxy`, rebuilds and restarts the server), Tailwind (`--watch=always`)
and `shadcn-templ bundle --watch`, and sets `ASSETS_DIR=assets` so CSS/JS are read from
disk uncached. It loads `.env`, but variables set in the shell win. It does not start the
API server, and it cannot run at the same time as the "Web-Client" launch config (same
port). Use the launch config for breakpoints.

App info (server and web-client, `internal/appinfo/`, one copy per module):
`APP_NAME` (default `open-diocese`), `APP_VERSION` (never a commit hash; empty = the
git tag the binary was built from, e.g. `server/v1.2.0` -> `v1.2.0`, otherwise `dev`),
`APP_ENV` (`development` | `staging` | `production`, strictly parsed, unset = production so nothing
dev-only is enabled by accident). Both log `starting <name> <version> (<env>)`.

Env files: copy `.env.example` to `.env` in `server/`, `web-client/` and
`identity-provider/`. Go does not read `.env` itself; VS Code (`envFile` in
`.vscode/launch.json`) or the shell loads it. `.env` files are git-ignored.

VS Code: launch configs "Server", "Web-Client", "Server + Web-Client" and
"Server-Tests" run `go generate` first (`.vscode/tasks.json`). "Web-Client (Dev)" and
"Server + Web-Client (Dev)" run `web-client/dev.sh` (live reload, no breakpoints) via the
built-in `node-terminal` type.

### Databases (server)

```sh
cd server
podman compose up -d --wait                    # Postgres (127.0.0.1:$POSTGRES_PORT)
podman compose --profile mysql up -d --wait    # plus MySQL (127.0.0.1:$MYSQL_PORT)
podman compose --profile mysql down -v         # stop and delete all data
```

- `server/compose.yaml` (project `open-diocese-db`), values from `server/.env`. Images
  pinned to multi-arch index digests. Separate from Zitadel's Postgres.
- Each server has three databases (created by `server/db/*-init.sh` on first start):
  the app database, `atlas_dev` (must stay empty; used to compute migrations) and
  `open_diocese_test` (store tests). Init scripts only run on an empty volume.

### Identity provider (Zitadel)

```sh
cd identity-provider
podman compose up -d --wait      # first start runs start-from-init (30–60 s)
podman compose logs -f zitadel-api
podman compose down -v           # full reset incl. volumes (needed after masterkey change)
```

- Runtime is **Podman Desktop** (rootful machine), not Docker Desktop. `podman` lives in
  `/opt/podman/bin`; `podman compose` delegates to `docker-compose`.
- The Podman VM enforces SELinux. Traefik needs `security_opt: [label=disable]` to read
  the container socket; without it every route returns 404.
- Zitadel is published on port **58081** (`PROXY_HTTP_PUBLISHED_PORT` and
  `ZITADEL_EXTERNALPORT` must always match). Console: `http://localhost:58081/ui/console`.

### Ports

| Service | Port |
|---|---|
| server (API) | 8080 |
| web-client | 8081 |
| Zitadel (via Traefik) | 58081 |

## Architecture decisions

Agreed so far (may still be revised):

- **API-first.** Versioned JSON API described by OpenAPI; the server owns the contract,
  clients are generated from it. All authorization and tenant filtering live in the
  server's domain/service layer, never in clients.
- **Frontend:** templ + htmx, server-rendered, BFF pattern. The web-client will handle
  Zitadel OIDC and keep tokens server-side in the session. No npm (supply-chain risk);
  third-party JS/CSS is vendored and pinned with a checksum. CSS: Tailwind v4
  (standalone CLI) with shadcn-templ components (CLI copy workflow; components are owned
  code in `web-client/components/`). No CDN or external fonts at runtime (privacy);
  the system font stack is used.
- **Identity:** Zitadel via standard OIDC. Roles and permissions are managed in the
  platform, not in Zitadel.
- **Database:** Postgres by default, MySQL possible through the DB layer. Not
  implemented yet (in-memory store for now).
- **Layering:** domain packages know nothing about HTTP; HTTP layers map between domain
  and API types; frontend pages know nothing about API wire types.
- **Dependencies:** keep them minimal; prefer the standard library (`net/http` ServeMux
  with method patterns, no router framework).

## Domain model (proposal, not final)

- Patriarchate is only an attribute of a diocese.
- Diocese = tenant = data-sharing boundary. Dioceses are strictly isolated; data is
  shared across dioceses only with the person's consent.
- Flat "units" below a diocese (church, school, workshop, …). Modules (persons, finances,
  events, …) can be switched on per unit.
- One person record per diocese, linked to many units. A person = contact data + life
  events (birth, baptism, marriage, …); event types are configurable. Each person has a
  "geistlicher Vater" (spiritual father) responsible for their documents.
- Every change is audited. Validation level per field: logged / proof / proof + four-eyes
  (life events at least four-eyes). Approval flows as a DB status model first.

Roadmap: TP1 foundation (backend + API) → TP2 events & verification → TP3
application/registration → TP4 member app → TP5 cross-diocese & privacy.

## Conventions

- Change the API by editing `server/openapi/openapi.yaml` first, then
  `go generate ./...` in **both** `server/` and `web-client/`. Generated files
  (`*.gen.go`, `*_templ.go`, `components/scripts_bundle.go`, `assets/css/output.css`,
  `assets/js/`) are git-ignored and never edited by hand.
- web-client generation lives in one place: `web-client/generate.go` (templ, then
  shadcn-templ bundle, then Tailwind last). `internal/apiclient/generate.go` runs
  oapi-codegen.
- Use Go initialisms (`ID`, `URL`); oapi-codegen is configured accordingly.
- Use compile-time interface checks (`var _ Iface = (*T)(nil)`).
- Errors: domain sentinel errors (`person.ErrNotFound`, `pages.ErrNotFound`) checked
  with `errors.Is`; API errors use the `Error` schema (`{"message": …}`); the frontend
  logs internals and shows the styled `ErrorPage` (404 via a catch-all route for every
  unmatched request, 500 for failures). Pages are rendered into a buffer first, so a
  failing template yields a clean 500, never a half page.
- HTTP servers set `ReadHeaderTimeout`; outgoing clients set a timeout.
- Tests use `httptest`; the web-client tests the backend adapter against a fake API
  instead of the real server.
- Commits follow Conventional Commits (`feat:`, `refactor:`, `fix:`).
