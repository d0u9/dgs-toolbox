# Configuration: Device network inventory

Status: implemented. This is the only network inventory format. There is no
historical-format reader, upgrade path or configuration-conversion tool. Actual
inventory edits are a separate operator task; loading never rewrites files.

The [configuration reference](../../configuration/conf.md) lists the keys and
defaults. Rhumb owns parsing, reference resolution, validation and derivation;
dgs displays their results.

## Purpose

Keep device network facts independent of deployment. A host may have multiple
interfaces and MACs, each interface may have multiple named IPs, and devices
without deployed services belong in the same inventory. IP-only and domain-only
connection targets are both valid. Private interface IPs and public ingress are
different facts.

## Ownership and layers

| Object | Owns | Boundary |
| --- | --- | --- |
| Network | Scope, preference, optional subnet and gateway | Not physical wiring or a new routing-table model |
| Host | Stable identity of a physical machine, VM or appliance | Not identified by a MAC |
| Interface | Local stable identifier, optional MAC | Not necessarily an OS interface name |
| Address | Named literal IP and network scope | Never a domain name |
| Endpoint | Explicit connection target in one scope | Reference to an address, or literal IP/domain; not a local ownership claim |
| Node | Deployment identity, optional host reference, runtime and instances | No authored network addresses or MACs |
| Instance | Service, protocol, ports, listeners and publication | Existing transport/application contracts remain |

DHCP and DNS are application protocols consuming these facts. Reservations
associate interface identities with IPv4 addresses; device DNS declarations
associate names with IPs. They do not maintain another copy of an IP.
`links.yaml` still represents sessions between instances, not L2 wiring.

## Files

```text
conf/
├── networks.yaml
├── hosts.yaml
├── names.yaml              # optional DNS aliases
├── naming.yaml             # optional naming rules
├── nodes/<group>/*.yaml
├── services/
├── routes.yaml
├── links.yaml
└── users.yaml
```

Optional `names.yaml` holds alias-to-target names without network fields.
There is no separate `dhcp.yaml` or backend-specific `dns.yaml`. Product-specific settings such as
lease durations and DNS forwarding remain with the appropriate service instance.

## Configuration

```yaml
# naming.yaml
domain: example.com
zones: [dev, vdev, cdev, idev]
device_zone: idev
interfaces: [wired, wifi, en]
---
# hosts.yaml
hosts:
  host-a:
    alias: host-a
    zone: dev
    primary: wired
    interfaces:
      wired:
        mac: "02:00:00:00:00:11"
        addresses:
          home-v4:
            network: home
            ip: 10.0.0.10
            dhcp_reservation: true
      wifi:
        mac: "02:00:00:00:00:12"
        addresses:
          home-v4:
            network: home
            ip: 10.0.0.11
            dhcp_reservation: true
    endpoints:
      home:
        from: {interface: wired, address: home-v4}
      internet:
        address: host-a.example.net
    reaches: [backend]
  host-b:
    endpoints:
      internet:
        address: host-b.example.net
devices:
  switch-1:
    primary: en
    interfaces:
      en:
        mac: "02:00:00:00:00:21"
        addresses:
          home-v4: {network: home, ip: 10.0.0.2, dhcp_reservation: true}
```

```yaml
# nodes/example/node-1.yaml
id: node-1
host: host-a
# Existing runtime, instances and deployment settings follow.
```

`home`, `internet` and `backend` must be declared network scopes. Nodes without
network facts may omit `host`; they cannot author `networks` or `reaches`.
Host/interface/address keys start with an ASCII letter or digit and continue
with letters, digits, hyphens or underscores.

Omitted maps/lists are empty. MAC is optional, reservations default to false,
and a host without `alias` publishes no name. `devices` holds appliances
nothing is deployed to, keyed by alias, with no endpoints or `reaches`. A host can contain only endpoints, only interface
facts, or MAC-only interfaces. No endpoint or interface address is selected
implicitly. Host binding is explicit and one-to-one, even when identifiers match.

## References and behavior

References have fixed depth: Node → Host; Endpoint → Interface → Address.
Endpoint `from` and literal `address` are mutually exclusive. A reference must
name both the interface and address in the same host and network scope.
Endpoints cannot reference other endpoints or DNS records.

An address edit changes the one owned IP; its endpoint, DNS and reservation
consumers follow. Switching an endpoint reference changes neither interface IP.
Literal endpoints do not follow string matches. No DNS lookup occurs during
loading, checking or rendering. Interface facts do not automatically publish
endpoints or infer additional reachability.

The existing network preference, explicit `reaches`, `universal`, same-node,
container and link rules continue to choose connection targets. Effective
`Node.Networks` and `Node.Reaches` are computed Go values, not YAML fields.
Invalid references produce diagnostics and no partial effective address set.

## Independent consumers

- DHCP rows require explicit reservation opt-in, a valid MAC and IPv4. A
  container with an address of its own on the network is always a row, as
  `node/instance`: its runtime assigns the address without asking. One
  MAC/network reserves at most one IPv4; other static IPs remain valid. Rows
  of interfaces identify `host/interface/address`; all are address-ordered and retain typed
  source identities. Invalid inventory emits no reservation rows.
