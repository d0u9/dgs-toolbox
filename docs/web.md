---
version: alpha
name: dgs-web-design
description: An inspired interpretation of HP's design language — a white-paper enterprise-consumer system anchored by HP Electric Blue (`#024ad8`) as the lone signal CTA, near-black ink (`#1a1a1a`) for headlines, geometric Forma-DJR sans throughout, and angular blue-chevron decorations that nod to the HP wordmark's slashes. Cards round at 8–16px, photos sit in soft 16px frames, and dark navy slabs anchor the customer-story and "how can we help" closing bands.

colors:
  primary: "#024ad8"
  primary-bright: "#296ef9"
  primary-deep: "#0e3191"
  primary-soft: "#c9e0fc"
  on-primary: "#ffffff"
  ink: "#1a1a1a"
  ink-deep: "#000000"
  ink-soft: "#292929"
  on-ink: "#ffffff"
  canvas: "#ffffff"
  paper: "#ffffff"
  cloud: "#f7f7f7"
  fog: "#e8e8e8"
  steel: "#c2c2c2"
  graphite: "#636363"
  charcoal: "#3d3d3d"
  hairline: "#e8e8e8"
  hairline-strong: "#c2c2c2"
  link: "#024ad8"
  link-pressed: "#0e3191"
  bloom-coral: "#ff5050"
  bloom-rose: "#f9d4d2"
  bloom-deep: "#b3262b"
  bloom-wine: "#5a1313"
  storm-mist: "#8ebdce"
  storm-sea: "#7fadbe"
  storm-deep: "#356373"
  error: "#b3262b"

typography:
  display-xxl:
    fontFamily: Forma DJR Micro
    fontSize: 72px
    fontWeight: 500
    lineHeight: 1.0
    letterSpacing: 0
  display-xl:
    fontFamily: Forma DJR Micro
    fontSize: 56px
    fontWeight: 500
    lineHeight: 1.0
    letterSpacing: 0
  display-lg:
    fontFamily: Forma DJR Micro
    fontSize: 44px
    fontWeight: 500
    lineHeight: 1.0
    letterSpacing: 0
  display-md:
    fontFamily: Forma DJR Micro
    fontSize: 32px
    fontWeight: 500
    lineHeight: 1.0
    letterSpacing: 0
  display-sm:
    fontFamily: Forma DJR Micro
    fontSize: 24px
    fontWeight: 500
    lineHeight: 1.17
    letterSpacing: 0
  display-xs:
    fontFamily: Forma DJR Micro
    fontSize: 20px
    fontWeight: 500
    lineHeight: 1.0
    letterSpacing: 0
  body-lg:
    fontFamily: Forma DJR Micro
    fontSize: 18px
    fontWeight: 400
    lineHeight: 1.33
    letterSpacing: 0
  body-md:
    fontFamily: Forma DJR Micro
    fontSize: 16px
    fontWeight: 400
    lineHeight: 1.38
    letterSpacing: 0
  body-emphasis:
    fontFamily: Forma DJR Micro
    fontSize: 16px
    fontWeight: 500
    lineHeight: 1.38
    letterSpacing: 0
  caption-md:
    fontFamily: Forma DJR Micro
    fontSize: 14px
    fontWeight: 400
    lineHeight: 1.5
    letterSpacing: 0
  caption-sm:
    fontFamily: Forma DJR Micro
    fontSize: 12px
    fontWeight: 400
    lineHeight: 1.33
    letterSpacing: 0
  caption-bold:
    fontFamily: Forma DJR Micro
    fontSize: 14px
    fontWeight: 700
    lineHeight: 1.3
    letterSpacing: 0
  link-md:
    fontFamily: Forma DJR Micro
    fontSize: 16px
    fontWeight: 500
    lineHeight: 1.38
    letterSpacing: 0
  button-md:
    fontFamily: Forma DJR Micro
    fontSize: 14px
    fontWeight: 600
    lineHeight: 1.4
    letterSpacing: 0.7px
    textTransform: uppercase
  button-sm:
    fontFamily: Forma DJR Micro
    fontSize: 12.6px
    fontWeight: 700
    lineHeight: 1.0
    letterSpacing: 0.126px
  price-md:
    fontFamily: Forma DJR Micro
    fontSize: 24px
    fontWeight: 500
    lineHeight: 1.17
    letterSpacing: 0

rounded:
  none: 0px
  xs: 2px
  sm: 3px
  md: 4px
  lg: 8px
  xl: 16px
  pill: 9999px
  full: 9999px

spacing:
  xxs: 4px
  xs: 8px
  sm: 12px
  md: 16px
  lg: 20px
  xl: 24px
  xxl: 32px
  section: 80px

density:
  font-size-ui: 13px
  font-size-sm: 12px
  font-size-xs: 11px
  font-size-title: 14px
  line-height-ui: 1.4
  control-height: 26px
  control-height-sm: 24px
  control-pad-x: 8px
  row-pad-y: 4px
  row-pad-x: 8px
  bar-height: 40px
  status-height: 22px
  gap-row: 6px

components:
  button-primary:
    backgroundColor: "{colors.primary}"
    textColor: "{colors.on-primary}"
    typography: "{typography.button-md}"
    rounded: "{rounded.md}"
    padding: 12px 24px
    height: 44px
  button-primary-pressed:
    backgroundColor: "{colors.primary-deep}"
    textColor: "{colors.on-primary}"
  button-primary-disabled:
    backgroundColor: "{colors.steel}"
    textColor: "{colors.on-primary}"
  button-ink:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.on-primary}"
    typography: "{typography.button-md}"
    rounded: "{rounded.md}"
    padding: 12px 24px
    height: 44px
  button-outline:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.primary}"
    typography: "{typography.button-md}"
    rounded: "{rounded.md}"
    padding: 12px 24px
    height: 44px
  button-outline-ink:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.ink}"
    typography: "{typography.button-md}"
    rounded: "{rounded.md}"
    padding: 12px 24px
    height: 44px
  button-text-link:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.primary}"
    typography: "{typography.link-md}"
    padding: 4px 0
  badge-pill-ink:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.on-primary}"
    typography: "{typography.body-md}"
    rounded: "{rounded.lg}"
    padding: 6px 12px
  badge-pill-outline:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.ink}"
    typography: "{typography.body-md}"
    rounded: "{rounded.lg}"
    padding: 6px 12px
  badge-sale-coral:
    backgroundColor: "{colors.bloom-coral}"
    textColor: "{colors.on-primary}"
    typography: "{typography.caption-bold}"
    rounded: "{rounded.sm}"
    padding: 4px 8px
  text-input:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.ink}"
    typography: "{typography.body-md}"
    rounded: "{rounded.md}"
    padding: 12px 16px
    height: 44px
  text-input-focused:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.ink}"
  text-input-search:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.ink}"
    typography: "{typography.body-md}"
    rounded: "{rounded.md}"
    padding: 12px 16px
    height: 40px
  card-product:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.ink}"
    rounded: "{rounded.xl}"
    padding: 24px
  card-product-feature:
    backgroundColor: "{colors.cloud}"
    textColor: "{colors.ink}"
    rounded: "{rounded.xl}"
    padding: 32px
  card-pricing-tier:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.ink}"
    rounded: "{rounded.xl}"
    padding: 24px
  card-pricing-tier-featured:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.ink}"
    rounded: "{rounded.xl}"
    padding: 24px
  card-customer-story:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.ink}"
    rounded: "{rounded.xl}"
    padding: 16px
  card-article-tile:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.ink}"
    rounded: "{rounded.xl}"
    padding: 16px
  card-category-icon:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.ink}"
    typography: "{typography.body-emphasis}"
    rounded: "{rounded.lg}"
    padding: 16px
  promo-strip-dark:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.on-primary}"
    typography: "{typography.body-md}"
    rounded: "{rounded.xl}"
    padding: 48px
  hero-promo-card:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.ink}"
    rounded: "{rounded.xl}"
    padding: 32px
  utility-strip:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.on-primary}"
    typography: "{typography.caption-md}"
    height: 36px
    padding: 0 24px
  nav-bar-top:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.ink}"
    typography: "{typography.body-md}"
    height: 64px
    padding: 0 32px
  nav-link:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.ink}"
    typography: "{typography.body-md}"
    padding: 8px 16px
  category-tab:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.ink}"
    typography: "{typography.body-emphasis}"
    rounded: "{rounded.pill}"
    padding: 8px 20px
  category-tab-active:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.on-primary}"
    rounded: "{rounded.pill}"
  faq-row:
    backgroundColor: "{colors.canvas}"
    textColor: "{colors.ink}"
    typography: "{typography.body-emphasis}"
    rounded: "{rounded.lg}"
    padding: 20px 24px
  chevron-decoration:
    backgroundColor: "{colors.primary}"
    textColor: "{colors.on-primary}"
    rounded: "{rounded.none}"
  help-band-dark:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.on-primary}"
    typography: "{typography.body-md}"
    padding: 64px 32px
  footer-dark:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.on-primary}"
    typography: "{typography.body-md}"
    padding: 64px 32px
