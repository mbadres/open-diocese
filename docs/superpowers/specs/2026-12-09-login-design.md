# Login (OpenID Connect, identity provider swappable)

Status: approved · 2026-12-09

## Intent

Users sign in before they see any data. The identity provider today is Zitadel
(`identity-provider/`), but it must stay **swappable**: open-diocese uses only open
standards (OAuth 2.0 / OpenID Connect), nothing Zitadel-specific. A future Flutter
mobile client must be able to use the same API with the same tokens.

Authorization (who may see or edit which module) is **not** part of this step. Most
modules will require permissions; that comes with the role model, which needs the
domain model (dioceses, units) first.

## Goals

- The web-client signs users in and out via OIDC (authorization code flow with PKCE,
  discovery, RP-initiated logout). Tokens stay on the web-client server; the browser
  only holds a session cookie (BFF).
- The API accepts only requests with a valid bearer access token (JWT) and answers
  401 otherwise.
- Anyone who can sign in is a platform user; there is no manual activation. The API
  records platform users (identity = issuer + subject) on their first request.
- In this step every signed-in user may see the persons pages (decided by the
  maintainer, "option A"); permissions come later.
- Works the same for a later mobile client: it signs in itself (RFC 8252, public client
  with PKCE) and calls the API with a bearer JWT.

## Non-goals (this step)

- Permissions, roles, dioceses, admin pages.
- Several web-client instances (sessions are in memory, see Approaches).
- Running web-client and API in containers behind the proxy (internal vs. public
  issuer URL).
- Automated Zitadel setup.

## Anti-goals

- Zitadel-specific APIs, SDKs, scopes (`urn:zitadel:…`), roles, organizations or actions
  in application code.
- Tokens in the browser (localStorage, JS-readable cookies, URLs).
- Session state that the API depends on (the API only knows bearer tokens).
- Personal data reachable without sign-in.

## Constraints

- Standards only: OAuth 2.0 (RFC 6749), PKCE (RFC 7636), bearer tokens (RFC 6750),
  JWT access tokens (RFC 9068), OIDC Core, Discovery, RP-Initiated Logout.
- Libraries: `golang.org/x/oauth2`, `github.com/coreos/go-oidc/v3`,
  `github.com/alexedwards/scs/v2` (web-client only). No others for auth.
- Existing rules hold: strict CSP without inline code, `Cache-Control: no-store` on
  pages, API owns the contract (`openapi.yaml` first), env values quoted, variable names
  spelled out (no `DB_`/`APP_`-style abbreviations; acronyms such as `OIDC`, `URL` are
  fine).
- Home page and error pages render without sign-in and without the API.

## Approaches

### API token check (decided: JWT)

| Approach | Trade-off |
|---|---|
| **JWT access tokens, verified locally** (chosen) | API needs only issuer URL and allowed audiences; no IdP call per request; supported by practically all providers. A token stays valid until it expires even if the account is blocked at the provider → short token lifetime (5–15 min). |
| Token introspection (RFC 7662) | Blocking at the provider takes effect at once, but every request calls the provider, the API needs its own credentials, and some providers (e.g. Auth0, Entra ID) have no introspection endpoint. |

### Web-client session storage (decided: in memory)

| Approach | Trade-off |
|---|---|
| **Server-side, in memory (`scs` memstore)** (chosen) | Tokens never leave the server; least new parts. Sessions are lost on restart (re-login is silent while the provider session lasts); one web-client process only. `scs` can switch to a Postgres/Redis store later without code changes. |
| Encrypted cookie | Survives restarts and scales out, but three tokens approach the 4 KB cookie limit, tokens leave the server (encrypted), one more key to manage. |
| Database/Redis for the web-client | Robust, but a new database for the web-client; too much for now. |

### Permissions in this step (decided: option A)

Signed in = may see persons. Alternatives were a minimal permission frame with a
configured platform administrator (B) and the full role model (C). Consequence of A:
until the role model exists, anyone who can create an account at the provider can see
the persons. **Use test data only, or disable self-registration in Zitadel**, until
permissions exist.

## Design

### Flow

