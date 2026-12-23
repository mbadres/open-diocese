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
(e.g. "Pachomius"), so keep it in one place: `APPLICATION_NAME` in the env files, with the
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
  (`/api/v1`); a test enforces it matches `servers[0].url` in the spec.
  `Options.Authenticate` (required, `NewRouter` panics without it) wraps all operations,
  so unauthenticated requests get 401 before any parameter parsing; the spec and the
  docs page stay public. `api` does not import `auth`; `main` passes the middleware in.
  Every response
  gets `nosniff`, `Cache-Control: no-store`, `Referrer-Policy: no-referrer` and a
  `default-src 'none'` CSP; the docs page sets its own CSP.
- `internal/person/` — domain package for persons. No HTTP or database knowledge.
  `Store` interface (lists ordered by family name, given name, id); `MemoryStore` for
  API handler tests; `SamplePersons()` as development seed data.
- `internal/user/` — domain package for platform users (accounts, not persons).
  `Identity` (issuer, subject, optional email/name from the token), `User` (own UUID),
  `Store.Ensure` (find or create by issuer + subject; empty values never erase stored
  ones), `WithUser`/`FromContext` for the request context, `MemoryStore` for tests.
- `internal/auth/` — bearer token check. `Verifier` (go-oidc: discovery, JWKS, signature,
  `iss`, `exp`, `nbf`; then `sub` present and `aud` containing a configured audience;
  every failure wraps `ErrInvalidToken`), `Authenticate` middleware (401 with
  `WWW-Authenticate`, reason only in the log; calls `Store.Ensure`, puts the user into
  the context), `ConfigFromEnv`. Tests sign JWTs with `crypto/rsa` (`signToken`), no HTTP.
- `internal/database/` — `ConfigFromEnv` (`DATABASE_*` fields; the URL/DSN is built here,
  escaped), `Open` (pool limits, 5 s ping; MySQL always gets `parseTime`), `Migrate`
  (golang-migrate on a separate connection, MySQL with `multiStatements`), `NewClient`
  (Ent). `Config.String()` and errors never contain the password.
- `internal/storage/` — `person.Store` (`Persons`, `SeedIfEmpty`) and `user.Store`
  (`Users`; writes only on changes, cuts overlong names, drops overlong emails) on Ent.
  The only package besides `database` that imports Ent.
- `internal/docs/` — serves the spec and a vendored Scalar API reference at `/api/docs/`
  with a strict CSP (no external resources at runtime). `scalar.js` is a pinned, vendored
  copy; its version and sha256 are documented in `docs.go`.
- `cmd/server/main.go` — wiring. Config via env: `PORT` (has a default),
  `API_DOCUMENTATION_ENABLED` (default true, parsed strictly), the database (`DATABASE_DRIVER`
  `postgres` | `mysql` strict; `DATABASE_HOST` default `localhost`; `DATABASE_PORT` empty = 5432 /
  3306; `DATABASE_USER`, `DATABASE_NAME` required; `DATABASE_PASSWORD` never logged), OIDC
  (`OIDC_ISSUER_URL`, an absolute http(s) URL, and `OIDC_AUDIENCES`, comma-separated,
  both required; `auth.ConfigFromEnv`), plus the app info below. At startup: OIDC
  discovery first (an unreachable issuer exits within ~10 s, before any migration), then
  migrate, open, and in `development` seed `SamplePersons()` into an empty table. An
  unreachable database exits within ~5 s.

### web-client

- `internal/apiclient/` — generated client (`client.gen.go`) from
  `../server/openapi/openapi.yaml`. Never edit by hand; change the spec and regenerate.
- `internal/auth/` — OIDC sign-in (code flow with PKCE, `x/oauth2` + go-oidc). Tokens
  stay in the in-memory `scs` session (lost on restart; one process only), the browser
  only gets the cookie. `/login`, `/auth/callback`, `POST /logout` (also at the
  provider); `RequireLogin` refreshes tokens 30 s before expiry and puts the access
  token into the context (`AccessToken`); `Viewer` for the header. Discovery runs on
  first use. Session values: strings and `int64` only (gob). Tests run against
  `fakeProvider` (`provider_test.go`).
- `internal/backend/` — adapts the generated client to the interfaces the pages need.
  The only package that knows the API's wire types. Pass `bearerToken` to every API call.
