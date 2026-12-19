# File Explorer Design

## Purpose

File Explorer is the shared file and directory selector for every interactive `dgs` command. It is a reusable Bubble Tea component rather than an app-owned workspace.

Read [`tui.md`](tui.md) first for the shared shell, keyboard, status-bar, and parameter-form conventions. This document defines the File Explorer-specific behavior.

The component owns:

- Directory loading and cached tree state.
- Focus, scrolling, disclosure, and keyboard navigation.
- Context filters and selection validation.
- File operations and their temporary input or confirmation state.
- Direct path input and completion.
- Tree-row presentation and colors.

The calling command owns the surrounding field label, opens and sizes the floating selector, configures what may be selected, and receives the selected path. It must not start a nested Bubble Tea program.

## Presentation

Display the Explorer as a floating selector over the calling parameter form. It has a title at the upper left and the active filter at the upper right:

```text
╭────────────────────────────────────────────────────────────╮
│FILE EXPLORER · SOURCE                                  DIR │
│~/Downloads                                                 │
│                                                            │
│› ▾ ~/Downloads                                             │
│    ▸ photos                                                │
│    ▸ scans                                                 │
│                                                            │
│- up  •  = root  •  / path  •  a new  •  d del  •  r ren   │
╰────────────────────────────────────────────────────────────╯
```

Use visible indentation to communicate tree depth. Keep expanded ancestors and siblings visible so the current location remains clear.

The three tree markers have distinct meanings:

```text
›  Keyboard focus
▾  Expanded directory
▸  Collapsed directory
```

An empty loaded directory may use `·`, a loading directory `…`, and a directory that could not be read `!`. Focus and disclosure state must remain understandable without color.

Use the calling panel's background for the Explorer rather than painting a separate block behind its rows. Teal identifies disclosure, the focused row has its own highlight, normal paths use high-contrast neutral text, and loading or error states use quiet or semantic colors. Preserve the hierarchy in light and dark terminals.

Use separators instead of adding a rectangle around every internal area. Temporary inputs and confirmations appear at the bottom without replacing the visible tree.

## Context filters

The caller configures what may be selected:

```text
DIR          Directories only
JPG, PNG     Files with the listed extensions
ALL FILES    Any file or directory
```

Show this compact label at the upper right of the Explorer.

In `DIR` mode, hide files. In an extension mode, keep directories visible for navigation, show only matching files, and allow only matching files to be selected. Extension matching is case-insensitive. In `ALL FILES` mode, show every file and directory and allow either to be selected; the caller tells which it received from the filesystem.

## Hidden entries

Entries whose name starts with `.` are hidden by default. `H` toggles them, reloading the tree, and while they are shown the filter label carries `· HIDDEN`, for example `ALL FILES · HIDDEN`. A caller may open the Explorer with hidden entries already shown. Navigating to a hidden path with `/` shows hidden entries, since the path would otherwise not appear. Path completion keeps its own rule and offers hidden entries only for a fragment starting with `.`.

Callers choose the appropriate filter. Command-specific filter choices belong in that command's design document.

## Tree navigation

Arrow keys and Vim keys are equivalent:

```text
Up / k         Move focus to the previous visible node
Down / j       Move focus to the next visible node
Home / gg      Move focus to the first visible node
End / G        Move focus to the last visible node
Right / l      Expand a directory; if expanded, move to its first child
Left / h       Collapse a directory; if collapsed, move to its parent
o              Toggle a directory or choose a file when valid for the filter
O              Collapse and focus the focused node's parent
w              Collapse every directory already present in the tree
-              Move the Explorer root up one directory
=              Make the focused directory the Explorer root
Enter          Choose the focused item when valid for the active filter; on a
               directory that is not selectable, expand it instead
Mouse wheel    Scroll while keeping focus in view
Primary click  Focus a row
Double-click   Toggle a directory; choose a file when valid for the filter
Space          Preview the focused file
H              Show or hide hidden entries
Esc            Cancel and return to the calling screen
?              Show contextual help
```

Disclosure commands do not confirm a selection. `w` does not load additional filesystem entries.

### Changing the Explorer root

