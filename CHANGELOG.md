# CHANGELOG

Releases from 0.8 onwards are fork releases. The 0.7.x sections below
document the upstream releases this fork builds on; the short-lived
0.7.5–0.7.6.1 fork bumps are folded into 0.8.

### 0.8.7.3 (2026-12-06)

Feature- und Hardening-Release. Es übernimmt die relevanten Änderungen aus
Upstream und den aktiven Forks der letzten Woche.

- Neues Journal anlegen: Fehlt die konfigurierte Journaldatei, bietet der
  Editor jetzt einen Button zum Anlegen an, statt dauerhaft „Loading editor“
  zu zeigen. Der Server legt die Datei ausschließlich neu an (`O_EXCL`) und
  überschreibt nichts.
- Buchungsdialog im Editor: Datum, Status, Empfänger, beliebig viele Buchungen
  mit Konto, Betrag und Währung, optionale Notiz, Live-Vorschau, automatischer
  Ausgleich eines leeren Betrags, Vorbelegung der letzten Buchung sowie
  Konto-/Empfänger-/Währungs-Autovervollständigung. Die Buchung wird in den
  Editor eingefügt und erst mit „Speichern“ in die Datei geschrieben.
- Ausgaben-Kategorien lassen sich in den Monats- und Jahres-Timelines einzeln
  ein- und ausblenden; „Alle“/„Keine“ ergänzen die Legende.
- Die Betragsachse der Ausgaben-Timelines wird zusätzlich rechts angezeigt.
- Erstinstallation: Ein Verzeichnis an der Stelle von `main.ledger` wird
  abgelehnt, statt eine unbrauchbare Konfiguration zu schreiben.
- Docker-Images laufen standardmäßig als UID/GID `10001:10001` und nutzen
  `/data/paisa`. Doku und Compose-Beispiel sind aktualisiert; für bestehende
  Docker-Installationen ist das ein Breaking Change (Mount-Ziel und Rechte
  anpassen, siehe Installationsanleitung).
- Docker-Images werden nativ auf AMD64- und ARM64-Runnern gebaut und erst
  danach zu Multi-Arch-Manifesten zusammengeführt.

### 0.8.7.2 (2026-11-30)

Follow-up to 0.8.7.1.

- Limit the unconfigured-installation API lockdown to a fresh, auto-created
  configuration. Existing LAN/Docker installations that deliberately run
  without user accounts keep their previous access instead of being locked out
  after the upgrade.
- Make the remaining bootstrap error explain the fix: run `paisa init`, open the
  UI via localhost, or start with `PAISA_ALLOW_REMOTE_ONBOARDING=1`.

### 0.8.7.1 (2026-11-29)

Correctness, hardening and performance release based on a full-stack code
review. It fixes silent wrong numbers in tax, import and dashboard paths and
removes several ways a request or provider outage could terminate the server.

- Stop calling `log.Fatal` from request and provider paths. Missing editor or
  sheet files, AMFI/NPS outages, an empty CII payload or a transient SQLite
  error now return errors instead of exiting the process.
- Close the unauthenticated API window on fresh installations that listen on a
  non-loopback address: only bootstrap endpoints stay reachable until the first
  user account exists.
- Render the yearly expense calendar by numeric month. The default `de-DE`
  locale produced `März`/`Apr.`/… and previously left every month empty.
- Keep FIFO lots separate per commodity in capital gains, harvest, Schedule AL
  and the German tax report. A sale of one fund can no longer consume another
  fund's older lot.
- Parse ambiguous import dates according to the configured locale (`en-US` is
  month-first) and reject refunds as duplicates of the opposite-direction
  charge. Credit-card statements targeting a liability account use the card
  sign convention instead of importing charges as payments.
- Date hledger error locations correctly on Windows (drive-letter paths) and
  include the file name.
- Bound every scraper HTTP call with a 30 s timeout, close Alpha Vantage
  response bodies, limit response sizes and reject empty AMFI/NPS/CII payloads
  instead of wiping the cache tables.