- `internal/pages/` — templ pages and handlers. Own view models (`pages.Person`) and
  interfaces (`PersonsService`), independent of wire types. `*_templ.go` files are generated.
  `HomePage` is static on purpose so it renders when the API is down. Register pages
  with data through `protected` (`Options.RequireLogin`, required); home and error pages
  are public. A 401 from the API shows the 500 page, never a redirect to `/login` (the
  provider signs in silently, so it would loop).
- `assets/` — embeds the built CSS/JS (`output.css`, `js/`) and the hand-written,
  committed files in `assets/static/` (e.g. `theme.js`, dark mode) and serves them under
  `/assets/`. Own JS lives in files, never inline, so a strict CSP stays possible. Only embedded files are served (no directory listings). Use
  `assets.StylesheetURL` / `assets.ThemeScriptURL` (content-hashed `?v=`, cached
  immutable); other requests
  revalidate via ETag. `ASSETS_DIRECTORY` (development only) serves the same files from disk,
  uncached.
- `components/`, `utils/` — shadcn-templ components, copied in via
  `go tool shadcn-templ add <name>` (config: `components.json`, theme:
  `assets/css/globals.css`). Owned code; review the diff after `add`.
- `internal/pages` gets the app info via `Register`; templates read it with `app(ctx)`
  (title, header, footer). The footer shows version and environment except in
  `production` (no release fingerprinting).
- `internal/security/` — middleware wrapping the whole web-client: strict CSP (`'self'`
  only, no inline scripts/styles/handlers; `form-action` also allows the issuer's origin
  for the sign-out redirect), nosniff, `X-Frame-Options`, `Referrer-Policy`,
  COOP/CORP, `Permissions-Policy`, and `Cache-Control: no-store` by default (pages hold
  personal data; assets override it). HSTS is left to the TLS-terminating reverse proxy.
  `TestPagesAreCSPCompatible` (pages) fails if a page renders something the CSP blocks.
- `cmd/web-client/main.go` — wiring. Env: `PORT`, `API_URL` (both have
  defaults; `API_URL` must include the base path), and required: `WEB_CLIENT_URL` (public
  address, no path), `OIDC_ISSUER_URL`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET` (never
  logged). HTTP client has a 10 s timeout. Assets are served outside the session (no
  cookie on cacheable files); `http.CrossOriginProtection` rejects cross-site POSTs.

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
go run ./cmd/server      # API reference at /api/docs/

# web-client
cd web-client
go generate ./...        # apiclient, templ (*_templ.go), JS bundle, output.css
go test ./...
go run ./cmd/web-client
./dev.sh                 # live reload via the templ proxy
```

`web-client/dev.sh` (VS Code task "Dev (web-client)") runs `go generate`, then watches
with templ (`--watch --proxy`, rebuilds and restarts the server), Tailwind (`--watch=always`)
and `shadcn-templ bundle --watch`, and sets `ASSETS_DIRECTORY=assets` so CSS/JS are read from
disk uncached. It loads `.env`, but variables set in the shell win. It does not start the
API server, and it cannot run at the same time as the "Web-Client" launch config (same
port). Use the launch config for breakpoints.

