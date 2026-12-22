# Doc Design

## Scope

`dgs doc` keeps important personal documents: passports, driver licences,
identity cards, insurance policies, certificates, payslips, utility bills, rent
receipts, bank statements, tax papers.

### Several trees

One `dgs doc` can keep more than one tree — papers, and books — each a tree of
its own, in its own folder, with its own Templates, Outlines and Cases. Only PDFs
are kept, in every tree. `doc.trees` names them; the page switches from a menu
in its top bar, and the tree is in the page's address (`?tree=books`), so two
tabs can hold two trees and a reload keeps its tree. `verify` and `export` take
`--tree <name>`. Nothing crosses between trees: an Item, an Outline and a Case
belong to one, and a folder an Outline is exported to may not lie inside any
tree.

Going to another page and coming Back returns a page as it was left, not to
its start: the PDF or file picked in a tree, Browse's and Log's search and
filters and the revision picked, Import's file, Merge's folder and the
choices made in it, and how far each list was scrolled. They are kept in the
browser's history entry for the page, beside what its address already holds.

It uses a TUI plus a local web page served by the same
process, where the interaction lives. Read [`../../tui.md`](../../tui.md) and
[`../../web.md`](../../web.md) before changing either. Open decisions are recorded in
[Doc backlog](../../roadmap.md#doc).

The questions the page asks while a form is filled in are answered from a
local cache of the tree, kept as [`cache.md`](cache.md) says.

## Pages

Separate pages, linked from the top bar:

| Page | What it is for |
| --- | --- |
| Browse `/browse/` | The Items as cards or a table, filtered; preview, edit fields, revisions and HEAD, delete and attach or replace a PDF on a selected revision. |
| Explore `/explore/` | An Outline's result: its PDFs in their tree, its Snapshots as folders, each folder counting the PDFs beneath it; picking a folder lists it, a PDF opens beside it; exporting the tree. |
| Templates `/templates/` | Each type's Template file, edited as written, listed as the tree of what extends what; new and delete. |
| Values `/values/` | Every value a field or the tags hold across the Items, with how many hold each; values written more than one way sit together, and ticked values are rewritten as one. |
| Rules `/rules/` | Making a rule: its folders and the PDFs each takes, with the tree it makes redrawn as it changes. |
| Snapshots `/snapshots/` | Taking a Snapshot from a rule, or beginning one empty, and editing its PDFs by hand. |
| Outlines `/outlines/` | Making an Outline from rules and Snapshots, each Snapshot at a folder given, with its tree redrawn as they change. Export to… writes a saved Outline into a folder chosen then, as Save As does; the Outline's file no longer has its folder set here. |
| Cases `/cases/` | A matter being dealt with and the Items it has needed; its export; archiving it. |
| Merge `/merge/` | Bringing a sub-tree or an export back in (M7). |
| Import `/import/` | Taking PDFs in. |
| Log `/log/` | What was done to the tree's Items, newest first, filtered. Last in the bar. |

### Issuer suggestions

Every text `issuer` field offers an editable list of previously saved issuers.
The scope is **current tree + document type + country**: both type and country
must match. Issuers from another type or country are not useful candidates,
even when their names happen to match. The owner is not part of the scope: one authority
issues a type to everyone in its region, so another owner's issuer is a
candidate too. This applies to every Template with a
text `issuer` field, not just visas; no Template change is needed.

- Import (including creation without a PDF), field editing and change-type
  forms use the same control. Changing the selected Template or country updates
  the candidates. Change-type forms use the target type; an old revision uses
  its own type and country.
- Country names and codes are normalized for matching: `AU`, `AUS` and
  `澳大利亚` identify the same country. The form uses the entered country, or
  the Template's country default when applicable. Without a recognized country,
  there are no candidates; it never falls back to a cross-country list.
- Choose a saved name or type a new one. Saving the Item makes that name
  available in the same type-and-country scope next time. Suggestions are
  optional, not validation constraints. Updating candidates does not replace
  an issuer already entered.
- Candidates come from Item sidecars, including retired Items and retained
  revisions. A revision's own type and country determine where its issuer is
  suggested; a later change of type or country must not relabel that history.
  Values are sorted and deduplicated after trimming surrounding whitespace;
  empty values are omitted.

There is no separate issuer catalogue, database or browser-only history.
Deleting all saved occurrences removes a name from the candidates. This keeps
the list reproducible from the tree, including after moving it to another
machine, and avoids a second source of metadata truth.

### Browse

Browse opens on the Items as cards or as a table,
chosen with two icon buttons, Cards (a grid of squares) and List (bulleted lines). In the list, each column is as wide
as its header's right edge is dragged, remembered per column, and a click on
a header sorts by that column, again to turn the order round; Sort offers
every field the Items in view hold, tags and revisions, and an arrow beside
it turns the order round. The thumbnail, the star and Item, the card's name
without its type, are always shown. The other columns are chosen from the
header's menu, opened by a right click on the header or its +, with the
shared list table, and dragged into any order; the choice, order and widths
are remembered in the browser. They are Type, any field the Items hold,
grouped under Fields, Tags, Expiry, Added and Rev., the revisions. At first
the list shows Type, Owner, Country, Tags, Expiry, Added and Rev. Tags are
drawn as the shared tag pills, on one line cut at the column's edge. A field's description is its header's tooltip. Each card or row shows the first page of HEAD, the fields that tell the document apart
(owner, country), the type, and where its expiry stands.

Along the top, in one row whatever is chosen, are search (fields, tags and
the text on the page; a field linking to another Item matches by that Item's
name too, so a plate finds every document about the car), the filter steps,
a **+ Filter** chip, **Owner**, **Country**, **Type**, **Issuer** and **About** chips that open
the dialog at that field's values, a **★ Frequent** chip that shows only the frequent
Items, the count, and the layout and sort. Filtering is walked into one step
after another, as Values lists a field's values: + Filter opens a large dialog over the
page, the steps so far and how many Items they leave at its top, and two
tables of the shared list table: the keys on the left — the order
suggested, how many of the Items left hold each, how many values — and the
picked key's values on the right — how many Items hold each, their share,
and the types holding it. A click on a column sorts by it. Each table has a
box over it; the keys' box finds a key by its name or by a value it holds,
and shows those values. Esc, × or a click outside closes it. The keys are
type, kind, expiry, Use (in use or retired), tags and every field the Items
left hold; a key every one of them holds the same value of is left out. The
suggested order puts keys most Items hold first, the finer before the
coarser, and a key that groups nothing — nearly every value held by one
Item, as a number or an amount — last. A linked field's values are named by
the Item linked; a date or month is chosen by year. Choosing a value adds a
step, drawn as a tag bubble after the others, `about 浙A00000 › Type other`:
a linked Item by the last part of its name, the whole on hover. The next
step offers only what the Items left hold. Clicking a bubble goes back to that
step: the steps after it are taken away and its key is offered again. Its ×
takes only that step away. Bubbles that do not fit scroll sideways; the row
never wraps. The steps are kept when the page is left and come Back. The
Items sort by date added, expiry, name or type; in the default date-added
order frequent Items come first and retired ones last; any other sort is by its
column alone. The layout, sort, order and the Frequent chip
are remembered in the browser. A thumbnail too tall or wide for its card shows
its middle. A card's name wraps to a second line before it is cut short.
Picking one opens a detail panel beside the cards. At its top,
fixed while the rest scrolls, is the picked revision one page at a time (‹ ›
turn it), as tall as the reader drags it. Below scroll its sections in four named groups: Details (fields, tags,
notes), Revisions and history, Related (Cases, sharing, similar Items),
and Retire or delete, with delete apart at the foot. Beside the page
buttons, Attach PDF… adds a PDF to a revision without one and Replace PDF…
saves another PDF as a new revision of one that has it. The panel is
as wide as the reader drags it, never narrower than 320px. Double-clicking a
card, or the picture, opens the revision in place of the cards, the panel
still beside it with every section and Replace PDF…, only without its picture and page buttons. Opening it is a step in the browser's
history: the browser's Back, Esc or ← Back return to the cards; Esc again,
or ×, closes the panel.
Browser viewer, beside the title here and at the foot of the preview on
every other page that shows a PDF (Import among them), shows it in the browser's own viewer
instead of the pages dgs draws from each page's embedded image, to tell a
PDF dgs draws wrongly — a layered scan whose text is a masked second image —
from one that is itself wrong. The choice is kept in that browser and holds
on every such page.

### Frequent

A few Items are opened far more often than the rest. The star on a card or
row, or the Frequent button in the detail panel, marks an Item frequent or
unmarks it. It is kept in the sidecar as `frequent: true`, so it travels with
the tree and a merge carries it in; marking and unmarking are history events.
"Frequent" rather than "favourite" or "highlight": it says why the Item is
first, and a highlight is something done to a PDF's text.

### Retired

Some documents stop being used without expiring: a staff card or a local
residence card once the owner has left the organisation or the place. Retire,
in the detail panel, sets such an Item aside, with an optional reason ("left
the company"). It is kept in the sidecar as `retired: true` and
`retired_reason`, and retiring, changing the reason and putting it back in use
are history events. Browse still shows a retired Item, faded, in grey, with a
"retired" badge whose hover gives the reason, and after every Item in use,
whatever the sort. The Use filter shows only Items in use or only retired
ones. Outlines and exports are not affected. A merge retires a matched Item the
Source has retired.

"Retired" rather than "expired", which is about a date, or "archived", which
Cases already use.

### Shared

A letter addressed to two people belongs to both, but an Item has one
owner: the owner field is one value everywhere, in a distinguishing key, a
layout's `{owner}` and a rule's `if`. So the letter is imported once, as the
owner's (the person named first), and shared with the other: Shared with, in
the detail panel, lists the people it is shared with, from the owner field's
options, or Import's Shared with for a new Item. It is kept in the sidecar as `shared_with`, sorted, never naming the
owner, and changing it is a history event. A merge adds the Source's people
to the matched Item's.

On Browse, filtering by owner shows an Item shared with that person too,
marked "shared by" its owner. An Outline is not changed by sharing: a folder
with `if: owner == emma` does not take an Item shared with Emma.

"Shared" rather than several owners: a second owner would make every key,
path and `if` that reads `owner` take a list, and a PDF would have more
than one place in an export.

### Visa replacement: separate Items, explicit relationship

Each visa grant is a separate record: it has its own grant number, dates and
supporting letter. A later grant does not become a revision of the earlier
grant. Revisions describe changes to the same record, such as corrected
fields or an attached scan; replacement describes a relationship between two
records. Keeping both Items preserves their documents and any Cases that
already refer to them.

The same owner and country are not enough to infer replacement. The owner
may need to keep multiple visas in use, so importing a visa never retires
another automatically. **Replaces** is an explicit, optional choice,
defaulting to none, on both PDF imports and creation without a PDF. The
detail panel also lets the reader apply the relationship after both Items
already exist. An in-place tree offers it for every type, an Item replacing
one of its own type; another tree only for `visa`.

Candidates are in-use Items of the same type that share the fields the
Template's `replaces` names:

```yaml
type: visa
replaces: [owner, country]
```

Each named field must be given on both and equal; a country field compares
countries however written (AU, 澳大利亚). A Template without `replaces`
uses `[owner]`, so a licence can replace one from another country. A child adds fields to its parent's `replaces`, never drops one.

For example, when visa B replaces visa A:

- B remains a separate Item in use; A is retired and shown with a
  **superseded** badge. Other visas stay as they were.
- A's detail panel, in **Retire**, shows **Superseded by: B**, linking to B.
- B's detail panel shows **Replaces: A**, linking back to A. The old record
  must explain why it was set aside, without requiring the reader to find
  the new record first.
- **Undo replacement** removes the relationship and restores A to use. It
  does not delete B or change either Item's snapshots, PDFs or Case entries.
  Replacement and undo are recorded in history.

Replacement is usage metadata, not an expiry date or a content revision.
It therefore reuses retirement's filtering and ordering without rewriting
`expires` or changing a revision ID. This also distinguishes an intentional
replacement from an ordinary retirement with a free-text reason.

The predecessor stores `superseded_by` (the successor's Item ID) together
with `retired: true` in one sidecar write. The reverse link is derived from
that field rather than stored a second time: there is only one relationship
to update or undo. Saving a new Item succeeds before its predecessor is
changed. If linking then fails, the UI reports that the new visa was saved
but replacement failed; the relationship can be applied from details.

A successor can replace only one predecessor. Self-links, already-retired
predecessors and retired successors are refused. A normal retirement edit
cannot bypass an active replacement; use **Undo replacement** first. A
missing related Item is shown by ID, for example in a partial exported tree.
Merge remaps successor IDs when source Items match different destination
IDs and refuses conflicting replacement targets.

### Values

The Values page lists, for one field picked on its left, every value the
Items' current fields hold, with the number of Items holding each; `tags`
counts an Item's tags and its revisions'. Values equal once case, spaces and
punctuation are dropped sit together, marked ≈, and a filter keeps only
those. Ticking values and writing one value for them rewrites each Item that
holds them through `POST /api/fields` (tags through
`POST /api/items/meta`), so each Item's history records the change. Earlier
revisions' fields are not rewritten. A Template refusing the new value
leaves that Item as it was and says so.

### Log

The Log page lists every history event of every Item in the tree, newest
first, as the server orders them (`tree.Log`). It filters by action, type,
Item, text, and frequent Items; picking an entry opens its Item on Browse.
An Item's own History on Browse is the same list for that one Item, and links
to the Log filtered to it.

Expiry is the end of HEAD's `date` when it is a span, read by the server
(`internal/doc/expiry`): **expired** after that day, **expires soon** within
[`doc.expiring_within_days`](../../configuration/doc.md) days (90 by default), **valid**, **no end date** for a span
left open at its end, and nothing for a one-day date or none. A Template
whose `date` is the issue day keeps the expiry in its own `expires` field
instead; when that has a value it is read in place of `date`'s end.

### Deleting

Nothing in a tree is erased. Deleting an Item on Browse, after the owner
confirms, moves its folder — sidecar and every revision's PDF — to
`trash/<item-id>-<time>/`. Deleting a Template moves its file to
`trash/templates/<type>-<time>.yaml`, and is refused while any Item has its
type. A revision's context menu offers Make HEAD and Delete revision. Deleting
a revision moves its PDF to `trash/<item-id>-<digest>-<time>.pdf`; when it was
HEAD, the latest remaining revision becomes HEAD. The final revision is
removed by deleting the Item. Something deleted by mistake is moved back by hand.

### Templates

The Templates page edits a Template's file as text and saves it exactly as
written, comments included, after it parses and validates. A type Items use
cannot be renamed and its kind cannot change, since every sidecar names both;
its fields can. Renaming an unused Template moves the old file to the trash.
The list is a file tree of what extends what: a type others extend is a
folder, opened by picking its row, and one none extends is a file; each row
shows its Item count, or `abstract`. A type's description and what it
extends show beside its name above the text, and on its row's hover.
Duplicate starts a new, unsaved Template from the one shown, under the type
`<type>_copy` (`_copy2`, … when taken); it is written only on Save.

The file is edited in the shared code editor: line numbers, YAML colours and
folding. An unsaved edit is marked, Ctrl/Cmd+S saves, and leaving the Template
asks first. Beside it a panel says what a Template can say. Deleting is in the
same panel, apart from Save, and waits until the Template's type is typed out;
a Template Items use cannot be deleted.

### Import

1. **Open folder…** opens the shared file dialog in folder mode, at the folder
   opened last time.
2. The page shows that folder's PDFs as a tree, subfolders included and kept
   as folders rather than flattened. Folders with no PDF in them are left out.
   PDFs already in the tree are marked.
3. Picking a PDF previews it; the form beside it takes a Template and its
   fields. The Templates are a list, one line each with the type and its
   description, the suggested one marked; past six a filter narrows it, and
   selection stays within its results. With no match, import is disabled.
   Into shows existing Items of that type as cards, alongside New item;
   choosing an existing Item asks only for its revision fields, while New item
   asks for the distinguishing fields. After
   an import the next PDF not yet imported is picked.
4. The opened folder is only read. The server serves and imports only PDFs
   under it.

### Preview

A scanned PDF is shown as pictures of its pages, drawn from each page's own
embedded scan, 1600 px on the long side, loaded as they
scroll into view. The browser's PDF viewer redraws a full-resolution scan on
every scroll and stutters. A page that is not a scan — one made on a
computer — is drawn instead, by PDFKit compiled in on macOS
(`internal/doc/pdfpage`), and never read for text, so every preview,
thumbnail and page shows its content, a filled form's fields included. Each
picture is kept in `cache.dir` by the PDF's SHA-256, page and size, so a page
is drawn once per machine;
deleting the cache costs a redraw. Only where drawing is not compiled in — not
macOS, or no cgo — is such a PDF shown in the browser's viewer.

Beside the pages is a strip of thumbnails, the page in view marked; one
clicked is scrolled to. With no saved zoom choice, a PDF opens fit to page.
The pages zoom — the bar's buttons (fit width, fit
page, in, out, 100%), Ctrl or ⌘ with the wheel or a trackpad pinch, and
`+` `−` `0` — about the pointer, and the zoom is kept for the next PDF. A page
zoomed past its picture's size is drawn again from the scan at up to 3600 px.
Dragging a page pans it; a drag that starts on text selects the text.

### Text and suggestions

The PDF's text is laid over the pictures of its pages, each line where it was
read, invisible until it is hovered or selected, so it is copied straight off
the page. It is the PDF's own text layer when it has one, else recognised from
the rendered page. There is no separate text panel: most PDFs are never
copied from. Recognition is PDFKit and
the Vision framework on macOS at its accurate level, compiled in through cgo;
elsewhere, and without cgo, the page says it is unavailable. The first four
pages are read.

Recognising a page takes about a second, so pages are read through a queue:

- page by page, two at once, and each is shown as soon as it is read;
- the page being looked at first, then the rest of its PDF, ahead of anything
  read in advance;
- while a PDF is looked at on Import, the next three not yet in the tree are
  read in advance;
- every page read is kept in the local cache (`doc.cache.dir`) by the PDF's
  SHA-256, so it is read once per machine, and a PDF met again in another
  folder or tree is not read again.

On import, each empty field whose Template `pattern` matches the text is filled
and marked as a suggestion; hovering or focusing it outlines the line on the
page it was read from. A field the reader typed in is never replaced, and
nothing is kept until the reader imports. Searching Items by their text, from
the same cache, comes later.

Loose PDFs inside the tree are allowed; they are imported by opening the
tree's own folder. Images are imported as PDFs ([Image import](#image-import)).

## The three layers

```text
Stored object  →  Item  →  Outline
```

- **Stored object** — the bytes of one PDF, identified by its SHA-256.
- **Item** — what the owner says the document is.
- **Outline** — a tree of PDFs made by rules. Each rule draws folders and
  says which Items, and which of their revisions, each takes. It is browsed as it is, and exported into a folder:
  `dgs doc` writes only to the folder; getting it into iCloud Drive, Google
  Drive or a NAS is a sync the owner does by hand.

The repository's own layout carries none of an Outline's meaning. One
Outline can hold a rule for identity documents and another for bills, each
with its own path, while a second Outline lays out the same identity
documents another way. The repository does not change.

## Items

Every document is an Item with a stable, globally unique ID (UUIDv7 or ULID),
separate from the SHA-256 of its file: the ID is logical identity, the digest
is content identity. There are two kinds.

### Documents: revisions and HEAD

A document is one thing that is reissued over time: a driver licence is
renewed, and the new card is a new **revision** of the same Item. Each revision
keeps its own fields and may have one PDF; front and back are scanned into
that one PDF, never as two files.

Each document has a **HEAD** that points at one revision, like git's HEAD.
Adding a revision moves HEAD to it. HEAD can be moved back by hand, for a
later import that turns out to be a rescan of an older card. What is current is
HEAD, not the highest revision number and not a computation over dates.

Browse links to a Change type page. It maps the current revision into a
Template of the same kind and saves a new snapshot. Previous snapshots keep
their original type and fields. The Item ID, notes and tags remain.

### Records

A record is one independent historical paper: a payslip, a bill, a statement.
It does not accept another paper as a renewal, so it has one revision for
good. Editing its details or adding its scan is an edit of that revision: a
new snapshot of the same paper, with HEAD identifying the current snapshot,
just as for a document.

### Revisions and their snapshots

A **revision** is one paper: the card issued in 2020, the card issued when
it was renewed in 2025. A **snapshot** is an immutable record of everything
known about one revision at one time: all Template field values, the type,
and the optional PDF; a snapshot that does not begin a revision is a
**correction**. A revision is the run of snapshots made of the same
paper; its current snapshot is its newest. A typo corrected, a date
narrowed, a type changed, a scan attached or a better scan put in its place
is the same paper known better, so it is a new snapshot of the same
revision, never a new revision.

A new revision is the owner's call, never dgs's guess. Only the owner says a
paper is a new one — a renewal, a reissue, a replacement card — by ticking
**New revision** when the snapshot is saved: on Import when a PDF is added
to an Item, and on Browse when fields are edited or a PDF is attached or
replaced. It is unticked every time, so whatever is saved without it is a
correction of the revision being edited, whatever changed. A record never
offers it.

A snapshot already saved can be put right on Browse:

- **Make new revision** on a snapshot that corrected a revision begins a
  revision with it; the snapshots made from it afterwards move with it.
- **Make correction** on the first snapshot of a revision makes its
  revision part of the one before, as if it had been saved as a correction.

Neither changes a snapshot's content or ID, nor moves HEAD; each is a
history event, and undoing one is doing the other.

Each snapshot names the revision it belongs to by the ID of that revision's
first snapshot, its `paper`. The first snapshot of a revision names itself.
The `paper` is not part of the snapshot ID (below), so two revisions may
hold snapshots with the same content and still be told apart, and the
revisions an Item has stay in the order they began.

Editing fields, changing type, attaching a PDF or replacing a PDF creates a
new snapshot of the revision being edited and moves HEAD to it. Editing an
older revision's snapshot makes a snapshot of that older revision; other
snapshots remain intact, and HEAD moves to it as before. Saving unchanged
content does nothing. Returning to content the same revision already kept
reuses that snapshot and moves HEAD instead of storing a duplicate; that
snapshot keeps its revision tags, and tags given with it are added.

What a revision is, rather than a snapshot, shows wherever papers are
counted:

- Browse lists an Item's revisions, numbered from 1 in the order they
  began, each with its current snapshot's fields and PDF. A revision's
  corrections are its history, opened under it; one may be picked to
  read it or to make HEAD again.
- In a rule's `defaults`, `revision: head` takes the snapshot HEAD names;
  `revision: all` takes every revision's current snapshot — each paper
  once, as last known — never the earlier snapshots of one paper.
- The layout key `revision` is the revision's number, counting from 1 in
  the order revisions began, so a corrected card keeps its number.
- `per_revision` fields are asked for when **New revision** is ticked, and
  are the fields that may differ from one revision to the next.
- A Case entry and an export manifest keep the snapshot they name, so what
  was handed over is still exactly what it was.


Import asks for both kinds of tags: the Item's, and the revision's own. An
imported Item's first revision starts with the Item's tags, since at first
the Item is that one revision, and the revision tags given are added to
them. A later revision gets only the tags given for it.

The revision ID is SHA-256 of a versioned, canonical JSON payload containing
the type, nonempty fields (keys sorted), and the PDF's SHA-256 or an empty
string. The PDF digest identifies only the attachment. Notes, tags, filenames
and timestamps do not affect the snapshot ID. Metadata edits do not create
revisions. One PDF may be shared by several snapshots with different fields.

Each snapshot holds its own type and field values, so a later edit changes no
earlier one and references to it stay valid. A sidecar is refused when a
revision lacks its id, type or paper, or when it has revisions and no head.
Case snapshots keep referencing the exact old version, including its lack of
an attachment. They do not silently follow a later scan. Revisions are
numbered in the order they began, a correction under the one it corrects; the
hash is the identity.

### Details before a scan

Import's **New without PDF** creates the first snapshot from a Template.
Browse shows **No PDF**; fields and expiry work normally. Import also supports
recording a replacement card without a scan.

Only the selected Item on Browse offers **Attach PDF in a new revision** or
**Replace PDF in a new revision**. These copy the chosen snapshot's field
values into a new snapshot with the selected attachment. The earlier snapshot
is kept. PDFs are independently read back before publication. A PDF already
kept by another Item is refused; an existing blob in this Item is verified
before reuse.

Verify checks hashed snapshots against their stored content. It skips
intentional missing attachments but still reports a missing or
changed PDF when a digest is recorded. Outlines and exports skip snapshots
without attachments; a HEAD without a PDF does not fall back to an older scan.
OCR and similarity reading skip these snapshots. Export manifests retain
each snapshot ID and its own field values even when snapshots share a PDF.

Tree merge carries the snapshots and their attachment blobs. A shared snapshot
reference with conflicting content is refused rather than overwritten. A
replacement link to an Item in neither tree is refused rather than dropped.
Deleting any snapshot saves the original sidecar in trash. Its PDF moves
to trash only when no remaining snapshot uses it; shared PDFs remain.

### Telling documents of one type apart

The owner fills in fields that tell an Item apart from others of the same type,
such as `country`: Emma may have a Chinese and an Australian driver licence,
which are two Items. For documents, `owner` + `type` + these fields name one
Item and must be unique; import refuses a second Item with the same ones.

## Templates and Outlines live in the repository

Templates and Outlines describe the documents, so they are kept in the
repository and travel with it when trees are merged. An Outline's folder is
only a default; the folder an export writes to is chosen then.

## Templates

A Template describes one type for import: the fields it fills in by default
and the fields it asks for. Adding a PDF means picking a Template and answering
only what it asks. Nothing is filed automatically: the page may suggest a
Template (see [Suggesting a type](#suggesting-a-type)), and the owner picks.

Every document has a type and an owner. A Template must list `owner` as a
`required` field, for records as for documents; a Template without it is
refused when it is loaded or saved. `country` is optional; where a Template
has it, it is of type `country`.

A field has a `type`, which checks its value and chooses the control the page
shows for it:

- `text` — the default.
- `date` — `YYYY-MM-DD`. A date field with no `pattern` is suggested from any
  date the text holds (see [Dates in the text](#dates-in-the-text)).
- `month` — `YYYY-MM`, entered with a month control. An expiry month remains
  valid through its last day.
- `time` — a time of day and the IANA time zone it was read in, kept as
  `15:30 Asia/Shanghai` or `15:30:05 Asia/Shanghai`. The page enters it with a
  24-hour hour/minute/second numeric inputs and a zone list: the field's `options`, which must be IANA
  zones, else the browser's own zone. Unique city names omit the region in
  the displayed choices; repeated city names retain the full path. Saved values
  always retain the full IANA zone. For a time without a saved zone, country
  China defaults to Shanghai and Australia to Sydney. Changing country updates
  this automatic default until a zone is chosen manually; saved zones stay intact.
  Other countries retain the offered default. A full-width colon is taken as a colon.
- `select` — one of the field's `options`.
- `item` — the ID of another Item, such as a passport's previous passport. The
  page picks it from the Items. A rule's layout may use the linked Item's
  keys (see below); export never copies the linked PDF.
- `revision` — one revision of another Item, written `<item-id>@<revision>`,
  such as the licence a translation was made from: a later renewal does not
  change what was translated. The page picks the Item, then its revision,
  HEAD at first. A rule's layout may use that revision's keys (see below);
  export never copies the linked PDF.

The page finds the linked Item by typing: the box narrows the Items offered
by any of their fields, such as a number or a date, and ↑/↓ and Enter pick
one. A button beside the box opens a table of the same Items, for a list too
long to read in a box: a filter, one button per type, and columns for the
type, the name, the date and the ID's end, suggested Items first and then
the newest. ↑/↓ move the picked row, Enter or a double click takes it, and
Clear empties the field.

An `item` or `revision` field may carry `match`: a field of the linked Item
(or `type`) mapped to a field of this form that it must equal. A
translation's `original` has `match: {type: of, owner: owner}`: once `of`
is `driver_licence`, only that owner's licences are offered, and saving an
original that disagrees is refused. A field left empty narrows nothing. A
value starting with `=` is the value itself: `match: {type: =tenancy}`
offers only tenancies. The key `anchor` matches whether the linked Item's
Template is marked `anchor: true`: `match: {anchor: =true}` offers every
Item documents hang under, whatever its type, so a new kind of anchor needs
no change to the Templates linking to it. The page asks the server which
Items to offer.

An `item` or `revision` field may also carry `within`, which suggests the
linked Item by a date:

```yaml
- key: about
  type: item
  match: {anchor: =true}
  within: {date: period, from: start, to: end}
```

`date` is a date or month field of this form; `from` and `to` are fields of
the linked Item. An Item whose span from `from` to `to` holds the date is
suggested — a month is held when it shares a day with the span, and an
empty `to` leaves the span open. The page marks the suggestion, and fills
the field in with it when the field is empty, only one Item is suggested,
and nobody has picked one. Any Item `match` allows can still be chosen.
`dgs doc link` fills the same in for every Item at once.

This is how documents are grouped by a part of life rather than by their
own fields. An anchor is an Item of a Template marked `anchor: true`,
usually without a PDF: a `tenancy` holds an address and the days lived
there, a vehicle its plate and the days it was owned. Anchors name their
span `start` and `end` and their short name `name`, so one `within` and one
`{about.name}` serve every kind. A document's `about` field links it to
one; a rule places a tenancy's leases, bills and receipts with
`rental/{about.address}/{about.start:compact}-{about.end:compact}/`, and
tells the kinds apart with `about.type`. A document is usually about one
anchor; a date two anchors' spans hold, such as a tenancy's and a car's,
suggests both and leaves the choice. With `multiple: true`, `about` may
link several anchors, as a flight two overlapping trips share: the IDs are
kept joined by `, `, the page offers one finder per Item and `+` for
another, an `each` per anchor places the document under every anchor it
names. `{about.name}` and the other linked keys come, inside the folder an
`each` made for one of those anchors, from that anchor, and elsewhere from
the first.
- `country` — `options` may give a fixed list: the page then picks from
  them as from a select, as cards up to six, with no free input. Without
  `options`, the page suggests countries already used in the tree and any
  other can be typed. A country however it is typed: its ISO code (`cn`, `CHN`), its
  English or Chinese name (`China`, `中国`) or a common alias
  (`中华人民共和国`, `PRC`), any case. It is kept in the field's `format`:
  `zh` (`中国`, the default), `en` (`China`), `alpha2` (`CN`) or `alpha3`
  (`CHN`). A name dgs does not know is refused. Two documents whose country
  is written differently, `AU` in one sidecar and `澳大利亚` in another, are
  the same document. The table is ISO 3166-1, in `internal/doc/country`.

A field may carry `when`, naming other fields of the form and the values
for which it is asked:

```yaml
- key: category
  required: true
  when: {form: [发票, 收据, 小票]}
```

The field is asked for only while every named field holds one of its listed
values; a multiple field holds one when any of its values is listed. The page
hides it otherwise, and saving drops its value and does not require it, so a
receipt's `回执` needs no category. The page shows it just
below the field its `when` names first. A child Template may add `when` to an
inherited field that has none.

A field of a document may be `per_revision: true`: Import asks for it again
when recording a renewal. Every snapshot stores all fields, including the
fields inherited from the preceding snapshot. A renewed card has its own number and expiry
and the old card keeps its own. Import asks for every field; adding a revision
asks only for the per_revision ones, suggested from the new PDF's text. On
the same form, the Item's current tags and notes can be edited and are saved
with the new revision; they belong to the Item, not to an individual revision.
On Browse, picking a revision shows its fields; saving edits creates a new
snapshot of that revision. Everything else — the page's list, a rule's `if` — uses HEAD's. A
layout key is the exported revision's own value, so exporting all revisions
can name the old card and the new one differently. A distinguishing field
names the document, so it cannot be per_revision; it may be optional, and
then empty is a value of its own, so a clean copy and an annotated one are two
documents. A record has one issue,
so its fields cannot be either.

A state a document passes through is a per_revision select. A contract is
first unsigned, then signed by one party, then by both; each copy is a
revision of one document, and HEAD's value is where it stands now:

```yaml
# templates/contract.yaml
type: contract
kind: document
fields:
  - key: signing
    type: select
    options: [未签, 甲方已签, 双方已签]
    per_revision: true
```

A layout's `[-{signing}]` names each copy by its state. `signed`, where a
type has it, stays the date of signing.

A sidecar may also hold `notes`, free text the owner writes. Notes are never a
key and never exported. The Item sidecar also keeps timestamped history events
for imports, field and metadata edits, HEAD changes, type changes, revision
deletion, PDFs actually written by exports, merges, and marking an Item
frequent or not, and retiring it or putting it back in use. Each event
has an operation time. Type changes keep the previous type and fields in the
history event.

### Suggesting a type

After a PDF's first page is read, the page ranks the Templates by how much
that page looks like the first pages of Items already filed under each: word
counts compared by cosine similarity, the best Item of a type standing for it.
A word is a run of letters or digits, lowercased, except digits alone, which
differ between copies of one form; Chinese and Japanese text counts as pairs
of adjacent characters. Only Items whose text has been read, on Import or
Browse, take part. The top Template is preselected, unless the owner already picked one for this
PDF, when its score passes a threshold (named, with a default, in the algorithm's package) and the
type has at least one Item; the owner can always pick another. It learns
nothing and stores nothing: the texts come from the rebuildable text cache.

### Dates in the text

Dates are found in the text in the forms scans carry: `2026-09-25`,
`2026.09.25`, `2026年9月25日`, and `25/09/2026`. A form with day and month in
digits both ways is read in the order `doc.date_order` names (`DMY` by
default). A date field with a `pattern` keeps only a match that is a date, written
`YYYY-MM-DD`; one with none takes the next date in the text that no earlier
date field took. A date the Template lists under `ignore_dates` — a birthday on every
page of a person's documents — is never suggested.

A key added to Items of a type (see [Missing keys](#missing-keys)) is added to
the type's Template, so later imports of that type ask for it.

## Outlines

Browse filters and lists, but has no levels and no order. An Outline puts
PDFs into a tree, the same tree whether it is looked at or exported. Its
tree is made of two kinds of part, alike in standing: rules, which place
the PDFs they pick as the Items are now, and Snapshots, fixed subtrees put
in as folders.

An Outline is one YAML file under `outlines/`, each rule one under `rules/`
and each Snapshot one under `snapshots/`, each named after its `name`,
written by the Outlines, Rules and Snapshots pages and never edited by hand.
Rules and Snapshots belong to the tree, not to one Outline: an Outline names
those it uses, and several Outlines can use one.

```yaml
# outlines/phone.yaml
name: phone
about: read on the phone          # optional
folder: ~/Library/Mobile Documents/com~apple~CloudDocs/Documents   # optional
defaults: {revision: head, valid: today}                           # optional
mount:                            # rules and Snapshots, in order
  - rule: identity
  - rule: rental
    at: 11-Rental                 # the folder it goes in; the top when empty
  - snapshot: visa-2026
    at: emma/visa
    as: 签证                      # optional: the folder's name; the Snapshot's when empty
```

- `folder` is where it is exported unless another is chosen then. A leading
  `~` is the home folder of the machine exporting, so one file usually fits
  every Mac. Without one, a folder is chosen every time.
- A rule's `name` is unique among the rules; a Snapshot or an Outline may
  share it. An export's manifest records the Outline's name against every
  file it wrote.
- Editing a rule changes it in every Outline using it. Renaming one renames
  it in each of them. Removing a rule from an Outline leaves it for the
  others; a rule no Outline uses stays until it is deleted.

### Rules

A rule draws folders and says what each takes. `folders` is a list, in
order; each folder has a `name` and may have folders of its own.

```yaml
# rules/identity.yaml
name: identity
folders:
  - name: '{#}-{owner}'
    each: owner
    order: [alice, bob]
    folders:
      - name: 01-CHN
        if: country == 中国
        take: [id_card, passport, driver_licence]
        file: '{#}-{name}'
        order: [身份证, 护照, 驾驶证]
      - name: 02-AUS
        if: country == 澳大利亚 && !tags in [draft]
        take: [record]
```

- **`take`** — the types the folder takes, each with every type below it.
- **`if`** — a condition that narrows what reaches the folder and those
  below it, in package `expr`'s language: `&&`, `||`, `!` and brackets;
  `key == value`, `key != value`, `key in [a, b]`, `key ~ text` for a value
  holding the text, and `has(key)` for a key that is filled. `!` binds before
  `&&`, and `&&` before `||`. For a key of several values, such as `tags`,
  `==` asks whether any is the value and `!=` whether none is. A value
  matches ignoring case, and a country however it is written. A value with
  a space, or one that is a word of the language, is quoted. Keys are those
  a name reads (below), linked ones such as `about.type` included, and two
  more: `tags`, the Item's and the revision's own, and `status`:
  `superseded` or `retired`, a superseded Item being both. A value matches
  the group its field names it in.
- **`each`** — a folder per value of a key, or per Item of a type with
  the Items linked to it by `about` or `for` inside. One that ends up empty
  is not made.
- **`order`** — with `each`, the order of the folders it makes, by value;
  values not listed come after, sorted. Otherwise the order of the PDFs in
  the folder, by the value of the key after `{#}` in `file`; PDFs whose value
  is not listed come after, in the Items' ID order. A single field name, such
  as `[date]`, sorts the PDFs by that field instead.
- **`start`** — the first `{#}` of the folders `each` makes.
- **`file`** — the name of each PDF, `{#}-{name}` unless given; the file's
  own extension is added. It may hold folders.
- **`defaults`** — `revision` (`head` or `all`), `valid` (`today` or
  `expired`) and `file`, for the folder and those below it.

The deepest folder that takes an Item has it, and an Item is placed once,
by the first folder in order; how rules and mounts share Items, numbers and
validity is in [Outlines](v2.md#outlines).

#### Names

Text in a name is written as it is, and `{key}` as the Item's value. Keys
are the Item's own fields, values derived from them (`year` and `month` from
`date`, its start when it is a span, its end when the span is open at the
start; `.start` and `.end` of any span; a span open at one end is written
as the one day it has), `id`, `type`, `kind`, `revision` (the revision's
number, counting from 1 in the order revisions began) and `ext`.

- `{#}` is the number, from `01`, the folder or PDF has beside the others.
  A name has one at most, before a key.
- `{country:alpha3}` writes a country as `CHN`; `:zh`, `:en` and `:alpha2`
  likewise. A date or month may be `:compact` (`20100101`), `:yyyy`,
  `:yyyymm` or `:fy`, the Australian financial year, named by the year it
  ends: `2023-08-03` is `FY2024`. A value that is no country or date is
  written as it is; any other format is refused.
- `{type:zh}` and `{type:en}` write the type's name from its Template's
  `names`; `{category:en}` a select value's from its field's.
- `{a|b}` writes the first key the Item has.
- `[...]` is optional: written only when the Item has every key in it.
  `[-{degree}]` writes `-本科`, or nothing. A group starting with `/`, at the
  end of a name, adds folders: `license[/{language}]`. Groups do not nest.
- `{original.level}` is a key of the Item that the field `original` links to,
  at the revision it names, or its current one.

Each value has `/`, `\`, control characters and the characters Windows
forbids replaced by `_`, and leading or trailing dots and spaces trimmed, so
it never adds a folder or escapes the export's folder.

A Case's `layout` and a Snapshot's `naming` are names too, without `{#}`:
each names one PDF. Two PDFs of a Case on one path get `_01`, `_02` before
the extension, in the Items' ID order.

### Not placed

A PDF a rule takes but cannot place — lacking a key, or wanting a path
another PDF wants, ignoring case, or needs as a folder — is reported with
the reason, never dropped. Export refuses to write anything while any PDF is
not placed. `year`, `month` and `date` are filled through the date field
they come from; a key no field of the Item's Template supplies cannot be
filled, only named — the rule or the Template has to change. Items no
folder takes are listed as outside the rule or Outline, which is no fault.

### Why here

Where an Outline put an Item's PDFs, or why it did not, is read from the
same plan the tree is drawn from: the rule or Snapshot that placed each and
its path, the keys it lacks, or the files that want the same path. An Item
nothing takes is `not selected`.

It is on View, under each PDF; on the Rules and Outlines pages, from the ?
beside each PDF; on the Snapshots page; and `dgs doc explain <item-id>
[<outline>...]` prints it for every Outline, or those named. The ID may be
shortened while only one Item's starts with it.

### The pages

Making the rules and looking through the result are kept apart:

- **Rules** makes a rule: its name, its defaults and its folders, each
  with the fields above, added, moved and nested in the form. Inputs offer
  the types, keys and values the Items have. Beside the form the rule's tree
  is redrawn as it changes, with what it cannot place and the Items outside
  it. Saving writes `rules/<name>.yaml`; renaming renames it in every
  Outline. A rule an Outline uses cannot be deleted.
- **Snapshots** takes and edits Snapshots (below).
- **Outlines** puts them together: the Outline's name, what it is for, its
  defaults, and its mounts in order, each a rule or Snapshot with the folder
  it goes in and the name it has there. Beside the form its tree is redrawn
  as it changes. A PDF dragged onto a folder is pinned there, and a number
  can be fixed. Saving writes `outlines/<name>.yaml`; renaming removes the
  old file.
- **Explore** shows the result, browsed as in a file manager. It lists the
  saved Outlines, a list that folds away, and draws the chosen one's tree
  down to each PDF's name, every folder counting the PDFs beneath it.
  Picking a folder lists its PDFs, and those beneath it under their folder,
  each linked to its Item on Browse; picking a PDF opens its pages beside
  the tree, with Show in Finder, which selects the tree's own file, and
  Open in Browse. Not placed is a row of the tree. **Export…** writes it
  (below).
  Nothing on it changes an Outline; Edit rules opens it on the Outlines page.
  **View** reads the Outline shown as a folder is read in Finder, and
  nothing else: the Outlines list, Export and Edit rules step aside, while
  the top bar stays to reach the other pages. Its folders and PDFs run down the left as a tree, each
  folder counting its PDFs; the PDF picked fills the middle, its pages with
  Open in Browse and Show in Finder; the right holds what the tree knows of
  it — name, type, expiry, revision, its path in the Outline, tags, fields
  and when it was added, read only — or of the folder picked — and, folded
  shut, [Why here](#why-here): how its rule placed it. Once opened, Why
  here stays open from PDF to PDF. Both sides
  drag wider or narrower, and this browser keeps their widths. ↑ and ↓ move
  down the tree, → or Enter open a folder, ← shuts it or goes to the folder
  holding the row, Space shows the PDF large over the rest and again shuts
  it, and Esc leaves. Not placed is not shown. View is in the address, `?view`,
  so a link or a reload opens on it.

### Snapshots

A Snapshot is a fixed subtree of PDFs: what was handed in for a visa or a
claim. The rules and the Items change after; the Snapshot does not. It
stands beside the rules: an Outline puts it in its tree as it puts a
rule's PDFs.

```yaml
# snapshots/visa-2026.yaml
name: visa-2026
about: handed in for the visa     # optional
taken: 2026-09-26T10:00:00+10:00
rule: ids                         # what it was taken from; absent when begun empty
files:
  - path: CN/passport.pdf         # inside the Snapshot's folder
    item: 01M3CQZ4J29EC3KMWDG5DGB6R3
    revision: 01M3CR0A…           # the revision's ID
    rule: ids                     # the rule that placed it, for a reader
folders:                          # optional: folders with no PDF in them
  - CN/old
naming: "{owner}-{type}.{ext}"    # optional: how a PDF added by hand is named
```

- On the Snapshots page one is taken from a rule — what it places now, at
  the paths it gives them — or begun empty. A rule with PDFs it cannot
  place is refused: place them first.
- One taken from a rule is compared with what that rule places now, above
  its tree: a PDF the rule picks that it lacks, one the rule no longer
  picks, one the rule puts at another path — renumbered, say — and one
  whose Item the rule takes at another revision, each with a button taking
  it into the Snapshot, or all at once. PDFs added by hand are left be.
  Nothing is saved until Save. A picked PDF's Why here says how the rule
  places its Item, as on the Rules page, or that it was added by hand.
- It is edited by hand after, in its tree: a folder made in the folder
  picked, PDFs added there several at once from a list narrowed by words
  matching any field, an owner, a country, a type, a tag, one field's
  value (`fy` 2023),
  whether it is in the Snapshot already and whether retired, the filters
  remembered in the browser, in a dialog listing them in columns as in
  Finder: Name, the name Name as gives it (a key it lacks in red), and
  the keys chosen by a right click on the header or its +, each dragged by
  its edge to size it and by its header to move it, a click on a header
  sorting by it, all remembered (each its Item's latest revision, named
  after the Item). A click on a row shows its PDF beside the list, page by
  page, as every preview shows one — ↑ and ↓ moving it; its box, or Space, ticks it. Named as, the other
  tab beside it, draws where the ticked would go, says which were named
  apart because the name was taken, and gives each Item lacking a key the
  naming needs a form to fill it in; Add waits until none lacks one, a PDF or folder dragged onto another
  folder or to the top, renamed, a PDF set to another revision of its Item,
  or either taken out — a folder with the PDFs in it. A folder a PDF leaves
  stays. The tree works as Finder's: a right click on a row
  offers New Folder, Add PDFs, Rename, Show in Finder and Remove, and on
  the space around the rows New Folder and Add PDFs at the top; a click
  there picks nothing; a name is typed in its row; Enter renames the row
  picked, Cmd-Delete removes it, Shift-Cmd-N makes a folder. Cmd-click
  adds a row to what is picked or takes it away, Shift-click picks every
  row from the last one picked; dragging one of them moves them all, and
  the menu and Cmd-Delete act on them all, asked first. Escape keeps only
  the last one picked. The filters
  fold away. Nothing is copied, as an archived Case copies nothing.
- A PDF added by hand is named by `naming`, a layout written as a rule's,
  relative to the folder it is added to; a `/` in it makes folders, and
  `{#}` is refused, since one PDF numbers nothing. Beside the Items, Add PDFs
  shows the ticked ones as the tree they would make, named as they would
  be, redrawn as the ticks or the layout change. Without `naming` it is
  named by its Item's label. `.pdf` is added when the name lacks it, and a
  name already there gets `_02`, `_03`. An Item lacking a key the layout
  needs is refused with the keys it lacks, and nothing is added. Changing
  `naming` renames no PDF already in the Snapshot by itself: Rename by
  Naming, on a PDF, a folder or several picked, renames those PDFs and the
  PDFs in those folders, each in the folder it is in.
- A folder with no PDF in it is kept under `folders`; one holding a PDF is
  not written. An Outline and an export see only the folders its PDFs are
  in: an empty folder is not exported.
- An Outline puts it in its tree as the folder `<at>/<name>`, or
  `<at>/<as>` when the Outline gives it a name there: one name, no `/`. One of its
  paths wanted by a rule's PDF too, or one needed as a folder, is a clash,
  and the export fails, as between two rules.
- Its name is unique among the Snapshots; a rule or an Outline may share
  it. Renaming one renames it in every Outline.
- A revision that leaves the tree, or an Item deleted, is listed as lost,
  never replaced by a newer one. An Outline with a lost file is not
  exported, as one with a PDF not placed is not.
- One an Outline uses cannot be deleted. Deleting moves its file into
  `trash/snapshots/`. Its Items stay.

## Export

Exports are deterministic: the same repository state and Outline produce the same
tree. Before writing, an export computes the whole plan — add, replace,
remove — and can show it without writing (dry run).

A file is published under the same contract as
[`../photo/import.md`](../photo/import.md): written under a `.dgs-part` name,
read back independently, and renamed to its final name only when the readback
matches its SHA-256.

A tree on a filesystem that can neither refuse an existing name on rename
nor hard-link, such as an SMB mount on macOS, publishes by checking then
renaming: when the server opens such a tree it takes `_dgs-lock` in the
tree's root and holds it while it runs. Only dgs writes a tree, so the
remaining risk, another program writing the same name between the check
and the rename, is accepted. A lock held by another host or live process
leaves the tree refusing such writes, as without it. An export folder on
such a filesystem does the same for the length of the export: it takes
`_dgs-lock` in the folder before any change and removes it at the end. Only
dgs writes an export folder's recorded files, and a held lock stops the export
before it changes anything.

Export removes only files it wrote itself, recorded in a manifest at the
root of the folder; anything else under it is never touched.

An Outline is exported as a whole: every rule and Snapshot, planned
together, into the folder chosen for it — this browser's choice, else its
own folder. A run is one Outline, several, or every Outline with rules or
Snapshots and a folder, and it is
checked entirely before anything is written. Any of these stops the whole
run, and no Outline is written:

- a PDF not placed, by any rule, and a Snapshot's PDF the tree has lost;
- a wanted path held by a file the export does not own (below), including one
  another Outline exported into the same folder;
- a folder inside the tree or holding it, two folders of the run
  overlapping, an Outline with no rule and no Snapshot, or no folder, a folder inside another
  tree, and a manifest that cannot be read.

The check lists every one of them, by rule and path; the export itself plans
and checks again from the state at that moment.

On Explore, **Export…** opens the shared file dialog on the folder the
Outline last went to from that browser, else its own; the dialog can make a new folder there. Choosing one checks the plan:
what stops it is listed beside the tree and nothing is written; a plan that
replaces or removes a file asks first; otherwise it writes. `dgs doc export [<outline>...]` does the same from the
command line, every Outline with rules and a folder when none is named;
`--to phone=/Volumes/Kindle/documents` chooses a folder, comma separated for
several; `-n` checks and writes nothing. It fails, writing nothing, when the
check finds anything.

- A wanted path held by a file the manifest does not record blocks the export:
  nothing is written until the owner moves it. A file already there with the
  wanted content is adopted instead.
- A recorded file changed since it was exported is never replaced or removed.
  Wanted, it blocks the export; no longer wanted, it is left where it is and
  the manifest forgets it.
- New files are written first, then replaced ones, then removals, so an
  export that stops early leaves the files it would remove in place. A
  replacement removes the old file just before it writes the new one.
- A path renamed only in case, of a file or a folder, is one name on a
  case-insensitive filesystem: its old file is removed before the new one is
  written, even when the content is the same.
- Folders a removal leaves empty are removed.
- The manifest is rewritten at the end, and also when an export stops early,
  so the next export only does what is left.

Export is incremental: a file whose path and SHA-256 the manifest already
records, and which still reads back to that digest, is not written again.

The manifest, `dgs-export.json`, records for each file its path, digest, the
Outline it is from, or `case-<name>` for a Case (under the key `view`), the
Item's ID and kind, and the revision with its fields at export time and
whether it was HEAD. An export replaces and removes only the files of the
Outline or Case it exports. A manifest of another version is refused. That is
enough to import an exported folder back into a repository: `dgs doc` reads
the manifest and recreates the Items, matching existing ones as a merge does.

## Cases

A Case is a matter being dealt with — renewing a passport, a lease
application — and the Items it has needed so far. What such a matter wants is
seldom known at the start: a photo ID first, a bill later, a payslip after
that. So a Case grows as it goes, then is archived when it is done.

- A Case refers to Items; it copies nothing. It lives in the tree as
  `cases/<name>.yaml`, so it moves, merges and is backed up with the tree.
  The name is the file's; the title is what the page shows.
- An Item goes in from the Cases page, or from the Item on Browse ("Add to a
  Case"), with a note on why it was wanted. Browse shows the Cases an Item is
  in.
- **Still needed** lists what was asked for that the tree does not have yet —
  "the last three electricity bills". Once the Item is filed, it meets the
  need and goes into the Case with the need's text as its note.
- The Case shows each Item's expiry, as Browse does, so an ID that will not
  last the matter out is seen early.
- **Export** copies the Case's Items into a folder to hand over, named by the
  Case's own layout (`{type}.{ext}` unless set, two of a type numbered). It
  is planned and checked as an Outline's export is and writes `dgs-export.json`,
  so a second export only brings the folder up to date. This takes the place
  of the Bundle once planned.
- **Archive** closes the Case: for each Item it records the revision that was
  current, and nothing changes until it is reopened. An archived Case's
  export takes those revisions, so after a passport is renewed it still
  shows, and exports, the one handed over. Nothing is copied to do this; if a
  recorded revision leaves the tree, the Case says so.
- Deleting a Case moves its file into `trash/cases/`. Its Items stay.

A Case belongs to one tree. In a tree of books, the same thing is a reading
list — for a flight, for a course — which is simply never archived.

## Searching

Browse's filter matches an Item by its fields and by the text read off its
current PDF: every word typed must appear, ignoring case, and a match shows the
line around it. A word matches inside a longer one, so Chinese, written
without spaces, matches as it is typed. "More like this" lists the Items whose
text is most like the one picked, by the same similarity as
[Suggesting a type](#suggesting-a-type).

Only text already in the cache is searched; nothing is read to answer a
search. Browse says how many Items have no text yet and can queue them all to
be read.

## Verify

`dgs doc export [<target>...]` is described under [Export](#export).

`dgs doc link [<tree>]` fills every empty link field whose `within`
suggests exactly one Item, such as the tenancy a bill is about, by its
billing period.
It lists each link, and those where several Items fit, and writes nothing
unless given `--apply`; each link is a new snapshot, as an edit on the page
is. A link where several fit is left to be chosen on the page.

`dgs doc explain <item-id> [<outline>...]` prints how each Outline places
an Item's PDFs, or why it does not, as [Why here](#why-here) describes, and
changes nothing.

`dgs doc verify [<tree>]` (`-q` for the result only) checks the repository against its sidecars and
changes nothing. It reports:

- a revision whose PDF is missing, or whose content no longer hashes to its
  name;
- a PDF under `items/` no sidecar names;
- a sidecar that does not parse, names an unknown Template, or whose HEAD is
  not one of its revisions.
- a file under `rules/`, `outlines/`, `snapshots/` or `cases/` that does not
  read on its own: it does not parse, is not valid, or is not named for what
  it holds; an Outline naming a rule whose file does not read is among them;
- such a file naming what the tree lacks: an Outline a Snapshot, a Snapshot an
  Item or one of its revisions, a Case an Item.

It exits non-zero when it reports anything.

## Metadata: sidecars are the truth

Each PDF has a YAML sidecar beside it, and the sidecars are the only metadata truth.
Everything else — the index the page queries, thumbnails — is a cache: it lives
on the local machine, outside the repository, and can be deleted and rebuilt
from the sidecars at any time. The owner edits on the page, never in YAML.

A cache is not a database: [`AGENTS.md`](../../../AGENTS.md) allows none, so
the index is held in memory and saved as a file.

## Repositories and merging

A **full tree** lives at home on the NAS. A **sub-tree** is a temporary
repository, usually on a laptop. Either is edited the same way; which one is
home matters only when merging.

A sub-tree is created with `init` on its own. Cloning one from the full tree
is deferred (see [Later](#later)). A merge brings the sub-tree's changes into
the full tree:

- The same PDF is recognised by its SHA-256 and stored once.
- There is no common state to compare against. Items are matched to the
  full tree's by `owner` + `type` + the distinguishing fields. A matched
  document's new revision is added and HEAD moves to it; the merge lists these
  for confirmation first. An unmatched Item is added as new. Records are
  matched by digest alone.
- HEAD moved on both sides is a conflict.

Conflicts are resolved by hand on the page before the merge completes.

The Merge page opens the folder to merge in and only reads it. It shows what
the merge would do — new Items, revisions added, HEADs moved, new Templates
and Outlines — and each conflict with both sides, to keep this tree's or take
theirs. The merge itself plans again from what both sides hold then, and is
refused while a conflict has no choice.

- An Item is matched first by its ID, so merging the same sub-tree again finds
  what it brought last time and changes nothing.
- HEAD: a side whose HEAD the other has never seen moved it. When one side
  did, HEAD goes there. When both did and they share a revision, it is a
  conflict; a sub-tree made on its own shares none, and HEAD moves to its new
  revision.
- Notes are never a conflict: notes the tree lacks are added below its own.
- Tags and Frequent are never a conflict: the tree gains the Source's tags,
  and an Item frequent on either side is frequent after.
- A new Item keeps the history it had in the other tree. Every Item the merge
  adds or changes gets a `merge` history event, listing what it changed.
- A Template or Outline both sides have, different, is a conflict. So is a
  new Outline using a rule this tree has differently: taking it changes the
  rule for every Outline here using it.
- What no choice resolves stops the merge: an Item whose type has no Template
  on either side, or two Items matching one.
- PDFs are copied in with the same readback as import, before the sidecar
  naming them is written.

An exported folder imports back the same way: the Merge page opens a folder with a
`dgs-export.json` as it opens a sub-tree. It brings the revisions that were
exported and the Items' fields; it carries no Templates or Outlines.

## Image import

Import lists PDFs and JPG/JPEG, PNG, HEIC/HEIF and TIFF images. An image
becomes a PDF page; more images of the opened folder may be added after it
under **Image pages**, reordered or removed, and together they become one
PDF, a page each in that order, such as the photos of one parking fine. A PDF
is never put together with images.

Nothing is lost. A JPEG whose colour needs no conversion — gray or YCbCr,
with no ICC profile or one of its own colour space — is embedded as its own
bytes, unchanged; its EXIF orientation is applied by the page drawing it
turned, and its profile goes with it. Any other image is decoded, oriented,
converted to sRGB and composited onto white, and its 8-bit pixels stored
losslessly. A page is the image's pixels at 300 per inch, without cropping.
Animated or multi-frame inputs contribute their first image only. No helper
program is required. HEIC/HEIF, TIFF and ICC colour conversion use macOS
ImageIO/ColorSync with cgo; other builds clearly refuse unsupported inputs.
Existing Photo Encode limits still apply (including refusing HDR HEIC).

**Keep original images in the doc tree** defaults to `doc.keep_original`
(`true`). In an in-place tree, name the generated PDF in **PDF filename**;
it goes directly in the chosen folder, and retained images keep their filenames
in a sibling directory named after the PDF without `.pdf`. Existing output
files or image directories are refused. Conversion stays in memory until
publication; existing imports are not relocated. In a by-Item tree, it archives each input's bytes as
`<source-sha256>.<extension>` beside the PDF. Turning it off stores only the
PDF. In both cases the source folder is untouched; the converted PDF is
written in a hidden `.dgs-import-*` folder under `items/`, on the tree's own
volume, and removed once imported. The sidecar records, per revision, the
SHA-256 of every image its PDF was made from (`source_digests`) and, when
archived, the originals in page order (`originals`: digest and extension). A
snapshot keeps one set of originals; trying to retain different input bytes
for a snapshot that already has originals is refused explicitly. Existing
originals are preserved, and merging adds originals missing on the target.
Every stored file uses independent readback before publication, and the
sidecar is written last. Verify checks archived originals too; tree merging
carries them, and discarding a revision moves its unshared originals into
trash. Outlines and exports continue to publish PDFs.

An image already in the tree is known by its own SHA-256, whatever PDF it
became: Import marks it, and importing it again is refused as a duplicate.
The same images give the same PDF only on the same converter and system;
another macOS may convert colour slightly differently, so the images'
digests, not the PDF's, recognise them.

Preview and OCR use converted PDFs in the discardable local `imagepdf` cache,
keyed by the converter version and every input's content, with a checksum.
Missing or corrupt entries are rebuilt.

## Layout on disk

```text
<tree>/
  dgs-doctree.yaml          # the marker: dgs doc init writes it, nothing else does
  templates/
    id_card.yaml            # one Template per type
  outlines/                 # one Outline per file, naming its rules
  rules/                    # one rule per file, shared by Outlines
  snapshots/                # one Snapshot per file
  cases/                    # one Case per file
  trash/                    # deleted Items and Templates, never erased
  items/
    <item-id>/
      item.dgs-item.yaml    # the sidecar: everything known about the Item
      <sha256>.pdf          # optional PDF per revision, named by its content
      <source-sha256>.png   # optional original image, one per page; extension matches input
```

- The marker is `dgs-doctree.yaml`. It is visible in the tree.
- In the default layout an Item's folder is named by its ID, so changing
  `owner` or `country` moves nothing. A tree may choose another layout
  instead; see [Storage Layouts](layout.md).
- A PDF is named by its SHA-256, so the same file is stored once and merging
  matches by digest.
- An export writes `dgs-export.json` in the folder it writes to (M6).
- PDFs anywhere else in the tree are loose, and allowed. Import copies a PDF in
  from wherever it is and leaves the original where it was.

### Storage layouts

The layout above is a tree's default. A new tree may instead place its PDFs in
directories built from their fields, with every sidecar kept in `items/`; see
[Storage Layouts](layout.md).

## Template format

```yaml
type: id_card
description: Identity cards and household registers
names: {zh: 身份证明, en: ID card}   # optional: {type:zh} and {type:en} in a layout
kind: document            # document: revisions and HEAD; record: one PDF
fields:
  - key: owner
    required: true
    distinguishing: true  # type + the distinguishing fields are unique
  - key: country
    type: country
    format: zh              # zh 中国, en China, alpha2 CN, alpha3 CHN
    required: true
    distinguishing: true
    description: The country that issued it  # shown beside the field's name
  - key: number
    per_revision: true      # each revision keeps its own
    pattern: '(\d{17}[\dXx])'
  - key: expires
    per_revision: true
    pattern: '[-－—–一~～至]\s*(\d{4}[.\-/]\d{2}[.\-/]\d{2}|长期)'
  - key: issued
    type: date
  - key: previous
    type: item
  - key: status
    type: select
    options: [valid, expired]
ignore_dates: [1990-01-01]  # never suggested as a date
defaults:
  country: AU
```

### Types that inherit

Types form a tree, as classes do: a field is defined once, in the type where
its meaning starts, and the types below inherit it.

```yaml
# templates/record.yaml
type: record
abstract: true            # no Item is of this type; it only passes fields down
fields:
  - {key: owner, type: select, options: [alex, emma], required: true}
  - {key: country, type: country, required: true}
  - {key: name}
  - {key: date, type: date, shape: [day, span]}

# templates/money.yaml
type: money
extends: record
abstract: true
fields:
  - key: category
    type: select
    values: {utility: [水, 电, 气, 网], housing: [房租, 物业, 车位]}

# templates/bill.yaml
type: bill
extends: money
kind: record
fields:
  - {key: date, shape: span}
  - {key: due, type: date}
```

- `extends` names one parent. A type inherits its fields, in the parent's
  order and before its own, their `required` and `distinguishing`, and its
  `defaults` and `ignore_dates`. It does not inherit `names`,
  `description`, `kind` or `anchor`.
- An inherited field may be listed again to make it required,
  distinguishing or `per_revision`, narrow its shape, or give it its own description and
  patterns. An inherited text field may also be given `suggest: true` and
  its `options`, which only offer values and narrow none. Anything else —
  another type, options without suggest, a select's options — is refused.
- An abstract type has no `kind` and no Item; Import does not offer it, and
  the Templates page draws it as a folder with the types extending it. Every other type states its
  `kind`.
- The tree is not fixed: changing `extends` changes only what a type
  inherits and what `type == <parent>` takes. A type another extends cannot
  be renamed or deleted first.
- A select field's `names` give its values in `en` or `zh`, as
  `names: {en: {房租: rent, 电: power}}`; a layout writes one with
  `{category:en}`, each of several values in turn, and a value without a
  name as it is kept. `if` still compares the kept value. Names are
  inherited with the field and cannot be changed below it.
- A `date` field's `shape` is `day` (the default), `span`, or both. A span
  is kept as `2025-01-01/2025-12-31`; an end not known is left empty,
  `2025-01-01/` or `/2030-03-01`, and an empty end is open. On the page a span is two date boxes; one that also takes a day
  keeps one day when the end is left empty.
- A `select` field may write `values`, its options in named groups, in
  place of `options`. A condition on a group takes each value in it. The
  groups are written only where the field is defined.

The file is named after its `type`. `description` is a short explanation shown
on the Import card and in the Templates list; it is optional.
A Template marked `single: true` has Items that never take a second revision,
such as a used ticket: Import offers no Item to add the PDF to, a revision of
one is refused, and a PDF whose distinguishing fields match an Item already
filed is told apart by those fields instead. It is not inherited.
A `select` field lists its allowed values under `options`. With `multiple: true` it
holds several, kept in the options' order joined by `, ` (`电, 水`), each
toggled on the page; its options may not hold a comma. A text field with
`multiple: true` holds several values the same way, in the order typed
(`alice, bob`), each a bubble on the page as tags are, with its options and
saved values offered. An `item` field with `multiple: true` links several
Items the same way, each checked against the tree. A rule writes the
joined value, and a condition asks for one of them with `==`
(`service == 水`). A text field with `suggest: true` offers, as it is typed,
the values Items of the same type hold for it now, in any country,
retired Items among them; values only earlier revisions hold are history and
are not offered. Any other value can still be typed.
Its `options`, when it lists any, are offered first, before the values
saved: `{key: driver, suggest: true, options: [alice, bob]}` offers alice
and bob from the start and still takes carol. A field's `description` says
what it holds; every form shows a `?` beside the field's name, which shows it
on hover and keeps it shown under the name when clicked. A field's `pattern` is a regular
expression that suggests its value from the document's text (below): the
first capture group, else the whole match. A value written more than one way
takes `patterns`, a list tried after `pattern`, in order: the first to find a
value that fits the field suggests it, so a date field passes over a match
that is not a date and tries the next.

```yaml
  - key: expires
    type: date
    patterns:
      - '有效期限.*[-－]\s*(\d{4}\.\d{2}\.\d{2})'   # 2016.01.01-2036.01.01
      - '(?i)expiry\W*(\d{2}/\d{2}/\d{4})'            # Expiry: 03/04/2031
``` The sidecar:

```yaml
id: 01J8...               # ULID
type: id_card
kind: document
fields: {owner: emma, country: AU}
head: <snapshot-sha256>
revisions:
  - id: <snapshot-sha256>
    paper: <snapshot-sha256>   # the revision's first snapshot; its own ID for that one
    type: id_card
    fields: {owner: emma, country: AU}
    digest: <pdf-sha256>   # empty when there is no attachment
    added: 2026-09-25T10:00:00+10:00
    source: scan.pdf
```

Every revision has an `id`, `type` and `paper`, and every Item a `head`; a
sidecar without them is refused. `notes` and `tags`, when the
owner has written any, are Item keys in the sidecar. Each revision, with or without a PDF,
may also have `tags` of its own — a reissue, a copy — kept on that revision;
the tags a revision has are the Item's and its own. Browse filters and
searches an Item by the tags its HEAD has, edits the Item's tags and the
picked revision's apart, and shows each revision's own beside it. Item tags and revision tags can both be added, edited or cleared without changing snapshot content. Changing a revision's tags
is a history event. Tags are lower case, with
spaces joined by hyphens, and duplicates removed. Import and Browse offer
existing tags as the owner types; Browse filters by tags in the current tree,
one tag a step.

## Later

See the [Doc backlog](../../roadmap.md#doc).

Its settings — `doc.trees`, `doc.web` — are in
[`configuration/doc.md`](../../configuration/doc.md).
