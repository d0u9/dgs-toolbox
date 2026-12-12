package conf

import (
	"strings"

	"github.com/d0u9/rhumb/inventory"
	"github.com/d0u9/rhumb/migrate"
)

// hostMigrationRows is one row per host field rhumb's migration can edit.
func hostMigrationRows(host string, h inventory.Host) []migrationRow {
	var rows []migrationRow
	for _, c := range migrate.HostEdits(h) {
		row := migrationRow{kind: "host-" + c.Kind, source: c.Source(host), before: c.From, after: c.To,
			host: host, iface: c.Interface, address: c.Address, network: c.Network}
		row.label = row.rowKind().hostLabel(h, c)
		rows = append(rows, row)
	}
	return rows
}

func hostChangeFromRow(row migrationRow) migrate.HostChange {
	return migrate.HostChange{Kind: strings.TrimPrefix(row.kind, "host-"), Interface: row.iface, Address: row.address, Network: row.network, From: row.before, To: row.after}
}
