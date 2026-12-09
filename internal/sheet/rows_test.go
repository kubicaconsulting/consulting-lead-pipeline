package sheet

import (
	"testing"
	"time"

	"github.com/kubicaconsulting/consulting-lead-pipeline/internal/model"
)

var day = time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)

func TestCompanyRowColumns(t *testing.T) {
	rows := CompanyRows([]model.Scored{{
		A:            model.Assessment{Company: "Acme", Market: "es", Domain: "acme.io", OpenRoleURLs: []string{"u1", "u2"}},
		CompanyScore: 95.96, Outreach: true, Flags: []string{"local_entity_unknown"},
	}}, day)
	if len(rows) != 1 || len(rows[0]) != len(CompanyColumns) {
		t.Fatalf("rows=%d cols=%d want %d", len(rows), len(rows[0]), len(CompanyColumns))
	}
	r := rows[0]
	if r[col(CompanyColumns, "company")] != "Acme" || r[col(CompanyColumns, "market")] != "es" {
		t.Errorf("row = %v", r)
	}
	if r[col(CompanyColumns, "company_score")] != 96.0 {
		t.Errorf("score = %v", r[col(CompanyColumns, "company_score")])
	}
	if r[col(CompanyColumns, "open_roles")] != "u1\nu2" || r[col(CompanyColumns, "last_assessed")] != "2026-11-25" {
		t.Errorf("roles/date = %v / %v", r[col(CompanyColumns, "open_roles")], r[col(CompanyColumns, "last_assessed")])
	}
	if r[col(CompanyColumns, "status")] != "new" {
		t.Errorf("status = %v", r[col(CompanyColumns, "status")])
	}
}

func TestLeadRowColumns(t *testing.T) {
	g := model.GateResult{Job: model.Job{Title: "Senior Go", Company: "Acme", Market: "es", URL: "u", Posted: day},
		X: model.Extracted{City: "barcelona", Mode: "hybrid", SalaryLoYear: 60000, SalaryHiYear: 70000, MainStack: "go", Level: "senior"}, Pass: true}
	rows := LeadRows([]model.GateResult{g}, []float64{81.24})
	if len(rows[0]) != len(LeadColumns) {
		t.Fatalf("cols=%d want %d", len(rows[0]), len(LeadColumns))
	}
	if rows[0][col(LeadColumns, "role_score")] != 81.2 || rows[0][col(LeadColumns, "posted")] != "2026-11-25" {
		t.Errorf("row = %v", rows[0])
	}
}

func col(cols []string, name string) int {
	for i, c := range cols {
		if c == name {
			return i
		}
	}
	return -1
}

func TestTierColumnsGoAfterNotes(t *testing.T) {
	// New columns are appended so existing dashboard formulas keep their letters.
	if CompanyColumns[18] != "notes" || CompanyColumns[19] != "tier" || CompanyColumns[20] != "tier_basis" {
		t.Errorf("company columns = %v", CompanyColumns)
	}
	if LeadColumns[15] != "notes" || LeadColumns[16] != "tier" {
		t.Errorf("lead columns = %v", LeadColumns)
	}
}

func TestRowsCarryTier(t *testing.T) {
	c := CompanyRows([]model.Scored{{A: model.Assessment{Company: "Acme"}, Tier: "2", TierBasis: "signals"}}, day)
	if c[0][col(CompanyColumns, "tier")] != "2" || c[0][col(CompanyColumns, "tier_basis")] != "signals" {
		t.Errorf("company row = %v", c[0])
	}
	l := LeadRows([]model.GateResult{{Job: model.Job{Company: "Acme"}, Tier: "3"}}, []float64{50})
	if l[0][col(LeadColumns, "tier")] != "3" {
		t.Errorf("lead row = %v", l[0])
	}
}

func TestRankColumnsFollowTier(t *testing.T) {
	// Hidden helper columns turn tier and status into numbers the sheet can sort on.
	if CompanyColumns[21] != "tier_rank" || CompanyColumns[22] != "status_rank" {
		t.Errorf("company columns = %v", CompanyColumns)
	}
	if LeadColumns[17] != "tier_rank" || LeadColumns[18] != "status_rank" {
		t.Errorf("lead columns = %v", LeadColumns)
	}
	c := CompanyRows([]model.Scored{{A: model.Assessment{Company: "Acme"}, Tier: "3"}}, day)
	if f, _ := c[0][21].(string); f != `=SWITCH(TO_TEXT(INDIRECT("T"&ROW())),"3",4,"2",3,"unknown",2,"1",1,0)` {
		t.Errorf("company tier_rank = %v", c[0][21])
	}
	if f, _ := c[0][22].(string); f != statusRank("R") {
		t.Errorf("company status_rank = %v", c[0][22])
	}
	l := LeadRows([]model.GateResult{{Job: model.Job{Company: "Acme"}, Tier: "2"}}, []float64{50})
	if f, _ := l[0][17].(string); f != tierRank("Q") || l[0][18] != statusRank("O") {
		t.Errorf("lead ranks = %v / %v", l[0][17], l[0][18])
	}
}
