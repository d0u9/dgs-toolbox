# Who owns what

Before writing a helper, a loop or a type, find what you need in this table
and use its owner. A fact has one owner; a caller never computes it again
from a local copy. When what you need has no row and a second caller needs
it, add the row in the same change: name the owner first, then write it there.

Every `owner` cell names a Go package and an exported name in it, or a file
under `internal/webui/assets/`. `TestOwnershipTable` in
`internal/architecture` fails when one of them no longer exists, so a row is
removed or renamed in the change that moves its owner.

## Process boundary

`gitrepo.Runner` decides which repository operations to perform, in what
order, and how to interpret their output. It owns repository state, timeout
policy and the decisions to fetch, fast-forward, commit or push.

`processgate` owns the approved executable and argument forms for each
external operation. Its Git constructors are the command allowlist. Callers
supply values such as a commit message, never free-form Git arguments.
Fixing the executable alone would still let a caller pass Git configuration
overrides or select an unreviewed subcommand. Review new forms in the gate
and keep repository workflow decisions in `gitrepo`. Only a failed PATH
lookup means Git is unavailable. Preserve working-directory errors.

## Files and the desktop

| To | Use | Not |
| --- | --- | --- |
| decide and interpret repository operations | `internal/gitrepo` `Runner` | workflow decisions in the process gate |
| construct an approved Git command | `internal/processgate` `GitCommand` | caller-provided command lines |
| dispatch a desktop operation | `internal/processgate` `Desktop` | starting a platform launcher directly |
| launch an approved external operation | `internal/processgate` `Run` | external commands in callers |
| prepare a Cred remote destination, permissions and overwrite policy | `internal/apps/cred` `NewSendPlan` | separate CLI and Vault send rules |
| resolve a CLI export destination and publish managed trees | `internal/destination` `Resolve` | protocol selection in callers |
| plan and build Conf deploy bundles, for the command line and the inspect page | `internal/apps/conf` `PlanBundles` | a layout, rebuild check or build of its own in either |
| choose node-relative bundle and artifact publication paths | `../rhumb/engine` `NodeExportDestinations` | removing service, instance or artifact path components in a caller |
| stage Conf CLI exports over SSH | `internal/processgate` `Rsync` | caller-supplied rsync options or writes directly to live paths |
| publish a batch of remote trees | `internal/processgate` `PublishTrees` | scripts or SSH arguments supplied by callers |
| publish a verified remote file | `internal/processgate` `Publish` | direct remote writes in apps |
| open usable age identities | `internal/cred/identities` `OpenUsable` | repeated discovery loops |
| derive SSH public metadata and check age eligibility | `internal/cred/recipients` `FromSSH` | reparse a serialized SSH key or discard its public part |
| check whether an identity can be registered | `internal/cred/identities` `CanRegister` | checking only for a public key |
| parse a recipient key for age | `internal/cred/recipients` `ParsePublicKey` | a prefix check and an age parser |
| publish a verified file inside an open directory | `internal/cred/publish` `InDirectory` | reopening an unchecked destination path |
| enforce recipient mixing and post-quantum copy rules | `internal/cred/seal` `CheckRecipients` | comparing key types in a flow |
| write or replace a file | `internal/atomicfile` `Write` | `os.WriteFile`, a temporary file and `os.Rename` |
| create a file that must not exist | `internal/atomicfile` `Create` | `os.OpenFile` with `O_EXCL` |
| say whether a file can be rebuilt | `internal/atomicfile` `Durability` | a sync chosen by hand |
| keep a replaced file's mode | `internal/atomicfile` `ModeOf` | `os.Stat` and `Perm` at the call site |
| move or rename without replacing | `internal/atomicfile` `Move` | a check followed by `os.Rename` |
| flush a directory entry | `internal/atomicfile` `SyncDirectory` | opening the directory and `Sync` |
| copy a file and verify it before naming it | `internal/verifiedcopy` `Copy` | `io.Copy` |
| name a verified temporary file | `internal/verifiedcopy` `Publish` | `os.Link` |
| create a folder a person named | `internal/filebrowse` `CreateFolder` | `os.Mkdir` in a view |
| create a folder within an opened directory | `internal/filebrowse` `CreateFolderIn` | reopening its path to create a directory |
| rename an entry a person chose | `internal/filebrowse` `Rename` | `os.Rename` |
| list a folder for a person | `internal/filebrowse` `List` | `os.ReadDir` in a view |
| complete a typed path | `internal/filebrowse` `Complete` | a reader of its own |
| move something to the trash | `internal/desktop` `Trash` | `os.RemoveAll` |
| open a workspace web page with failure diagnostics | `internal/tui/workspace` `OpenPage` | logging only when the workspace receives a result |
| open a file or URL in its application | `internal/desktop` `Open` | `exec.Command` |
| preview a file | `internal/desktop` `QuickLook` | `exec.Command("qlmanage")` |
| show a file in the file manager | `internal/desktop` `Reveal` | `exec.Command` |
| expand a leading `~` | `internal/homepath` `User` | `strings.HasPrefix(path, "~/")` |
| expand `~` against a given home | `internal/homepath` `Expand` | a join of its own |