- Refuse clearly truncated full price refreshes, resolve price identity by
  provider code instead of an `OR` on name/code, and validate the journal before
  clearing prices.
- Publish journal prices and postings in one transaction. Serialize editor,
  importer and sheet writes so the importer's rollback cannot truncate a
  concurrent edit.
- Restrict sheet writes to `.paisa` files and refuse to read or overwrite the
  journal/configuration through the sheet API.
- Include import rules and import manifests in backup archives, understand
  `include` directives with trailing comments, and report skipped files in
  `backup-manifest.json`.
- Replace unsynchronized `sync.Once` cache resets with immutable snapshots.
- Use a real missing-price check in Harvest and the German report; missing
  quotes no longer appear as a 100 % loss or a zero date.
- Limit recent transactions by transaction, not by posting, so cards never show
  half a transaction.
- Improve the XIRR solver with a bracketing fallback instead of silently
  returning 0 % when Newton fails.
- Fix the retirement expense average for ledgers with less than two years of
  history and clamp credit-card statement/due days to the month length.
- Add HTTP server timeouts and a global request-body limit; enlarge the login
  rate-limiter store and throttle per username as well as per IP; spend the
  same Argon2 work for unknown usernames.
- Stop the price runner slot leaking when `/api/price/delete` panics.
- Frontend: guard recurring sequences without a future/past schedule, render an
  empty savings goal, make the dashboard budget follow the selected month,
  reset the diff modal index, debounce rebalance requests, unsubscribe the
  obscure store, and add Escape/focus-trap/focus-restore to the shared modal.
- Frontend: make `date < [x]` exclusive, only treat fully parenthesised amounts
  as negative, parse German thousands (`1.000`), keep direct postings in an
  expense drilldown, keep month labels stable across time zones, escape ledger
  text in notes, tooltips and table cells, handle empty editor/import inputs,
  and count concurrent requests for the spinner.
- Performance: batch posting inserts, avoid repeated full-config clones for
  salary classification, resolve price date ranges without sorting a whole
  series, and use `atomic.Pointer` snapshots for hot read caches.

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

### 0.8.6.6 (2026-11-23)

Automatic background price updates and the follow-up hardening.

- Run price updates automatically Monday to Friday at 22:30 in the configured
  time zone, with catch-up on server start and when the UI opens. The schedule
  is configurable through the new `price_update` block; readonly deployments
  and installations without provider-backed commodities are unaffected.
- Keep the UI responsive during updates: the server runs one background job at
  a time, exposes its status and job ID, and the web UI only shows a short
  toast while it watches the job. "Update Prices" now performs a full refresh
  in the background.
- Fetch only a seven-day overlap for incremental runs, validate every provider
  response before writing, merge by date so partial responses never delete
  history, batch large inserts, and load up to four commodities in parallel.
- Support time-windowed fetches for Yahoo, currency, EU metal and Alpha Vantage
  providers; other providers keep their full-history fallback.
- Persist the last attempt, success, partial success and failure in a
  versioned state file, let `paisa update` share that state, and report price
  failures with a non-zero exit code.
- Keep the configuration editor usable when `price_update` is unset and make
  invalid schedule values fall back with a single warning instead of blocking
  startup.
- Keep the UI usable when a background price refresh finishes while a page is
  still loading, and clear the global loading indicator after failed requests
  instead of leaving the logo spinner on screen.
- Embed IANA timezone data so named time zones load even when the
  operating system or container has no timezone database.
- Parse quoted commodity names with spaces and punctuation in Ledger and
  hledger price output, so funds such as
  `"AXIS SMALL CAP FUND - DIRECT PLAN"` keep their names during price sync.
- Reject Yahoo price responses whose timestamp and close arrays differ in
  length instead of panicking; cached prices and the remaining commodities
  continue to sync.
- Generate imported ledger entries with `YYYY-MM-DD` dates and quoted
  payees and consolidated descriptions, so spaces and punctuation cannot
  corrupt the journal.
