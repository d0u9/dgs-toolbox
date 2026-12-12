package conf

import (
	"github.com/d0u9/rhumb/inventory"
	"github.com/d0u9/rhumb/migrate"
)

// migrationRowKind is one kind of row in the migration table: the section
// it is listed under, the hint its detail shows, the key a saved plan finds
// it by, and how an edit of it enters the migration plan. A derived row is
// computed by the preview: it is never edited or saved.
type migrationRowKind struct {
	section string
	hint    string
	derived bool
	key     func(migrationRow) string
	apply   func(o *migrate.Options, row migrationRow)
	// hostLabel names a host edit's row; only host kinds have one.
	hostLabel func(h inventory.Host, c migrate.HostChange) string
}

func rowBefore(row migrationRow) string { return row.before }

func hostRowKey(row migrationRow) string {
	return row.host + "/" + row.iface + "/" + row.address + "/" + row.network
}

func endpointLabel(_ inventory.Host, c migrate.HostChange) string { return "ENDPOINT " + c.Network }

func applyHostRow(o *migrate.Options, row migrationRow) {
	o.Hosts = append(o.Hosts, hostChangeFromRow(row))
}

// migrationRowKinds is every kind of migration row: the only list.
var migrationRowKinds = map[string]migrationRowKind{
	"node": {section: "NODE", key: rowBefore,
		apply: func(o *migrate.Options, row migrationRow) { o.Node.To = row.after }},
	"network": {section: "NETWORKS", key: func(row migrationRow) string { return row.network },
		apply: func(o *migrate.Options, row migrationRow) {
			o.Networks = append(o.Networks, migrate.Rename{From: row.network, To: row.after})
		}},
	"host-ip": {section: "INTERFACE ADDRESSES", key: hostRowKey, apply: applyHostRow,
		hint: "This edits the interface IP. All references, DNS and reservations follow it.",
		hostLabel: func(h inventory.Host, c migrate.HostChange) string {
			return "IP " + c.Interface + "/" + c.Address + " (" + h.Interfaces[c.Interface].Addresses[c.Address].Network + ")"
		}},
	"host-mac": {section: "INTERFACE ADDRESSES", key: hostRowKey, apply: applyHostRow,
		hostLabel: func(_ inventory.Host, c migrate.HostChange) string { return "MAC " + c.Interface }},
	"host-endpoint": {section: "CONNECTION ENDPOINTS", key: hostRowKey, apply: applyHostRow, hostLabel: endpointLabel},
	"host-target": {section: "CONNECTION ENDPOINTS", key: hostRowKey, apply: applyHostRow, hostLabel: endpointLabel,
		hint: "Target format: interface/address. This switches the endpoint; it does not edit either IP."},
	"instance": {section: "INSTANCES", key: rowBefore,
		apply: func(o *migrate.Options, row migrationRow) {
			o.Instances = append(o.Instances, migrate.Rename{From: row.before, To: row.after})
		}},
	"published": {section: "PUBLISHED", key: func(row migrationRow) string { return row.instance + ":" + row.port },
		apply: func(o *migrate.Options, row migrationRow) {
			o.Published = append(o.Published, migrate.PublishedChange{Instance: row.instance, Port: row.port, To: row.after})
		}},
	"route": {section: "ROUTES", key: rowBefore,
		apply: func(o *migrate.Options, row migrationRow) {
			o.Routes = append(o.Routes, migrate.Rename{From: row.before, To: row.after})
		}},
	"secret": {section: "SECRETS", derived: true},
}

// rowKind is the kind of row. A kind missing from migrationRowKinds is a
// programming error, so it panics rather than being listed under a guess.
func (row migrationRow) rowKind() migrationRowKind {
	k, ok := migrationRowKinds[row.kind]
	if !ok {
		panic("migration row of unknown kind " + row.kind)
	}
	return k
}
