package sheet

import (
	"strings"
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

func TestImportantColumnsComeFirst(t *testing.T) {
	// The columns scanned most sit on the left; raw evidence sits on the right.
	wantC := []string{"company", "tier", "company_score", "status", "outreach", "industry_tier", "reason",
		"open_roles", "last_assessed", "notes", "sponsorship", "local_entity", "headcount", "funding",
		"platform", "flags", "tier_basis", "domain", "website", "sources", "market", "tier_rank", "status_rank"}
	wantL := []string{"company", "title", "tier", "role_score", "status", "level", "salary_lo", "salary_hi",
		"mode", "city", "main_stack", "posted", "url", "notes", "flags", "source", "market", "tier_rank", "status_rank"}
	if strings.Join(CompanyColumns, ",") != strings.Join(wantC, ",") {
		t.Errorf("company columns = %v", CompanyColumns)
	}
	if strings.Join(LeadColumns, ",") != strings.Join(wantL, ",") {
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

func TestRankFormulasReadTheirOwnRow(t *testing.T) {
	// Whole-column INDEX references survive sorting and column moves.
	c := CompanyRows([]model.Scored{{A: model.Assessment{Company: "Acme"}, Tier: "3"}}, day)
	if f := c[0][col(CompanyColumns, "tier_rank")]; f != `=SWITCH(TO_TEXT(INDEX(B:B,ROW())),"3",4,"2",3,"unknown",2,"1",1,0)` {
		t.Errorf("company tier_rank = %v", f)
	}
	if f := c[0][col(CompanyColumns, "status_rank")]; f != `=SWITCH(INDEX(D:D,ROW()),"interviewing",6,"applied",5,"watching",4,"new",3,"rejected",2,"closed",1,3)` {
		t.Errorf("company status_rank = %v", f)
	}
	l := LeadRows([]model.GateResult{{Job: model.Job{Company: "Acme"}, Tier: "2"}}, []float64{50})
	if f := l[0][col(LeadColumns, "tier_rank")]; f != `=SWITCH(TO_TEXT(INDEX(C:C,ROW())),"3",4,"2",3,"unknown",2,"1",1,0)` {
		t.Errorf("lead tier_rank = %v", f)
	}
	if f := l[0][col(LeadColumns, "status_rank")]; f != `=SWITCH(INDEX(E:E,ROW()),"interviewing",6,"applied",5,"watching",4,"new",3,"rejected",2,"closed",1,3)` {
		t.Errorf("lead status_rank = %v", f)
	}
}

func TestRowValuesFollowHeaders(t *testing.T) {
	c := CompanyRows([]model.Scored{{A: model.Assessment{Company: "Acme", Market: "es", Domain: "acme.io",
		Reason: "why", Sources: "src"}, CompanyScore: 70}}, day)[0]
	for name, want := range map[string]any{"company": "Acme", "market": "es", "domain": "acme.io",
		"reason": "why", "sources": "src", "company_score": 70.0, "notes": ""} {
		if got := c[col(CompanyColumns, name)]; got != want {
			t.Errorf("company %s = %v, want %v", name, got, want)
		}
	}
	g := model.GateResult{Job: model.Job{Title: "Go", Company: "Acme", Market: "es", URL: "u", Source: "linkedin"},
		X: model.Extracted{City: "barcelona", Mode: "hybrid", MainStack: "go", Level: "senior"}}
	l := LeadRows([]model.GateResult{g}, []float64{50})[0]
	for name, want := range map[string]any{"company": "Acme", "title": "Go", "url": "u", "source": "linkedin",
		"city": "barcelona", "mode": "hybrid", "main_stack": "go", "level": "senior", "market": "es", "status": "new"} {
		if got := l[col(LeadColumns, name)]; got != want {
			t.Errorf("lead %s = %v, want %v", name, got, want)
		}
	}
}

func TestOtherRoleRows(t *testing.T) {
	g := model.GateResult{Job: model.Job{Title: "Staff Engineer", Company: "Acme", Market: "es", URL: "u"},
		X: model.Extracted{Level: "lead"}, Track: "staff", Tier: "3", Pass: true}
	rows := OtherRoleRows([]model.GateResult{g}, []float64{77.77})
	if len(rows[0]) != len(OtherRoleColumns) {
		t.Fatalf("cols=%d want %d", len(rows[0]), len(OtherRoleColumns))
	}
	r := rows[0]
	if r[col(OtherRoleColumns, "track")] != "staff" || r[col(OtherRoleColumns, "role_score")] != 77.8 {
		t.Errorf("row = %v", r)
	}
	// The rank formulas must point at this tab's own tier (D) and status (F) columns.
	if !strings.Contains(r[col(OtherRoleColumns, "tier_rank")].(string), "INDEX(D:D") ||
		!strings.Contains(r[col(OtherRoleColumns, "status_rank")].(string), "INDEX(F:F") {
		t.Errorf("rank formulas = %v / %v", r[col(OtherRoleColumns, "tier_rank")], r[col(OtherRoleColumns, "status_rank")])
	}
}