- Support Beancount 3 through `bean-query`: read source locations from
  `ANY_META('filename')`/`ANY_META('lineno')`, skip generated padding
  postings, and import prices from the `#prices` table. Beancount 2 keeps
  using the `prices` table.

### 0.8.6.4 (2026-11-15)

Fork adoptions from upstream v0.8.0 and active Paisa forks. The breaking
quote-currency migration and the India-only FinBodhi providers from
upstream v0.8.0 are intentionally not included.

- Invalidate the server's in-memory caches when `paisa update` finishes
  in another process, and always clear them after a partly failed sync.
- Skip Ledger virtual postings (`[Account]`, `(Account)`) so they no
  longer pollute account lists, balances or editor autocomplete.
- Continue syncing the remaining commodities when a configured price
  provider code is unknown, and return HTTP 400 instead of a panic from
  the price-provider maintenance endpoints.
- Ignore untrusted `X-Forwarded-For` headers when deriving the client IP,
  so the per-IP rate limiter cannot be bypassed.
- Parse unexpected beancount stderr output without panicking.
- Show a compact per-account gain overview on phones and size charts
  without their container padding.
- Build with Go 1.26.11 to address GO-2026-6859 (HTTP/1 server crash in
  `net/http`).

### 0.8.6.3 (2026-11-09)

Fork adoptions from upstream commits between 2 and 9 November 2026.

- Stop subtracting budget rollover twice from the projected month-end
  balance and budget deficit.
- Treat credit-card bills as paid when the remaining balance is below
  one currency unit after bank rounding, and show "No dues" for bills
  without a meaningful amount due.
- Report checking accounts as cash instead of investments: no gain, XIRR
  or absolute return, a separate cash amount in the asset balance, and
  parent-group gains that exclude checking balances.
- Size expense breakdown labels from the longest amount and percentage
  so long labels no longer overlap the bars.
- Show a commodity's provider type and id on the price page when the
  newest price comes from a ledger `P` directive.
- Rename the Purified Bytes providers to FinBodhi while continuing to
  accept the legacy `com-purifiedbytes-*` configuration codes.
- Parse Beancount numbers through stringified values so commodities with
  digits and high-precision costs are imported correctly.

### 0.8.6.2 (2026-11-02)

Fork adoptions from upstream and the active Paisa forks, plus follow-up
fixes found during release testing.

- Parse import-template amounts with the configured locale, including
  de-DE, en-IN, fr-FR and de-CH grouping, parenthesized negatives,
  exponent notation and decimal precision; render them without
  scientific notation.
- Correct Indian capital-gains rules: tax long-term equity sales from
  1 April 2018, apply the 23 July 2024 rate change, cap grandfathering
  at the sale price, use calendar-year holding periods, and keep debt
  indexation behind the 1 April 2023 cutoff.
- Net capital-gain totals across accounts and floor the short/long-term
  tax liabilities without dropping a signed taxable amount.
- Exclude future-dated postings from balance, allocation, gain,
  net-worth, portfolio and goal reports.
- Add an OFX/QFX statement parser, persistent import rules, statement
  ingestion and staging APIs, a staging table with a rule studio, and
  duplicate matching within and across statements.
- Add Kotak and ICICI bank-statement presets, including `Dr / Cr`
  detection, day-first dates and thousands separators.
- Add statement provenance manifests with SHA-256 IDs,
  `already_imported` detection, commit tracking and persisted row
  balances.
- Add a reconciliation report and panel with bank-balance checks and
  clear handling for statements without a balance column.
- Include every file referenced by journal `include` directives in the
  backup ZIP; keep excluding the database and redact password hashes
  unless explicitly requested.
- Add allocation drift/tolerance status and cash-injection or
  full-rebalance plans.
- Add multi-currency net-worth, gain and XIRR conversion with date-exact
  FX rates and visible empty states when rates are missing.
- Add the AllRatesToday ECB currency price provider with bounded HTTP
  requests and a dedicated `currency` commodity type.
- Replace browser `confirm()` with an accessible queued dialog and guard
  unsaved editor/sheet changes.
- Default the financial-year picker to the latest year with data and
  derive the date range from the loaded report.
