package conf

var actionHelp = map[string]string{
	"defaults": `Print the service defaults as JSON from conf.root or --root.

Examples:
  dgs conf defaults example --root /path/to/generator

Returns the values supplied by the defaults template function.
Requires the service's defaults.yaml and reads independently of inventory and secrets.`,
	"nodes": `List declared nodes in ID order from conf.root or --root.

Examples:
  dgs conf nodes --json
  dgs conf nodes --node host-a --json`,
	"init": `Write the scaffold a generator root starts from, overwriting nothing.

Examples:
  dgs conf init /path/to/generator
  dgs conf init /path/to/generator --secrets /path/to/secrets --gitignore

With no directory argument, use conf.root. --secrets selects a separate secrets
root instead of conf.secrets; --gitignore also writes its ignore file.
Creates starting files without overwriting existing files.`,
	"export": `Render the targets a selector matches and write them to a folder, a zip or deploy bundles.

Examples:
  dgs conf export node:host-a --to /path/to/export
  dgs conf export service:example-web --zip /path/to/export.zip
  dgs conf export user:alice export:link --to - --format yaml
  dgs conf export node:host-a --bundle --to /path/to/bundles

At least one selector is required. Terms use field:value; a bare word names
an instance. Values may contain * (quote such selectors in the shell).
Same-field terms are alternatives; different fields narrow each other.
Use dgs conf --targets to discover targets and configure conf.root/secrets.
--to selects a directory (default conf.export.dir) or - for stdout;
--format yaml bundles stdout documents. --zip selects a ZIP destination.
--bundle builds, under --to, one deploy bundle per matched instance with a
manifest. Files go to files/<service>/<instance>/, bundles to
bundles/<service>/<instance>/; several nodes add <node>/ after the first part.
A node with only one bundle has it directly under bundles/.
--download build fetches releases into the bundle or builds a declared source
with --go-toolchain.
For releases, install leaves the download to ctl on the machine.
--asset name=path replaces a declared release asset with a local archive; repeat for different names.
--services (default conf.services) names the directory of deploy definitions.
--install-root and --label-prefix (default conf.install_root, conf.label_prefix)
set a Linux bundle's install root and the unit/launchd label prefix.
Existing outputs require overwrite confirmation; scripts must use --overwrite.
Confirmed, a bundle built under another label prefix is rebuilt (not macOS).
--yes skips the plaintext-write prompt but does not authorize overwriting.
This renders configuration; it does not copy bundles or run deployment scripts.`,
	"bundle": `Build the deploy bundle for one exported instance, as rhumb deploy build does.

Examples:
  dgs conf bundle /path/to/export/files/example-web/node-1-example-web --to /path/to/bundle
  dgs conf bundle /path/to/export/files/example-share/node-1-example-share --to /path/to/bundle --platform linux/arm64

The argument is one instance's export directory, holding its manifest.
Reads only the export, not conf.root or conf.secrets.
--to is required. A bundle already there is rebuilt; another bundle is refused.
--platform defaults to the node's; a host bundle needs one of the two.
--bin bundles a local program instead of downloading a release.
--download build fetches the release or builds a source into the bundle.
--go-toolchain selects a Go SDK executable for a Go source.
For releases, --download install leaves the download to ctl install.
--asset name=path replaces a declared release asset with a local archive; repeat for different names.
--services (default conf.services) names the directory of deploy definitions;
a host service without one there is refused. --install-root (default conf.install_root, else /srv/rhumb)
is where a Linux bundle with no deploy.dir installs, as <root>/<service>.
--label-prefix (default conf.label_prefix, else rhumb) begins the unit and
launchd label. A bundle of the same instance built under another prefix is
refused unless --relabel; a macOS one always is: uninstall it first.
Copy the bundle to its machine and run ./ctl install. A script passes --yes
to ctl, which approves what it would ask about except what can lose data.`,
	"bundle-gc": `List what installed bundles left behind when deleted without ctl uninstall.

Examples:
  dgs conf bundle-gc
  dgs conf bundle-gc --yes

Run it on the machine the bundles were installed on. It recognizes only
bundles built with the same tool name (--tool, else conf.tool, else dgs).
Looks for systemd units in /etc/systemd/system, launchd agents in
~/Library/LaunchAgents and shims in ~/.local/bin whose bundle directory is
gone. A bundle counts as gone only while its parent directory exists, so a
bundle on an unmounted disk is left alone.
Units and agents are looked for under --label-prefix (default
conf.label_prefix, else rhumb), the prefix the bundles were built with.
Lists only; --yes stops each launchd agent and removes it and each shim. A
systemd unit belongs to root: its entry comes with a script to run as root.`,
	"migrate": `Report, or apply, a migration without the TUI.

Examples:
  dgs conf migrate node --node from=host-a,to=host-b`,
	"migrate node": `Report, or apply, moving a node's workload and renaming what it names.

Examples:
  dgs conf migrate node --node from=host-a,to=host-b
  dgs conf migrate node --node from=host-a,to=host-a --network from=lan,to=home
  dgs conf migrate node --node from=host-a,to=host-a --route from=files,to=share --apply --yes

The same plan as Migrate on the inspect page. Afterwards: dgs conf secret mv
for each moved secret path the report lists, redeploy what it lists, then
dgs conf bundle-gc on the old machine.`,
	"secret": `Generate the credentials the inventory implies, or move a secret path.

Examples:
  dgs conf secret sync
  dgs conf secret mv host-a/app-01 host-b/app-01`,
	"secret sync": `Generate the credentials the inventory implies.

Examples:
  dgs conf secret sync
  dgs conf secret sync --yes

Reads configured conf.root and conf.secrets and generates missing
credentials implied by the inventory. Existing credentials are not
regenerated or deleted. --yes skips confirmation.`,
	"secret mv": `Move a secret path after a rename.

Example:
  dgs conf secret mv host-a/app-01 host-b/app-01

Moves a node, instance or single secret under conf.secrets. It never
replaces an existing file; run dgs conf secret sync afterwards to confirm
the tree is in step.`,
	"dns": `Print backend-neutral DNS records as JSON.

Example:
  dgs conf dns internet --domain example.com

Reads the configured inventory and prints {network, records}.
Each record has name, type, value and source. CNAMEs are preserved,
including external domain endpoints used by published services.
Invalid inventory produces no JSON. It does not query DNS or contact a provider.
TTL, proxy settings, authentication and synchronization belong to your DNS tool.`,
	"reservations": `Print the address reservations a network's router should hold, in address order.

Example:
  dgs conf reservations home

The required argument is a network name in the configured inventory.
Prints that network's address reservations in address order and returns.
Device interfaces can each reserve an address, identified as
host/interface/address. A container with an address of its own on the network
is always listed, as node/instance.
Invalid inventory is refused before any reservation rows are printed.
It does not configure or contact a router.`,
}

const artifactHelp = `Write one node artifact to artifacts/<name>/, or to artifacts/ when it is the
node's only one. Explicit exports include plaintext credentials.
Only bindings with exports require conf.secrets.
Existing directories are reused. Confirm replacements or use --overwrite --yes.

Examples:
  dgs conf artifact export node:host-a tools --to ./out
  dgs conf artifact export node:host-a tools --zip ./tools.zip`
