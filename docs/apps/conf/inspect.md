# Configuration: Inspect

`dgs conf inspect` answers "what does this configuration actually say" from
six angles — a node, a user, a service, an instance, a port, a secret — and
draws the whole thing as a connectivity graph. Four inventory views are tabs;
Migrate is a fifth tab for editing a proposed move and generating its report.
Instance and port remain rows within the inventory tabs. [`inventory.md`](https://github.com/d0u9/rhumb/blob/master/docs/inventory.md) is the model;
this page is a way to look at it without reading YAML by hand.

[Device network inventory](network-inventory.md) separates host interfaces and IPs
from connection endpoints. Bound node details show the host/source, every
interface MAC, its computed names and named addresses, reservations and endpoint
targets. The connectivity graph shows a bound host with its node once; unbound
hosts, including domain-only and MAC-only ones, and every device remain visible
with their authored facts.

## Why a separate command from `export`

`export` answers "give me these files." Inspect answers "what is true here,
and why" — it renders nothing to disk, and its one side effect, editing a
secret, is opt-in and explicit. Splitting them keeps `export`'s tree about
selection and keeps inspect free to be a much denser, cross-referenced view
without competing for the same screen.

## Layout

Two regions, composed.

**Tabs** — Nodes, Users, Services, Secrets and Migrate — in the shell's shared
top-bar tab strip, per [`tui.md`](../../tui.md#top-bar): `Tabs()` names them,
`[` and `]` cycle, a click sends `TabSelectedMsg`. The inventory tabs each
have an index: instances under a node; the devices and
credentials a person's files hang off, and the files under each; the
deployments of a service under it; the whole store under Secrets. Migrate
holds a proposal table and its report. Instance and port get no tab of their own,
because neither has an independent list worth browsing — every instance
already appears under its node and under its service, and every port under
its instance.

**Nodes holds machines and nothing else.** What is rendered for a person with
no device file has no node file behind it, so it is not a node and does not
appear there; Users is where it sits. The two answer one question each — what
runs on this machine, and what does this person receive — and a tree mixing
them answered neither cleanly, since the row standing in for a person had to
call itself a node and contradict itself in the same breath.

A file rendered for a person shows `credential / route / export`, or
`profile / route / export` for a device profile. A device without a profile
shows `route / export`. The muted detail names the service. This keeps the
identity visible when narrow columns omit the detail, and distinguishes
files sharing a route but using different credentials, profiles or formats.
A person's shared holder names the credential when there is only one, and
`credentials` when it contains several. Rows under a single-credential holder
still repeat the credential, so a row reads the same when its holder is out of
view. A file with several routes shows `credential / instance` or
`profile / instance`, since the instance's local name already carries the route
and format. The full instance ID remains the selection/export key and the
detail pane title.

Under Users a device and a credential sit at one level, because they answer
one question: which of a person's identities this file was rendered for. A
person with device files shows those; one without shows the credentials
themselves.

**An index opens folded one level above its files.** A group and the holders
under it are shown — whose machines these are and which machines they are on
Nodes, a person and their devices and credentials on Users — and what hangs
off a holder is not. That level is the answer to "which machines" and "whose
identities", which is the question an index is opened with; what a machine
runs, or what was rendered for one identity, is the next question and is
asked by opening that row with `l`. An inventory of any size opened as a wall
of instances otherwise, and the rows someone came for scrolled off before
they could read them.

Nodes and Services are the same set of instances indexed from opposite ends.
A node answers "what runs on this machine", which is what an export is for; a
service answers "where is this deployed", which otherwise means reading every
node file in turn and is the question asked when a service is upgraded or
its template changes. Neither can be derived from the other by folding: one
groups by machine and the other by software, and both groupings are wanted.

**Two columns, leading narrow**, per
[`tui.md`](../../tui.md#shared-column-skeletons), inside whichever tab is
active for the four inventory views: that tab's index on the left, one third of the width; the detail pane
on the right, the rest. Moving the cursor in the index updates the detail
pane immediately — there is no separate open or closed state, and no
full-screen swap between them. Both stay on screen together, so a reader can
compare an instance's detail against its neighbour in the index without
losing either. Switching tabs resets the cursor to the top of the new index
and the detail pane to whatever that lands on — a tab switch is a fresh view,
not a continuation of the last one. Migrate instead uses equal columns and
retains the proposal when switching away and back, so edits are not lost.

This is the first command to use the column skeleton `tui.md` already names
but no command yet implements it, and the second to use the tab strip
(`cred`'s key manager is the first).

## The six views

Node, user, service and secret are tabs; instance and port are reached
inside them — an instance is a row under its node or its service, and a port
a row under its instance in the Services tree.

Each view starts from one identifier and shows everything reachable from it
one hop out. A reference to another thing — an instance's node, a user's
device — is named, not linked: the index beside it already lists everything
in the same tab, so following one within a tab is moving the cursor to that
row; following one across tabs — a user's device, an instance's node from the
Users tab — means switching tabs first. Whether cursor-following is still
enough once an index is long enough to scroll past what is visible is worth
revisiting; it is not, yet.

- **Node** — its networks and what it reaches; every instance on it, derived
  ones marked as such, since a client node's instances are all derived and
  listing only the authored ones leaves the heading empty; for a client
  node, its owner.
- **Instance** — its service, ports and its own values; what runs it, when
  that is not a host process; the node it
  runs on; every route it is a hop of, and for a derived client, the route it
  was derived for, which is not the same relation; every secret it holds, by
  path and by who holds it, never by value; its upstream, if it has one.
- **User** — their credentials, each with its note; their access list, each
  route with the hop it enters, since a route name is chosen for the person
  picking it in their client and says nothing on its own here; their devices
  and what each granted route derives for each of them, or, for someone with
  no device file, what each credential derives. A granted route that derives nothing —
  an entry service with no `exports` — is listed saying so, because the
  person still holds a credential for it and an absent line cannot be told
  from a missing route.
- **Service** — what its manifest declares: `auth`, the ways `exports` names,
  the template, the defaults kind, the output name, its own secrets and which
  of them `shared` sends outward; where it is deployed; and how many files the
  routes into it produce for people. The manifest half belongs here and
  nowhere else: a node view is about one machine, and a template path or an
  output name is a fact about the software. An export is not in this index —
  nothing deploys one — and is named on the service that offers it.
- **Port** — one named port of one deployed instance: its number, its
  instance and node, the routes entering it, and the account table it holds.
  A port is the unit a table belongs to, so two ports of one process carry
  two independent sets of credentials and the view is per port.

## The Secrets tab

Every other view reads the inventory. This one reads the store as well, and
shows the two against each other: the tree is laid out as the store is —
instance, then port or `own`, then one row per credential — and each row
says whether the inventory implies it, whether a file is there, and both
when they agree. Instance credentials show the source group, node, instance
and slot in their path below the port. A source node outside a group has no
group segment. A path conflict is marked on the affected rows while other
credentials remain visible.

That comparison is the tab's reason to exist, because each way they can
disagree is silent everywhere else. A path with no file renders an error in
the middle of an export. A file nothing implies is a credential `secret
sync` will never regenerate and never delete, and on disk it looks exactly
like one that is still in use. The status bar carries the counts, and says
`in step` when there is nothing to report.

A `.previous` beside a value is named with its age, and past seven days it
says the rotation is unfinished — the same limit
[`validate`](https://github.com/d0u9/rhumb/blob/master/docs/inventory.md#rotation) enforces, reached here by looking rather
than by running a check.

**No value is read.** The path, the account it belongs to and its state are
all derived from the inventory and from the store's shape. Revealing one is
[its own step](#editing-a-secret): a view that printed values on the way
past would put every credential in the terminal's scrollback.

The Services index is **deployments only, three levels deep**: a service,
the instances of it that run somewhere, and under each of those the ports it
listens on with the accounts on each.

An export instance is not in it. It is a file handed to a person, and
it belongs under that person in the Users tab; listing it here made one
Shadowsocks server serving five people read as six instances of the service,
which answers neither "where does this run" nor "who has this". The number
of client files is kept, beside the instance that serves them.

The index goes one level deeper than the Nodes index because the port is
where the account table is. An index stopping at the instance can say a
Shadowsocks server has two ports and cannot say that four people are on one
of them and one relay on the other, which is the question a per-principal
service is looked at for.
- **Secret** — one credential's path, decoded per
  [Secrets](https://github.com/d0u9/rhumb/blob/master/docs/inventory.md#secrets): which instance, which port, which
  principal, and the account name it renders as. Its state against the
  store, and its rotation leftover when it has one. The value is not read;
  `Enter` reveals it in place, with the same warning a
  preview uses: plaintext, stays in this terminal's
  scrollback. `e` opens it for editing — see
  [Editing a secret](#editing-a-secret).

Jumping between views does not re-read the inventory; one load serves the
whole session, the same as `export`'s tree does today.

## The connectivity graph

The same load produces a graph, and **a port is the unit of it**: a port is
what holds principals, what a grant is written against and what a secret
belongs to, so a server listening on two of them is two shapes and a line says
which one it lands on. The boxes nest — a group, a node inside it, a process
inside that holding the ports one running program serves — and every edge is a
resolved connection from the model
[`inventory.md`](https://github.com/d0u9/rhumb/blob/master/docs/inventory.md#what-is-derived) computes as
`derive.Model.Edges`. A line carries the account crossing it, because the port
it lands on says the rest.

**A containerised process carries a badge on its box.** The process box is
one running program, which is the boundary a container draws too, so the fact
sits there once instead of on each port inside it. What it tells the reader is
how to read the `bind` under it: `0.0.0.0` in a container is the container's
interfaces, not an open listener — see
[what runs the process](https://github.com/d0u9/rhumb/blob/master/docs/inventory.md#what-runs-the-process). It is what the
inventory says, not something `dgs` observed: no port mapping was read, and a
badge is never a claim that a port is or is not reachable.

**A line out of a reverse proxy carries the name that route arrived at**
instead — the `published` of the port it lands on. Every line out of a
[fan-out instance](https://github.com/d0u9/rhumb/blob/master/docs/inventory.md#a-service-that-fans-out) leaves one entrance,
so what tells them apart is exactly that name; the proxy itself holds no
credential, and repeating its instance name on each line would say nothing the
shapes at either end do not already. An ordinary edge into a published port is
unchanged: one line has no siblings to be told apart from, and the account
crossing it is still the thing on it.

A site a proxy serves from its own disk has no downstream instance and so no
line at all — it is the proxy's own configuration, not an edge — which is why
the picture shows fewer names than the rendered file does.

**Container networks are membership areas inside a machine.** Network Services
shows each process once. Service cards list their network memberships. Network
outlines remain visible in the overview. Selecting a service emphasizes its
joined networks and dims the others; unrelated processes are excluded from
those outlines. Connection labels stay in the selection panel and tooltips
while tracing a service, keeping the routing channels clear. Services with the
same set of network memberships are laid out together, leaving shared services
in distinct overlapping areas and routing space between those areas. A network
can have separate outline islands rather than enclosing non-members. Double-
clicking a host title frames its services. Search keeps the current view when
its result is visible and opens Details only when needed to reveal an
otherwise hidden result. Network areas share the colors of their corresponding
filter swatches, including across hosts. Ports and Details keep the process
contents in its first joined network and show references in further networks,
with fixed membership addresses on lines. A container network nothing joins
has no area. A container that is itself a member of a network shows its address
there in its title; Inspect's instance detail adds its MAC and DNS name, and the
node detail lists the node's uplinks.

**Every line says which network it runs over,** and the page lists the
networks as switches: each network in `networks.yaml`, in preference order,
then each container network by name, then loopback. A line belongs to the
container network its two ends share, else the network its address was
chosen on, else loopback. Switching one off takes its lines out of the
picture, and the list can colour the lines by network instead of by kind —
the question a reader switching networks on and off is usually asking.

**Declarations from `hosts.yaml` are optional context.** Each is still in the
API, carrying its network and address, but is hidden initially because it runs
no instance and has no connection. **Include declarations** shows them in either
view. Their empty enclosing box is also absent while they are hidden. A runtime
service with no derived connection stays visible; absence of a line does not
mean it is just a declaration. Each declaration belongs to its network switch.

Someone with no device file has no node box, so the box standing in for one is
named after the credential this file authenticates with — the same name the
secrets tree files it under.

`t` from any view opens it, in a local web page: automatically laid out, pannable,
and fitted to what it holds. It is `t` for topology because `g` is the first
row and `w` folds everything, both from the File Explorer's keys.

**There is no terminal rendering of it.** A graph is the one thing an index
cannot be — an index is a tree, and what this shows is the edges between its
branches — and a static block-character layout would be a worse picture of
that than the four indexes already are. The web page is where a graph is
worth drawing, so it is the only place it is drawn.

The page reads `/api/graph` on every load, and the graph is built from the
root on disk when that request arrives: reloading after an edit shows the
edit. It listens on loopback only — the shape of a whole inventory is not a
thing to serve to the network by default — and one page runs per process, so
reopening the command reuses it rather than failing to bind.

An instance is drawn as a server or a client by **where it is written**, not
by how many edges touch it: a service reached from a browser has no edge at
all, and a service with no `clients` derives none, so nothing points at
it either. Both are servers. An authored instance that also dials out is a
relay — one hop in the middle of a chain. Clicking a shape dims everything
it is not connected to, which is how one instance's reach stays readable in
a picture too dense to trace by eye.

The web page follows the pattern [`geo/gpx`](../geo/gpx.md) already
establishes: an embedded static bundle and a small JSON API. It draws with
[D3.js](https://d3js.org/), vendored and embedded with its licence — a static
file, no build step or runtime download. D3 owns SVG rendering, panning, zooming and the radial layouts.
[ELK Layered](https://eclipse.dev/elk/reference/algorithms/org-eclipse-elk-layered.html)
positions the nested Network boxes and routes their connections through
horizontal and vertical channels. The unmodified elkjs 0.11.0 bundled library
is embedded with its EPL-2.0 licence; its source is available from
[elkjs](https://github.com/kieler/elkjs). No external helper or runtime
download is used.

The page uses the shared `webui` frame and controls, matching GPX and Doc:
Inter and shared UI text sizes, the 40px top bar and 22px status bar, GPX mode
buttons and shared segmented detail controls. Search, filters, selection and
legend occupy a left sidebar with the shared resizable splitter. Graph actions
sit in a compact workspace toolbar; counts and keyboard hints stay in the
status bar. Borders, radii and diagram label sizes use shared tokens. Narrow
windows scroll toolbars horizontally rather than wrapping the page bars.


Unlike `geo/gpx`'s `web/`, which is mapping and GPX editing mixed into one
bundle nothing else can reuse, the page and its vendored library live in a
package of their own: `internal/webgraph`, taking a generic node/group/edge
shape and knowing nothing about nodes, instances or secrets. It exposes an
`http.Handler`, a `Server` and a small JSON contract — groups, nodes and edges,
each optionally tagged with filters the page lists as switches; a caller supplies a
`Load` function producing its own graph as that shape, plus a `Legend` saying
what each `Kind` means. This inventory's `topology.Graph` maps onto it in one
file inside `internal/apps/conf`, which is where the Container/Shape/Edge
vocabulary belongs and where it stays — `webgraph` never imports `topology`,
or anything else about this design. The next place `dgs` wants a topology or
dependency graph — GPX's own stop graph, one day, or something in `cred` —
imports `webgraph` and writes the same one file, rather than choosing a
library or building a page again.

### Explicit views and detail

Wheel and pinch gestures only change scale; they never change the view or its
contents. The header has direct buttons for **Network**, **Ring: hosts** and
**Ring: services**. Network has four explicit detail buttons:

- **Hosts.** Each machine is one shape. Connections between a directed pair
  of machines are aggregated and count the currently enabled network lines.
  Ownership boxes stay around the machines.
- **Services.** One node per running process, with connections aggregated
  between processes, inside their host boxes.
- **Ports.** Processes, ports and individual lines, with secondary labels hidden.
- **Details.** The same geometry as Ports, with secondary labels shown.

A group carries `collapse` when it represents a machine and `summary` when it
represents a running process. These generic flags let the page draw machine
and service projections without learning this app's inventory vocabulary.
Service projection draws each process once rather than once per listening port,
and preserves client shapes and connections between services on the same host.
A process shared by multiple rendered instances remains one running component.
Network Services shows every joined container network as an overlapping area,
including networks with no exclusive member. One service node can belong to
several areas. Ports and Details additionally show individual listening ports:
full contents stay in the first joined network and references show further
memberships.

Run `make test-webgraph` for the graph regression checks. The frontend suite
executes the production listeners, renderer, D3 geometry and ELK routes with
synthetic data. Its DOM and SVG boundary records elements without a browser;
checks cover views, zoom, search, selection, network regions, filtering,
declarations, relayout, reload, empty graphs and asynchronous layout failures.
Browser typography, pixel overlap and native pointer gestures still need visual
checks.

### Connectivity and radial hierarchy

Network uses layered layout with explicit spacing for nodes and connection
channels, including connections crossing nested boxes. Orthogonal routes avoid
unrelated nodes; bends are rounded locally rather than replaced by a broad
spline that could cut back through a box. Separate input and output attachment
points fan multiple connections along the node boundary. High-degree nodes
receive more height to keep those attachment points legible. The fit includes
connection bends, so return paths and self-loops are not clipped.

Layout runs asynchronously and only the latest requested view is published.
Failures are shown in the page rather than falling back to crossing straight
lines. Network nodes and boxes are selected with a click; manual node dragging
is disabled to preserve the calculated routes. Dragging the background pans.
Re-layout restores the calculated diagram. Connection labels appear on hover
or selection, and selected paths stay bright while unrelated paths fade.
Selecting a component also lists its incoming and outgoing connections.

Both rings use [D3 cluster](https://d3js.org/d3-hierarchy/cluster), as in the
[Radial cluster tree](https://observablehq.com/@d3/radial-cluster/2) example:
ordered hierarchy branches run from the centre to leaves at the same radius.
Grey branches mean containment, not connectivity. Ring connection labels stay
in the sidebar and tooltips so bundled paths do not carry overlapping words.
Coloured, directed connections follow the hierarchy with [edge bundling](https://observablehq.com/@d3/hierarchical-edge-bundling).

- **Ring: hosts** has machines at the leaves, grouped by ownership. It shows
  one directed connection per machine pair with a count for multiple lines.
- **Ring: services** has running components at the leaves. Host sectors have
  an outline and a host label enclosing the services on that machine. Multiple
  port connections between the same services are counted together. Connections
  between different services on one host are retained. Container membership
  edges stay in Network rather than being presented as service connections.

The rings are sorted by label and ID and do not permit free node dragging.
Re-layout reconstructs the same radial positions; it cannot scramble the ring.
Network also keeps its calculated node positions while the viewport is panned. Geometries are cached
per projection and filter selection. Network filtering recomputes aggregate
counts, and empty context boxes are removed before layout.

The sidebar searches node and group labels and details. Choosing a result opens
Network Details, enables its filters and declaration switch when necessary,
selects it and frames it. Clicking the background or pressing Escape clears
selection. Double-clicking a machine in Network Hosts opens its contents;
otherwise double-click frames the component. Nodes are keyboard focusable with
Enter or Space to select. Zoom buttons, wheel and pinch control scale; `+` and
`-` zoom, and `F` fits. Resizing preserves the viewport.

Secret values never reach the graph or its API. A node's tooltip names what a
credential is for, never its value.

## The check report

`dgs conf --check` is everything the four tabs would have told you about the
inventory being wrong, written to stdout without opening anything. It is an
[App report](../../tui.md#app-reports): a boolean flag on the app's own
command, declared in the registry beside it.

It runs, in this order:

1. Every inventory file that would not parse, and every manifest with no
   template. These come first because everything below is computed from what did
   parse, so a rule failing underneath may be a consequence rather than a
   fault of its own.
2. [`validate`](https://github.com/d0u9/rhumb/blob/master/docs/inventory.md#validation), rule by rule.
3. The secrets store against the paths the inventory implies, in both
   directions, each named individually — a missing path is `secret sync`'s to
   generate, and an orphaned one is a person's to remove or rename. Equal
   counts of the two say so, because that pattern is a rename rather than a
   pair of unrelated faults.

A clean inventory is one line naming what was read. A report that printed
the whole inventory when nothing is wrong is a report nobody reads the top
of. Anything found is one line each and a non-zero exit, so it fits a
pre-commit hook or a shell loop over several roots.

The count is the error's own message rather than a line of the report: the
report is stdout and the error is stderr, and printing it in both puts the
same sentence in two places.

`dgs conf defaults <service> --root <dir>` prints the service defaults as JSON,
using the same values as the template function `defaults()`. It reads the
service definition independently of inventory and secrets.

`dgs conf nodes --json` lists all declared nodes in ID order, including those
without targets. Use `--node host-a` to select one. Both return the same
`nodes` array from rhumb using `conf.root` or `--root`.

`dgs conf --targets` is the other report: what the generator root holds,
grouped by node, per
[export.md](https://github.com/d0u9/rhumb/blob/master/docs/export.md#targets-and-selectors).

## Editing a secret

`e` on a secret view opens every credential under that view's instance —
[`secret edit`](https://github.com/d0u9/rhumb/blob/master/docs/inventory.md#viewing-and-editing-several-at-once), which this
command is what implements it. This is also the answer to the open question
[`export.md`](https://github.com/d0u9/rhumb/blob/master/docs/export.md#open-questions) has carried since the TUI-first
design: a leaf command's page performing a write, inside the TUI, guarded by
the same confirmation dialog every other write in `dgs` uses. It is not a
Cobra subcommand and needs no separate decision about the command model —
[`secret show`](https://github.com/d0u9/rhumb/blob/master/docs/inventory.md#viewing-and-editing-several-at-once)'s read-only
half is the same view with `e` left unpressed.

Rules carried over unchanged from the design:

- A value changed is written back to its own file, one file per changed
  value.
- A key removed in the editor is left alone; deleting a credential is
  `secret sync`'s decision, not an edit session's.
- A key added that names no path the inventory implies is refused.

## Marking and exporting

The Nodes and Users tabs are also where the TUI exports from:

- `Space` marks a row and everything under it.
- `a` marks the whole tab, or clears every mark.
- `x` exports what is marked, or the row under the cursor when nothing is.

Marks are one set shared by both tabs. What is written is in
[`export.md`](https://github.com/d0u9/rhumb/blob/master/docs/export.md#what-is-written). Services and Secrets carry
no checkboxes.

## What is not here

- **Editing anything but a secret.** The node, instance, user and route views
  are read-only; changing the inventory is still done in its YAML files.
- **A saved or exported image of the graph.** The web page is for looking, not
  for producing a document; if that turns out to be wanted, it is a small
  addition once the layout exists, not a reason to delay this.

## Exporting from the page

Exporting from the TUI happens on the inspect page's Nodes and Users tabs,
per [`inspect.md`](#marking-and-exporting). No separate page is
needed: those two tabs are already the target tree, one by machine and one
by person, so a page of its own would draw the same tree again.

### Selecting

Every row on Nodes and Users carries a checkbox, and marking follows the
tri-state behaviour the recipient checklist in
[`cred/vault.md`](../cred/vault.md#the-flow) uses:

- `Space` marks the row under the cursor and every instance under it: a group,
  a node, a person, a device or credential, or one instance. Pressing it again
  on a fully marked row unmarks the row.
- An instance can then be unmarked on its own. A parent shows `[x]`, `[-]` or
  `[ ]` when all, some or none of its instances are marked.
- `a` marks every instance on the tab, or clears every mark when the tab is
  already fully marked.
- An instance is one process. A device profile that runs a program is one
  instance, named by the profile, and the routes it takes hang under it as
  its own rows. Unmarking some of them exports the program with only the
  routes left marked — this once; the profile's `access` is what narrows it
  for good.

```text
▾ [-] u-node-group-10-01
  ├─ [x] ss-sfo01                ssserver
  └─ [ ] bin-node1               microbin
▾ [x] alex
  ▸ [x] macbook                  alex's device, 2 files
```

The box sits beside the name, after the row's indent, branch and fold marker,
so it keeps the tree's depth.

What is marked is one set of instances, not one per tab. A device marked
under its node on Nodes shows marked under its owner on Users, since they are
the same entry seen from two directions. So nodes and people can be mixed in
one export. The status bar's centre counts the marked instances.

Folded rows keep their mark. A broken target can be marked, and the export
refuses it by name, the same way the command line does.

### Previewing

`Enter` on an instance renders that one target and shows the result, scrollable,
without writing anything. It is the same rendering the export performs, so a
template that cannot find a secret says so here —

```text
missing MicroBin auth password
```

— rather than in the middle of an export, or after the archive has been handed
to someone.

Rendered output is plaintext secrets on the terminal, and stays in its
scrollback. The preview says so, for the same reason opening a vault file does.

### Exporting

`x` exports every marked instance. With nothing marked, it exports what the
row under the cursor stands for: one node, one person, one device, or one
instance. On Services, an instance row exports that one deployment. So
exporting a single thing needs no marking.

The steps are the shared ones: a form, then the confirmation dialog, then the
result in the status bar. The form's header counts the targets and names the
first three, so what is about to be exported is on screen while choosing how.

- **Format.** Bundle (the default), Folder or Zip, and Show — then the
  default — when every file is for one person.
- **Destination.** A directory chosen with the File Explorer: `Enter` on the
  row opens it, starting at `conf.export.dir`.
- **ZIP file name.** Shown only for Zip, initially `conf-export.zip`. The name
  may be changed before confirmation; `.zip` is added when omitted. It must be
  a file name, not a path. The confirmation shows the final archive path.
- **Download.** Shown only for Bundle: when a bundle's release is fetched.
  Per node (the default) follows the node's `download` and fetches
  on the machine where it says nothing; the confirmation shows what each
  bundle will do. On machine leaves it to `./ctl install`, which needs
  the machine online and keeps the bundle small; At export puts the program
  in the bundle, for a machine that cannot reach the release. Both override
  every node. It matters
  only to a service whose program is a release.
- **Replace files already there.** Off by default. When it is off and a file
  would be replaced, the form says so and does not go on. This matches the
  command line's `--overwrite`.

`n` renders every target before anything is written. The confirmation then
lists each file and marks those it `(overwrites)`, the same plan the command
line prints. A successful export clears the marks.

### Deployment bundles

Bundle writes, for each instance with a manifest, what `rhumb deploy build`
makes of its export: `ctl`, `compose.yaml`, `mnt/` and the manifest. Each goes
where the command line puts it, by the rule under
[CLI exports](#remote-cli-exports). Copying one to its
machine and running `./ctl install` there deploys it; no `rhumb` is needed
beside `dgs`. A script runs `./ctl install --yes`, which approves what `ctl`
would ask about, except what can lose data.

The confirmation lists each bundle with what will run it — docker compose,
systemd or launchd, and the platform — and where its program comes from. A
bundle that cannot be built, such as a host instance whose service has no
deploy definition, stops the form naming it, before anything is built or
downloaded. When the build is done, the status bar says where the bundles are
and that each is copied to its machine and installed with `./ctl install`.
Migration reports list storage and dependencies outside the instance directory.

The export the bundles are built from goes to a private temporary directory and
is removed afterwards, whether the build succeeded or not: it is every
credential in plaintext. The confirmation lists each bundle and marks those it
`(rebuilds)`; with Replace off, an existing one stops the form, as a file does
for Folder. A bundle directory holding another instance's bundle is never
replaced.

### Showing one person's files

When every selected file is for one person, Show comes first in the form, and
it is the default. A person's files are the ones pasted into a client, and a
share link is shorter to copy than to write to disk and open again.

Show writes nothing. `n` renders the files and puts them on screen one at a
time. `Tab` moves to the next file and `↑` `↓` scroll. `c` copies the file on
screen to the clipboard through the terminal (OSC 52), up to the 64 KiB a
terminal clipboard takes. The view says the text is plaintext with every
credential in it, and that it stays in the terminal's scrollback.

Show is not offered for a server's files, or for files of more than one
person. Those go to a folder or an archive.

## Configuration keys

These keys are the design's. They belong in `docs/configuration/conf.md` and in
the index table there, written in the change that implements them, per the rule
in [`AGENTS.md`](../../../AGENTS.md). They are listed here so the design reads on
its own, and are not yet a reference.

| Key | Meaning | Default |
| --- | --- | --- |
| `conf.root` | The directory holding `services/` and the inventory. | empty — the page opens with no root and asks for one |
| `conf.secrets` | The root of the secrets tree. | empty — an instance needing a secret refuses to render |
| `conf.export.dir` | Where the destination form opens, for a folder or an archive. | empty — the home directory |

Paths follow the rules in
[`configuration/index.md`](../../configuration/index.md): `~`, `$NAME`, absolute
after expansion.

## Refreshing external changes

Press `r` (or `Ctrl+R`) in Nodes, Users, Services, Secrets, or the Migrate
plan list to reload the generator root, service manifests and secret-store
metadata from disk. Loading runs outside the UI update; the current tab,
existing selected row, fold states and surviving export marks are retained.
A failed generator load keeps the previous snapshot and reports the error;
refresh also works after an initial load failure. Refresh notices clear on the
next key. Secret values are not revealed.

Refresh is unavailable inside export forms and migration editing flows.
Save or discard an unsaved migration draft before refreshing; a successful
refresh rebuilds the migration workspace from the new inventory. In a migration
table, `r` continues to mean Report.

## Remote CLI exports

Explicit `--to` and `--zip` accept `[user@]host:path`. The host can be
an OpenSSH alias. Use an absolute path, a login-relative path or `~/path`.
Prefix a local name containing a colon with `./`. The configured default
and the interactive file picker remain local.

```sh
dgs conf export node:host-a --bundle --to host-a:/srv/out
dgs conf bundle ./instance --to host-a:~/bundle
dgs conf bundle ./instance --to ./bundle --asset example.tar.gz=./archive.tar.gz
dgs conf export node:host-a --to host-a:~/files
dgs conf export node:host-a --zip alice@host-a:~/out.zip
dgs conf artifact export node:host-a tools --to host-a:~/out
dgs conf artifact export node:host-a tools --zip host-a:~/tools.zip
```

Every export, local or remote, directory or ZIP, writes under its destination:

| Export | Path |
| --- | --- |
| `conf export` | `files/<service>/<instance>/` |
| `conf export --bundle` | `bundles/<service>/<instance>/` |
| `conf artifact export` | `artifacts/<artifact>/` |

An export covering several nodes adds `<node>/` after the first directory. A node
with only one bundle, or only one artifact, in the inventory leaves out that name:
its contents go directly under `bundles/` or `artifacts/`. One destination can
hold all three, but separate exports of different nodes can write to the same
paths: give each node its own destination. `conf bundle` writes one bundle to
exactly the directory `--to` names. Changing the selection does not move previous
exports.

A bundle or an artifact changes path when its node goes from one to several or
back. The old copy stays where it was. On macOS a bundle with no `deploy.dir`
runs where it was unpacked and keeps its data in its `mnt/var/`, so deleting the
old copy deletes that data. Follow
[A bundle that changes path](https://github.com/d0u9/rhumb/blob/master/docs/export.md#a-bundle-that-changes-path)
first.

Use a trusted account and private destination. Exports can contain plaintext
credentials. The SSH host key must already be trusted. Install rsync on both ends
with support for `-s` (protected arguments) and `--copy-dest`. Local dgs
uses system OpenSSH. The remote account needs `/bin/sh`, standard Unix file
tools and a SHA-256 utility. No remote dgs or rsync daemon is needed.
Missing rsync stops the transfer. There is no fallback.

One CLI export checks all targets together, prepares one private sibling
directory, runs rsync once and publishes the batch in one receiver session.
The four operations share a private OpenSSH control socket for this export.
An idle connection expires after 15 seconds and can reconnect after a prompt.
No SSH configuration is changed. Rsync uses existing files as
the basis for delta transfers. The receiver checks SHA-256 and permissions
before publication. Paths through symbolic links
are rejected. A failed inspection stops the export.

Folder and artifact exports verify and publish each file independently.
A ZIP is one file. Earlier files or bundles can remain after a later failure.
Export waits for an answer on a terminal; without one it fails at once unless
`--yes` is given. It asks about existing targets. With `--yes`, replacement
also requires `--overwrite`. Standalone `conf bundle` keeps its local rebuild
and `--relabel` rules.

Each bundle is built privately and verified in full before publication.
A new directory is renamed into place. Rebuilding rechecks the existing
identity and host bundle ownership list under a lock. It replaces only
managed entries and rolls back on handled errors. Host bundles track
individual files, including nested paths. Files removed from the managed
list disappear on rebuild. Other files stay in place, and an unmanaged
file blocking a new path stops publication. Readers can see intermediate entries during replacement.
A directory without a bundle identity is never rebuilt: an existing entry
that shares a bundle name stops publication. An interrupt removes the local
and remote staging directories before the command exits.
Do not run installation or other writers concurrently. If SSH loses the
confirmation, inspect the destination before retrying. A hard stop can
leave a lock and a private staging directory containing backups.

## Node artifacts

```sh
dgs conf artifact export node:host-a tools --to ./out
dgs conf artifact export node:host-a tools --zip ./tools.zip
```

Use one exact node and artifact name, and a directory or archive.
Existing directories are reused. Confirm replacements or use `--overwrite --yes`.
Unrelated files, including previously exported files no longer selected, remain.
Directory and ZIP exports hold the artifact under `artifacts/<artifact>/`,
or directly under `artifacts/` when it is the node's only one. The command uses
the generator root and rhumb's node artifact manifest. Keep source files and values non-sensitive.
To include an existing user export, declare it on the receiving node:

```yaml
artifacts:
  tools:
    exports:
      private/token.json: {user: alice, export: notify}
```

Only this binding needs `conf.secrets`. Select exactly one personal export
or one for this node. The rendered file goes to `artifacts/private/token.json`
under `--to` with mode `0600`. It is never passed to artifact templates. Both directory
and ZIP outputs contain plaintext. Use a fresh directory after removing
credentials from the binding.

`dgs conf --check` validates every declared artifact. Keep the configured
secrets directory outside all artifact sources and vice versa. Each directory
selected by `each` must contain at least one file.