- Improve mobile navigation, postings, balance tables, cash-flow cards
  and touch targets.
- Add compound annualized lot returns to the gain API.
- Move goal intelligence and expense-pace projection into the backend.
- Add `go fix` modernize targets and guard boolean binary AST parsing.
- Fix account glob matching on Windows, table column alignment in the
  current-balance and retirement views, and the retirement projection
  line breaks.
- Record the fork adoption decisions and the intentionally deferred
  changes in `docs/development/fork-adoption-decisions.md`.
- Support import column references beyond `Z` (`AA`, `AB`, …) for wide
  CSV and Excel files.
- Reject editor file names whose extension differs from the journal
  extension.
- Validate nested journal files against their own directory so relative
  includes resolve correctly, and return validation errors instead of
  terminating the server.
- Detect comma, semicolon, tab and pipe delimiters automatically, accept
  common German bank headers such as `Buchung`, `Auftraggeber` and
  `Saldo`, and report an explicit error when a statement yields no rows.
- Treat positive values in a signed amount column as credits and keep the
  existing debit default for charges-only statements.
- Allow explicit column mapping for any bank or language, including a
  chosen header row, with the mapping remembered per header signature.
- Prefer the merchant column as the payee and keep the transaction text
  as the memo, and pre-select rule, history, taxonomy and fallback
  suggestions so staged rows are ready to commit.
- Remember the staging source account between imports.
- Keep account-tree indentation when table cells truncate long account
  names.
- Show the reconciliation panel only in Statement Staging, which is the
  flow that records the provenance manifests it reads.

### 0.8.6.1 (2026-10-31)

- Keep every backup from the current day; retain one backup per day for
  the previous seven days and one per week for the previous four weeks
  before deleting older backups.
- Show the currency symbol for Net worth, Net Investment and Gain / Loss
  on the classic dashboard.
- Add “Net after tax (cash flow)” and “Net after saving (cash flow)”
  rows to the cash-flow tooltip so a month’s surplus or deficit is
  visible without adding bars.
- Apply the same cash-flow tooltip to `cash_flow/monthly`.
- Stop the recurring calendar from stretching one week to a thousand
  pixels; long days now scroll inside their own cell.
- Replace the expense category palette with clearly separated colors and
  keep subcategories inside their parent’s color family.
- Space and wrap the legends on `expense/monthly`.
- Space and wrap the legends on `expense/yearly`.
- Show the readable commodity name and symbol as an accessible tooltip
  on Assets > Balance.
- Add an optional `display_name` for commodities so the Assets > Balance
  tooltip can show a readable label alongside the ledger commodity and
  symbol.
- Fix the breadcrumb so it follows every navigation and add spacing
  around its chevrons.
- Show income tax payments (advance and back payments) under
  `Expenses:Tax:IncomeTax` in the tax overview and CSV export.
- Render the posted money flow on the preview dashboard in the running
  month as well.

### 0.8.6 (2026-10-29)

- Add the manual `npm 12 gate` workflow that verifies npm 12.2.1 on Linux,
  Windows and macOS before the package manager is switched. The first run
  passed on all three platforms.
- Switch the package manager to npm 12.2.1 after the gate passed:
  `packageManager`, `engines`, the GitHub workflows and the Docker web
  builds now use npm 12.2.1.
- Upgrade beancount to 3.2.3 with the official `beanquery` 0.2.0 package;
  replace the removed `bean-report` reports with BQL queries and preserve
  exact posting precision through nested query columns.
- Fix the Windows release build of ledger 3.4.1 under MinGW by defining the
  byte order and disabling the incompatible readline detection.
- Refresh the 20 transitive Go modules in the compiled import graph; the
  remaining 53 tooling/optional-backend updates stay deferred.
- Update sass and sass-embedded to 1.107.0.

### 0.8.5.3 (2026-10-28)

- Refresh the toolchain baseline: Node 24.22.1, npm 11.19.1, Bun 1.4.4,
  Go 1.26.10, Alpine 3.24.