1. Anonymous user opens `/persons` → web-client redirects to `/login?return=/persons`.
2. `GET /login`: creates state, nonce and PKCE verifier, stores them in the
   (pre-login) session, redirects to the provider's authorization endpoint with scopes
   `openid profile email offline_access`.
3. Provider signs the user in, redirects to `GET /auth/callback?code&state`.
4. Callback: checks state, exchanges the code (with PKCE verifier and client secret),
   verifies the ID token (signature, issuer, audience, expiry, nonce), **renews the
   session ID** (no session fixation), stores access/refresh/ID token, expiry and the
   display name/email from the ID token, redirects to the stored `return` path (only
   local paths, otherwise `/`).
5. Page handlers call the API with `Authorization: Bearer <access token>`. If the token
   expires within 30 s, the web-client refreshes it first and stores the new tokens. If
   the provider rejects the refresh, the session ends and the user is sent to `/login`;
   if the provider is down, the 500 page is shown and the session is kept.
6. `POST /logout`: destroys the session, then redirects to the provider's
   `end_session_endpoint` (from discovery) with `id_token_hint` and
   `post_logout_redirect_uri` = the web-client's base URL. Without that endpoint:
   redirect to `/`.

### Web-client

- Routes: `GET /login`, `GET /auth/callback`, `POST /logout`. Home (`/`), assets and
  error pages stay public; everything else requires a session.
- Header: signed in → display name and a "Sign out" button (form `POST /logout`);
  signed out → "Sign in" link.
- Session cookie: `HttpOnly`, `SameSite=Lax` (the callback is a top-level redirect from
  the provider), `Secure` when the base URL is `https`. Idle timeout 2 h, absolute
  lifetime 12 h.
- Cross-site POSTs (logout) are rejected with Go's `http.CrossOriginProtection`.
- CSP: `form-action` must allow the provider's origin, because the logout form ends in
  a redirect to it (Chrome applies `form-action` to redirects). The policy is built from
  the configured issuer URL; `TestPagesAreCSPCompatible` keeps guarding it.
- `PersonsService` stays free of OIDC: the backend adapter takes the access token from
  the request context (put there by the auth middleware).
- API answers 401 → the 500 error page, with the cause in the log; no redirect to
  `/login`. Expired tokens are refreshed beforehand, so a 401 means a configuration
  error (e.g. wrong audience), and the provider's silent sign-in would cause an
  endless redirect loop.
- Provider discovery happens on first use (`/login`), not at startup, and is retried
  when it failed: the web-client starts and the home page renders while the provider
  is down; `/login` then shows the 500 error page. Configuration errors (missing env)
  still fail at startup.

### API (server)

- Middleware on `/api/v1/*` except the OpenAPI document: reads
  `Authorization: Bearer`, verifies the JWT against the provider's keys (discovery +
  JWKS, cached and rotated by `go-oidc`): signature, `iss`, `exp`/`nbf`, and `aud`
  containing at least one configured audience. Failure → `401` with the `Error` schema
  and `WWW-Authenticate: Bearer` (RFC 6750). No details about why a token failed in the
  response; the reason is logged.
- Platform users: new Ent entity `User` (UUID id, `issuer`, `subject` unique together,
  `email`, `name`, created/updated timestamps), migrations for both databases. On each
  authenticated request: look up by (issuer, subject); create if missing; update email
  and name when the token says otherwise. The domain package `internal/user` knows
  nothing about JWTs; the middleware maps claims to a domain identity and puts the user
  into the request context.
- New endpoint `GET /api/v1/users/me` (`operationId: getUsersMe`) returns the
  current platform user as schema `User` (id, email, name). Issuer and subject stay
  internal. The path leaves room for `/users` and `/users/{id}` (administration) and
  sub-resources like `/users/me/permissions` later.
- OpenAPI: `bearerAuth` security scheme (HTTP bearer, JWT) as global requirement;
  `401` response documented. Scalar docs keep working without sign-in (they only show
  the spec).
- Startup fails with a clear message if the issuer is unreachable (discovery), like the
  database check. After startup the API no longer depends on the provider, except to
  fetch rotated signing keys.

### Configuration

web-client `.env`:

```
WEB_CLIENT_URL="…"                              # public base URL; callback = + /auth/callback
OIDC_ISSUER_URL="…"
OIDC_CLIENT_ID="…"
OIDC_CLIENT_SECRET="…"                          # never logged
```

server `.env`:

```
OIDC_ISSUER_URL="…"
OIDC_AUDIENCES="…"                              # comma-separated; web-client now, mobile client later
```

All values required (fail fast). Quoted, documented in `.env.example`.

### Provider setup (Zitadel, manual, documented)

Steps in CLAUDE.md (identity provider section), all plain OIDC settings:

1. Project "open-diocese"; application "web-client": type Web, code flow,
   authentication with client secret (basic), redirect URI
   `<WEB_CLIENT_URL>/auth/callback`, post-logout URI `<WEB_CLIENT_URL>/`,
   development mode on (allows `http://` locally), token type **JWT**, refresh token
   enabled.
2. Access token lifetime 5–15 min (instance OIDC settings).
3. Decide self-registration (see option A above).
4. `OIDC_AUDIENCES`: the value Zitadel puts into `aud` of the access token (project ID
   and/or client ID; check a real token once and document it).

### Tests

- Web-client: a fake OIDC provider (`httptest`: discovery, JWKS, token endpoint, test
  keys) drives login, callback (state/nonce mismatch, bad return path), refresh
  (success and failure), logout (with and without end-session endpoint), protected vs.
  public routes, cross-origin logout rejected, CSP still compatible.
- API: JWTs signed with test keys: valid, expired, wrong issuer, wrong audience, wrong
  signature, missing header, `alg: none`; user created on first request, updated on
  changed claims, same user on second request; `/users/me`.
- Existing tests keep working (handlers get an authenticated context).

## Decided by the maintainer

- Only open standards; the identity provider stays swappable.
- API checks JWT access tokens locally (not introspection).
- Signed in = platform user; no manual activation.
- Option A: every signed-in user sees the persons in this step; permissions later.
- Session storage in the web-client's memory (`scs`).
- A future Flutter client must work with the same approach.
- User and person stay separate: a `User` is an account (one per login), a person is a
  registry record (one per diocese). A user can later be linked to at most one person
  per diocese, a person to at most one user; links are confirmed, never created
  automatically by a sign-in. The link comes with the domain model (dioceses), not in
  this step.
- Current-user endpoint: `GET /api/v1/users/me`.
- `operationId` follows method + path, so generated functions match the endpoint:
  HTTP method, then each path segment in PascalCase, path parameters as
  `By<Param>`. `GET /users` → `getUsers`, `GET /users/me` → `getUsersMe`,
  `GET /persons/{id}` → `getPersonsByID`, `POST /persons` → `postPersons`. Existing
  operations are renamed in this step: `ping` → `getPing`, `listPersons` →
  `getPersons`, `getPerson` → `getPersonsByID` (Go: `GetPersonsByID`, initialisms as
  configured).

## Calls made in this design (open for correction)

- Platform `User` entity and `GET /api/v1/users/me` are part of this step (identity anchor
  for roles and audit later; the web-client shows the name from it or from the ID
  token).
- Library choice: `x/oauth2`, `go-oidc`, `scs`.
- Session timeouts (2 h idle, 12 h absolute), refresh 30 s before expiry.
- Home stays public; all other pages need sign-in.
- Web-client discovers the provider lazily (home works while it is down); the API
  discovers it at startup and fails fast.
- Implementation by the maintainer; the plan is written as a guide.
- CSP `form-action` gets the issuer origin.
- Provider setup is manual and documented, not scripted (scripting would need the
  Zitadel management API).
- Env names `WEB_CLIENT_URL`, `OIDC_ISSUER_URL`, `OIDC_CLIENT_ID`,
  `OIDC_CLIENT_SECRET`, `OIDC_AUDIENCES`.

## Left to the builder

- Package layout in the web-client (e.g. `internal/auth`) and the server
  (`internal/auth`, `internal/user`, `internal/storage`).
- How the login return path and PKCE data are kept in the session.
- Exact error pages/messages for failed sign-in (styled `ErrorPage`, no internals).
