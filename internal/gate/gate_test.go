package gate

import (
	"slices"
	"testing"
	"time"

	"github.com/kubicaconsulting/consulting-lead-pipeline/internal/config"
	"github.com/kubicaconsulting/consulting-lead-pipeline/internal/model"
)

var now = time.Date(2026, 11, 25, 6, 0, 0, 0, time.UTC)

func cfg(t *testing.T) *config.Config {
	t.Helper()
	c, err := config.Load("../../config", "es")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// base is a job that passes every gate: senior Go role in Barcelona, hybrid.
func base() model.Job {
	return model.Job{
		ID: "1", Title: "Senior Backend Engineer", Company: "Acme", URL: "https://x/1",
		City: "Barcelona", Desc: "We build our platform in Go. Hybrid, 2 days in office.",
	}
}

func one(t *testing.T, j model.Job, seen []model.SeenCompany) model.GateResult {
	t.Helper()
	p, e := Run([]model.Job{j}, seen, now, cfg(t))
	if len(p)+len(e) != 1 {
		t.Fatalf("got %d passed + %d excluded", len(p), len(e))
	}
	if len(p) == 1 {
		return p[0]
	}
	return e[0]
}

func TestGates(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*model.Job)
		pass   bool
		reason string // expected in Reasons when excluded
		flag   string // expected in Flags when passed
	}{
		{"base passes, salary unknown flagged", func(j *model.Job) {}, true, "", "salary_unknown"},
		{"salary below floor", func(j *model.Job) { j.SalaryText = "45.000 - 50.000 €" }, false, "salary_below_floor", ""},
		{"salary between floor and target", func(j *model.Job) { j.SalaryText = "60.000 - 65.000 €" }, true, "", "salary_below_target"},
		{"madrid hybrid excluded", func(j *model.Job) { j.City = "Madrid" }, false, "location_mode", ""},
		{"valencia remote passes", func(j *model.Job) { j.City = "Valencia"; j.WorkMode = "Remote"; j.Desc = "Go platform." }, true, "", ""},
		{"rights required", func(j *model.Job) { j.Desc += " You must have the right to work in the EU." }, false, "requires_work_rights", ""},
		{"based in flagged", func(j *model.Job) { j.Desc += " Debes residir en España." }, true, "", "based_in_wording"},
		{"junior excluded", func(j *model.Job) { j.Title = "Junior Backend Engineer" }, false, "seniority", ""},
		{"java only excluded", func(j *model.Job) { j.Title = "Senior Java Engineer"; j.Desc = "Spring Boot. Hybrid." }, false, "stack", ""},
		{"solutions architect passes without a target stack", func(j *model.Job) {
			j.Title = "Senior Solutions Architect"
			j.Desc = "AWS, Kubernetes and API integrations with enterprise customers. Hybrid."
		}, true, "", "stack_not_required"},
		{"staff engineer still needs a target stack", func(j *model.Job) { j.Title = "Staff Engineer"; j.Desc = "Spring Boot. Hybrid." }, false, "stack", ""},
		{"consulting still needs a target stack", func(j *model.Job) { j.Title = "Freelance Backend Consultant"; j.Desc = "Java and Spring. Hybrid." }, false, "stack", ""},
		{"senior title but 3+ years excluded", func(j *model.Job) { j.Desc += " 3+ years of experience." }, false, "experience_below_min", ""},
		{"10+ years flagged as preferred", func(j *model.Job) { j.Desc += " 10+ years of experience." }, true, "", "experience_10_plus"},
		{"unknown level flagged", func(j *model.Job) { j.Title = "Backend Engineer" }, true, "", "level_unknown"},
	}
	for _, k := range cases {
		j := base()
		k.mutate(&j)
		g := one(t, j, nil)
		if g.Pass != k.pass {
			t.Errorf("%s: pass=%v reasons=%v", k.name, g.Pass, g.Reasons)
			continue
		}
		if k.reason != "" && !slices.Contains(g.Reasons, k.reason) {
			t.Errorf("%s: reasons=%v, want %s", k.name, g.Reasons, k.reason)
		}
		if k.flag != "" && !slices.Contains(g.Flags, k.flag) {
			t.Errorf("%s: flags=%v, want %s", k.name, g.Flags, k.flag)
		}
	}
}