- Upgrade the frontend stack: Svelte 5.57, SvelteKit 3.1, Vite 8.3,
  TypeScript 6.0, ESLint 10, Prettier 3.9, Font Awesome 7, Tabulator 6.7,
  and the numeric/color/format libraries.
- Upgrade the Go stack (Gin 1.12, GORM 1.31, Wails 2.17, SQLite) and
  close the `golang.org/x/net` and `x/crypto` security findings.
- Upgrade hledger to 1.52.4 and add a chained-price regression test;
  keep beancount 2.3.6 because v3 removes `bean-report` and moves
  `bean-query` to the separate `beanquery` package.
- Move the Nix web build to `buildNpmPackage`, update the flake to
  `nixos-26.05`, and remove node2nix.
- Add a machine-readable dependency audit gate (npm + govulncheck) to CI
  and weekly Dependabot updates; the gate blocks confirmed critical/high
  findings. npm 12 is deferred to a default-branch follow-up PR.
- Freeze the refreshed dependency set and record the verified commit in
  `docs/reference/dependency-freeze.md`.

### 0.8.5.2 (2026-10-28)

- Move the tax pages from `/more/tax` to `/tax`, so they are reachable
  directly from the top-level navigation.
- Remove the help question marks from the breadcrumb.
- Correct the fork release history to `0.8.1`, `0.8.2`, `0.8.4` and
  `0.8.5.1`.
- Hide the India-only portfolio analysis page and the mutual-fund
  portfolio sync action outside the `india` regional profile.

### 0.8.5.1 (2026-10-27)

- Fix accessibility warnings in the navbar and on the demo button.
- Handle relative `source` names reported by hledger without aborting the
  parse.
- Rename accounts in CRLF ledgers from the editor.
- Polish the Germany tax overview: show amounts in diagnostics, restore
  the year label after a failed load, and ignore stale responses.
- Collapse all tax overview sections on open, hide categories without
  postings, align table columns across categories, and fix the source
  label in the dark theme.
- List the valid `tax_category` keys in the legacy-tag and
  unknown-category diagnostics.

### 0.8.5 (2026-10-27)

