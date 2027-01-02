# AGENTS.md

Pocket ID — a passkey-only OIDC provider. Go backend serves a SvelteKit SPA (embedded in
the binary for production). This file lists what isn't obvious from reading the code.

## Layout

- `backend/` — Go module (gin, GORM, [ory/fosite fork](#backend-go)). Its own toolchain, not part of the repository.
- `frontend/` — SvelteKit 5 SPA. Builds into `backend/frontend/dist` and is embedded via `go:embed`.
- `packages/ui/` — `@pocket-id/ui` on npm: the components, app shell, sign-in frame, appearance theming, design tokens and fonts, shared with other Pocket ID projects. The frontend consumes its source via `workspace:*`, so edits apply without a build step. `release.yml` publishes it with every Pocket ID release that includes commits to it, under its own version derived from those commits and tracked by `ui-v*` tags.
- `packages/tests/` — Playwright end-to-end tests (drives a Dockerized full stack).
- `packages/email-templates/` — React Email templates, built into `backend/resources/email-templates`.
- `charts/pocket-id/` — Helm chart, which always runs Pocket ID in high-availability mode on Postgres. It configures Pocket ID through the `env` and `secretEnv` maps instead of one value per setting, so a new environment variable needs no chart change, and each file in `ci/` is a values file that CI lints and renders.

## See and test a change

`pnpm sandbox` runs an isolated Pocket ID without Docker: the backend and a Vite dev server on free ports, with the users, groups and clients of the end-to-end tests.
Every command first builds and starts what is missing or outdated, so frontend edits are live and backend edits only need the next command.
It never touches a dev server or database of the developer, so use it instead of starting servers by hand.

```sh
pnpm sandbox shot /settings/apps /settings/admin/users   # screenshots as the admin Tim, plus console errors and failed requests
pnpm sandbox shot /settings/apps --user craig --phone --dark --locale de   # craig is no admin, "none" is signed out
pnpm sandbox run <<'EOF'                                 # any Playwright code, already signed in and with a passkey for confirmations
await page.goto('/settings/admin/user-groups');
await page.getByRole('button', { name: 'Add group' }).click();
await shot('add-group');
console.log(await page.getByRole('dialog').ariaSnapshot());
EOF
pnpm sandbox test user-group -g "Create"                 # end-to-end specs by file name, needs no Docker but leaves the data as the last test did
pnpm sandbox up                                          # prints the URLs, including a sign-in link for a browser that can't use passkeys
pnpm sandbox reset [--empty] [KEY=value]...              # fresh data, needed after editing a migration, optionally unseeded or with environment variables
pnpm sandbox down                                        # stop it once you are done
```

Agents that share a checkout each set their own `SANDBOX=<name>`, because they would otherwise change each other's data.
The `ldap`, `audit-log-stream`, `dbsc` and `cli` specs, the sync tests in `scim` and the initial sign-up in `user-signup` need the Docker stack below, the last one because only the production build redirects a fresh install to `/signup/setup`.

## Build / test / lint

```sh
# backend/   — the exclude_frontend and unit tags are mandatory locally; CI uses them too
go test -tags=exclude_frontend,unit ./...                          # unit/integration tests
go test -tags=exclude_frontend,unit -run TestName ./internal/...   # a single test
# Tests that need Postgres are skipped unless POCKET_ID_TEST_POSTGRES_URL points at a server (each test creates its own database)
docker run -d --rm --name pocket-id-test-pg -e POSTGRES_PASSWORD=postgres -p 55432:5432 postgres:19
POCKET_ID_TEST_POSTGRES_URL='postgres://postgres:postgres@localhost:55432/postgres?sslmode=disable' go test -tags=exclude_frontend,unit ./...
golangci-lint run  # lint (config: backend/.golangci.yml - includes build tags)

# frontend/  (or root)
pnpm check        # svelte-check on packages/ui and frontend — the ONLY frontend type gate (no unit tests exist)
pnpm -C frontend check --threshold error   # the same for the frontend without the warnings
pnpm lint         # vp check — oxlint + oxfmt check via Vite+ (note: not enforced by CI, and it always fails with two "Invalid tsconfig" errors because oxlint can't run the Svelte content mapper)
pnpm format       # vp fmt — REQUIRED before opening a PR
```

The whole end-to-end suite (needs Docker; the stack serves the app on `https://localhost:1511`, so a dev backend on `:1411` can keep running).
It uses the self-signed certificate in `packages/tests/setup/tls`, which `playwright.config.ts` trusts for Chromium and Node, and runs the full Chromium build with Device Bound Session Credentials enabled:

```sh
cd packages/tests/setup && docker compose up -d --build   # rebuild after ANY code change, or you test stale code
# docker-compose-francis.yml runs the same suite against a standalone Francis runtime instead of the embedded one
# It needs FRANCIS_VERSION in packages/tests/setup/.env: echo "FRANCIS_VERSION=$(./francis-version.sh)" > .env
cd ../../.. && pnpm test                         # = playwright test in packages/tests/
```

The official OpenID conformance suite (needs Docker, starts and removes its own stack).
`packages/tests/conformance.ts` only plays the person in the browser, the tests and the verdict come from the suite:

```sh
pnpm conformance                # every plan, with the reports and screenshots in .tmp/conformance
pnpm conformance --rerun 1:17   # a single module, as <plan>:<module> counted from 1 like the output does
```

Findings we accept are listed with a reason in `packages/tests/resources/conformance/`, and the run also fails when a listed one no longer occurs, so fix a new finding instead of listing it unless the specification leaves it open.
To update the suite, raise `suiteVersion` in `conformance.ts`.

## Critical gotchas

- **`exclude_frontend` and `unit` build tags.** Without them plain `go run`/`go test`/`golangci-lint` fail
  to run. Always pass `-tags exclude_frontend,unit` for backend dev/test/lint.
- **Never edit generated files:** `frontend/src/lib/paraglide/**` (Paraglide i18n output) and
  `backend/frontend/dist/**`. For i18n, only edit `frontend/messages/en.json`; other locales come
  from Crowdin.
  `pnpm check` and the dev server compile new keys, never run the Paraglide CLI, whose output breaks a running dev server.
- **UI messages are ICU MessageFormat** (inlang ICU1 plugin), so a count is one message with `{count, plural, one {# user} other {# users}}` instead of a `_one` key or a `count === 1` branch, and a straight `'` before `{` starts a quoted literal (use `’`).
  Bold text and links are tags rendered by `formatted-message.svelte`: `<b>{name}</b>` and a link tag named after a key of its `links` prop (`<license>CC BY 4.0</license>` with `links={{ license: url }}`), so URLs stay out of the message.
- **Emails are translated at send time.** Their text lives in `backend/resources/i18n/email/en.json` (other locales from Crowdin) and the React Email sources only reference keys through `t()`, so after changing a `.tsx` run `pnpm build` in `packages/email-templates` and commit the generated `.tmpl` files.
  An email uses the recipient's `users.locale`, else that of the admin who caused it, else English; a new UI language also needs an entry in `locales` in `backend/internal/i18n/i18n.go` and in `dateLocales` in `backend/internal/email/localizer.go`.
  A right-to-left language also goes in `rtlLocales` in `frontend/src/lib/utils/locale.util.ts` and in `Dir` in `backend/internal/email/localizer.go`, and new UI code uses logical classes (`ms-*`, `pe-*`, `start-*`, `text-start`) and mirrors directional icons with `rtl:-scale-x-100`.
- **Migrations are split by DB.** Raw SQL via goose in
  `backend/resources/migrations/{sqlite,postgres}/`, one `<version>_<name>.sql` file per migration
  with a `-- +goose Up` and a `-- +goose Down` section. Add a file with the same version to **both**.
  Not GORM AutoMigrate. A SQLite migration that rebuilds a table starts with `-- +goose NO TRANSACTION`
  and wraps its statements manually (`PRAGMA foreign_keys=OFF; BEGIN; … COMMIT; PRAGMA foreign_keys=ON;`).
  The baseline is the schema v3 started with; a database of an earlier major version is brought there by
  [pocket-id/upgrade](https://github.com/pocket-id/upgrade), which
  `backend/internal/bootstrap/upgrade_tool_bootstrap.go` downloads, verifies and runs.
- **Column types must match across DBs for export/import.** A SQLite export must import into Postgres
  and vice versa, so every column must map to the same `DBExportKind` (`backend/internal/utils/db_util.go`)
  on both: JSON/binary is `JSONB`/`BYTEA` ↔ `BLOB`, timestamps are `TIMESTAMPTZ` ↔ `DATETIME` (never
  `INTEGER`/`TEXT`), and nullability must match. `TestDBSchemaParity` enforces this (needs Postgres, see above).
  `cli.spec.ts` compares an export with `packages/tests/resources/export/database.json`, so a migration also raises the `version` there and adds a new column to every row of its table (BLOB and JSONB values are base64), and it must match what `backend/internal/e2etest/service.go` seeds.

## Backend (Go)

- **Config:** global `common.EnvConfig` (caarlos0/env); any secret var supports a `*_FILE` variant.
- **Logging:** stdlib `log/slog` only (bridged to OpenTelemetry). No zerolog/logrus in app code.
- **Handlers and API docs:** register JSON handlers through the typed endpoints in `internal/httpserver` (`JSON`, `BodyJSON`, `UpdateJSON`, `NoContent`, `BodyNoContent`), which bind the body, write the response and document both from the handler's types.
  Summaries, tags and parameters are fuego options at the registration on `authz.Router`, where a list route passes `openapi.List[Model]()` to document the pagination, sort columns and filters from the model's `sortable`/`filterable` tags, and only handlers that write files or several kinds of response use `httpserver.Handle` with `openapi` helpers; a route without docs stays out of the spec.
  `go run -tags exclude_frontend ./cmd/openapi` prints the spec the docs site renders, and a new tag must be added to `tags` in `internal/openapi`.
  A route that requires an admin scope is registered on `r.Group("/admin")` so it lives below `/api/admin/`, which lets a proxy block the admin API with one rule; `authz.Router` panics on an admin route outside that prefix or any other route inside it.
- Fosite comes from Pocket ID's **fork** `github.com/pocket-id/fosite`, not `github.com/ory/fosite`. It ports upstream fixes from `ory/hydra`.

## Frontend (SvelteKit)

- **Svelte 5 runes only:** `$state`, `$derived`, `$props`, `$bindable`. No `export let`. Event
  modifiers are gone — use `preventDefault` from `#lib/utils/event-util.ts` (`onsubmit={preventDefault(fn)}`).
- **Forms:** use the custom `createForm(schema, initial)` from `#lib/utils/form-util.ts` with
  `FormInput` from `@pocket-id/ui/form-input` — match the surrounding file. Import zod as `import { z } from 'zod/v4'`.
- **UI that isn't about Pocket ID's own data lives in `packages/ui`**, imported as `@pocket-id/ui/<component>` and `cn` from `@pocket-id/ui/utils`.
  That includes the dashboard layouts (`shell`), the sign-in card (`auth`), the theme an admin picks (`appearance`) and the page building blocks (`page-header`, `setting-row`, `copy-button`, …).
  Single components are named exports (`import { Button } from '@pocket-id/ui/button'`), compound ones are namespaces with unprefixed parts (`import * as Dialog from '@pocket-id/ui/dialog'`, then `Dialog.Content`).
  They must stay app-agnostic because Astro and other SvelteKit apps use them: no Paraglide, `$app/*`, `mode-watcher` or Pocket ID services.
  The strings they render come from `setUiLabels` in the root layout, so a new one needs a key in `labels.ts` and a message in `en.json`.
  App behavior goes in a wrapper under `frontend/src/lib/components` (e.g. `hash-tabs.svelte`, `logo.svelte`, `login-wrapper.svelte`), which is then what the app imports.
- **Entry transitions set `translate` and `scale` as arbitrary properties** (`starting:[translate:0_100%]`, `starting:[scale:var(--pop-scale)]`), never `starting:translate-*` or `starting:scale-*`, because WebKit can drop Tailwind's registered `--tw-*` properties inside `@starting-style`, which made Safari skip the phone drawer's and sheet's slide-in.
- **Icons are Solar**, bundled at build time by `unplugin-icons` (`import TrashIcon from '~icons/solar/trash-bin-minimalistic-bold'`), never Lucide, in `packages/ui` too, so its consumers need the plugin.
  Bold for actions (buttons, menu items and the "…" that opens them, command palette commands, confirm dialogs), Bold Duotone for icons that stand for something (nav items, features, setting rows, devices, claims, states), Linear for controls (close, chevrons, arrows, checkmarks, search, sidebar toggles).
- **Groups of settings are cards, lists stay open.** On settings pages a group of fields or setting rows goes in a `SettingsCard`, also when it is the only group on its tab.
  A list that fills a tab (members, groups, passkeys, devices, clients, permissions, custom claims) goes in a `SettingsSection`, as open rows with hairlines like the index tables and My account.
  Never mix both on one tab, and never put a card in a dialog or sheet.
  Inside a card every block brings its own `py-4`, like `SettingRow` does, and a list inside a card has no border of its own.
- **Sheets create or edit, dialogs pick or confirm.** A form that creates or edits something (a user, client, API, claim, permissions) opens in a sheet (`@pocket-id/ui/sheet`) with its Save in the footer.
  A short single-purpose step opens in a dialog: picking items to add (`user-groups/picker-dialog.svelte`, which new pickers reuse), renaming, renewing and confirming.
  Dialogs already turn into bottom sheets on phones, so never make a sheet just for the phone layout.

## Coding Style Guidelines

### Comments

- Exactly one sentence per line
- There is NO maximum line width: never wrap a single sentence across multiple comment lines, no matter how long that sentence is
- A new line in a comment means a new sentence; a wrapped line does not exist
- No trailing period on single-line comments
- Prefer comments that explain intent, invariants, or why a branch exists
- Avoid comments that simply restate the next line of code
- For multi-step logic, use short section comments to separate the steps and explain why each step exists
- Inside a function, put a one-sentence comment above each major action; the comments double as visual separators between sections and should say what the step does and why, not how
- Favor a few well-placed section comments over a wall of code; a reader should be able to skim the comments and understand the method's flow

```go
// Wrong — one sentence wrapped across multiple lines
// This function performs the main validation logic. It checks
// the input against the schema and returns an error if the
// input is invalid.

// Wrong — trailing period on single-line comment
// Validate the input.

// Right — one sentence per line, each line as long as it needs to be
// This function performs the main validation logic
// It checks the input against the schema and returns an error if the input is invalid

// Right
// Validate the input

// Right
// Normalize the request host so callers can pass either Host or X-Forwarded-Host values

// Right
// Browsers do not accept a cookie Domain attribute set to an IP address
// Returning an empty domain tells the caller to set a host-only cookie instead

// Wrong — restates the code
// Trim whitespace and lowercase the host
host = strings.TrimSpace(strings.ToLower(host))
```

Section comments inside a function — one sentence per major action, describing what and why, acting as visual separators:
