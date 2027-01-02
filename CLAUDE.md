# Working on CommunityOS

`docs/master-development-blueprint.md` is the plan. Where `docs/architecture/blueprint-review.md` or an ADR in
`docs/decisions` differs from it, they win. Build one phase at a time and stop for review after each.

## Commands

`make help` lists them. Before committing: `make lint test test-integration`, and `make build test-e2e` when
a screen or endpoint changed. `make services` starts what the tests need.

Integration tests **skip** without `TEST_DATABASE_URL` and still print `ok`. The make target sets it, and
`CI=1` turns a skip into a failure.

## Two documents that are always up to date

- `API.md` comes from `backend/api/openapi.yaml`: never edit it, run `make generate`. Its first part is `backend/tools/apidoc/intro.md`.
- `FEATURES.md` changes **in the same commit** as what the product can do: a new screen, but also a new function, limit or change on an old one.
  A test finds missing screens only; the rest is up to you.

## Backend (`backend`, Go)

- Order for a new endpoint: migration, `queries/*.sql`, `make generate`, service, route,
  `api/openapi.yaml`, tests. `tests/contract_test.go` fails when routes and OpenAPI differ.
- A route declares its access and permission. The service then calls `Principal.Require` **on the loaded
  record**; the route check alone does not know whose record it is.
- Read and write tenant data in `db.TenantTx`. `db.SystemTx` crosses tenants: a test limits who may use it.
- A new table with `tenant_id` needs a row-security policy and composite foreign keys that include the
  tenant. `tests/schema_test.go` fails without the policy.
- Add new permissions and roles by migration, and update `docs/architecture/rbac-matrix.md`.
- Every change to business data writes its audit event, and any outbox event, in the same transaction.
- A record outside the caller's scope is `404`, never `403`.
- Migrations that have been released are never edited. They run as a login that is no superuser.
- Never log or store in audit metadata: passwords, tokens, codes, identity numbers.
- Money is integer minor units or `numeric`, never a float. Do not invent tax or legal rules.

## Web (`frontend/apps/web`, Next.js)

- Next.js 16 differs from older versions. Its documentation is in `node_modules/next/dist/docs`.
- Types come from OpenAPI: `make openapi`. Call the API with `call(api.GET(...))`, which throws `ApiError`.
- `permissions` from `/me` only decide what to show. The API decides what is allowed.
- Render queries with `<Loaded>`, so that waiting and failure are always handled.
- Build screens from `components/` and the colour names in `app/globals.css` (ADR-0041, 0063). No package that adds its
  own `<style>`: the security policy refuses it. A new menu entry needs an icon in `features/shell/places.ts`.
- The name plate and `data-kind` colours show which workspace is active. Keep them on every screen.
- Words on screen: plain, sentence case, and name what happened. No codes or internal terms.
- Every screen is translated: write `t("Hello {name}", { name })` (`lib/language.tsx`, ADR-0042). Screens of the office, listed in
  `words/office.ts`, need the text in `words/hi.json`; all others in each `words/*.json`. A test names what is missing. Messages and
  errors of the server have their own in `backend/internal/platform/language/words`. A Hindi walk (`tests/e2e/hindi.ts`) finds English left over.
- Each new screen gets an `inspect()` in a browser test: accessibility, sideways scrolling, console errors.

## Apps (`frontend/apps/mobile`, Expo)

- They show the web screens (ADR-0059). A new screen belongs into the web, not here. What a screen may ask the app is in `src/bridge.ts` and
  `lib/app.ts` of the web: change both, and keep apps working that are older than the screens.
- `android/` and `ios/` are generated from `app.config.ts`. Settings, building, and locking a phone: `docs/operations/apps.md`.