- Add a Germany [tax overview](https://github.com/Aerics84/paisa/blob/master/docs/reference/tax/deductions.md)
  page that groups deductible-expense candidates by tax return section,
  reports coverage gaps, and shows raw Anlage KAP values.
- Add a `tax_category` posting tag for ledger, hledger and beancount,
  plus configurable account rules for tax deductions.
- Add CSV export of the tax overview and surface sales without matching
  purchase lots.
- Fix saving import templates terminating the server when
  `salary_income_accounts` is unset; save errors are now returned to the
  UI instead of killing the process.
- Make regression snapshots deterministic with stable query ordering and
  timezone-aware month boundaries.
- Match transfer account globs against subaccounts, and keep WAL and
  `busy_timeout` settings when the connection pool grows.
- Use a theme-aware warning color for the savings rate.
- Polish the preview dashboard layout, currency formatting and month
  selector styling.

### 0.8.4 (2026-10-25)

- Add total and invested savings rates to the yearly investment cards,
  with a 20 % guideline highlight and documented formulas.
- Exclude internal asset transfers from the savings rate, and interest
  from the retirement goal's investment basis.
- Classify payroll income and allow configuring the salary income
  accounts used by the savings rate and monthly review.
- Add a preview dashboard with a selected-month financial review: net
  income trend, top/flop positions, checking account history and Sankey
  flows.
- Index postings and prices, and compute cash flow from a single posting
  query.
- Remove untrusted HTML rendering and rate-limit requests per client IP.
- Enable SQLite WAL, prune old editor backups and make the price cache
  concurrency-safe.
- Authenticate Yahoo requests with a cookie and crumb, and normalize
  GBp/GBX prices to GBP.
- Keep journal dates in the configured timezone across the API, CSV
  export and running balance.
- Read hledger `acost` for cost basis, and fix mixed positive and
  negative account globs.
- Handle empty import template lists and preserve decimal precision when
  importing.
- Fix Svelte 5 runtime errors, restore the classic dashboard tile layout,
  and repair dark-theme card backgrounds and chart sizing.
- Merge upstream v0.7.8, including the path traversal fix.
- Bump Go to 1.26, build separate Intel and Apple Silicon macOS releases,
  and restore the CI, Docker and docs workflows.
- Upgrade the bundled ledger to 3.4.1.

### 0.8.2 (2026-04-29)

- Modernize the frontend stack: Svelte 5, Bulma 1, Vite 8 and Bun 1.3,
  with an npm 11 lockfile.
- Rework the dashboard overview layout on Bulma 1.
- Add repo-local formatting hooks and check gofmt only on changed files.
- Normalize imported broker quantities.
- Fix import formatting on Windows.
- Fix Docker npm preparation and clean npm installs in CI.
- Harden regression tests when the ledger binary is missing.

### 0.8.1 (2026-04-28)

- Add built-in import templates for Trade Republic and Scalable Capital
  trade and cash CSV exports.
- Add CSV export for the Germany capital income report.
- Extend the Germany capital income report with partial exemption,
  withholding tax credits and review diagnostics.
- Fix CAMT parsing and Europe import template rendering.
- Add a pre-push test preflight.

### 0.8 (2026-04-28)

- Add the Germany tax regime with a capital income report: annual
  allowance, capital income tax, solidarity surcharge and optional church
  tax.
- Add Germany/EU starter configuration and sample journals to
  `paisa init`.
- Add import templates for CAMT.053 and MT940 bank statements, plus
  generic Germany/EU broker trade and cash exports.
- Add a Yahoo-based European metal price provider
  (`com-yahoo-eu-metal`) with EUR per gram prices.
- Add expense subcategory drilldown and separate monthly expense scopes.
- Improve retirement goal forecasting.
- Centralize version management in `VERSION`, including the About page
  and the version reported by Docker images.
- Support Indian and decimal-comma digit grouping in amount parsing.
- Trim Yahoo stock history to the available FX range.
- Publish Docker images at `ghcr.io/aerics84/paisa`.
- Build with Node 24 in CI and Nix.

### 0.7.8 (2026-10-21)

- Fix path traversal allowing file reads and backup deletion outside the ledger and sheet directories ([#420](https://github.com/ananthakumaran/paisa/issues/420)).
- Treat filenames literally when finding and deleting backups.

### 0.7.7 (2026-10-18)

- Allow configuring the server bind host.
- Ignore null Yahoo prices instead of treating them as zero.
- Show relative file paths and line ranges in Ledger sync errors.
- Add separate Intel and Apple Silicon macOS builds.

### 0.7.6 (2026-09-06)

- Include transaction id in the export
- Update Node.js and Go versions and remove Bun.
- Fix the ledger formula and update fonts.

### 0.7.5 (2025-12-02)

- Build fixes

### 0.7.4 (2025-02-23)

- Update price data domain
- Fix NixOS build

### 0.7.3 (2025-02-23)

- Fix yahoo price fetcher
- Build fixes

### 0.7.1 (2024-10-20)

- Fix remote code execution [vulnerability](https://github.com/ananthakumaran/paisa/issues/294)

### 0.7.0 (2024-08-26)

- Add [docker image variant](https://github.com/ananthakumaran/paisa/pull/274) for hledger and beancount
- Bug fixes

### 0.6.6 (2024-02-10)

- Improve tables (make it sortable)
- Show tabulated value on allocation page
- Show invested value on goals page
- Bug fixes

### 0.6.5 (2024-02-02)

- Add Liabilities > [Credit Card](https://paisa.fyi/reference/credit-cards) page
- Support password protected XLSX file
- Allow user to configure timezone
- Bug fixes

### 0.6.4 (2024-01-22)

- Add checking accounts balance to dashboard
- Improve template management UI
- Improve spinner and page transition
- Bug fixes

### 0.6.3 (2024-01-13)

- Introduce [Sheets](https://paisa.fyi/reference/sheets/): A notepad calculator with access to your ledger
- Remove flat option from cashflow > yearly page
- Dockerimage now installs paisa to /usr/bin
- Improve legends rendering on all pages
- Allow user to cancel pdf password prompt
- Add new warning for missing assets accounts from allocation target
- Support hledger's balance assertion
- Bug fixes

### 0.6.2 (2023-12-23)

- New logo
- Allow goals to be reordered
- Show goals on the dashboard page
- Bug fixes

### 0.6.1 (2023-12-16)

- Add new price provider: [Alpha Vantage](https://paisa.fyi/reference/commodities/#alpha-vantage)
- Make first day of the week configurable
- Support ledger strict mode
- Add user login support, go to `User Accounts` section in configuration page to enable it
- Show notes associated with a transaction/posting
- Bug fixes

### 0.6.0 (2023-12-09)

- Add individual account balance on goals page
- Add [keyboard shortcuts](https://paisa.fyi/reference/editor/) to format/save file on editor page
- Add ability to search posting/transaction by note
- Add option to reverse the order of generated transactions on import page
- Add option to clear price cache
- Bug fixes

### 0.5.9 (2023-11-26)

- Improve postings page
- Add income statement page (Cash Flow > Income Statement)
- Bug fixes

### 0.5.8 (2023-11-18)

- Add ability to specify rate, target date or monthly contribution to
  [savings goal](https://paisa.fyi/reference/goals/savings/)
- Improve price page
- Bug fixes

### 0.5.7 (2023-11-11)

- Add [goals](https://paisa.fyi/reference/goals)
- Remove retirement page (available under goals)
- Bug fixes

#### Breaking Changes :rotating_light:

Retirement page has been moved under goals. If you have used
retirement, you need to setup a new [retirement goal](https://paisa.fyi/reference/goals)

### 0.5.6 (2023-11-04)

- Add support for Income:CapitalGains
- Add option to control display precision
- Add new price provider for gold and silver (IBJA India)
- Add option to disable budget rollover
- Bug fixes

### 0.5.5 (2023-10-07)

- Support account icon customization
- Add beancount ledger client support

### 0.5.4 (2023-10-07)

- Add calendar view to recurring page
- Support [recurring period](https://paisa.fyi/reference/recurring/#period) configuration
- Support European number format
- Bug fixes

### 0.5.3 (2023-09-30)

- Add Docker Image
- Add Linux Application (deb package)
- Move import templates to configuration file
- Bug fixes

#### Breaking Changes :rotating_light:

User's custom import templates used to be stored in Database, which is
a bad idea in hindsight. It's being moved to the configuration
file. With this change, all the data in paisa.db would be transient
and can be deleted and re created from the journal and configuration
files without any data loss.

If you have custom template, take a backup before you upgrade and add
it again via new version. If you have already upgraded, you can still
get the data directly from the db file using the following query
`sqlite3 paisa.db "select * from templates";`

### 0.5.2 (2023-09-22)

- Add Desktop app
- Support password protected PDF on import page
- Bug fixes

#### Breaking Changes :rotating_light:

- The structure of price code configuration has been updated to make
  it easier to add more price provider in the future. In addition to
  the code, the provider name also has to be added. Refer the
  [config](https://paisa.fyi/reference/config/) documentation for more details

```diff
     type: mutualfund
-    code: 122639
+    price:
+      provider: in-mfapi
+      code: 122639
     harvest: 365
```

### 0.5.0 (2023-09-16)

- Add config page
- Embed ledger binary inside paisa
- Bug fixes

### 0.4.9 (2023-09-09)

- Add [search query](https://paisa.fyi/reference/bulk-edit/#search) support in transaction page
- Spends at child accounts level would be included in the budget of
  parent account.
- Fix the windows build, which was broken by the recent changes to
  ledger import
- Bug fixes

### 0.4.8 (2023-09-01)

- Add budget
- Add hierarchial cash flow
- Switch from float64 to decimal
- Bug fixes

### 0.4.7 (2023-08-19)

- Add dark mode
- Add bulk transaction editor
