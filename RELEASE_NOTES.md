<!--
Update this file before creating a release tag. The release workflows use it as
the GitHub release body. Keep the heading and bullets in sync with the matching
CHANGELOG section.
-->

### 0.8.7.3 (2026-12-06)

Feature and hardening release based on upstream and the active forks.

- The editor now offers to create the configured journal when the file is
  missing, and the server refuses to overwrite an existing one.
- A new Add Entry dialog builds transactions from date, status, payee,
  postings, amount, commodity and note, with live preview, auto balancing and
  autocompletion from the journal.
- Expense categories can be toggled independently in the monthly and yearly
  timelines, with All/None controls in the legend.
- Expense timelines show the amount scale on both sides.
- First-run setup rejects a directory at the journal path instead of writing a
  broken configuration.
- Docker images run as UID/GID `10001:10001` and use `/data/paisa`. Update the
  mount target and permissions when upgrading; see the installation guide.
- Docker images are built natively on AMD64 and ARM64 runners and merged into
  multi-arch manifests.

### 0.8.7.2 (2026-11-30)

Follow-up to 0.8.7.1: existing installations without user accounts are no
longer locked out by the new bootstrap guard. Only a fresh, auto-created
configuration is restricted, and the error now names the available bootstrap
options.

### 0.8.7.1 (2026-11-29)

Correctness, hardening and performance release. See `CHANGELOG.md` for the
full list.

- No more `log.Fatal` from HTTP/provider paths; provider calls are bounded and
  body reads are limited.
- Fresh non-loopback installations only expose bootstrap API endpoints until
  the first account exists.
- FIFO and tax reports keep commodities separate; import dates respect the
  locale, refunds are not duplicates, and credit-card signs are correct.
- Journal writes are serialized and prices/postings are published atomically.
- Sheet API is restricted to `.paisa`; backups include import rules/manifests
  and report skipped files.
- The German yearly expense calendar, savings goals, budget tile, diff modal,
  rebalance card, modal keyboard support and several date/number parsing bugs
  are fixed.
- Hot caches use immutable snapshots; posting inserts are batched.

### 0.8.7 (2026-11-27)

Preview dashboard and upstream hardening release.

- Add curated dashboard presets (`Overview`, `Cash flow`, `Investor`, `Minimal`) and per-section visibility, stored locally in the browser.
- Add a Recent Transactions section that links back into the preview ledger.
- Make the preview readable in the light theme, including secondary text and chart axes, and add contrast and Axe checks.
- Turn the preview sidebar into an accessible mobile drawer with focus management, `inert` background, scroll lock and reduced-motion support.
- Keep keyboard focus inside the Customize dialog and close the mobile drawer automatically when the viewport grows, so the page never stays inert or scroll-locked.
- Use the higher-contrast dashboard token for the preview topbar subtitle and animate the drawer out with reduced-motion support.
- Translate all new dashboard and navigation labels into German and English.
- Bind `paisa serve` to `127.0.0.1` by default; the container images keep listening on all interfaces with an explicit `--host 0.0.0.0`.
- Add a system theme mode (`system`, `light`, `dark`) that follows OS changes only in system mode and applies the theme before first paint.
- Add the `expandEscapes` import template helper for flattening multiline CSV descriptions.
- Keep the networth chart working when the selected date range has no data.
- Fail `npm run lint` on warnings, clean up the remaining unused imports and catch bindings, and run lint in CI.

### 0.8.6.7 (2026-11-25)

Hardening release for the frontend, authentication, data layer, localisation
and delivery. It changes defaults for new installations and removes the daisyUI
styles, so review the upgrade notes before deploying.

- Run the full frontend test suite in CI with a coverage gate, and run an
  accessibility gate that fails on new violations instead of suppressing them.
- Hash passwords with salted Argon2id while still verifying legacy `sha256:`
  hashes. Issue in-memory sessions through an `HttpOnly`, `SameSite=Strict`
  cookie, add CSRF origin checks, CSP and security headers, and throttle failed
  logins per client IP.
- Generate the TypeScript API wire types from the Go response structs, so the
  frontend no longer maintains duplicate hand-written contracts.
- Finish the Svelte 5 runes migration across routes and components, remove
  daisyUI, and enforce JavaScript and CSS asset budgets.
- Add versioned SQLite migrations with WAL-safe backups, and move configuration
  access behind a race-safe store shared by the server and CLI.
- Provide a German and English UI that follows `config.locale`, default new
  installations to the `germany-eu` profile, and add first-run onboarding with
  a choice between the German/EU and India setups.
- Ship an installable PWA app shell with an offline shell for navigations. API
  responses are never cached.
- Correct the reference documentation for first-run defaults, authentication
  and the scope of the regional profiles.
- Allow the browser-side Handlebars compiler under the Content-Security-Policy.
  Without this exception the template editor could not compile, the import
  preview stayed empty, and imports silently wrote nothing.
- Keep hledger syncs working for journals with cost-basis lot prices by
  ignoring hledger's synthetic lot-annotated price directives.
- Open the configured journal file by default in the Ledger editor instead of
  whichever file sorts first (for example an included commodities file).
- Warn in Diagnosis when a quoted commodity is used with more than five decimal
  places but has no commodity format directive, which Ledger can misread as a
  thousands separator.

#### Upgrade notes

- Sessions live in memory, so a restart invalidates them; log in again after
  upgrading. Changing the user-account list or a password also revokes all live
  sessions.
- Legacy `sha256:` password hashes are upgraded to Argon2id on the next
  successful login when the configuration is writable. A rollback to 0.8.6.6
  cannot verify Argon2id hashes, so restore the configuration backup or
  recreate the account.
- Existing configurations keep their previous defaults. The Germany/EU-first
  `germany-eu` defaults apply only to new installations and the onboarding
  flow. `germany-eu` covers Germany and EU-oriented defaults; it is not a full
  DACH profile.
- `paisa init` no longer truncates an existing non-empty journal; move or rename
  it before regenerating demo data. Docker/LAN first runs need loopback access
  or the explicit `PAISA_ALLOW_REMOTE_ONBOARDING=1` opt-in; see the installation
  guide.
- Custom CSS that targets daisyUI `du-*` classes must be adjusted, because
  those classes no longer exist.
- When rolling back, clear the PWA cache and unregister the service worker so
  the browser does not keep serving the 0.8.6.7 shell.

Known limitation: read-only mode is enforced by the API and disables the main
write actions, but a few secondary controls may still be visible. Advanced
rule/account examples and backend diagnostics remain technical English.