`-` moves the Explorer root to its parent. After loading, focus the previous root as a child. Repeating `-` can move from a nested starting directory to `/`; at `/` it has no effect.

`=` makes the focused directory the new root. If a file is focused, use its containing directory. Rebase indentation at depth zero and automatically expand the new root by one level. Load direct children asynchronously when necessary, but do not recursively expand descendants.

## File operations

```text
a              Create a directory
d              Delete the focused file or directory
r              Rename the focused file or directory
R              Refresh the filesystem tree
```

`a` opens a name input at the bottom. When a directory is focused, create inside it; when a file is focused, create beside it. `r` opens the same input with the current name. Accept only a single valid path segment.

`d` opens a bottom confirmation naming the target. Only `y` moves it to the trash, where it can be taken back; `n` or `Esc` cancels. A rename never replaces an existing name; it is refused instead. Show confirmation controls in this area once—do not repeat them in the Explorer footer or global status bar.

The Explorer root cannot be renamed or deleted. `R` discards cached entries and reloads the root.

On macOS, File Explorer uses the system Trash. On Linux, it uses the home Trash for that filesystem and a per-volume Trash for other mounts. If a volume has no usable Trash, the operation reports an error and leaves the original in place.

After creating, renaming, or deleting, update the current tree in place. Preserve expanded nodes, scroll position, focus context, and surrounding entries. Do not rebuild the root and force the user to navigate back.

While editing a name, printable keys—including `q` and the Vim navigation letters—belong to the input. `Enter` applies and `Esc` cancels without closing File Explorer.

## Direct path input

`/` opens an initially empty, shell-like path input at the bottom without replacing the tree. Support absolute paths, paths relative to the focused directory, and `~`.

Completion behaves like a shell's. `Tab` with no candidate grid open:

- completes a single candidate outright;
- completes several candidates to their common prefix, as bash does — `~/.ssh/id<Tab>` becomes `~/.ssh/id_ed25519` when both `id_ed25519` and `id_ed25519.pub` exist;
- when that adds nothing, or the input ends in a separator, opens the **candidate grid** without changing the input.

The grid sits immediately above the input and lays candidates out like `ls`: as many columns as fit, each as wide as the longest name. Directories come first and end in a separator, drawn in the disclosure colour so they are distinguishable without it. A heading names the directory being listed — keeping its end when it must be shortened — and how many candidates match, with `↑`/`↓` when the grid scrolls. The grid takes at most half the Explorer's height.

With the grid open:

```text
Tab / Shift+Tab   Highlight the next or previous candidate, wrapping
Arrow keys        Move the highlight within the grid
/                 On a highlighted directory, enter it and list its contents
Typing            Narrow the grid to what now matches
Enter             Keep the highlighted candidate in the input and close the grid
Esc               Close the grid, staying in path input
```

The highlighted candidate is shown in the input as it moves. With no grid open, `Enter` navigates the tree to the path and `Esc` leaves path input.

Completion reads only the directory containing the current path fragment; it never recursively scans the filesystem. The final fragment is matched by prefix, ignoring case; only when nothing matches by prefix is it matched fuzzily, so `/tmp/f<Tab>` still offers `/tmp/1-foo/` and `/tmp/2-far/` when no entry starts with `f`. Show hidden entries only when the fragment begins with `.`. File candidates must obey the active filter.

Path input never confirms the caller's final value: `Enter` on an eligible node or a double-click on an eligible file performs the final selection. This keeps file operations available after direct navigation.

Regular-file rows show a human-readable size in a right-aligned column. Directory rows reserve that area for navigation rather than reporting filesystem-specific directory entry sizes.

Pasting replaces the prefilled input instead of appending to it. Trim trailing spaces, newlines, and other whitespace from pasted and submitted paths.

## Loading and state

Load children only when their parent is expanded. Do not recursively scan the filesystem. Retain loaded nodes until the tree is refreshed or its root changes.

Distinguish an empty directory, an in-progress load, and a failed load. Loading and filesystem mutations must not block keyboard handling.

The status bar shows controls for the active Explorer state. While a bottom input or confirmation is active, hide duplicate controls from the global status bar.

## Deferred design

See the [File Explorer backlog](roadmap.md#file-explorer).
