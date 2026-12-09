package score

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/kubicaconsulting/consulting-lead-pipeline/internal/config"
	"github.com/kubicaconsulting/consulting-lead-pipeline/internal/model"
	"github.com/kubicaconsulting/consulting-lead-pipeline/internal/tier"
)

func cfg(t *testing.T) *config.Config {
	t.Helper()
	c, err := config.Load("../../config", "es")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func near(a, b float64) bool { return math.Abs(a-b) <= 0.1 }

func TestCompanyFintechModernising(t *testing.T) {
	s := Company(model.Assessment{IndustryTier: "fintech", Headcount: 400, Funding: "unknown", Platform: "modernise", Sponsorship: "unknown", LocalEntity: "yes"}, cfg(t))
	if !near(s.CompanyScore, 84.5) || !s.Outreach {
		t.Errorf("score=%v outreach=%v breakdown=%v", s.CompanyScore, s.Outreach, s.Breakdown)
	}
}

func TestCompanyAgency(t *testing.T) {
	s := Company(model.Assessment{IndustryTier: "agency_outsourcing", Headcount: 30, Platform: "maintenance", Sponsorship: "unknown", LocalEntity: "yes"}, cfg(t))
	if !near(s.CompanyScore, 21.0) || s.Outreach {
		t.Errorf("score=%v outreach=%v", s.CompanyScore, s.Outreach)
	}
}

func TestFundingImpliesMaturity(t *testing.T) {
	s := Company(model.Assessment{IndustryTier: "fintech", Funding: "c_plus", Platform: "unknown", Sponsorship: "unknown", LocalEntity: "yes"}, cfg(t))
	if !near(s.Breakdown["maturity"], 20) {
		t.Errorf("maturity = %v", s.Breakdown["maturity"])
	}
}

func TestNoLocalEntityBlocksOutreach(t *testing.T) {
	s := Company(model.Assessment{IndustryTier: "fintech", Headcount: 400, Platform: "both", Sponsorship: "offered", LocalEntity: "no"}, cfg(t))
	if s.Outreach || !slices.Contains(s.Flags, "no_local_entity") {
		t.Errorf("outreach=%v flags=%v", s.Outreach, s.Flags)
	}
}

func TestUnknownLocalEntityFlagged(t *testing.T) {
	s := Company(model.Assessment{IndustryTier: "fintech", Headcount: 400, Platform: "both", LocalEntity: "unknown"}, cfg(t))
	if !s.Outreach || !slices.Contains(s.Flags, "local_entity_unknown") {
		t.Errorf("outreach=%v flags=%v", s.Outreach, s.Flags)
	}
}

func TestAllUnknownDoesNotPanic(t *testing.T) {
	s := Company(model.Assessment{}, cfg(t))
	if !near(s.CompanyScore, 42.5) {
		t.Errorf("score = %v, want 42.5", s.CompanyScore)
	}
}

func TestRole(t *testing.T) {
	c := cfg(t)
	top := model.GateResult{X: model.Extracted{Level: "senior", SeniorSignals: []string{"a", "b", "c", "d"},
		ScopeSignals: []string{"rebuild", "scale", "standards", "ic_track"}}, Tier: "3"}
	if r := Role(top, c); !near(r, 100) {
		t.Errorf("top role = %v", r)
	}
	plain := model.GateResult{X: model.Extracted{Level: "senior"}} // tier unknown, no scope
	if r := Role(plain, c); !near(r, 25*0.8+35*0+40*0.5) {
		t.Errorf("plain role = %v", r)
	}
}

func TestRoleIgnoresSalaryOutsideTier(t *testing.T) {
	c := cfg(t)
	g := model.GateResult{X: model.Extracted{Level: "senior", ScopeSignals: []string{"rebuild"}}, Tier: "2"}
	rich := g
	rich.X.SalaryHiYear = 120000
	if Role(g, c) != Role(rich, c) {
		t.Errorf("salary changed the role score outside the tier: %v vs %v", Role(g, c), Role(rich, c))
	}
}

func TestRoleScope(t *testing.T) {
	c := cfg(t)
	base := model.GateResult{X: model.Extracted{Level: "senior"}, Tier: "2"}
	with := func(sig ...string) float64 { g := base; g.X.ScopeSignals = sig; return Role(g, c) }
	if d := with("rebuild", "scale") - with(); !near(d, 35*(0.35+0.20)) {
		t.Errorf("rebuild+scale adds %v", d)
	}
	if v := with("maintenance"); !near(v, with()) {
		t.Errorf("maintenance-only should floor scope at 0: %v vs %v", v, with())
	}
	if d := with("rebuild") - with("rebuild", "maintenance"); !near(d, 35*0.30) {
		t.Errorf("maintenance removes %v", d)
	}
}

func TestNoSponsorshipBlocksOutreach(t *testing.T) {
	s := Company(model.Assessment{IndustryTier: "fintech", Headcount: 400, Platform: "both", Sponsorship: "none", LocalEntity: "yes"}, cfg(t))
	if s.Outreach || !slices.Contains(s.Flags, "no_sponsorship") {
		t.Errorf("outreach=%v flags=%v", s.Outreach, s.Flags)
	}
}

func TestRolePrefersTenPlusYears(t *testing.T) {
	g := model.GateResult{X: model.Extracted{Level: "senior", YearsRequired: 10}}
	if r := Role(g, cfg(t)); !near(r, 25*0.9+40*0.5) {
		t.Errorf("role = %v", r)
	}
}

// lowPlatform scores 62 as Tier 3 and 58.3 as Tier 2.
func lowPlatform(t3 bool) model.Assessment {
	a := model.Assessment{IndustryTier: "other_product", Headcount: 500, Platform: "maintenance", Sponsorship: "unknown", LocalEntity: "yes",
		RevenueModel: "own_product", Clients: "international", Equity: "seniors", CrossBorder: "no"}
	if t3 {
		a.Equity, a.CrossBorder = "all", "yes"
	}
	return a
}

func TestTier3PassesLowerBar(t *testing.T) {
	s := Company(lowPlatform(true), cfg(t))
	if s.Tier != "3" || !near(s.CompanyScore, 62) || !s.Outreach {
		t.Errorf("tier=%q score=%v outreach=%v", s.Tier, s.CompanyScore, s.Outreach)
	}
	s = Company(lowPlatform(false), cfg(t))
	if s.Tier != "2" || s.Outreach {
		t.Errorf("tier=%q score=%v outreach=%v", s.Tier, s.CompanyScore, s.Outreach)
	}
}

func tier1(platform string) model.Assessment {
	return model.Assessment{IndustryTier: "fintech", Headcount: 3000, Platform: platform, Sponsorship: "offered", LocalEntity: "yes",
		RevenueModel: "it_support", Clients: "national", Equity: "none", CrossBorder: "no"}
}

func TestTier1NeedsHigherBar(t *testing.T) {
	s := Company(tier1("product"), cfg(t)) // 70: would pass at 65
	if s.Tier != "1" || !near(s.CompanyScore, 70) || s.Outreach {
		t.Errorf("tier=%q score=%v outreach=%v", s.Tier, s.CompanyScore, s.Outreach)
	}
	s = Company(tier1("both"), cfg(t)) // 82.5: exceptional
	if !s.Outreach {
		t.Errorf("tier=%q score=%v outreach=%v", s.Tier, s.CompanyScore, s.Outreach)
	}
}

func TestOutreachCompaniesGetSurvivalCheck(t *testing.T) {
	s := Company(tier1("both"), cfg(t))
	if !slices.Contains(s.Flags, "survival_check") {
		t.Errorf("flags=%v", s.Flags)
	}
	s = Company(tier1("product"), cfg(t))
	if slices.Contains(s.Flags, "survival_check") {
		t.Errorf("flags=%v", s.Flags)
	}
}

func TestAdSalaryAddsToResearchSignals(t *testing.T) {
	a := model.Assessment{Company: "Acme", IndustryTier: "fintech", Platform: "both", LocalEntity: "yes", RevenueModel: "own_product", Clients: "international", Equity: "seniors"}
	if s := Company(a, cfg(t)); s.Tier != "2" {
		t.Fatalf("without ads: tier=%q basis=%q", s.Tier, s.TierBasis)
	}
	ads := []model.GateResult{
		{Job: model.Job{Company: "Acme"}, X: model.Extracted{SalaryLoYear: 90000, SalaryHiYear: 110000}},
		{Job: model.Job{Company: "Acme"}, X: model.Extracted{SalaryLoYear: 50000, SalaryHiYear: 60000}},
		{Job: model.Job{Company: "Other"}, X: model.Extracted{SalaryLoYear: 30000, SalaryHiYear: 40000}},
	}
	s := CompanyWithAds(a, ads, cfg(t)) // highest ad midpoint €100k: +3
	if s.Tier != "3" || s.TierBasis != "auto 3: salary €100k, own product, international clients, equity for seniors" {
		t.Errorf("tier=%q basis=%q", s.Tier, s.TierBasis)
	}
}

func TestAdHintsFillUnknownAssessmentFields(t *testing.T) {
	a := model.Assessment{Company: "Acme", IndustryTier: "fintech", Platform: "both", LocalEntity: "yes", RevenueModel: "own_product", Clients: "unknown", Equity: "unknown", CrossBorder: "unknown"}
	ads := []model.GateResult{{Job: model.Job{Company: "Acme SL", Lang: "en"}, X: model.Extracted{TierHints: []string{"international", "equity_all"}}}}
	s := CompanyWithAds(a, ads, cfg(t))
	if s.Tier != "3" || tier.AutoTier(s.TierBasis) != "3" {
		t.Errorf("tier=%q basis=%q", s.Tier, s.TierBasis)
	}
}

func TestAgencyIndustryIsTier1(t *testing.T) {
	s := Company(model.Assessment{IndustryTier: "agency_outsourcing", LocalEntity: "yes"}, cfg(t))
	if s.Tier != "1" || s.TierBasis != "auto 1: consultancy" {
		t.Errorf("tier=%q basis=%q", s.Tier, s.TierBasis)
	}
}

func TestRoleTierFactor(t *testing.T) {
	c := cfg(t)
	g := model.GateResult{X: model.Extracted{Level: "senior"}}
	t3, t1 := g, g
	t3.Tier, t1.Tier = "3", "1"
	if d := Role(t3, c) - Role(t1, c); !near(d, 40*(1-0.3)) {
		t.Errorf("tier 3 vs 1 difference = %v", d)
	}
}

func TestAdConsultingWordDoesNotOverrideResearch(t *testing.T) {
	// "outsourcing" in one ad must not turn a researched product company into an agency.
	a := model.Assessment{Company: "Acme", IndustryTier: "fintech", RevenueModel: "own_product", Clients: "international", Equity: "seniors", CrossBorder: "yes", LocalEntity: "yes"}
	ads := []model.GateResult{{Job: model.Job{Company: "Acme"}, X: model.Extracted{TierHints: []string{"consulting"}}}}
	s := CompanyWithAds(a, ads, cfg(t))
	if s.Tier != "2" || s.TierBasis != "auto 2: own product, international clients, equity for seniors, cross-border hiring" {
		t.Errorf("tier=%q basis=%q", s.Tier, s.TierBasis)
	}
}

func TestManualTierOverrideWins(t *testing.T) {
	a := tier1("product") // auto Tier 1, score 70: below the Tier 1 bar of 80
	a.TierOverride = "2"
	s := Company(a, cfg(t))
	if s.Tier != "2" || !strings.HasPrefix(s.TierBasis, "manual; auto 1: ") {
		t.Errorf("tier=%q basis=%q", s.Tier, s.TierBasis)
	}
	// Tier 2 sub-score (0.85×25) and the Tier 2 bar (65) now apply.
	if !near(s.CompanyScore, 70-7.5+21.25) || !s.Outreach {
		t.Errorf("score=%v outreach=%v", s.CompanyScore, s.Outreach)
	}
}

func TestInvalidTierOverrideIgnored(t *testing.T) {
	a := tier1("product")
	a.TierOverride = "tier two"
	if s := Company(a, cfg(t)); s.Tier != "1" || strings.HasPrefix(s.TierBasis, "manual") {
		t.Errorf("tier=%q basis=%q", s.Tier, s.TierBasis)
	}
}
