# Dagger app

The authenticated web UI for Dagger, served at `app.dagger-ai.com`.

TanStack Start 1.x on React 19 and Vite 8, rendered client-side, talking to the
Go API at `api.dagger-ai.com` over REST with a Supabase-issued bearer token.

Two sibling projects are easy to confuse with this one:

- `web/` — the public marketing site, static Astro, no auth
- `api/` — the Go API this app calls

## Requirements

Node 24 (see `.nvmrc` and `engines.node` in `package.json`) and npm 11.

## Getting started

```sh
npm install
cp .env.example .env    # then fill in the values
npm run dev
```

The dev server listens on port 3000. Set `PORT` to change it. `strictPort` is
enabled, so if the port is already taken the server fails loudly instead of
silently moving to the next one.

## Environment variables

| Variable | Purpose |
| --- | --- |
| `VITE_API_URL` | Base URL of the Go API, e.g. `https://api.dagger-ai.com` |
| `VITE_SUPABASE_URL` | Supabase project URL, used for auth |
| `VITE_SUPABASE_ANON_KEY` | Supabase anon key, used for auth |
| `SUPABASE_URL` | Server-only Supabase project URL for `/auth/callback` |
| `SUPABASE_ANON_KEY` | Server-only Supabase anon key for `/auth/callback` |

**The `VITE_*` values are inlined at build time, not read at runtime.** Vite
replaces every `import.meta.env.VITE_*` reference with a string literal during
`npm run build`, so the values must be present when the build runs — not only
when the dev server starts. Changing them requires a rebuild.

Because they are inlined, they are also **public**: anyone can read them in the
client JavaScript. `VITE_SUPABASE_ANON_KEY` is designed for that and is protected
by row-level security. Never put a service-role key, or any other secret, in a
`VITE_*` variable.

`SUPABASE_URL` and `SUPABASE_ANON_KEY` are read on the server per request by the
`/auth/callback` handler, falling back to the `VITE_*` values when unset. They
hold the same public project URL and anon key — never a service-role key.

`src/lib/config.ts` validates the three `VITE_*` values when it is imported,
throwing a message naming whatever is missing or blank.

## Authentication

Supabase Auth is wired through `@supabase/ssr` with cookie storage (no
localStorage) and PKCE. `useAuth()` (`src/lib/auth/auth-provider.tsx`) exposes
`user`, `session`, `status` and `signOut()`. Every call to the Go API goes
through `apiFetch`, which attaches the access token, refreshes once on `401`
and retries once, validates responses with zod, and is the only module that
calls `fetch` for API traffic. `/` and future protected routes sit under the
`_authed` pathless layout, whose guard redirects unauthenticated visitors to
`/login?returnTo=<path>`.

The browser client disables Supabase's automatic URL session detection
(`detectSessionInUrl: false`). `/auth/callback` and `/reset-password` exchange
single-use PKCE codes explicitly; auto-detection would consume a recovery code
before the reset page's own exchange ran.

For local development, point `VITE_API_URL` at the local Go API
(`http://localhost:8080`) and set `ALLOWED_ORIGIN=http://localhost:3000` in
`api/.env` so the browser's cross-origin API calls pass CORS.

### Supabase and GitHub configuration

In the Supabase dashboard, set the Auth **Site URL** and add these **Redirect
URLs**:

- `<origin>/auth/callback` — GitHub OAuth return path
- `<origin>/reset-password` — password recovery link target
- `<origin>/login` — email verification return path (`?verified=1`)

In the GitHub OAuth app (Settings → Developer settings → OAuth Apps), set the
**Authorization callback URL** to
`https://<project-ref>.supabase.co/auth/v1/callback`, and enable GitHub as a
provider in Supabase Auth.

The password-reset flow assumes the recovery email link returns a PKCE `?code=`
to `/reset-password`. If the project uses a custom email template that returns
`token_hash`/`type=recovery` instead, that flow needs updating.

### Content Security Policy

`src/start.ts` sets a `Content-Security-Policy` header on app responses from
`buildCsp()` in `src/lib/security/csp.ts`: `connect-src` allowlists the Go API
and Supabase origins, `form-action 'none'`, `base-uri 'none'`,
`frame-ancestors 'none'` and `object-src 'none'`. In production, the middleware
generates a per-request nonce for `script-src` and passes it through the request
context to `router.options.ssr.nonce` so TanStack Start's inline hydration
scripts carry the matching nonce. Forms in the app call `preventDefault()` and
are never submitted natively. `require-trusted-types-for` is deliberately
deferred to a follow-up ticket.

## Scripts

| Script | What it does |
| --- | --- |
| `npm run dev` | Dev server with HMR |
| `npm run build` | Production build into `.output/` |
| `npm run start` | Run the built server (`node .output/server/index.mjs`) |
| `npm run preview` | Preview a local build |
| `npm run typecheck` | `tsc --noEmit` |
| `npm run test` | Vitest, single run |
| `npm run lint` | Biome linter only |
| `npm run check` | Biome lint + format + import order |
| `npm run check-ci` | `biome ci` — same checks, never writes; used in CI |
| `npm run format` | Biome formatter |
| `npm run generate-routes` | Regenerate `src/routeTree.gen.ts` |

## Rendering model

The app is client-rendered. `src/start.ts` sets `defaultSsr: false`, so the
server returns a shell and the router renders in the browser. Only `/login` and
`/auth/callback` opt back into server rendering, with a route-level `ssr: true`.

Two consequences worth remembering when adding routes:

- Route loaders do not run on the server, so nothing fetches before first paint.
  Expect a shell, then data.
- The auth guard redirects on the client. A protected URL returns HTML and then
  redirects, rather than being refused by the server.

## Routing

File-based routing under `src/routes`. `src/routeTree.gen.ts` is generated by the
router plugin on dev and build — never edit it by hand. It is safe to delete; it
comes back.

Imports resolve through the `#/*` alias, which maps to `src/*` and is declared in
both `tsconfig.json` (`paths`) and `package.json` (`imports`).

## Styling

Tailwind 4 via `@tailwindcss/vite`, configured in `src/styles.css`. Theme tokens,
if and when they are needed, go in that file's `@theme` block.

## Deployment

The Railway service for this project uses **`/app` as its root directory**
(not the repository root).

Railpack installs with `npm ci`, runs `npm run build`, and starts the generated
Nitro server at `node .output/server/index.mjs`, which binds to the `PORT`
Railway provides. Node 24 is declared in both `.nvmrc` and `engines.node` — keep
the two in sync if you move to a new major.

Set the three `VITE_*` variables in the Railway service's build variables. They
are baked into the bundle at build time, so a runtime-only variable will not
reach the client. Also set `SUPABASE_URL` and `SUPABASE_ANON_KEY` as runtime
variables for the `/auth/callback` handler (they fall back to the `VITE_*`
values at build time when unset).

## CI

`.github/workflows/ci-app.yml` runs on changes under `app/**`: `npm ci`,
`typecheck`, `biome ci`, `test`, `build` on Node 24.
