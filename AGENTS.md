# AGENTS.md

## Public repository — privacy is mandatory

**This repository is public. Anyone can access, copy and retain its contents
and Git history. Never put private, personal, confidential or deployment-specific
data in this repository, even temporarily or in an untracked or ignored file.**

- This applies to code, comments, docs, examples, tests, fixtures, snapshots,
  logs, screenshots, generated files, commit messages and PR descriptions.
- Never include real credentials, tokens, passwords, keys, secrets, personal
  records, account identifiers, local user paths, hostnames, addresses or network
  inventories. Encryption, redaction of only the secret, and `.gitignore` do not
  make real private data suitable for this public repository.
- Use wholly synthetic cases: `alice`, `bob`, `host-a`, `node-1`; domains under
  `example.com`, `example.net`, `example.org` or `.test`; IPs in `192.0.2.0/24`,
  `198.51.100.0/24`, `203.0.113.0/24` or `2001:db8::/32`; invented private
  networks such as `10.0.0.0/24`; invented MACs starting `02:00:00`.
- Keep real configuration, inputs, secrets and outputs outside the repository.
  Reproduce bugs with invented data; implement generic capabilities here and
  keep deployment-specific definitions in private configuration.
- Check changes and generated artifacts for private data before staging or
  sharing. Never bypass privacy hooks (`--no-verify`) or disguise rejected values.
- If real data seems necessary, stop and ask the maintainer for a synthetic
  alternative. If private data is found, stop propagating it and report without
  quoting it. Deleting it in a later commit does not undo disclosure.

## No concrete services — mandatory

**`dgs` is a general tool. It does not know what its users deploy. Never add a
concrete service to this repository: no deploy definition, shipped script,
embedded asset or special case for a named program.**

- The only exceptions are `examples/` and tests. Both stay synthetic, and
  nothing in them is embedded in the binary.
- Tests exercise `dgs` behavior, never the deployment of a specific service.
  A test needing a service uses an invented definition.
- Definitions a user deploys live in that user's configuration, read through
  `conf.services`. Nothing falls back to a definition inside `dgs`.

## Model integrity — mandatory

