# Credentials: Vault

`dgs cred vault` works with a folder of age-encrypted files — the vault. It
lists them, says which this machine can open, opens one into memory, and runs
Actions on what is inside.

It builds on [keys](keys.md): the identities it decrypts with and the recipient
folder it names hosts from are the ones that page shows.

## Opening a folder

The vault folder is `vault` in `cred/config.json`; see
[`configuration/cred.md`](../../configuration/cred.md). The page can also switch
to another folder with the shared File Explorer by pressing `/`. With no `vault` configured the
page opens with no folder and asks for one.

## Browsing (B)

### Which files are listed

- The folder is searched recursively. All visible real subdirectories are
  listed, including empty ones and those containing no `.age` files. Select a
  directory and press `a` to add an encrypted file there, or `A` to create a
  subdirectory. On a file, `A` creates a folder beside it. Enter a single
  non-hidden name; an existing name is refused. The cursor follows the new
  directory. An empty vault supports creating a folder at its root. Git does not
  record an empty folder, so it reaches other machines once it holds a file.
- Hidden files and directories (a name starting with `.`, such as `.git`) are
  skipped.
- A symbolic link to a directory is not followed.
- Only names ending in `.age` are considered. Other files — a README, images —
  are not read.
- A `.age` file is an age file when it starts with the binary header
  `age-encryption.org/v1` or the armored `-----BEGIN AGE ENCRYPTED FILE-----`.
  A `.age` file that does not is listed as **damaged**.

### What is known without decrypting

Only the header is read; the payload is not.

- **age recipients (`age1pq1…`, `age1…`) are anonymous.** The header carries a fresh
  ephemeral key per recipient, so the only way to know whether a file is for an
  identity is to try that identity.
- **SSH recipients carry a four-byte tag** of the public key they are for. A tag
  matching one of this machine's SSH identities says the file is for it, even
  while that identity is passphrase-protected. A tag matching an SSH key in the
  recipient folder names that host.

  Such a match is shown as a hint, labelled as SSH keys only, matched by tag and
  incomplete: four bytes can collide, and age recipients never appear.
  A complete record of who a file is for belongs to encrypting (E).
- **A passphrase-encrypted file** (`age -p`) has a single scrypt stanza.

### Status

Each file gets one status, the first that applies:

| Status | Meaning |
| --- | --- |
| **damaged** | The header cannot be read, or an identity unwraps it but the header MAC does not verify. |
| **decryptable** | A usable identity on this machine opens it. The identity is named. |
| **needs passphrase** | An SSH tag matches a passphrase-protected identity on this machine. |
| **passphrase** | Encrypted with a passphrase rather than to recipients. |
| **unsupported** | Every recipient is of a kind `dgs` does not handle: such as a plugin recipient. |
| **not for this machine** | None of the above. |

The list marks each with a symbol as well as a colour: `✓` decryptable, `⚿`
needs passphrase or passphrase, `✗` not for this machine or unsupported, `!`
damaged.

### Scanning

The file list appears first; statuses fill in as files are checked, four at a
time. Switching folder or leaving cancels a scan in progress. `R` scans again.
Nothing is cached between scans.

### Layout

Two columns, leading narrow. The left is the folder as a tree, directories
expandable and collapsible (including empty directories), each file with its status mark. The right is the
selected file: its path, size and modification time, status and the identity
that opens it, the recipient stanzas in its header by kind and count, and the
SSH hints above.

