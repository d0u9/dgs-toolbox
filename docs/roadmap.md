# dgs roadmap

Open and deferred work across the applications. Product designs and completed
milestones are linked from the relevant sections. A deferred item needs a
decision before implementation. A parked item records the condition for
resuming work. [Vault credential delivery](apps/cred/vault-credential-delivery-plan.md)
has its own implementation plan.

## Credentials

- **E4 — Recipients across files.** Remove a host from, or replace it in, every
  file whose record lists it, from the keys page: list the files first, then
  re-encrypt each with `seal.Reseal`, reporting those that fail.
- **Publishing without hard links**, for a vault on exFAT or a network share: see
  [`vault.md`](apps/cred/vault.md#limitations).
- **Recipient trust confirmation.** Only the owner writes the recipient folder,
  so for now every recipient in it is trusted. If that changes, a key that is
  new, replaced or renamed should be confirmed on this machine before it can be
  encrypted for, in the manner of SSH's `known_hosts`. Decryption is unaffected
  because it uses only local identities.
- **More key metadata** — kind (SSH user or host key), status (active or
  retired), history. Added when something needs them.
- **Post-quantum age keys** (`age1pq1…`). Not used. age will not mix them with
  other recipients in one file, so supporting them would shape how recipients
  are chosen.
- **Age plugin identities** — YubiKey, Secure Enclave, TPM. Would have to be
  compiled into `dgs` rather than run as plugins.

## Capture

- **Archiving a Capture from a Recipe.** The Archive session ships — see
  [`archive.md`](apps/capture/archive.md) — and moves organized Captures out of the root by
  hand. `capture.archive` remains absent from the Actions on purpose, so no
  Recipe can quietly retire a Capture as a side effect of organizing it; an
  Action for it would need to answer what happens to a Capture a later pass
  wants to organize again.

- **`datetime` and `multi_select` input controls.** `FIELDS` renders `text`
  inline and `multiline` in an overlay; the other two input types have no
  control yet, so a requirement carrying one can be seen but not filled. The
  Recipes that need them — Reminder and Calendar — therefore stay blocked
  unless a workflow file sources the field; Reminder Here needs neither and
  runs. They were built anyway, to keep the organizer model honest
  against Actions whose requirements differ from Obsidian's, and are excluded
  from the first pass on purpose.
- **The remaining Action implementations.** The Obsidian and reminder Actions
  write; `apple.notes.create` and `apple.calendar.create` declare and refuse.
  They need their APIs and the input controls their fields ask for.
- **A note per place.** `obsidian.timeline.locations` records places as one running
  timeline, which is what the vault it was written for keeps. A note per place —
  the earlier `obsidian.location.upsert` — is a different thing, deferred for
  want of a need rather than of a design. Writing a note that may already exist and may have been edited by hand
  is a different problem from appending to one: it means deciding what counts as
  the same place when the name is typed by hand, whether a second visit's
  coordinates replace the first's, and how to change one frontmatter key while
  leaving every other key — and the meta-bind controls among them — exactly as
  they were.

  The cheaper design to reach for first, if the need appears: write
  `[[Place Name]]` into the daily entry and create no note at all. Obsidian
  shows it as a link waiting to be filled, its backlinks already list every day
  the place was visited, and a note gets created — with the reader's own
  template — only if they ever want to write something there. That answers every
  question above by not asking it.
- **Per-Recipe Action parameters.** A Recipe names its Actions but cannot
  configure them, so every Recipe writing a daily note writes to the same place.
  Recipe files already spell Actions as objects (`- id: …`) so a `with:` can be
  added without rewriting them, and the Action definitions would need to declare
  what they accept.
- **Additional Action report formats and generated reference.** `--actions`
  prints the registry in text. A test checks that the hand-written
  [Action reference](apps/capture/actions.md) names every Action. Markdown, JSON and HTML
  reports and generating the reference from the registry remain deferred.
- **Configuration migration.** Config decoding is strict, so removing a field
  breaks every existing config file with an `unknown field` error that does not
  say what to delete. Removing `capture.route.destinations` broke exactly this
  way. Either downgrade unknown fields to a warning or recognise and ignore
  fields known to be retired.

## Configuration

Possible follow-ups to [node migration](apps/conf/migration.md).

- Moving a subset of instances between two nodes that both remain active.
- An owned DNS record inventory with authoritative readback.
- Explicit retirement of old secret paths after a verified cutover. Apply
  retains the old paths for rollback.

## Geo

- **GPX segmentation.** Detect days using overnight rests in the track's local
  time zone, derive default names from segment endpoints, and offer a destination
  folder picker in the TUI. The proposed overnight rule uses a configurable
  night window (original default 00:00–06:00) and minimum rest (original default
  three hours). A day continues past midnight when no qualifying rest occurs.
  Existing manual segmentation is described in the [GPX design](apps/geo/gpx.md#segments).
- **GPX editing and route planning.** Shifting the clock of a source, drawing
  existing tracks faintly as references, estimating route times from speed,
  and deriving elevation from a digital elevation model remain deferred.
  Map matching, 3D flyover and additional source formats such as FIT are
  later options.
- **Device location is parked.** Resume after finding and verifying a macOS
  authorization flow compatible with the single-executable installation, or
  after an explicit decision to change that contract.
  [Investigation](apps/geo/location-status.md#保留的约束与未决事项).

## Photo

### Import decisions

The core Processing engine is implemented. The following decisions must be settled before adding the corresponding conflict handling and recovery enhancements:

- How Replace publishes atomically when a final destination already exists and how the previous file remains recoverable.
- Whether to add a faster, weaker metadata-only mode; the implemented incremental
  mode requires size and SHA-256 agreement for an existing-copy claim.
- How to identify a Source file reliably when SD-card timestamps are coarse or unreliable.

### Import interface

- Review layout and file grouping.
- Duplicate and conflict presentation.
- Result-stage retry controls beyond starting a fresh import.
- Partial-success, empty, warning, and error variants of Result.
- Narrow-terminal layout beyond shared shrinking behavior.

### Encode

Additional output formats, RAW decoding, cropping, filters, target byte
budgets, saved presets and HEIC GPS export are not part of this first version.

## Doc

### Deferred projects

- **Convergence** — types that inherit, conditions as one `if` expression, a
  rule's paths nesting: built, and in [`index.md`](apps/doc/index.md). What is left is
  the one-off migration of the real tree. [`convergence.md`](apps/doc/convergence.md)
  keeps the reasoning.

- **Accounts on a server** — not decided. The same web pages served to several
  people, each seeing and editing only part of the Items.
  - Sign-in with accounts in a YAML file, password hashes only; HTTPS.
  - Access is per Item, not per folder: a generated tree is a view, and one
    Item appears in several. What a person sees is the tree built from the
    Items they may read.
  - An `acl` field on `record`, inherited by every type, holds groups, not
    people. A Template's `defaults` fills it when a PDF is added. Only an
    owner or an admin may change it.
  - `users.yaml` holds groups and a `policy` of `if` expressions per group,
    for access without touching sidecars.
  - Readers are the owner, the members of the groups in `acl`, and the
    groups a policy matches. Grants only add; there is no deny. Write access
    comes from policy only.
  - Every endpoint filters: search, Browse, an Item, its PDF, `/api/values`,
    `about` links (a link to an unreadable Item shows no content), export,
    Outlines, Snapshots. Templates and Rules are admin only.
  - Concurrent writers need a lock or a version check per sidecar; history
    events record who made them.
  - Shipped as the same `dgs` binary in a Docker image, run as a server mode
    of `dgs doc`, not as a second program.
  - Groundwork worth doing before: every Item read goes through one function;
    history events carry an `actor`; `internal/doc/expr` knows nothing of
    rules.

- **Integrity follow-ups.** [Doc Verify](apps/doc/index.md#verify) already checks PDFs,
  sidecars, digests and rules. The following notes record the original
  proposals for wider recovery, backup and verification scheduling.
  - An operation touching several files (a move on a changed date, a merge)
    writes each file as a temporary, reads it back, then renames it, as Photo
    Import does. Steps are ordered new before old and are idempotent, so an
    interrupted run leaves at worst an extra file, which `verify` reports and
    a rerun finishes.
  - `verify --deep` hashes every PDF again to catch bit rot. A server runs
    `verify` daily and `--deep` weekly, and reports what it finds.
  - A deleted or damaged PDF comes back only from a backup (NAS snapshots, an
    off-site copy); `verify` finds it, and its digest checks the restore.

### Additional design work

- Convert existing Outlines and rules. The one-off migration of the real tree
  belongs to the operator.
- For recorded paths, decide whether a missing required path field blocks
  import or uses a defined fallback. Defer field-derived storage and attachment
  edits and merge until their contracts are settled.
  [Storage layouts](apps/doc/layout.md).
- A cloned sub-tree needs to retain its base state for a three-way merge.
  [Current merge workflow](apps/doc/index.md#repositories-and-merging).

### Volumes

Not planned now; a long-term option.

A tree may register further volumes, known by their volume UUID rather than
their mount path. A file on a registered volume counts as inside the tree and
stays where it is; its sidecar path names the volume.

```yaml
# _dgs/tree.yaml
layout: in-place
volumes:
  media: { id: <volume-uuid> }
```

```yaml
# a sidecar's file
path: media:videos/2024/birthday.mov
```

While a volume is not mounted, its Items still show with their fields and
cached thumbnails, marked offline; show in Finder is disabled; a check
reports the volume offline and how many files it skipped, not missing files;
an export skips them and lists them. Once mounted again, under whatever
mount name, it is found by its UUID.

## File Explorer

The Explorer does not currently provide recursive fuzzy search, zoxide integration, multi-selection, file previews, bookmarks, or recent locations. Do not add these without a confirmed design change.