---

## Scope

This is the shared visual design language for every web page `dgs` serves — the
GPX map page and any page added later. It is a reference for tokens, components
and layout rules; per-app page behaviour stays in `docs/apps/<app>/`.

## The shared module

The tokens, page frame and controls below live in one place: `internal/webui`,
embedded in the binary and mounted by every server that serves a page, under
`/ui/`. A page links `/ui/tokens.css`, `/ui/base.css` and `/ui/controls.css`,
then adds a stylesheet of its own for what only it draws — the graph canvas,
the map workspace.

Pages use `/ui/api.js` for JSON requests and `/ui/html.js` when interpolating
text into HTML. The request helper keeps the HTTP status and parsed error body
for callers that handle a structured rejection, such as Doc import reuse.

JSON requests use `/ui/api.js`, which retains the HTTP status and decoded error body for callers that can offer a retry. Use `/ui/html.js` when interpolating text into HTML and the shared status-bar helpers to display errors.

Every page loads `/ui/dialog.js` for shared dialog positioning. File dialogs,
notifications and confirmations move when their heading is dragged, with a
mouse, pen or touch. Buttons and inputs within a heading keep their usual
behaviour. A custom title bar uses `data-dialog-handle`. Movement stays inside
the viewport; resizing the window brings moved dialogs back into view.

A page may serve its shared and local styles through `ScaleStylesheet` for
a confirmed compact density. It scales fixed pixel lengths, keeps relative
units, asset URLs and literal text intact, and leaves pointer coordinates
unchanged. Splitters accept the same scale for remembered design sizes.

The shared `controls.js` builds buttons, icon buttons and two-line row labels.
`selection.js` recognizes double-clicks across rows that are rebuilt after
selection, keeping single-click selection separate from framing. Shared CSS
also owns segmented controls. Pages supply domain actions and labels.

`dialog.js` owns modal forms, including prompt, choice and confirmation
dialogs: validation, Escape/cancel, initial focus and focus restoration. Pages
build domain-specific fields and return values through `formDialog`.
Destructive confirmation initially focuses Cancel. Use the bundled Inter
face, finer text for metadata and tabular digits for changing measurements;
charts inherit the same font instead of using a separate canvas default.

The module also carries the **file dialog**. A page links `/ui/filedialog.css`, imports `openFile` or
`saveFile` from `/ui/filedialog.js`, and mounts the endpoints
`internal/webfile` serves under `/ui/files/` — `dir`, one folder's folders and
files, and `places`, the list down the dialog's side. A page that saves mounts
them with `Writable`, which adds the three a save needs: `taken`, whether a
name is already there and what of; `folder`, one new folder; and `rename`. A
page that only opens leaves `Writable` off, and then nothing the dialog can
reach changes anything on disk. `folder` and `rename` change only what is
inside the page's root, links followed. The dialog can browse the whole disk.
For GPX clients on other machines, file previews stay inside the configured
root. The computation behind all of them is
`internal/filebrowse`, so a TUI file view lists a folder with the same code.

Every page's handler is wrapped in `webui.Guard`. It answers only a Host that
is an address or `localhost`, so a site that makes its own name resolve to
this machine (DNS rebinding) reaches nothing; it refuses a cross-site change
with `http.CrossOriginProtection`. A page served to the network takes changes
only from a loopback address or an address assigned to the serving machine.

Every page loads `/ui/ime.js` first. While an input method composes a word
— pinyin, kana, a dead key — it keeps every input and key event from the
page's handlers, so a filter does not run on half a word and an Enter or Tab
that picks a candidate does not pick a row or move the focus; when the word
is entered, the field gets one input event. A page's own handlers need no
check of their own.

Icons on every page except GPX's are [Lucide](https://lucide.dev)'s (ISC
licence), embedded, not fetched: `/ui/icons.js` holds the ones in use and
draws them with `iconSvg(name)` or `icon(name)`, and gives an element in a
page's HTML with `data-icon="name"` its icon. A button that is only an icon
keeps its title and an `aria-label`. A plain script, which cannot import the
module, or a stylesheet copies the one icon it draws, naming Lucide. Text
symbols stay text: `·` between facts, `→` in a sentence, `⌘` in a key.

It also carries the **file tree**: a set of slash-separated paths drawn as
nested folders, folders first, each row with an outline folder or file icon
and its name in the monospace face, and a hairline down every open folder so
depth reads at a glance. A click on a folder opens or shuts it. A page links
`/ui/filetree.css`, imports `fileTree` from `/ui/filetree.js` and passes the
files with what only it knows: which row is picked, what a click on a file
does or where it links, a short note drawn at the right of a row, and
which files are marked — already taken in: a marked file is drawn green, its
file icon holding a check. A page may also give a folder its own icon
and class, and let a folder row be picked: the row then takes a chevron that
opens or shuts it, and a click elsewhere on it picks it; the chevron takes
the row's full height and its left edge, so it is easy to hit. A page may name
folders to draw though no file is in them, and hook each row as it is drawn,
as Snapshots does to drag PDFs and folders between folders. The tree draws
and reports clicks; what a row means stays with the page. The doc app's
Outline trees — on Outlines, Rules, Snapshots and Explore — are drawn with it, each PDF row carrying a button, shown on hover, that
shows the PDF in Finder; so does each PDF row on Import. The lists down the
left of Templates, Outlines, Rules, Snapshots, Explore and Cases are drawn
with it too: Templates as the tree of what extends what, the others one file
row per name, Cases in an Open and an Archived folder. A row stays one line:
at its right only a count or a short badge, and what describes it — what it
is for, where it is used — in the row's tooltip. A page may set the order
sibling folders are drawn in.

It also carries the **combo box**: a text box with its choices in a small
card under it. A page links `/ui/combo.css`, imports `suggest` from
`/ui/combo.js` and calls it with the input and a function answering the
choices; typing narrows them, ↑/↓ and Enter pick, and a `search` function may
answer the text a choice is found by when it differs from the text shown.
The card is compact, 12px rows as a menu has, and is held inside the window:
a list wider than the room right of the box moves left.

It also carries the **tooltip**: what describes a thing, in a small raised
card beside it while the pointer rests on it or the keyboard is on it. A page
links `/ui/tooltip.css`, imports `tooltip` from `/ui/tooltip.js` and calls it
with the node and a list of lines: the first is drawn as a heading in the
monospace face, the rest beneath it in the muted colour. It replaces the
browser's `title`, which comes late, cannot be styled and cuts long text. The
tip opens a moment after the pointer comes to rest — at once when another has
just closed, so running down a list is not kept waiting — sits to the right
of the thing, or to its left near the window's edge, and closes when the
pointer or focus leaves, on a click, on `Esc` and on a scroll. It holds no
command: anything in it is only a description of what is already there.

It also carries the **splitter**: the hairline between two panes that the
reader drags to resize them. A page puts a `.splitter.col` or `.splitter.row`
beside the pane and calls `splitter` from `/ui/splitter.js` with a minimum, a
maximum and a storage key of its own, so the size is remembered per browser.

It also carries the **code editor**, for a page that edits YAML as written:
line numbers in a gutter, keys, strings, numbers and comments in their own
colours, and a fold mark beside each line that opens a block, which hides the
block behind a `⋯ n lines` note. It is a plain textarea over the coloured text,
so typing, undo and the clipboard stay the browser's own; folded lines still
count in the numbers and come back in the value. A page links
`/ui/codeedit.css` and calls `codeEditor` from `/ui/codeedit.js`, with what an
edit and Ctrl/Cmd+S do.

It also carries **tags**, in `/ui/tags.css`. The tag field
(`window.tagField` from `/ui/tags.js`) edits them as bubbles. A tag shown
and not edited — in a list column, a card, an information pane — is a
`.tag-pill` inside a `.tag-pills` run: a small grey label with a hairline
edge, so it stays seen on a selected row. The run keeps to one line, cut at
its holder's edge, unless it has `wrap`. A page never draws the field's
bubble for a tag that cannot be edited.