Whether a path lies inside a root is `filepath.IsLocal` on `filepath.Rel`,
from the standard library; never `strings.HasPrefix(rel, "..")`.

## Values and text

| To | Use | Not |
| --- | --- | --- |
| know when a photo was taken | `internal/imaging` `EXIFCaptureTime` | `exif.DateTime` |
| read a capture time from a stream | `internal/imaging` `ReadCaptureTime` | a reader of its own |
| key a file by its extension | `internal/apps/photo/photofile` `ExtensionKey` | `strings.ToUpper` of `filepath.Ext` |
| name a place | `internal/geo` `Place` | a struct of the same fields |
| report a problem in a cred file | `internal/cred/diag` `Problem` | a `Problem` type per package |
| say "1 file", "2 files" | `internal/text` `Plural` | `fmt` and an `if` |
| show a size in bytes | `internal/text` `Bytes` | a `formatBytes` of its own |
| show a duration | `internal/text` `ClockDuration` | a `formatDuration` of its own |
| shorten a line | `internal/text` `Truncate` | slicing by hand |
| wrap or fit text in a box | `internal/text` `Wrapped` | a loop of its own |

## Interaction

| To | Use | Not |
| --- | --- | --- |
| ask y/N on the command line, or fail without a terminal | `../rhumb/cli` `Confirm` | reading stdin by hand |
| list a page's keys | `internal/tui/shortcuts` `View`, from `Status.Right` | a help page in a workspace |
| navigate a TUI tree by keyboard or mouse | `internal/tui/tree` `Navigator` | app-specific navigation key switches |
| edit one line of text in the TUI | `internal/tui/textedit` `New` | `textinput.New` |
| declare an app, its commands, actions and flags | `internal/app` `App` | fields in `internal/tui` |
| be a workspace the shell hosts: status, tabs, shell keys | `internal/tui/workspace` `CommandModel` | importing the shell, `internal/tui` |
| check an app's declarations | `internal/app` `Check` | a check in the CLI |
| attach a safe reason to an error | `internal/diagnostic` `WithReason` | logging arbitrary error text |
| open and rotate the diagnostic log | `internal/logging` `Open` | opening a log file in an app |
| own an app's settings | `internal/config` `NewPart` | a field of `config.Config` |

## Served pages

| To | Use | Not |
| --- | --- | --- |
| serve a page once per owner | `internal/webui` `Server` | `net.Listen` and `http.Serve` |
| protect a page | `internal/webui` `Guard` | an origin check of its own |
| limit a request body | `internal/webui` `MaxBytesReader` | passing a wrapped writer to net/http |
| answer JSON | `internal/webui` `WriteJSON` | `json.NewEncoder(w)` in a handler |
| answer an error | `internal/webui` `WriteError` | `http.Error` with JSON by hand |
| fetch JSON from a page | `api.js` `getJSON` | `fetch` and `response.json()` |
| post JSON from a page | `api.js` `postJSON` | `fetch` with a body of its own |
| put text into HTML | `html.js` `escapeHTML` | an `esc` of its own |

## Documents and GPX

| To | Use | Not |
| --- | --- | --- |
| choose a doc tree's layout by name | `internal/doc/layout` `Select` | comparing the marker's string |
| learn which Items a tree change touched | `internal/doc/tree` `ReportChanges` | a list of routes |
| lay out a GPX's parts as the page lists them | `internal/geo/gpxedit` `Lay` | walking tracks, routes and waypoints in a handler |
| find a part by its key | `internal/geo/gpxedit` `Locate` | parsing `t0`, `r0`, `w0` by hand |
