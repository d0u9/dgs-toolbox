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

## Project and scope

- Go, Cobra, Bubble Tea; Bubbles and Lip Gloss when useful. `dgs` is the only
  installed executable: copying it must suffice. Embed runtime assets and native
  integrations; no required or optional helper executable or script on `PATH`.
  Native APIs use platform/cgo build tags and clear unsupported fallbacks.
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
- Before writing a helper, a loop or a type, look up what you need in
  [docs/architecture.md](docs/architecture.md), the table of who owns what,
  and use its owner. When a second caller needs something with no row, add
  the row and its owner in the same change before writing the code.
  `TestOwnershipTable` in `internal/architecture` fails on an owner that no
  longer exists.
- Reuse algorithms before adding them. Domain packages take plain values and
  import no TUI, HTTP, configuration or app code. Keep one concern per package,
  parameters as arguments with documented named defaults, and constructed-input
  tests beside the algorithm. Apps/handlers compose results; browser code only
  computes interaction geometry.
- `TestImportBoundaries` in `internal/architecture` guards imports of the TUI,
  configuration and app packages and restricts direct imports of `internal/tui`.
  App declarations in `internal/app` may use configuration types. The
  configuration loader cannot depend on app or domain definitions. App
  subpackages are domain packages unless named in
  [app-layer-subpackages.txt](internal/architecture/app-layer-subpackages.txt).

## Documentation and validation

- Update design docs only for confirmed decisions; leave undecided parts open.
- Setting changes must update both the relevant [configuration reference](docs/configuration/)
  and its [index](docs/configuration/index.md), including names, meanings and
  defaults. Update affected [examples](examples/); their load test must pass.
- Keep registered Actions and descriptions current in
  [Cred Actions](docs/apps/cred/actions.md) and
  [Capture Actions](docs/apps/capture/actions.md); catalogue tests check coverage.
- Run checks relevant to the change. Use `go test ./...` for repository-wide Go
  validation; timeline changes also use `make test-timeline` for native,
  WebAssembly and bundled plugin parity. Do not install or deploy just to test.

## Known violations

- Existing direct TUI importers and long functions are recorded in
  [tui-imports.txt](internal/architecture/tui-imports.txt) and
  [long-functions.txt](internal/architecture/long-functions.txt).
  Remove entries as their violations are fixed.