The same failures keep coming back: a package that knows every app, a fact
computed again by each caller, a second copy of a helper that already had an
owner, a write or move that bypasses the code that makes it safe, and two
types for one concept. These rules prevent them. A change that cannot keep a
rule stops and says so rather than adding a special case. Each rule names the
guard that enforces it; [rules without a guard](#rules-without-a-guard) are
listed at the end.

- **One owner per fact.** A fact is computed by one function in the package
  that owns it, listed in [docs/architecture.md](docs/architecture.md).
  Before writing a helper, a loop or a type, look it up there and use its
  owner. When a second caller needs something with no row, add the row and
  its owner in the same change before writing the code.
  `TestOwnershipTable` fails on an owner that no longer exists.
- **Shared layers know no app.** `internal/config`, `internal/tui`,
  `internal/cli` and `internal/app` hold mechanisms, never a particular
  app's settings, commands or names. An app declares what it adds — its
  `App`, its commands and actions, its settings as a `config.Part[T]` in
  `internal/apps/<app>/settings` — and the shared layer reads the
  declaration. Adding an app touches no shared package.
  `TestSharedLayersKnowNoApp` fails on a shared layer naming an app's ID;
  `App.Check` refuses a
  declaration the CLI cannot run; `TestAppsDeclareTheirConfigurationPart`
  checks each app's settings part.
- **Layers import downwards.** Domain packages take plain values and import
  no TUI, HTTP, configuration or app code. App subpackages are domain
  packages unless named in
  [app-layer-subpackages.txt](internal/architecture/app-layer-subpackages.txt).
  The configuration loader depends on no app or domain definition.
  `TestImportBoundaries` enforces this and restricts direct imports of
  the shell, `internal/tui`, to
  [tui-imports.txt](internal/architecture/tui-imports.txt), which names only
  `cmd/dgs`; a workspace imports the contract in `internal/tui/workspace`.
- **Side effects have one owner each.** Writing, creating, moving and
  trashing files, opening and previewing them, and starting a page go
  through their owners in docs/architecture.md, which own atomicity,
  durability and refusing an existing name. `TestWritesNameTheirDurability`
  fails on a write that does not say whether its file can be rebuilt.
- **Ask a read model; do not scan it.** A derived model, rhumb's included,
  answers through methods. A caller with a new question adds a method to the
  owner (in `../rhumb` when the model is rhumb's) instead of walking its
  collections.
- **One shape per concept.** A concept has one type wherever it is used: a
  place is `geo.Place`, a cred problem is `diag.Problem`. A new type with the
  fields of an existing one reuses it.
- **Kinds go behind one interface and one list.** When several kinds share a
  behaviour — Capture actions, doc layouts — the owning package defines one
  interface and one registry of its implementations. Adding a kind is one
  implementation and one registry entry; generic code never switches on a
  kind's name, and a forgotten case fails to build.
- **State belongs to a value.** A page's or session's state lives in the
  value its handler builds, never in package variables.
- **One property per flag.** A declaration that would answer two
  independent questions is split before the second meaning is added.

## Patterns

Each pattern is used for the reason given, and only once a second kind or a
second caller exists; with one, a plain function is enough.

- *Strategy with a registry*, for behaviour that varies by kind: one
  interface, one implementation per kind, one list. Models:
  `organizer.actionStrategy` with `actionStrategies`, and
  `internal/doc/layout`'s `Select`.
- *Part registry*, for something each app contributes to a shared
  mechanism: the app declares a typed part, the mechanism iterates the
  registry. Model: `config.Part[T]` collected by `app.ConfigRegistry`.
- *Read model with query methods*: a caller with a new question adds a
  method. Model: rhumb's `derive.Model`, `resolve` and `inventory` queries.
- *Single source for side effects*: one function per effect owns its safety.
  Models: `atomicfile.Write`, `Create` and `Move`, `verifiedcopy.Copy`,
  `desktop.Trash`.
- *Lock behaviour before moving code*: characterization tests in a commit
  of their own, unchanged through the move.

## Logging — mandatory

Code depends on a logging abstraction, never on a logging library. Replacing
the backend changes one adapter and the entry point, and no call site.

- **One abstraction.** The abstraction is the standard `*slog.Logger`; its
  backend is a `slog.Handler`. Do not declare another logging interface or
  import a logging library elsewhere.
- **Bound at the entry point.** `internal/logging` owns the handler, the log
  file and its rotation; `cmd/dgs` connects it, with file, level and size
  limit read from the shell configuration. The logger is passed in, never
  read from a package variable, `slog.Default` or `slog.SetDefault`.
- **No ad-hoc diagnostics.** Do not use `log.Print`, `fmt.Print`, `println`
  or `os.Stderr` for diagnostics: the TUI owns the terminal. Command results
  go to stdout and a command's final error to stderr. Prompts, OpenSSH and
  rsync stderr, and the clipboard's terminal sequence are not logs.
- **Domain packages return errors.** They report failures to the app layer,
  which logs them, and do not import `internal/logging`. Rhumb returns errors
  too and logs nothing.
- **Handle an error once.** Return it with context or log it where it is
  handled, not both. Log an error deliberately ignored, with the reason it is
  safe to continue; a write that cannot fail needs neither.
- **Structured and levelled.** The message is constant and values are named
  fields, one name per meaning. `error`: an operation failed; `warn`:
  degraded but continuing; `info`: lifecycle; `debug`: detail for diagnosis.
- **Served pages.** `internal/webui` logs each 5xx response once, with method,
  path and status, and the error when known. Handlers do not log it again.
- **No secrets.** Never log credentials, decrypted content, personal data,
  request bodies or URL queries, at any level. Remove them from error text
  first. A log stays on this machine and never enters the repository.

## Project and scope

- Go, Cobra, Bubble Tea; Bubbles and Lip Gloss when useful. `dgs` is the only
  installed executable: copying it must suffice. Embed runtime assets and native
  integrations; no required or optional helper executable or script on `PATH`.
  Native APIs use platform/cgo build tags and clear unsupported fallbacks.
- Only `internal/processgate` may launch external programs.
  `TestProcessGate` enforces this boundary. The approved exceptions to
  single-executable operation are system OpenSSH for the fixed file and directory
  receivers (Cred Send and Conf CLI exports), external rsync over OpenSSH
  for Conf CLI staging, Git for repository operations, and platform desktop launchers
  for opening, previewing and revealing files. Callers use typed operations.
  Never expose executable selection, raw arguments or a shell to callers.
  Each new integration requires explicit approval, a registry entry, an
  ownership row and a guard review.
- Before changing Conf bundles, installation or migration, read the
  [bundle policy](../rhumb/docs/export.md#bundle-ownership-and-host-dependencies)
  in the local rhumb checkout. Rhumb owns these decisions. Keep Conf's
  previews and confirmations consistent with them.
- Conf CLI exports resolve explicit destinations through
  `internal/destination`. Only the transport backend calls the fixed SSH
  receivers. `TestImportBoundaries` prevents Conf from calling the gate directly.
- Follow confirmed app designs in [docs/apps/](docs/apps/). Do not expand Photo
  Encode beyond JPEG exports, GPX beyond confirmed milestones, or add runtime
  plugin loading or speculative infrastructure. Bundled plugin management is
  documented in [docs/apps/plugins/](docs/apps/plugins/).
- During development, use `go.work` to import local `../rhumb` rather than
  binding development to a released version: a change may require coordinated
  edits in both repositories. Keep those edits within the requested scope.
- Go functions and methods may occupy at most 80 source lines, including
  their signature and closing brace. `TestFunctionLength` in
  `internal/architecture` enforces this limit.

## Data integrity

- Photo Import: [design](docs/apps/photo/import.md). File operations begin only
  when the user starts Processing. Use bounded whole-file workers,
  same-directory `.dgs-part` files, source SHA-256 during copy, independent
  destination readback, verified atomic publication, whole-file retry and
  versioned `.dgs-state`. **Never publish the final name before readback matches
  the source digest.** Keep processing outside the TUI and test with filesystems.
  Reuse `internal/verifiedcopy`.
- GPX: [design](docs/apps/geo/gpx.md). Never write to a GPX that `dgs` did not
  create. Edits belong in its sidecar; embedding them requires a new GPX.
  A recording cannot be recorded again; a sidecar can be entered again.
- Credentials: [designs](docs/apps/cred/). Decrypted content stays in memory
  unless a user-confirmed Action writes it. Replace a vault only after the new
  vault decrypts back to the same SHA-256.
- Files are written through `internal/atomicfile`, and each write names its
  `Durability`: `Truth` for a file nothing can rebuild (originals, sidecars,
  document metadata, credentials, state), flushed before publication and its
  directory after; `Cache` for what a reader rebuilds. `TestWritesNameTheirDurability`
  in `internal/architecture` fails on a write that leaves it unnamed.
- Original files and sidecars are truth. Caches/indexes/databases live locally,
  outside the described tree, at documented configurable paths. Write originals
  first, then cache. Missing, corrupt or unknown-version caches are discarded
  and rebuilt, never migrated or repaired; test that rebuilding yields the same
  result. Claim only the documented filesystem/API durability boundary.

## Interfaces and architecture

- Read [docs/tui.md](docs/tui.md) before changing interactive flows and follow
  its component links. Read [docs/web.md](docs/web.md) before changing served
  pages. App-specific decisions stay in app docs.
- One process, one active leaf, one top-level `tea.Program`. The shell owns
  selection, lifecycle, sizing and bars; leaves expose workspace models, status
  and hints, never nested programs. Switching commands creates a fresh model.
- Leaves open their TUI; incomplete commands open scoped pickers. Registered
  CLI actions take arguments, write stdout and return without a TUI, and are
  excluded from pickers. An action may share a leaf's name: positional
  arguments or action flags run the action; otherwise the leaf opens. The two
  must not define a flag of the same name. A direct app's workspace flag marked
  `Actions` sets the configuration its actions read too, and no action may
  declare it again; `App.Check` refuses such a declaration. Esc at a leaf root
  returns to the picker; there it exits.
- TUI text is English: labels, hints, statuses, dates and weekday names
  (`Wed`, not a localized name). Localized names belong in what `dgs` writes
  for the user — notes, through mapping tables — never in the TUI. Served web
  pages may carry limited non-English text.
- Top and status bars are exactly one row each; shorten or omit on narrow
  terminals, never wrap. Top: path/context left, local time right. Status:
  state left, summary center, hints right. Workspace belongs to the active model.
- Keep one concern per package, parameters as arguments with documented
  named defaults, and constructed-input tests beside the algorithm.
  Apps/handlers compose results; browser code only computes interaction
  geometry.

## Documentation and validation

- Update design docs only for confirmed decisions; leave undecided parts open.
- Setting changes must update both the relevant [configuration reference](docs/configuration/)
  and its [index](docs/configuration/index.md), including names, meanings and
  defaults. Update affected [examples](examples/); their load test must pass.
- Keep registered Actions and descriptions current in
  [Cred Actions](docs/apps/cred/actions.md) and
  [Capture Actions](docs/apps/capture/actions.md); `TestDocumentNamesEveryAction`
  and `TestActionsDocumentNamesEveryAction` check coverage.
- Run checks relevant to the change. Use `go test ./...` for repository-wide Go
  validation; timeline changes also use `make test-timeline` for native,
  WebAssembly and bundled plugin parity. Do not install or deploy just to test.

## Rules without a guard

These are kept by review, because no test sees them. Each says why.

- *One shape per concept* and *a second copy of a helper*: a test cannot
  tell two types or functions that mean the same thing from two that look
  alike. Review asks of every new type and helper whether
  docs/architecture.md or the standard library already has it.
- *Ask a read model*: a loop over a collection is often right; only intent
  says whether it rebuilds a fact the owner should answer.
- *State belongs to a value* and *kinds behind one interface*: a package
  variable or a `switch` is often legitimate (a table, a parser).
- TUI text in English and one-row bars: what a screen shows is checked by
  the components' own tests, not by a rule over the repository.

## Known violations

These predate the rules above. Do not copy or extend them; remove each
entry in the change that fixes it. `TestGuardsAreNamed` fails on a guard
this file names that does not exist, and on a guard in
`internal/architecture` this file does not name.

- Functions over 80 lines: [long-functions.txt](internal/architecture/long-functions.txt).
- Logging: `internal/logging` and its guard do not exist yet. `log.Printf` in
  `internal/apps/doc/web`, discarded cache-save errors in `internal/doc` and
  `internal/apps/doc/web`, and ignored `desktop.Open` errors in the GPX and
  Doc workspaces predate the rule.
