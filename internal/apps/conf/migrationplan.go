package conf

import (
	"dgs-toolbox/internal/apps/conf/migrationplan"
	"fmt"

	"github.com/d0u9/rhumb/migrate"
)

func migrationRowKey(row migrationRow) string { return row.rowKind().key(row) }

func migrationPlanFromTable(m *migrationTable) migrationplan.Plan {
	p := migrationplan.Plan{Version: migrationplan.Version, SourceNode: m.selectedNode, SourceHost: nodeByID(m.l.Inv, m.selectedNode).Host, Scenario: m.scenario}
	for _, row := range m.rows {
		if row.rowKind().derived {
			continue
		}
		p.Rows = append(p.Rows, migrationplan.Row{Kind: row.kind, Key: migrationRowKey(row), From: row.before, To: row.after})
	}
	return p
}

func applyMigrationPlan(m *migrationTable, p migrationplan.Plan) error {
	if p.Version != migrationplan.Version {
		return fmt.Errorf("unsupported migration plan version %d", p.Version)
	}
	m.selectedNode = ""
	m.rows = nil
	m.selectNode(p.SourceNode)
	if p.SourceHost != nodeByID(m.l.Inv, p.SourceNode).Host {
		return fmt.Errorf("migration source host has changed; create a new plan")
	}
	if m.selectedNode != p.SourceNode || len(m.editableRows()) != len(p.Rows) {
		return fmt.Errorf("migration source inventory has changed; create a new plan")
	}
	for i, saved := range p.Rows {
		current := m.rows[i]
		if saved.Kind != current.kind || saved.Key != migrationRowKey(current) || saved.From != current.before {
			return fmt.Errorf("migration source inventory has changed at %s; create a new plan", saved.Key)
		}
		if saved.To == "" {
			return fmt.Errorf("migration plan has an empty target at %s", saved.Key)
		}
	}
	for i, saved := range p.Rows {
		m.rows[i].after = saved.To
	}
	switch p.Scenario {
	case migrate.Relocate, migrate.Replace:
		m.scenario = p.Scenario
	default:
		return fmt.Errorf("migration plan has unknown scenario %q", p.Scenario)
	}
	m.refreshSecretRows()
	m.refreshRows()
	return nil
}