func TestRecentlyAssessed(t *testing.T) {
	j := base()
	seen := func(days int, urls ...string) []model.SeenCompany {
		return []model.SeenCompany{{Key: "acme", LastAssessed: now.AddDate(0, 0, -days), RoleURLs: urls}}
	}
	if g := one(t, j, seen(10, j.URL)); g.Pass || !slices.Contains(g.Reasons, "recently_assessed") {
		t.Errorf("same role 10 days ago: pass=%v reasons=%v", g.Pass, g.Reasons)
	}
	if g := one(t, j, seen(10, "https://x/old")); !g.Pass {
		t.Errorf("new role 10 days ago should pass: %v", g.Reasons)
	}
	if g := one(t, j, seen(61, j.URL)); !g.Pass {
		t.Errorf("61 days ago should pass: %v", g.Reasons)
	}
}

func TestKey(t *testing.T) {
	if a, b := Key("Glovoapp23 SL", ""), Key("GLOVO", ""); !Same(a, b) || b != "glovo" {
		t.Errorf("Key = %q / %q, want the same company", a, b)
	}
	if Same(Key("Acme", ""), Key("Acmeco Bank", "")) == false {
		t.Errorf("prefix names should match")
	}
	if Same(Key("Bit", ""), Key("Bitpanda", "")) {
		t.Errorf("short prefixes (<4 chars) must not match")
	}
	if k := Key("Acme", "acme.io"); k != "acme.io" {
		t.Errorf("Key with domain = %q", k)
	}
	if k := Key("Beta Insure S.L.", ""); k != "betainsure" {
		t.Errorf("Key = %q, want betainsure", k)
	}
	if k := Key("Acme", "https://www.Acme.io/careers"); k != "acme.io" {
		t.Errorf("Key from URL = %q", k)
	}
}

func TestBatchDedupeKeepsRichest(t *testing.T) {
	a, b := base(), base()
	b.ID, b.URL, b.Desc = "2", "https://x/2", b.Desc+" Plus a much longer description of the role."
	p, _ := Run([]model.Job{a, b}, nil, now, cfg(t))
	if len(p) != 1 || p[0].Job.ID != "2" {
		t.Fatalf("passed=%d first=%v", len(p), p)
	}
}

func TestSeenByDomainMatchesJobByName(t *testing.T) {
	j := base()
	j.Company = "Glovo"
	seen := []model.SeenCompany{{Key: "glovoapp.com", Name: "Glovo", LastAssessed: now.AddDate(0, 0, -5), RoleURLs: []string{j.URL}}}
	if g := one(t, j, seen); g.Pass || !slices.Contains(g.Reasons, "recently_assessed") {
		t.Errorf("company seen by domain not matched by name: pass=%v reasons=%v", g.Pass, g.Reasons)
	}
}

func TestAdRefusingSponsorshipExcluded(t *testing.T) {
	j := base()
	j.Desc += " No visa sponsorship available."
	if g := one(t, j, nil); g.Pass || !slices.Contains(g.Reasons, "sponsorship_refused") {
		t.Errorf("pass=%v reasons=%v", g.Pass, g.Reasons)
	}
}

func TestMinimumOnlySalaryNotExcluded(t *testing.T) {
	j := base()
	j.SalaryLo = 50000
	if g := one(t, j, nil); !g.Pass || !slices.Contains(g.Flags, "salary_min_only") {
		t.Errorf("board min-only: pass=%v reasons=%v flags=%v", g.Pass, g.Reasons, g.Flags)
	}
	k := base()
	k.SalaryText = "Desde 50.000€ brutos/año"
	if g := one(t, k, nil); !g.Pass || !slices.Contains(g.Flags, "salary_min_only") {
		t.Errorf("text min-only: pass=%v reasons=%v flags=%v", g.Pass, g.Reasons, g.Flags)
	}
}

func TestJobSalaryAloneGivesTier2(t *testing.T) {
	j := base()
	j.SalaryText = "95.000€ - 110.000€ brutos/año"
	g := one(t, j, nil)
	if g.Tier != "2" || g.TierBasis != "auto 2: salary €102k" {
		t.Errorf("tier=%q basis=%q", g.Tier, g.TierBasis)
	}
}