App info (server and web-client, `internal/appinfo/`, one copy per module):
`APPLICATION_NAME` (default `open-diocese`), `APPLICATION_VERSION` (never a commit hash; empty = the
git tag the binary was built from, e.g. `server/v1.2.0` -> `v1.2.0`, otherwise `dev`),
`APPLICATION_ENVIRONMENT` (`development` | `staging` | `production`, strictly parsed, unset = production so nothing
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
podman compose up -d --wait                                        # Postgres (default)
podman compose stop postgres && podman compose up -d --wait mysql  # switch to MySQL
podman compose stop mysql && podman compose up -d --wait postgres  # switch back
podman compose down -v                                             # stop, delete all data
```

- `server/compose.yaml` (project `open-diocese-db`), values from `server/.env`: both
  servers create `DATABASE_USER`/`DATABASE_PASSWORD`/`DATABASE_NAME` (no separate
  container credentials; MySQL root gets `DATABASE_PASSWORD`) and publish on
  `127.0.0.1:DATABASE_PORT`, so only one runs at a time. Stopping keeps the data. To
  use MySQL, switch the container and set `DATABASE_DRIVER="mysql"`. Images pinned to
  multi-arch index digests. Separate from Zitadel's Postgres.
- Each server has three databases (created by `server/db/*-init.sh` on first start):
  the app database, `atlas_dev` (must stay empty; used to compute migrations) and
  `open_diocese_test` (database tests). Init scripts only run on an empty volume.
- Database tests (`internal/database`, `internal/storage`) use the `DATABASE_*`
  settings with the database name from `TEST_DATABASE_NAME` and skip without it (so
  they never empty the app database). They share `open_diocese_test`, so run them
  with `-p 1`, against the running container:

  ```sh
  set -a; . ./.env; set +a
  TEST_DATABASE_NAME=open_diocese_test go test -p 1 ./...                        # Postgres
  DATABASE_DRIVER=mysql TEST_DATABASE_NAME=open_diocese_test go test -p 1 ./...  # MySQL running
  ```

### Schema changes (Ent)

```sh
cd server
# 1. edit ent/schema/*.go
go generate ./...                                      # regenerate the Ent client
go run ./cmd/migrations <name>                         # Postgres running: migrations/postgres/
podman compose stop postgres && podman compose up -d --wait mysql
DATABASE_DRIVER=mysql go run ./cmd/migrations <name>   # migrations/mysql/
podman compose stop mysql && podman compose up -d --wait postgres
```

- Ent client in `server/ent/` is generated and git-ignored; `ent/schema/` and
  `ent/generate.go` are source. Migration files (incl. `atlas.sum`) are committed and
  never edited once released; the server applies pending ones at startup.
- `go test ./migrations` fails while a migration exists for only one database.
- Keep both databases equivalent in the schema: set `MaxLen` on strings, use the shared
  `timestamp` schema type for times (MySQL `datetime(6)`, not `TIMESTAMP`).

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
- Zitadel is published on `PROXY_HTTP_PUBLISHED_PORT`; `ZITADEL_EXTERNALPORT` must always
  match it. Console: `/ui/console`.
- Changing the port of an initialised instance: update both variables and recreate the
  containers, then set the base URI of "Login V2" (console: Default settings > Features)
  to `<issuer>/ui/v2/login/`. It is stored in the database, so sign-in keeps redirecting
  to the old port until then (correct the port in the address bar to get in once).

Setup for sign-in (once per instance, in the console, as a user with `IAM_OWNER`;
without that role the console only shows the user's own profile):

1. Create the project `open-diocese` and in it the application `web-client`: type Web,
   authentication method "Code" (with client secret; the web-client uses PKCE as well).
   Development mode on for `http://` addresses only, never in production.
2. Redirect URI `<WEB_CLIENT_URL>/auth/callback`, post logout URI `<WEB_CLIENT_URL>/`
   (with the trailing slash).
3. Copy the client ID and secret (shown only once) to `OIDC_CLIENT_ID` and
   `OIDC_CLIENT_SECRET` in `web-client/.env`.
4. In the application (each section has its own save button): enable the grant type
   "Refresh Token"; under the token settings choose the token type JWT (the API cannot
   verify opaque tokens) and enable "Include user's profile info in the ID Token" (the
   header shows the name). Leave the role options off; roles live in the platform.
5. Set `OIDC_AUDIENCES` in `server/.env` to the **project ID**. The access token's `aud`
   holds the client ID and the project ID; the project ID also covers applications added
   to the project later. If it does not match, the API answers 401 and logs the
   token's audiences (`auth: rejected token: … audience [...] not accepted`).
6. Default settings > OIDC token lifetime: access token 0.25 hours (15 minutes; the
   default is 12 hours). The API does not ask Zitadel about a token, so it stays valid
   until it expires. The web-client refreshes it on its own.
7. Self-registration (Default settings > Login behavior, "User Registration allowed") is
   on by default. The API has no permissions yet, so every account sees all persons: turn
   it off before the instance is reachable from outside.

The access token carries no email or name, so these columns in `users` stay empty.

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
- **Database:** Ent; Postgres by default, MySQL by changing the `DATABASE_*` env only.
  Versioned migrations per dialect (Atlas diff, golang-migrate format), applied at
  startup. No database-specific SQL in application code.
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
- `operationId` = HTTP method + path segments in PascalCase, path parameters as
  `By<Param>`, so generated functions match the endpoint: `GET /users` → `getUsers`,
  `GET /users/me` → `getUsersMe`, `GET /persons/{id}` → `getPersonsByID`,
  `POST /persons` → `postPersons`.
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