The left tree uses the shared [tree navigation](../../file-explorer.md#tree-navigation):
`j` and `k` (or arrows) move between visible rows, `l` expands or enters a
folder, `h` folds or goes to its parent, `o` toggles a folder or opens a file,
`O` folds the parent, and `w` folds all directories. `gg` and `G` go to the
first and last visible rows. A click focuses a node, and a double-click toggles a folder or opens a
file. Enter also toggles a folder or opens a file.

## Post-quantum keys

A post-quantum key (`age1pq1…`) is never combined with another kind: one X25519
or SSH recipient would leave the file open to a quantum computer. When one
recipient is post-quantum, all must be. Adding, changing recipients, saving a
copy and `dgs cred e` refuse a mix before writing and name the keys
that are not post-quantum; none is dropped silently. A file for X25519 and SSH
keys alone is still written. The rule is `seal.CheckRecipients`.

Checking a host or a group checks all its keys, so one that lists old and new
keys is refused until one kind is unchecked.

## Adding a file or folder (E2)

Built before opening files, so the vault has something in it. Changing the
recipients of a file already there is E3 and not part of this.

### The flow

1. `a` on the vault page. The new file goes into the directory under the cursor,
   or the directory of the file under it; the last step can change that.
2. **Source.** The File Explorer in `ALL FILES` mode, so a file or a folder can be
   chosen, opening at the home directory with hidden entries hidden (`H` shows
   them).
3. **Recipients.** A checklist of groups, then hosts with their keys beneath
   them. Each entry occupies one row, with its count or key information inline;
   narrow widths shorten or omit that information. Checking a group or a host
   checks every key under it, and a key can then be unchecked on its own; a group or host shows `[x]`, `[-]` or `[ ]` for all,
   some or none of its keys. The keys this machine holds an identity for start
   checked, only the post-quantum ones when it holds any.
   - `p` opens **Passphrase** instead: the passphrase and a repeat of it, in
     masked fields; an empty one or a mismatch is refused. age does not combine
     a passphrase with recipients, so the checked keys are not used. `Esc`
     returns to the checklist and forgets what was typed.
4. **Name.** The file name, editable, and the directory, changeable with the File
   Explorer.
5. **Confirm.** The shared confirmation dialog names the source, the file to be
   written, every recipient, and the entries `archive_skip` leaves out of a
   folder's archive.
   - When that name, or its record, is already in the vault, the dialog asks to
     replace it instead: it is titled `REPLACE IN VAULT`, its action is
     `Replace`, and it says what the file holds now is lost and that nothing of
     the old version is kept. Cancelling returns to the name, where another one
     can be typed.
6. The result is reported in the status bar and the vault is scanned again.

Refused before confirming:

- no recipient is checked and no passphrase was given;
- the recipient folder has errors, when encrypting to recipients, since a host could be silently missing from a
  group;
- the name is there and is not a regular file, such as a directory or a symbolic
  link;
- the plaintext is larger than 64 MiB, the limit a file can later be opened
  with.

When no checked key belongs to this machine, the confirmation says the file
cannot be opened or checked here. A new file may be published unverified;
replacing an existing file is refused unless the new ciphertext can be
decrypted back and its SHA-256 matches the source. Only identities matching
the selected recipients are used to verify an addition.

With a passphrase the confirmation says the file cannot be opened without it and
that a forgotten one cannot be recovered. The result is always checked, with the
passphrase.

### What is written

- A file is encrypted as it is, to `<name>.age`.
- A folder is archived as gzip-compressed tar, to `<name>.tar.gz.age`. The archive
  holds the folder by its name, every entry within it including hidden ones,
  with their permission bits. A symbolic link or any other non-regular entry
  refuses the folder rather than archiving something unexpected.
  - Junk is left out: the names in `archive_skip` in `cred/config.json`, which
    default to what macOS, Windows, Linux file managers and git write beside
    the files — `.DS_Store`, `._*`, `Thumbs.db`, `desktop.ini`, `.git`, `.gitignore` and the
    rest of the list in
    [`configuration/cred.md`](../../configuration/cred.md). A matching
    directory is not walked. Dotfiles are not junk by themselves: `.ssh` and
    `.env` are archived. The confirmation names what is left out, and `[]` in
    `archive_skip` archives everything.
- The output is binary age, not armored.
- The source is not touched. The result reminds that its plaintext is still
  where it was.

### Publication

1. The plaintext is read into memory and its SHA-256 taken.
2. It is encrypted to a `<name>.age.dgs-part` file created beside the
   destination, which must not already exist, and synced.
3. The part file is decrypted back with this machine's identities, or the
   passphrase, and its
   SHA-256 compared; a mismatch removes it and fails.
4. It is linked to the destination name, which fails rather than replace a file
   that appeared meanwhile, and the part name removed.
5. The recipient record is written.

When the confirmation was a replacement, step 4 renames the checked part over
the destination instead, keeping its permission bits, and step 5 replaces the
record: `created` and `comment` are kept from the old record, `updated` is set,
`recipients` are the new ones. Nothing of the old version is kept — a copy of it
is exactly what a removed recipient can still open.

The plaintext buffer is overwritten when done, as far as the process can.

### The recipient record

Beside each file, `<name>.age.json`:

```json
{
  "version": 1,
  "created": "2026-09-15T14:00:00+10:00",
  "comment": "Production deploy key",
  "updated": "2026-10-02T09:30:00+10:00",
  "archive": "tar.gz",
  "recipients": [
    {
      "public_key": "age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p",
      "host": "server-linux-01",
      "description": "Main age key"
    }
  ]
}
```

- `archive` is `tar.gz` for a folder and absent for a file.
- `encryption` is `passphrase` for a file encrypted with a passphrase, whose
  `recipients` is then empty, and absent otherwise.
- `updated` is when the recipients were last changed, absent until they are.
- `comment` is an optional plaintext explanation of what the encrypted file is
  for. It can be changed with `m` on the selected vault file; changing it does
  not decrypt or re-encrypt the file.
- A recipient is its public key; `host` and `description` are what the recipient
  folder called it when the file was written, kept for reading, not matched on.
- The record is plaintext and names hosts.
- The vault list shows only `.age` files, so records are not listed.

## Changing recipients (E3)

`e` on a file in the vault list changes the keys it is encrypted to.

- A **decryptable** file starts straight away; one that **needs a passphrase**
  asks for the passphrase of its protected SSH identity first, unlocked for this
  change only. A **passphrase** file has no recipients: `e` changes its
  passphrase instead, below. Other statuses cannot be decrypted and are
  refused.
- The checklist is the one adding uses. It starts with the keys the file's
  record lists checked, and lists recorded keys the recipient folder no longer
  has under **not in the recipient folder**, checked, so that they can be
  removed. A file without a record starts with this machine's keys checked, and
  says that what it was encrypted to before is not known.
- Continuing is refused while the recipient folder has errors, with nothing
  checked, when the checked keys are the ones recorded, or when no checked key
  belongs to this machine. A replacement must be verifiable here.
- The confirmation names the keys added and removed. Whenever a key is removed,
  or the file had no record, it says that a removed key can still open any copy
  of the old version — its own, git history, a backup — and that a secret it
  holds should be changed too. At least one selected recipient must be
  decryptable here so the replacement can be checked before publication.

Re-encrypting:

1. The file is decrypted into memory, up to 64 MiB.
2. It is encrypted again, with a new file key, to a `.dgs-part` beside it, in the
   same format — armored stays armored — and synced.
3. The part is decrypted back with this machine's identities and compared by
   SHA-256.
4. It is renamed over the file, keeping the file's mode, only once the check
   has passed. No copy of the old version is kept: it is exactly what a removed key can still open.
5. The record is rewritten through a temporary file: `created` and `archive`
   kept, `updated` set, `recipients` replaced. A file without a record gains one.

## Saving a post-quantum copy

`s` on a file encrypts it again, to post-quantum keys, as **another file**. The
original and its record are only read, so old files are retired one at a time,
with `d`, once their copies are known to work.

- A **decryptable** file starts straight away; one that **needs a passphrase**
  asks for that of its protected identity. A **passphrase** file and other
  statuses are refused.
- The checklist offers only post-quantum keys. Those of this machine and of the
  hosts in the file's record start checked. A host without one stays listed,
  with no keys. At least one checked key must belong to this machine.
- The **Name** and the **Folder** in the vault follow the rules for moving a
  file, and start as the original's, which is taken: choosing a free place is
  the user's part. A destination or record that exists is refused, never
  replaced. A missing folder is created. A symlink cannot redirect the copy
  outside the vault. Both files are created in the same open directory.
  Saving a copy requires hard links for exclusive publication.
- The confirmation names the recipients, and the recorded ones whose host has no
  checked key: they open the original but not the copy.
- The copy is written to a `.dgs-part`, decrypted back with this machine's
  identities, compared by SHA-256, and only then named. It keeps the format,
  binary or armored. Its record keeps `comment` and `archive`, and has its own
  `created`.
- The two files are independent afterwards: a change to one does not reach the
  other. Deleting the original does not remove it from git history or a backup.

## Changing a passphrase

`e` on a **passphrase** file changes its passphrase.

- Three masked fields: the current passphrase, the new one and a repeat. An
  empty field, a repeat that does not match, or a new passphrase equal to the
  current one is refused.
- The current passphrase is checked by decrypting, after confirming; a wrong
  one returns to the fields and says so.
- The confirmation says that the old passphrase can still open any copy of the
  old version, and that a secret it holds should be changed too.
- The file is re-encrypted as above, with the new passphrase instead of
  recipients, and always checked with it. The record keeps `encryption:
  passphrase` and sets `updated`.

## Renaming and moving a file (E8)

`r` on a file renames it and moves it to another folder of the same vault. Both
are one operation, since both are a rename of the file and of its record.

- A form with two fields: the **Name**, which starts as the file's name, and
  the **Folder**, relative to the vault's own folder, which starts as the one
  the file is in. An empty folder is the vault's own folder, and the folders
  the vault already has are listed beneath the form.
- The name follows the listing rules: a single name, ending in `.age`, not
  starting with a dot, so that a renamed file is still a file the vault lists.
  A folder with a hidden part is refused for the same reason.
- A folder that does not exist yet is created, `0755`, and the confirmation
  says so. A path leaving the vault is refused rather than cleaned away.
- The recipient record `<name>.age.json` moves in the same operation, under the
  new name: a record beside a file of another name is not that file's record.
  When the file moves and its record does not, the result says exactly that.
- A destination that exists, as a file or as a record, is refused rather than
  replaced. A name differing only in case is a rename of the same file.
- Nothing is decrypted or re-encrypted: the file opens afterwards exactly as it
  did, for the same keys.
- A folder row is refused: files are moved one by one. A file open in memory is refused with a note to close it first.
- Git is not run. The move reaches the other machines with the next `p`.

The cursor follows the file to its new place, since the tree sorts it
elsewhere. The folder is scanned again afterwards.

## Deleting an entry (E5)

`d` on a file or directory in the vault list moves it out of the vault.

- The file goes to **the trash**, not away: `~/.Trash` on macOS, the
  freedesktop.org trash elsewhere, the same way `dgs cred keys` deletes an
  identity. A vault file is often the only copy of what is inside it, and the
  one mistake this page can make that nothing else undoes is worth a step
  backwards.
- Its recipient record `<name>.age.json` goes with it, in the same move. The
  record is plaintext, names hosts, and describes a file that is no longer
  there.
- The confirmation names both paths and says that the vault is the only copy
  unless the folder is in git or a backup.
- A folder row opens a confirmation naming the whole directory. Confirming
  moves that directory to the trash as one item, including all its contents
  (hidden files, non-vault files and subdirectories). The vault root itself
  cannot be removed.
- A file open in memory is refused too, with a note to close it first — moving
  it while its contents are on screen leaves a page describing a file that is
  not there.
- Deleting does not re-encrypt anything. A key that could open the file still
  opens any copy of it that a backup or git history holds.

The status bar says what moved and where. The folder is scanned again
afterwards, so the list is what is on disk.

## Publishing to git (E6)

`p` publishes the folder the vault is in: `git add -A`, `git commit`, `git
push`, in one flow, so that a change made here reaches the other machines
without leaving the page.

- It runs **the `git` on `PATH`** — the user's own. Their identity, signing
  key, credential helper and hooks are what a commit from this machine is
  expected to carry, and a commit written any other way would be subtly
  different from the same command in a terminal. `dgs` is still one binary: it
  carries no git, and says so when there is none.
- Refused, before anything is typed, when git is not installed, when the vault
  folder is not inside a working tree, or when `HEAD` is detached — there is no
  branch to push and a commit there is easy to lose.
- With nothing to commit and nothing the remote lacks it says so and asks
  nothing.
- The **commit message** is asked for, with a default naming what moved: the
  file's name for one change, a count for several. With nothing to commit —
  only a commit that was never pushed — no message is asked for.
- The **confirmation** names the steps, the branch, where the push goes, and
  the paths that are staged. It says plainly that everything changed under the
  working tree is staged, not only the vault folder, since the repository may
  hold more than the vault. It warns when the remote is ahead, because the push
  may then be rejected, and when there is no remote at all, in which case the
  commit is made and nothing is pushed.
- The push sets the upstream when the branch has none, so the next one needs no
  argument. Nothing is forced and nothing is pulled: a rejected push is
  reported as git reported it, and is resolved in a terminal.
- The status bar says what was committed, as how many files and the short
  hash, and whether it was pushed.

The steps live in [`internal/gitrepo`](../../../internal/gitrepo), which reads a
working tree and publishes it as plain values, with no TUI of its own.

## Updating from git (E7)

`f` brings in what another machine published: `git fetch`, then a
fast-forward of the branch the vault folder is on.

- **Fetching runs first, always.** It touches only `.git`, never the working
  tree, so it is safe whatever is in the folder, and what it finds is what the
  dialog is then about.
- **Only a fast-forward is offered.** The vault holds encrypted files, and a
  conflict in one cannot be resolved by anyone — not in this TUI, not in an
  editor. An update that could leave the working tree half-merged is therefore
  not one this page makes.
- After fetching, the page says which case it is:

  | State | What happens |
  | --- | --- |
  | level with the upstream | says so, asks nothing |
  | only ahead | says so, and that `p` publishes |
  | only behind | the confirmation below |
  | **diverged** — both sides moved | refused, naming both counts, to be merged or rebased in a terminal |
  | no remote, or no upstream | says which |

- The **confirmation** names the branch, the upstream, how many commits arrive,
  their subjects, and the paths they change — the part that matters for a
  vault. It says that only a fast-forward is made: nothing here is merged,
  rebased or stashed.
- A local change to a file the update would bring is git's own refusal, with
  git's reason: `merge --ff-only` stops before writing, and the local file is
  left as it is. Commit it with `p`, or move it aside, then update.
- The folder is scanned again afterwards, since what is on disk has changed.
- Nothing is fetched on its own. A network request happens when `f` is pressed
  and at no other time.

`git pull` is not used. It merges or rebases according to the user's
configuration, and which of the two a credentials vault gets should not depend
on a setting somewhere else.

## Opening a file (C)

### Decrypting

`Enter` on a file in the vault list opens it:

- A **decryptable** file is decrypted with the identity that opens it.
- A **passphrase** file asks for its passphrase.
- A file that **needs a passphrase** asks for the passphrase of the protected SSH
  identity its header names, unlocks that identity for this one file, and
  decrypts with it.
- Other statuses do not open, and say why.

The passphrase is typed into a masked field in an overlay. A wrong one says so
and asks again; `Esc` gives up. It is used once and not kept: the next file asks
again, and the unlocked identity is discarded when the file has been decrypted.

Decryption stops at 64 MiB of plaintext, the limit a file can be added with.

### What is inside

The plaintext is recognised by content, not by name:

- **gzip-compressed tar**, **tar** or **zip** is expanded into a tree of entries,
  one level only: an archive inside it is an entry like any other file.
- Anything else is a single entry named after the file without `.age`.

An archive's expanded size is bounded by the same 64 MiB, so a small archive
cannot unpack into more than a file could hold. An archive entry whose name is
absolute or climbs out with `..`, or which is a symbolic link, hard link or
device, is listed and marked `!`; it has no content, and Actions that write
refuse it.

Each file entry is recognised as one of: **SSH private key**, **SSH public
key**, **age identity**, **private key** (one beside other content, such as a TLS
certificate with its key), **text** (valid UTF-8 without NUL bytes), or **other**.
Directories are entries too.

### Layout

Opening moves the page to three columns, trailing-wide:

- **VAULT** — the vault list, dimmed, with the open file marked.
- **CONTENTS** — the entries, as a tree for an archive. Its top row stands for
  the whole file, so an archive can be saved in one Action rather than a
  top-level folder at a time. It uses the shared
  [tree navigation](../../file-explorer.md#tree-navigation); `o`, `Enter` or a
  double-click on a file opens its Actions.
- **PREVIEW** — the selected entry: its path, type, size, mode and SHA-256, then
  its content, scrollable. Text is shown with long lines wrapped. An SSH private
  key or age identity is shown masked — its type and, where it has one, its
  public key and fingerprint — until `v` shows its content; `v` again hides it.
  Other content is described, not shown.

Above the entries, when the file has a recipient record, PREVIEW's first view of
the file names the hosts and keys it was encrypted to; without a record only the
header's view from browsing is shown.

`c` copies the selected entry to the clipboard through OSC 52, when it is text
or an SSH public key of at most 64 KiB — terminals cap what OSC 52 carries.
For an age or SSH private key, the preview shows available public keys and
`c` copies only those keys, one per line, even while private content is visible.
Private keys are never copied, since the clipboard is readable by other
programs and outlives `dgs`; the status bar says that what was copied stays on
the clipboard until replaced.

`Tab`, `Shift+Tab` and `Alt+←/→` move between the three columns. The breadcrumb
names the open file.

### Closing

The open file is closed, and its plaintext discarded, when:

- `Esc` is pressed in any of the three columns;
- another file is opened from VAULT;
- the page is left;
- nothing is pressed or clicked for `close_after`, five minutes by default; see
  [`configuration/cred.md`](../../configuration/cred.md). The status bar says
  that it closed and why.

Only one file is open at a time. Closing overwrites the plaintext buffers `dgs`
holds with zeros before dropping them. That is as far as a process can go:
`dgs` cannot guarantee the plaintext was never swapped to disk, or that no other
copy — made by the Go runtime, or shown on the terminal and kept in its
scrollback — survives, and does not claim to.

## Actions (D)

Actions are catalogued in [`actions.md`](actions.md). They cover SSH keys,
age identities, text, binary files and directories. Save a binary file with
`file.save` or a directory with `dir.save`. Use [`file.send`](actions.md#filesend)
to send a single file over SSH, including a selected file inside an archive.
Adding a public key to
`authorized_keys` is deliberately not offered: it grants login to whoever holds
the private key.

- `Enter` on an entry in CONTENTS opens a menu of the Actions for its kind, a
  folder included: `dir.save` writes it and everything under it to a chosen
  folder.
- An Action runs in three steps: a form for its parameters, the shared
  confirmation dialog naming every path it writes, then the result in the
  status bar.
- Actions, with `c`, are the only way plaintext leaves memory, and each says
  where it puts it.

Several SSH login keys are kept one folder per server — the key, its `.pub` and
optionally a `Host` block — added with `a`. `ssh.install` puts each key in
`~/.ssh/keys/` with its own `Host` entry in `~/.ssh/config.d/`, using
`IdentitiesOnly` so that SSH offers only the right key.

## Limitations

These are known and not handled.

- **Filesystems without hard links.** A new file — a vault file, its record, an
  identity, an Action's output — is published by linking a checked temporary
  file to its name, because a link fails where the name is already taken and a
  rename would silently replace it. exFAT and FAT32 (most USB sticks and SD
  cards), and many SMB or FUSE mounts, have no hard links, so there those writes
  fail with "operation not supported". Nothing is damaged: the temporary file is
  removed and existing files are untouched. Reading, opening, and changing a
  file's recipients, which renames over the file on purpose, are not affected.
  Keep the vault, and the folders Actions save to, on a filesystem with hard
  links, such as APFS, ext4, btrfs or xfs.
- **Copying needs OSC 52.** `c` asks the terminal to set the clipboard with the
  OSC 52 sequence. iTerm2, kitty, WezTerm and Ghostty support it; macOS's
  Terminal does not, and copies nothing. Inside tmux it needs
  `set -g set-clipboard on`. A terminal may also drop a sequence longer than it
  accepts, which is why copying is limited to 64 KiB.
- **Leftover part files.** A `.dgs-part` file left by a crash mid-write is not
  cleaned up. The vault list ignores it, and it can be deleted by hand.