func TestJobSalaryPlusGlobalSignalsGivesTier3(t *testing.T) {
	j := base()
	j.SalaryText = "95.000€ - 110.000€ brutos/año"
	j.Desc += " Our product is used by customers in 40 countries. Stock options for senior engineers."
	g := one(t, j, nil)
	if g.Tier != "3" {
		t.Errorf("tier=%q basis=%q", g.Tier, g.TierBasis)
	}
}

func TestJobTierConsultancyIsTier1(t *testing.T) {
	j := base()
	j.Desc += " Somos una consultora tecnológica; trabajarás para nuestro cliente final del sector bancario."
	g := one(t, j, nil)
	if g.Tier != "1" || g.TierBasis != "auto 1: consultancy" {
		t.Errorf("tier=%q basis=%q", g.Tier, g.TierBasis)
	}
}

func TestJobTierFromAdSignals(t *testing.T) {
	j := base()
	j.Desc += " Our product is used by customers in 40 countries. Stock options for senior engineers."
	g := one(t, j, nil)
	if g.Tier != "2" || g.TierBasis != "auto 2: own product, international clients, equity for seniors" {
		t.Errorf("tier=%q basis=%q hints=%v", g.Tier, g.TierBasis, g.X.TierHints)
	}
}

func TestJobTierUnknownWithoutEvidence(t *testing.T) {
	g := one(t, base(), nil)
	if g.Tier != "unknown" {
		t.Errorf("tier=%q basis=%q", g.Tier, g.TierBasis)
	}
}

func TestHollowLeadTitleFlagged(t *testing.T) {
	j := base()
	j.Title = "Lead Backend Engineer"
	j.Desc = "Maintain and extend existing features of our Go services, following established standards. Hybrid, 2 days in office."
	g := one(t, j, nil)
	if !slices.Contains(g.Flags, "hollow_title") {
		t.Errorf("flags=%v", g.Flags)
	}
}

func TestLeadTitleWithSeniorScopeNotHollow(t *testing.T) {
	j := base()
	j.Title = "Lead Backend Engineer"
	j.Desc = "Maintain and extend our Go services and own system design for the payments platform. Hybrid, 2 days in office."
	g := one(t, j, nil)
	if slices.Contains(g.Flags, "hollow_title") {
		t.Errorf("flags=%v", g.Flags)
	}
}

func TestScopeSignalsExtracted(t *testing.T) {
	j := base()
	j.Desc = "Replace our monolith with event-driven services handling 40M events/day. You will define technical standards alongside our staff engineers. Hybrid, 2 days in office, Go."
	g := one(t, j, nil)
	for _, k := range []string{"rebuild", "scale", "standards", "ic_track"} {
		if !slices.Contains(g.X.ScopeSignals, k) {
			t.Errorf("missing %s in %v", k, g.X.ScopeSignals)
		}
	}
	if slices.Contains(g.X.ScopeSignals, "maintenance") {
		t.Errorf("unexpected maintenance in %v", g.X.ScopeSignals)
	}
}

func TestMaintenanceScopeSignal(t *testing.T) {
	j := base()
	j.Desc = "Maintain and extend existing features in Go. Fast-paced environment. Hybrid, 2 days in office."
	g := one(t, j, nil)
	if !slices.Contains(g.X.ScopeSignals, "maintenance") || slices.Contains(g.X.ScopeSignals, "scale") {
		t.Errorf("scope = %v", g.X.ScopeSignals)
	}
}

func TestClosedCompanyExcludedWhateverTheDate(t *testing.T) {
	// A company marked closed in the tracker keeps its row but never comes back for outreach,
	// even long after its last assessment and with a new ad.
	seen := []model.SeenCompany{{Key: "acme", Name: "Acme", LastAssessed: now.AddDate(-1, 0, 0), Status: "closed"}}
	g := one(t, base(), seen)
	if g.Pass || !slices.Contains(g.Reasons, "company_closed") {
		t.Errorf("pass=%v reasons=%v", g.Pass, g.Reasons)
	}
}

func TestOpenStatusDoesNotExclude(t *testing.T) {
	seen := []model.SeenCompany{{Key: "acme", Name: "Acme", LastAssessed: now.AddDate(-1, 0, 0), Status: "watching"}}
	if g := one(t, base(), seen); !g.Pass {
		t.Errorf("reasons=%v", g.Reasons)
	}
}