It also carries the **name guard** for dangerous actions, `/ui/confirm.js`
(see [Buttons and dangerous actions](#buttons-and-dangerous-actions-docs-pages-are-the-reference)).

It also carries the **status bar**: the one row along the bottom of a page
where every piece of news lands. A page links `/ui/statusbar.css`, imports
`/ui/statusbar.js`, calls `mount()` once and then `show`, `showError`,
`setState`, `setSummary`, `setHints` and `clear`. It is the web half of the
TUI shell's status bar and carries the same three regions — state on the left,
the middle, hints on the right — so a reader looks in one place whichever face
of `dgs` they are using. The three are grid columns, and the middle is its own
column between the two ends, so what it says stays centred on the row whatever
the ends hold.

Two things want that middle, and it holds one line at a time. `setSummary`
writes the standing line: what the page is showing, or what the tool in hand
does now, such as what a click on the map would do. It is the one part that
may carry `<strong>` and `<kbd>`, because a key is named as a key. `show`
writes the news over it. News wins while it is the newest thing the reader has
been told; the summary comes back when the news is cleared, or when the
summary itself changes, because a summary changing means the reader has just
done something else. Like the top bar it is exactly one row and never
wraps: a message longer than the row is cut with an ellipsis and kept whole in
its title.

It is thinner than the top bar — `--status-height`, not `--bar-height` — and
set in `--font-size-xs`. A terminal cannot draw a row shorter than a character
cell; a browser can, and the bar holds text and nothing to click, so it gives
the height back to the page. The state on the left is set in small capitals,
which reads as a label rather than as news and tells the two apart at a
glance. Its two ends are held further in from the sides than the top bar's,
because a browser window is rounded at the bottom and text at the very edge of
the last row is cut by the corner.

What belongs there is a one-off event: what was saved, renamed or refused. The
lasting state of one thing — a track whose sidecar would not read, a route leg
that would not route — stays beside that thing, where it can carry its own
*Retry*. A message is not taken away after a while, because the reader may
have been looking elsewhere when it arrived; the next message replaces it.

It also carries the **context menu**: the small list of commands a right click
opens on the thing under the pointer. A page links `/ui/menu.css`, imports
`openMenu` from `/ui/menu.js`, and calls it with the `contextmenu` event and a
list of sections. A section is a list of items — a label, a title, what to do,
and whether the item is disabled or destructive — and sections are drawn with
a rule between them, so commands of one kind sit together. An empty section is
left out, so a page builds its sections from what is there without counting
first. Only one menu is open at a time; it closes on a choice, on a click
elsewhere, on `Esc`, on a scroll outside it and on resize, and it flips back
inside the window near an edge; one taller than the window scrolls within
itself. A menu offers nothing that is not also reachable without
it: it is a shortcut to the row's own actions, never the only way to one.

It also carries the **list table**, Finder's list view: a page links
`/ui/listtable.css`, imports `listTable` from `/ui/listtable.js`, and gives it
every column there may be and what a row is. A click on a header sorts by it,
again the other way; its right edge drags it wider or narrower and a
double-click fits it to its widest cell; a header dragged onto another moves
it there; a right click on the header, or its `+`, chooses the columns shown.
Columns marked fixed, such as the name, are always shown first. Order, widths
and sort are remembered in this browser under the page's key. A page whose
list follows a Sort control of its own, or keeps groups together, sorts the
rows itself and the headers only set that order; a page with a set list of
columns turns the chooser off. Every sortable list uses it: doc's Browse,
Values and Snapshots' Add PDFs, and the file dialog.
Every list table looks the same: cells at `--font-size-sm`, headers at
`--font-size-xs` in graphite, the sorted one in primary, rows padded
`--row-pad-y` by `--row-pad-x` over a hairline, and the row states of *Rows:
hover, selection, focus* — `.selected` and `.focused` on the `<tr>`. A page's
stylesheet adds only what is its own, such as a thumbnail's size or a
sticky header's offset, never a font size, a padding or a row colour.

The dialog is what a reader already knows from Finder and Explorer:

- Places down the side — the folder `dgs` opened at when it is not the home
  directory, *Home*, the folders under it a document is likely to be in, and,
  on macOS, each mounted volume. Only folders that are there are listed, and
  the one being browsed is marked.
- One size, whatever is in the folder: a share of the window — 68% of its
  width, 72% of its height, within a floor and a ceiling — not a size the
  contents decide. A folder of three files and a folder of three hundred draw
  the same dialog. Everything inside gives way to it: the rows that do not fit
  scroll, a long message from the page scrolls after a few lines, and a deep
  path is cut to one line rather than wrapping. The dialog is never taller
  than the window, because a dialog whose top is off the screen cannot be
  cancelled.
- The corner **drags it to another size**, and that size is kept for the next
  dialog, as the sort order and the hidden-file toggle are. A reader who wants
  a taller listing says so once.
- A bar over the listing: `↑` to the folder above, an editable full path, and `↻`.
  The **Edit path** button opens the path editor from the folder breadcrumbs;
  Tab reaches the button, and Enter or Space activates it.
  Enter opens the typed folder; relative paths start in the current folder and
  `~` names home. Tab fills the common prefix of matching folders; suggestions
  allow choosing among matches. Escape restores the current path.
- Right-click a file or folder to **Rename**, or press **F2**. Open and Save
  share the inline editor when the server permits writes. Enter commits;
  Escape abandons the edit. An existing name is refused.
- Three columns — *Name*, *Date Modified*, *Size*. Clicking a heading sorts by
  it, clicking it again turns the order round, marked `^` or `v`. A name sorts
  the way it reads, so `2` comes before `10`. Folders stay above files, and
  the choice is kept for the next dialog.
- A **filter** over the file types, named by the page: `GPX files`, `All
  files`. Folders are listed whatever the filter, because the dialog browses
  through them. Beside it, a *Hidden files* toggle, also kept between dialogs.
- Keys as a file manager answers them: the arrows move the selection, Right
  steps into a folder, Left or Backspace goes up, typing jumps to the row whose
  name starts that way, Enter confirms, Esc cancels. Double-clicking a folder
  opens it; double-clicking a file confirms.
- One action button, and Cancel. Clicking a folder marks where the reader is,
  to step into or rename; it is never what an open answers, so the button stays
  off until a file is marked, unless the page asked for a folder. Opening
  answers one path, or several when the page asks for several — Shift extends the selection, Cmd or Ctrl adds one
  row. Saving answers the folder being browsed and the name that was typed.
  The dialog only chooses a path: writing it stays the server's work.
- A **preview** beside the listing, in open and save alike: the one marked
  file as it is — a PDF in the browser's own viewer, an image, the first
  64 KB of a text file — or a note saying why there is nothing to show.
  *Preview* in the bar turns it off and on, and the choice is kept in the
  browser. Which files can be shown is `filebrowse.PreviewKind`'s to say,
  and `GET /ui/files/preview` answers only those, so it is never a way to
  fetch any other file.

Saving adds what a save dialog has and an open dialog does not:

- A **name field** under the listing. Clicking a file puts its name there, so
  writing over a file is picking it. A name is one entry of the folder being
  browsed: a name holding `/` or `\` is refused rather than followed.
- The **filter's extension** is added when the name was typed without one, and
  changing the filter changes the extension with it — the name stays, the type
  follows the choice.
- **New Folder** in the bar. The name is typed on a row of its own at the top
  of the listing, where the folder will be. A name already taken is refused:
  nothing is replaced or merged.
- **F2** renames the one row that is selected, in place. It stays in its
  folder, and a name already taken is refused, so renaming never replaces
  anything. Enter commits, Esc gives up without cancelling the dialog.
- A name that is **already a file** is confirmed — *Replace the file?* — before
  it is answered. A name that is already a **folder** is refused outright: a
  save never replaces a folder. A page whose server will not write over a file
  turns the confirmation off, and then a name already taken is refused too: the
  dialog never answers a path the write would be refused for.

Two rules keep the module worth having:

- A page never re-declares a shared token and never hard-codes a value a token
  carries. A test walks every stylesheet `dgs` serves and fails on a `var(--x)`
  that `tokens.css` does not declare and the page does not declare itself.
- A page declares a token of its own only for something no other page has —
  the purple the GPX page marks hand-removed points with. When a second page
  wants it, it moves into `tokens.css`.

Every page `dgs` serves is light only. The system has one surface vocabulary,
and a second set of values for a dark one is not part of it.


## Overview

HP reads like a long-running consumer-electronics catalog crossed with an enterprise-software product page. The whole system sits on **pure white** (`{colors.canvas}` — `#ffffff`) with thin gray panels (`{colors.cloud}` / `{colors.fog}`) for alternating section bands. There is one chromatic action color — **HP Electric Blue** (`{colors.primary}` — `#024ad8`) — and one ink color (`{colors.ink}` — `#1a1a1a`); together they do ninety percent of the work. Type is a single family across every surface: **Forma DJR Micro**, HP's bespoke geometric grotesque, set at weight 500 for headlines and 400 for body — clean, neutral, slightly mechanical.

The signature gesture is **angular blue chevrons** — sharp 0-radius slashes derived from the HP wordmark's pair of parallel slashes — that anchor the homepage hero, the laptop-page hero, and the printer pricing page. They appear on the left and right edges of the primary banner card, layered behind product photography. Outside those decorative slashes, every other surface is rectilinear with **soft 8–16px corners** on cards and a 4px corner on buttons.

The system breaks into three voice modes: a **white commercial body** for product browsing (cards, category icons, pricing tiers); a **dark navy slab** (`{colors.ink}` near-black) for testimonial bands, the closing "How can we help?" footer-prelude, and the page footer; and a **light fog band** (`{colors.cloud}` / `{colors.fog}`) for utility sections like comparison strips and FAQ accordions. The blue accent appears only on filled CTAs, link text, the chevron decorations, and the active price-stamp on a featured tier — never as a section background.

**Key Characteristics:**
- Pure white canvas (`{colors.canvas}`) with deep ink (`{colors.ink}`) running every body surface; light fog bands (`{colors.cloud}`, `{colors.fog}`) alternate for section rhythm
- HP Electric Blue (`{colors.primary}`) is the lone CTA fill and link color; it appears at most twice per viewport
- Bespoke Forma DJR Micro across every surface — display, body, button, caption — at weights 400 / 500 / 600 / 700
- Cards round at `{rounded.xl}` (16px) for product/pricing tiles; buttons sit at `{rounded.md}` (4px) with capitalize labels
- Geometric blue chevrons (`{colors.primary}` rectangles cut at 45°) frame hero photography and reinforce the wordmark
- Dark-navy slabs (`{colors.ink}`) close every page rhythm — testimonial bands, "how can we help?" prelude, and the footer
- Section rhythm: utility-strip → top nav → white body → cloud-band → ink slab → cloud-band → ink footer

## Colors

> **No Interaction sub-section.** Hover colors are silently filtered. Allowed sub-sections: Brand & Accent, Surface, Text, Semantic.

### Brand & Accent
- **HP Electric Blue** (`{colors.primary}` — `#024ad8`): the system's lone signal — primary CTA fill, link color, chevron-decoration fill, active sub-nav indicator. Reserved.
- **Bright Blue** (`{colors.primary-bright}` — `#296ef9`): a slightly lighter variant used inside dark slabs (testimonial-card buttons, dark-band CTA links) where the deeper blue would muddy.
- **Deep Navy** (`{colors.primary-deep}` — `#0e3191`): pressed state for the primary CTA and the visited-link color.
- **Soft Blue** (`{colors.primary-soft}` — `#c9e0fc`): pale-blue surface used inside customer-story cards and selection chips.

### Surface
- **Canvas** (`{colors.canvas}` — `#ffffff`): the universal page background. White, full opacity.
- **Paper** (`{colors.paper}` — `#ffffff`): card surfaces — same white as canvas, with hairline borders or shadows providing the lift.
- **Cloud** (`{colors.cloud}` — `#f7f7f7`): the lightest gray section band, used for alternating-row backgrounds and product-feature card groups.
- **Fog** (`{colors.fog}` — `#e8e8e8`): a slightly darker gray surface band, used for FAQ outer panels and the "Trending laptops" header strip.
- **Steel** (`{colors.steel}` — `#c2c2c2`): hairline border used on outlined elements with stronger emphasis (focus states, active filter).
- **Bloom Coral / Bloom Rose** (`{colors.bloom-coral}` / `{colors.bloom-rose}` — `#ff5050`, `#f9d4d2`): the "Get 25% off" sale-tag chip + soft pink lifestyle accent on the sale hero.
- **Storm Mist / Sea / Deep** (`{colors.storm-mist}`, `{colors.storm-sea}`, `{colors.storm-deep}` — `#8ebdce`, `#7fadbe`, `#356373`): the teal-storm tones reserved for the printer-plan illustration backdrop and supporting infographic accents.

### Text
- **Ink** (`{colors.ink}` — `#1a1a1a`): the universal text color on white surfaces — headlines, body, button labels, navigation.
- **Ink Deep** (`{colors.ink-deep}` — `#000000`): pure black used for the wordmark and 1px hairline strokes around badge outlines.
- **Ink Soft** (`{colors.ink-soft}` — `#292929`): an alternate near-black used inside dark-navy slabs as a subtle textural shift.
- **On Ink** (`{colors.on-ink}` — `#ffffff`): pure white used for headline and body text on every dark-navy slab.
- **Charcoal** (`{colors.charcoal}` — `#3d3d3d`): muted body color on white surfaces — secondary descriptions, fine-print disclaimers.
- **Graphite** (`{colors.graphite}` — `#636363`): smaller-print color, used for legal lines and timestamp metadata.

### Semantic
- **Bloom Deep** (`{colors.bloom-deep}` — `#b3262b`) + **Bloom Wine** (`{colors.bloom-wine}` — `#5a1313`): error and discount-emphasis colors. The deep brick reads as "sale" or "destructive" depending on placement.
- **Storm Deep** (`{colors.storm-deep}` — `#356373`): used as a neutral status accent (e.g., printer-plan tier "Versatile" tier color).

## Typography

### Font Family

The voice is **single-family**: Forma DJR Micro (HP's bespoke geometric grotesque, fallback Arial) across every surface — display, body, button, caption. Forma DJR Micro is a wide, slightly rounded grotesque designed at small optical sizes to stay legible at UI-chrome scale. HP runs it at weight 400 for body, 500 for display headlines, 600/700 for emphasis and button labels.

The 16/14/12-px caption tier carries the catalog metadata — model numbers, spec rows, fine print — at weight 400 with a 1.4–1.5 line-height. Button labels lift to weight 600/700 with positive 0.5–1.1px letter-spacing and uppercase transform — the only place the system tracks letters.

### Hierarchy

| Token | Size | Weight | Line Height | Letter Spacing | Use |
|---|---|---|---|---|---|
| `{typography.display-xxl}` | 72px | 500 | 1.0 | 0 | Hero headline (homepage, laptop hub) |
| `{typography.display-xl}` | 56px | 500 | 1.0 | 0 | Section headlines on landing pages |
| `{typography.display-lg}` | 44px | 500 | 1.0 | 0 | Sub-section headlines on shop pages |
| `{typography.display-md}` | 32px | 500 | 1.0 | 0 | Promo strip headlines, FAQ section headers |
| `{typography.display-sm}` | 24px | 500 | 1.17 | 0 | Card titles, pricing-tier names |
| `{typography.display-xs}` | 20px | 500 | 1.0 | 0 | Inline list headers, accordion labels |
| `{typography.body-lg}` | 18px | 400 | 1.33 | 0 | Lead paragraphs |
| `{typography.body-md}` | 16px | 400 | 1.38 | 0 | Default body |
| `{typography.body-emphasis}` | 16px | 500 | 1.38 | 0 | Bolded run-in copy |
| `{typography.caption-md}` | 14px | 400 | 1.5 | 0 | Specs, metadata, captions |
| `{typography.caption-bold}` | 14px | 700 | 1.3 | 0 | Sale tags, in-card highlights |
| `{typography.caption-sm}` | 12px | 400 | 1.33 | 0 | Footnotes, legal lines |
| `{typography.link-md}` | 16px | 500 | 1.38 | 0 | Inline link emphasis |
| `{typography.button-md}` | 14px | 600 | 1.4 | 0.7px | Primary/secondary button labels (uppercase) |
| `{typography.button-sm}` | 12.6px | 700 | 1.0 | 0.126px | Compact button labels in tight cells |
| `{typography.price-md}` | 24px | 500 | 1.17 | 0 | Tier and product price stamps |

### Principles

The typographic decision worth flagging: HP runs **weight 500 for every display size**, including the largest 72px hero headline. Most editorial systems jump to 600/700 at hero scale; HP doesn't. The result feels open and approachable rather than commanding — appropriate for a brand that sells across consumer, SMB, and enterprise audiences in the same catalog.

Forma DJR Micro's rounded-grotesque shapes do most of the warmth. There's no italic in the system except inside legal disclaimers; emphasis is carried by weight (500 → body-emphasis, 700 → caption-bold) instead.

### Note on Font Substitutes

Forma DJR Micro is proprietary (Commercial Type / Mark Caneso). Closest open-source substitutes:
- **Inter** at weights 400 / 500 / 600 / 700 — slightly narrower than Forma DJR Micro; bump font-size by ~3% to compensate
- **Manrope** at weights 400 / 500 / 600 / 700 — closer in proportion, gentler curves; use directly with no metric adjustment
- **Roboto** at weights 400 / 500 / 700 — flatter character; use as last-resort fallback

`dgs` uses **Inter**, embedded in the binary. Manrope was tried first and read too thin at the 11–13px UI sizes the pages use; Inter's larger x-height and tabular figures hold up there.

When swapping, set body line-height to 1.4 and display line-height to 1.0 explicitly — the Forma DJR Micro line-height numbers are tight, and most substitutes default looser.

## Layout

### Spacing System

- **Base unit**: 8px. Smaller half-step at 4px. The scale is gentle — most card padding lands at 16px or 24px; section gap at 80px.
- **Tokens (front matter)**: `{spacing.xxs}` 4px · `{spacing.xs}` 8px · `{spacing.sm}` 12px · `{spacing.md}` 16px · `{spacing.lg}` 20px · `{spacing.xl}` 24px · `{spacing.xxl}` 32px · `{spacing.section}` 80px
- **Section padding**: `{spacing.section}` (80px) vertical between major bands on desktop; collapses to ~48px on mobile.
- **Card internal padding**: `{spacing.xl}` (24px) for product cards; `{spacing.xxl}` (32px) for promo strips and feature cards; `{spacing.md}` (16px) for compact article tiles.
- **Gutter**: `{spacing.xl}` (24px) between grid columns at desktop; `{spacing.md}` (16px) on tablet/mobile.

The 80px section gap is the universal rhythm constant — it appears between every major homepage band, between the hero and the comparison table on the printer-plan page, and between feature rows on the laptop-shop page.

### Grid & Container

- **Desktop max-width**: 1366px content container with full-bleed-on-canvas section backgrounds.
- **Hero**: a single full-width photo card (homepage and laptop-hub hero) with the headline overlay positioned upper-left or upper-right.
- **Product family grid**: 4 columns at >1200px, 3 at 1024–1199px, 2 at 768–1023px, 1 below 768px.
- **Pricing tiers**: 4 columns at >1024px, 2x2 grid at 768–1023px, single-column accordion below 768px.
- **Footer**: 5-column link grid at >1024px, collapsing to 2-column then accordion on mobile.

### Whitespace Philosophy

Whitespace is **commercial-clean** — generous around hero photography, tight around catalog spec rows. Product cards leave breathing room above and below the photo (≥32px) so the laptop or printer reads as a hero shot rather than a thumbnail. The fine-print disclaimer regions (legal, footnote rows) tighten line-height to 1.3 and shrink type to 11–12px so the bulk of fine print stays compact.

## Tool Density

The scale above is the marketing scale — a 44px CTA, 16px body, an 80px band
between sections. The pages `dgs` serves are not that. They are workspaces: a
file tree, a map, a timeline, a graph and its key, all on screen at once,
where a row costs vertical space the reader needs for the work.

So the system has two layers. The **semantic layer** — colour, radius,
elevation, type family — is the one above, and every page uses it unchanged.
The **density layer** replaces size only, and only on these pages:

| Token | Value | Replaces |
|---|---|---|
| `--font-size-ui` | 13px | `{typography.body-md}` as the default body size |
| `--font-size-sm` | 12px | secondary rows, fields, table cells |
| `--font-size-xs` | 11px | metadata, panel headings, captions |
| `--font-size-title` | 14px | a page or panel title |
| `--line-height-ui` | 1.4 | body line-height |
| `--control-height` | 26px | the 44px button height |
| `--control-height-sm` | 24px | icon buttons and compact fields |
| `--bar-height` | 40px | the top bar's row |
| `--status-height` | 22px | the status bar's row, thinner: text only, nothing to click |
| `--row-pad-y` / `--row-pad-x` | 4px / 8px | the 24px card padding, for a list row |
| `--gap-row` | 6px | the gap between rows in a list |

Controls are styled once, in the shared `controls.css`: every one-line
field and every select, wherever it sits — a filter bar, a detail panel, a
rule, a dialog — is `--control-height` high with its text centred, and every
button is one of `.button`, `.icon-button`, `.text-button` or `.chip`. A
page's stylesheet places a control and sizes its width; it never sets a
control's height, padding, border, radius, background or font.

Shared workspace variants in `controls.css` cover modes (`.ui-mode`),
underlined tabs (`.ui-tab`), inline row icons (`.ui-row-icon`), divided icon
groups (`.ui-icon-group`), map controls (`.ui-map-tool`, `.ui-map-button`,
`.ui-map-nav`) and divider triangle grips (`.ui-fold-hide`, `.ui-fold-show`).
These explicit variants preserve the confirmed compact editing interface.
`.compact-controls` uses 22px actions and fields for dense editing groups.
Map controls use 29px square targets; their SVGs use 16px artwork and the
standard Lucide stroke of 2. Pages position these variants without reskinning
them. The GPX page applies its confirmed 90% density to all served styles.

What does not change: the palette, the radius scale (buttons at
`{rounded.md}`, containers at `{rounded.lg}` and `{rounded.xl}`), the
elevation levels, and the rule that `{colors.primary}` stays scarce. A dense
page earns its density by giving up size, not by giving up the language.

Touch targets are the documented exception the other way: these pages are
driven by a pointer on a desktop, so the 44×44px minimum applies to a page
built for touch, not to the workspace chrome.

## Rows: hover, selection, focus

A list row can be under the pointer, picked out for a command, and the one
being looked at, all at once, so the three are drawn as three different
things and none of them hides another:

| State | Treatment | Token |
|---|---|---|
| Hover | The row's background goes to the lightest gray. | `--hover` |
| Selected | The row's background goes to soft blue. | `--selected` |
| Selected and hovered | The same blue a step deeper — never the hover gray, which would take the selection off the row under the pointer. | `--selected-hover` |
| Focused | A band down the row's left, in the colour of the thing itself where the thing has one — the track's colour on the GPX page — widened, over the lightest gray, with the name in ink. A second wash of blue would say the same as the selection and read as one state; a band and a colour say a different thing. Where the thing's colour can be changed, that band is the colour control itself, so the colour is set where it is shown and the row needs no swatch beside the name. | the thing's own colour, `--primary` where it has none |

The trap is specificity, not colour: `.list li:hover` is more specific than a
single state class, so a rule written as `.row.selected` alone loses to it and
the selection disappears under the pointer. A selected row states its hover
itself.

## Elevation & Depth

| Level | Treatment | Use |
|---|---|---|
| 0 — Flat | No border, no shadow. | Section bands (white, cloud, fog), full-bleed photo heroes |
| 1 — Hairline | 1px solid `{colors.hairline}` (`#e8e8e8`) border, no shadow. | Outlined buttons, comparison-table cells, FAQ accordion outers |
| 2 — Soft Lift | `0 2px 8px rgba(26, 26, 26, 0.08)`. | Product cards, pricing-tier columns, customer-story tiles |
| 3 — Floating Modal | `0 8px 24px rgba(26, 26, 26, 0.12)`. | Add-to-cart drawer, mobile-nav sheet, image zoom modal |

The system is mostly flat — depth is communicated by **color contrast** (cloud-band vs. white card on the same band) rather than shadow elevation. The Soft Lift level is the workhorse for the catalog — every product tile and pricing column gets it; nothing else does. Modal-floating is rare and reserved for transient overlays.

### Decorative Depth

The system's most distinctive depth gesture is the **HP blue chevron pair** — two angular `{colors.primary}` slashes (no radius, no shadow) that sit on the left and right of the homepage hero card and the laptop-shop hero. They're not decorative noise; they're a literal echo of the HP wordmark's two parallel slashes, scaled up to architectural size. Treat them as a brand artifact, not a generic geometric flourish.

Photography on the homepage and laptop-shop pages frames product imagery inside `{rounded.xl}` (16px) containers with a soft 1px hairline. Lifestyle photography (testimonials, "How HP works for X") sits full-bleed inside dark-navy slabs without rounding.

## Shapes

### Border Radius Scale

| Token | Value | Use |
|---|---|---|
| `{rounded.none}` | 0px | Hero chevron decorations, full-bleed photo heroes, marquee strips |
| `{rounded.xs}` | 2px | Secondary chip backgrounds, sale-tag pills |
| `{rounded.sm}` | 3px | Default secondary CTA radius (small touch zones) |
| `{rounded.md}` | 4px | Primary buttons, secondary buttons, text inputs |
| `{rounded.lg}` | 8px | Badge pills, category-icon cards, FAQ row containers |
| `{rounded.xl}` | 16px | Product cards, pricing tiers, customer-story tiles, photo frames |
| `{rounded.pill}` | 9999px | Category sub-nav tabs, search-pill input, filter chips |

The system maintains a clear two-tier philosophy: **buttons stay sharp** (4px, almost rectilinear) while **cards and photo frames stay soft** (16px). This split is the visual signature — sharp interactive elements against softer container surfaces.

### Photography Geometry

Hero photography sits in `{rounded.xl}` (16px) frames with no border. Product family thumbnails inside the laptop-grid are 1:1 (square) on a `{colors.canvas}` background, padded so the laptop is shown at ~70% of the frame. Customer-story photography uses 16:9 inside the same `{rounded.xl}` frame. There are no full-bleed circular avatars; testimonial avatars are 4px-rounded squares.

## Buttons and dangerous actions: doc's pages are the reference

Every page uses the same few buttons, as `/ui/controls.css` draws them; the
`dgs doc` pages set how they look, and a page that differs is brought into
line rather than the other way round. A page does not restyle them.

| Class | For |
| --- | --- |
| `.action` (or `.button.primary`, the same) | The one action a view is about — Save, Import, Export. Filled blue, semibold. |
| `.button.secondary` | `button-outline-ink`: an action beside the primary one that must still read as a button — Save tags, Open, Replace PDF…, Retire. Ink text in an ink frame, filled ink under the pointer. |
| `.link-button` | `button-text-link`: a quiet action in a heading or a row, one that goes somewhere or finds something — Change type…, Whole tree's log…, Find similar. Blue text, no box. |
| `.button` | The older hairline box on paper. A page moving to the two above leaves it; a new page does not use it. |
| `.small-button` | With `.button`, an action on one row of a list: Remove, Take out. |
| `.button.danger` | Delete, discard, move to the trash: red outline, red fill under the pointer. |
| `.chip` | A setting, not an action: a filter, a mode. |

A dialog ends the same way: Cancel is a `.button`, the answer an `.action`,
or a `.button.danger` when the answer destroys something. A `.chip` is never
an action, however blue it would look.

A dangerous action is never beside the ordinary ones. It lives in a
`.danger-zone` — a red frame on a faint red ground, at the end of the panel it
belongs to — with a red heading and a `.danger-note` saying exactly what
happens ("moves into the trash; nothing is erased"). Where losing it would be
more than a click to undo, the button stays disabled until the name of what it
acts on is typed: `guardByName` from `/ui/confirm.js`. A danger zone that
cannot act says why, in its note, instead of disappearing.

## Components

> **No hover states documented.** Every component spec below documents only Default and Active/Pressed states. Variants live as separate front-matter entries.

### Buttons

**`button-primary`** — the lone HP Electric Blue CTA
- Background `{colors.primary}`, text `{colors.on-primary}`, type `{typography.button-md}` (uppercase, 0.7px tracking), padding `{spacing.sm} {spacing.xl}` (12 × 24), height 44px, rounded `{rounded.md}`
- Pressed state `button-primary-pressed` — background `{colors.primary-deep}`, same text
- Disabled state `button-primary-disabled` — background `{colors.steel}`, white text
- Used for: "Buy now", "Shop now", "Get a printer", primary form submit

**`button-ink`** — black filled CTA
- Background `{colors.ink}`, text `{colors.on-primary}`, padding `{spacing.sm} {spacing.xl}`, height 44px, rounded `{rounded.md}`, type `{typography.button-md}`
- Used for: "Buy now" on dark photo overlays, secondary primary actions where the blue would clash with imagery

**`button-outline`** — blue-text outlined CTA
- Background `{colors.canvas}`, text `{colors.primary}`, 1px `{colors.primary}` border, padding `{spacing.sm} {spacing.xl}`, height 44px, rounded `{rounded.md}`
- Used for: "Compare", "Customize", "Learn more" — secondary actions on white surfaces

**`button-outline-ink`** — black-text outlined CTA
- Background `{colors.canvas}`, text `{colors.ink}`, 1px `{colors.ink}` border, padding `{spacing.sm} {spacing.xl}`, height 44px, rounded `{rounded.md}`
- Used for: "View" buttons inside product family card grids — neutral against the blue primary

**`button-text-link`** — inline blue link with underline
- Background `{colors.canvas}`, text `{colors.primary}`, type `{typography.link-md}`, padding `{spacing.xxs} 0`
- Used for: "See details", "Read more" inside cards and disclaimer rows

### Cards & Containers

**`card-product`** — the workhorse product tile
- Background `{colors.canvas}`, rounded `{rounded.xl}` (16px), padding `{spacing.xl}` (24px), Soft Lift shadow
- Layout: hero photo (1:1 ratio) on top, title in `{typography.display-xs}`, spec rows in `{typography.caption-md}`, price in `{typography.price-md}`, CTA pinned to bottom
- Used for: laptop catalog cards, desktop catalog cards

**`card-product-feature`** — full-row feature card with photo + copy
- Background `{colors.cloud}`, rounded `{rounded.xl}`, padding `{spacing.xxl}` (32px)
- Layout: photo on the left (50% width), copy on the right with section eyebrow + title + body + CTA pair
- Used for: "Trending laptops" feature rows, "Shop these must haves"

**`card-pricing-tier`** + **`card-pricing-tier-featured`**
- Background `{colors.canvas}`, rounded `{rounded.xl}`, padding `{spacing.xl}`, Soft Lift shadow
- Tier name in `{typography.display-sm}`, monthly price in `{typography.display-md}` with `{typography.caption-md}` cadence, page count caption, full feature list, primary CTA
- Featured tier carries `{colors.primary}` text accent on the price-stamp + a `{colors.primary}` thin top border instead of a colored card background — never inverted to dark

**`card-customer-story`** — the three-up testimonial tile
- Background `{colors.canvas}`, rounded `{rounded.xl}`, padding `{spacing.md}` (16px), Soft Lift shadow
- 16:9 photo at top in `{rounded.xl}` frame, quote excerpt in `{typography.body-md}`, attribution row at the bottom
- Used in the "See what our customers say" homepage section

**`card-article-tile`** — the four-up "Latest from HP" tile
- Background `{colors.canvas}`, rounded `{rounded.xl}`, padding `{spacing.md}`, Soft Lift shadow
- 16:9 thumbnail at top, date eyebrow in `{typography.caption-sm}`, title in `{typography.body-emphasis}`, "Read more" link

**`card-category-icon`** — the small icon-and-label card in the homepage "Our Products" row
- Background `{colors.canvas}`, rounded `{rounded.lg}` (8px), padding `{spacing.md}`
- 48px icon at top, label in `{typography.body-emphasis}` below
- Used for: Laptops, Desktops, Printers, Computer Tools, Accessories, Enterprise Solutions

**`hero-promo-card`** — the homepage hero card with chevron decorations
- Background `{colors.canvas}`, rounded `{rounded.xl}`, padding `{spacing.xxl}` (32px)
- Photography occupies left half; copy block (eyebrow + headline + price stamp + CTA pair) occupies right half
- Flanked by `chevron-decoration` blue slashes outside the card's bounding box on left and right edges

**`promo-strip-dark`** — the inline dark navy promo block
- Background `{colors.ink}`, text `{colors.on-ink}`, rounded `{rounded.xl}`, padding `{spacing.xxl} 48px`
- Used for: "When did work start getting in the way of work?" mid-page promo, the SMB testimonial slab

### Inputs & Forms

**`text-input`** + **`text-input-focused`**
- Background `{colors.canvas}`, text `{colors.ink}`, rounded `{rounded.md}`, padding `{spacing.sm} {spacing.md}`, height 44px
- 1px `{colors.steel}` border in default; gains 1px `{colors.ink}` border on focus (no halo)

**`text-input-search`** — pill search in the top nav
- Background `{colors.canvas}`, rounded `{rounded.md}`, padding `{spacing.sm} {spacing.md}`, height 40px, 1px `{colors.steel}` border, magnifying-glass icon at right

**`badge-pill-ink`** — filled tag pill
- Background `{colors.ink}`, text `{colors.on-primary}`, rounded `{rounded.lg}`, padding 6px 12px, type `{typography.body-md}`
- Used inline next to product titles to mark "New" or featured indicators

**`badge-pill-outline`** — outlined tag pill
- Background `{colors.canvas}`, text `{colors.ink}`, 1px `{colors.ink}` border, rounded `{rounded.lg}`, padding 6px 12px

**`badge-sale-coral`** — the sale price-stamp
- Background `{colors.bloom-coral}`, text `{colors.on-primary}`, rounded `{rounded.sm}`, padding `{spacing.xxs} {spacing.xs}`, type `{typography.caption-bold}`
- Used for: "Save $200", "25% off" overlay tags on hero promo cards

### Navigation

**`utility-strip`** — the top-of-page utility bar
- Background `{colors.ink}`, text `{colors.on-primary}`, height 36px, padding 0 {spacing.xl}, type `{typography.caption-md}`
- Holds: country/locale picker, "For Business / For Home" toggle, "Sign in" link, cart link

**`nav-bar-top`** — desktop top nav (sits below utility strip)
- Background `{colors.canvas}`, height 64px, padding 0 32px
- Layout: HP wordmark logo flush left → middle category list (Laptops / Desktops / Printers / Accessories / Solutions / Support) → right slot with Search field, Sign-in link, Cart icon
- 1px `{colors.hairline}` bottom border separates nav from page

**`nav-link`**
- Background `{colors.canvas}`, text `{colors.ink}`, type `{typography.body-md}`, padding `{spacing.xs} {spacing.md}`
- Active page draws a 2px `{colors.primary}` underline below the text baseline

**Top Nav (Mobile)**
- Same height, hamburger icon replaces the middle category list, Search and Cart stay visible
- Drawer expands as a full-canvas sheet with `{typography.body-lg}` link list and a sticky Sign-in CTA at bottom

**`category-tab`** + **`category-tab-active`** — the pill sub-nav
- Default: background `{colors.canvas}`, text `{colors.ink}`, type `{typography.body-emphasis}`, rounded `{rounded.pill}`, padding `{spacing.xs} {spacing.lg}`
- Active: background `{colors.ink}`, text `{colors.on-primary}`, same rounding
- Used on the laptop-shop page for "All / Trending / On Sale" filtering, and on the homepage "How can we help?" closing band

### Signature Components

**`chevron-decoration`** — the geometric blue slash motif
- Background `{colors.primary}`, rounded `{rounded.none}`, no shadow
- Renders as a sharp parallelogram cut at ~60° angle, sized to the height of the hero card it flanks
- Reserved for hero bands and full-page banners — never decorative noise inside cards

**`faq-row`** — the accordion row on the printer-plan FAQ
- Background `{colors.canvas}`, rounded `{rounded.lg}`, padding `{spacing.lg} {spacing.xl}`, type `{typography.body-emphasis}`
- 1px `{colors.hairline}` divider between rows; chevron-down icon on the right collapsed, chevron-up when expanded
- Body answer renders inside the same row container in `{typography.body-md}` after expansion

**`help-band-dark`** — the closing "How can we help?" prelude band
- Background `{colors.ink}`, text `{colors.on-primary}`, padding 64px {spacing.xl}
- Layout: large lifestyle photograph as the band background (low-opacity) with chip-style category tabs centered: Browse Topics / Live Chat / Contact / Diagnose / Order Status

**`footer-dark`**
- Background `{colors.ink}`, text `{colors.on-primary}`, type `{typography.body-md}`, padding 64px {spacing.xl}
- 5-column link grid (Company / Shop / Support / Resources / Connect) with `{typography.body-emphasis}` headers and `{typography.caption-md}` link rows
- Bottom strip carries social icons, language picker, and legal lines in `{typography.caption-sm}` muted to `{colors.steel}`

## Do's and Don'ts

### Do
- Reserve `{colors.primary}` for the primary CTA, link color, and `chevron-decoration` motif — at most twice per viewport
- Set every headline in Forma DJR Micro at weight 500 with line-height 1.0 — resist the urge to bump weight at hero scale
- Use `{rounded.xl}` (16px) for cards and photo frames; `{rounded.md}` (4px) for buttons and inputs — keep the two-tier split sharp
- Pair white `{colors.canvas}` body bands with `{colors.cloud}` (`#f7f7f7`) alternating bands; let the gray do the breathing
- Close every page rhythm with a dark-navy `{colors.ink}` slab — the "How can we help?" prelude + footer
- Set button labels in uppercase with `{typography.button-md}` (0.7px tracking) — the only place the system tracks letters
- Use Soft Lift shadow exclusively for product cards and pricing tiers — leave section bands flat
- Frame product photography inside `{rounded.xl}` containers; never use full-bleed circular masks

### Don't
- Don't introduce secondary saturated colors outside `{colors.primary}` family + the `bloom-coral` sale-tag and `storm` printer-plan accents
- Don't apply heavy material shadows — depth is via color contrast (cloud vs. white) and Soft Lift only
- Don't round buttons above `{rounded.md}` (4px); a soft 8px+ button reads as a different brand
- Don't run Forma DJR Micro below 12px — small caption at 11px is the floor
- Don't use the chevron decoration as inline noise; it is a hero-only architectural element tied to the wordmark
- Don't drop ink text opacity to create hierarchy — switch surface or shift to `{colors.charcoal}` / `{colors.graphite}` instead
- Don't replace the HP wordmark with a generic sans lockup; the wordmark is a custom mark with its own ratio

## Responsive Behavior

### Breakpoints

| Name | Width | Key Changes |
|---|---|---|
| Mobile | < 480px | Single-column stack; hamburger nav; section padding drops to ~48px; hero serif scales to ~36px |
| Mobile-Large | 480–767px | Same column count; hero scales to ~44px; pricing tiers stack vertically |
| Tablet | 768–1023px | 2-column product grid; pricing 2x2; nav still full text labels |
| Desktop | 1024–1279px | 3-column product grid; 4-column pricing; full nav |
| Desktop-Large | ≥ 1280px | 4-column product grid; 1366px content max-width with full-bleed bands |

### Touch Targets

Every interactive element clears 44×44px on mobile. `button-primary` at 44px height + 24px horizontal padding meets WCAG-AAA touch target. `category-tab` at 8px 20px padding bumps to 12px 24px on touch screens. Nav-link tap areas extend invisibly beyond the text run to the full 44px row height. Sticky cart/sign-in icons in the top nav use 44×44 invisible hit boxes around their visible 24×24 glyph.

### Collapsing Strategy

- **Utility strip**: stays visible on every breakpoint; dropdowns collapse into a single "Account" icon below 768px
- **Top nav**: middle category list collapses into a hamburger drawer below 1024px; the right-side Search + Sign-in + Cart stay visible
- **Hero**: stays single-column at every breakpoint; chevron decorations shrink to ~60% size on tablet and disappear entirely on mobile
- **Product family grid**: 4 → 3 → 2 → 1 column as breakpoints shrink; cards keep `{rounded.xl}` corners at every size
- **Pricing comparison table**: 4-column grid on desktop collapses to 2x2 on tablet, then stacks into individual accordion-style cards on mobile
- **Footer**: 5-column link grid → 2-column tablet → single-column accordion on mobile; HP wordmark stays flush left

### Image Behavior

Hero photography uses `{rounded.xl}` containers at every breakpoint. The chevron decorations vanish on mobile; the underlying photo card centers in the viewport. Lifestyle photography in the testimonial and "how-can-we-help" bands maintains 16:9 ratio with horizontal cropping rather than letterboxing on mobile. There are no art-direction crop swaps between desktop and mobile — the same image is used at every size.

## Iteration Guide

1. Focus on ONE component at a time; resist refactoring an entire section in one pass
2. Reference component names and tokens directly (`{colors.primary}`, `{typography.display-xxl}`, `{rounded.xl}`, `card-product`) — do not paraphrase to hex/px in prose
3. Add new variants as separate component entries (`-pressed`, `-disabled`, `-focused`); never bury state inside prose
4. Default body to `{typography.body-md}`; reach for `{typography.body-emphasis}` for run-in bolds; keep display sizes for true heading roles
5. Keep `{colors.primary}` scarce — at most two flame elements per viewport (one CTA + one chevron decoration). Three flame items in one viewport is over-saturation
6. When introducing a new section band, choose from `{colors.canvas}` / `{colors.cloud}` / `{colors.fog}` / `{colors.ink}` — six pre-defined surface modes is the entire surface vocabulary

File explorer workspace rows can use `.ui-file-row`: 28px height for both parent and child items, with the shared small text size. Pages supply indentation and column layout without increasing the child row height.

Disabled secondary buttons keep an opaque graphite outline and cloud surface; only their text becomes steel. Disabling an action must not make its button boundary disappear into the workspace.

Pages can wrap number inputs with `numberStepper` from `controls.js` to offer
stacked decrease and increase buttons inside the field. Each arrow’s entire
upper or lower half is clickable, without adding width. Native stepping preserves
minimum, maximum and step constraints; `step="any"` buttons change by one.