- Names are computed, never written: see [DNS layers](#dns-layers). A host
  identifier is not a DNS name by itself. Service `ports.published` remains with services and preserves
  proxy-ingress derivation. Domain endpoints generate CNAMEs for published service names; endpoints alone
  do not request records.
- Local bind/publication behavior stays with existing instance/deployment rules.
  Public ingress does not prove local IP ownership; new interface data does not
  automatically change container bindings or widen listeners.

IP ownership is counted per address declaration and scope. MAC ownership is
counted per participating interface and scope, so several IPs on one interface
are not duplicate MAC owners. References never create another owner. Subnet,
reference and DNS conflict checks report the authored sources.

## Conflict checking

`dgs conf --check` and migration previews use rhumb's shared validator. Explicit
listener IPs are normalized before comparison. A wildcard and a specific bind
of the same IP family conflict on the same node, port and protocol. Containers
are checked against their derived host mappings; ports with no host mapping
claim no host listener. Empty binds retain service-default semantics, including
the existing duplicate-empty-bind check; no default listener or cross-family
IPv6 socket behavior is inferred.

Fixed container addresses and gateways compare normalized IPs. Members of one
declared process share one container address claim and must agree on the fixed
address, or runtime allocation, on every joined network. Independent containers
cannot claim the same address on one node's container network. Each runtime
owner is counted once per normalized address, even when another owner already
claims it, so additional members do not repeat that conflict in the report.

A container subnet must not overlap another container network on the same node.
It is not compared with host-interface subnets: the host interface may be the
gateway interface of that same container bridge. The current model cannot
distinguish this from an independent conflicting network; checks between those
scopes remain undecided.

These checks inspect authored and derived values; they do not probe a running
service, apply network settings or load any bundled deployment definition.

## DNS layers

Host and device names are computed from `naming.yaml`, as rhumb's
[names on a network](https://github.com/d0u9/rhumb/blob/master/docs/inventory.md#names-on-a-network)
describes. With alias `a` in zone `z`, each interface `i` is
`a-i.z.<domain>` on all its addresses (A and AAAA), and the primary interface
also carries `a.z.<domain>`. Above, host-a is `host-a.dev.example.com` and
`host-a-wired.dev.example.com` on 10.0.0.10, and `host-a-wifi.dev.example.com`
on 10.0.0.11; switch-1 is `switch-1.idev.example.com` and
`switch-1-en.idev.example.com`. Interface keys of a named host or device must
be in its `interfaces`, a zone in its `zones`, and devices are in its
`device_zone`.

`match` in `naming.yaml` declares the user's own identifier rules as regular
expressions: `nodes`, `hosts` and `devices`. A named group `group` in `nodes`
must equal the node's directory. `dgs conf --check` reports what breaks them.

A service's published name is a CNAME to the name of the interface its
answering host's endpoint selects; with no such interface it uses the
endpoint: A/AAAA for an IP, CNAME for a domain. Proxy routes use the proxy
host. Any other name is an alias in `names.yaml`.

```yaml
# Optional generator-root names.yaml:
names:
  nas.example.com: host-a.dev.example.com
```

Aliases follow targets into every network containing them, including alias
chains. Targets absent everywhere, duplicate names (a name holds one A and one AAAA, never a CNAME beside them),
missing internal targets, cycles and chains beyond 8 CNAME hops are errors.
Explicit domain endpoints can terminate outside the inventory. `flatnames`
refuses such chains without querying DNS.
DNS names compare case-insensitively with a final dot ignored.

Identical records requested by different published ports merge into one record;
repeating a name inside one port is an error. Physical-network aliases and
interface/device names do not enter container tables. Rule 30 isolates DNS tables
by network, but rule 18 separately restricts primary published names (the first
entry) globally, including across nodes whose networks are different.

Templates choose their backend: `names "home"` returns `.Name`, `.Type`, `.Value`
and `.Source` records (`A`, `AAAA`, `CNAME`); `flatnames "home"` resolves chains to
IP records for hosts-only backends. Container tables remain scoped to their own
node and contain fixed IP records. `dgs conf dns <network>` exports generic `{network, records}` JSON with
`name`, `type`, `value`, `source` fields. External tools choose provider-specific
settings and apply records. No live DNS queries, backend writes or historical
format adapters are part of this feature.

Inventory YAML contains one mapping document; extra documents and null roots
are rejected. Root and nested merges retain YAML override precedence while
rejecting effective null records. Both raw `names` and `flatnames` report DNS
input/graph errors instead of exporting a partial table; templates that never
read either function can still render independently.

## Existing machine-move workflow

The existing Migrate page continues to support machine moves, with IP, MAC,
endpoint and network-scope edits targeting their actual Host fields. It does not
convert configuration formats or extract network inventory from node files.
Saved plans use one current schema and record the source host. Reports are bound
to input digests; changed inputs refuse apply. Replacements are loaded and
validated in a temporary tree before writes, with existing backup and handled
rollback behavior. This is not multi-file crash atomicity.

## Completion boundary

The delivery covers the single format, reference resolution, validation, DHCP
listing, DNS integration, inspection, machine-move adaptation, examples and tests.
It does not include a configuration migration/conversion tool or compatibility
adapters. It does not apply OS settings or update real DHCP/DNS servers.

No VLAN/switch/bond topology, dynamic discovery, IP allocation, automatic
failover, DHCPv6, full dual-stack support or general DNS RRsets are introduced.
Multiple stored addresses do not imply multi-answer DNS or load balancing.
