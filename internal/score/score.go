// Package score turns structured company assessments and gated ads into scores.
package score

import (
	"math"

	"github.com/kubicaconsulting/consulting-lead-pipeline/internal/config"
	"github.com/kubicaconsulting/consulting-lead-pipeline/internal/gate"
	"github.com/kubicaconsulting/consulting-lead-pipeline/internal/model"
	"github.com/kubicaconsulting/consulting-lead-pipeline/internal/tier"
)

// Company scores one assessment with no ads to draw tier evidence from.
func Company(a model.Assessment, c *config.Config) model.Scored {
	return CompanyWithAds(a, nil, c)
}

// CompanyWithAds scores one assessment. Its tier uses the assessment's signals,
// filled in from the company's own ads in gated (matched by dedupe key) where the
// assessment says unknown, and the highest salary those ads disclose.
// A valid TierOverride (chosen by hand in the tracker) replaces the computed
// tier, for the score and the threshold alike.
// Outreach needs the threshold for the company's tier and a local legal entity
// that is not known to be missing; every outreach company is flagged
// survival_check, a reminder to ask the survival questions on the first call.
func CompanyWithAds(a model.Assessment, gated []model.GateResult, c *config.Config) model.Scored {
	t := tier.Classify(companySignals(a, gated), tier.Thresholds{Tier3Salary: c.Tier3Salary, Tier2Salary: c.Tier2Salary})
	switch a.TierOverride {
	case "1", "2", "3": // set by hand in the tracker: keep the computed basis for reference
		t.Tier, t.Basis = a.TierOverride, "manual; "+t.Basis
	}
	sub := map[string]float64{
		"tier":        tierScore(t.Tier, c),
		"industry":    industry(a.IndustryTier, c),
		"maturity":    maturity(a.Headcount, a.Funding),
		"platform":    lookup(a.Platform, map[string]float64{"scale": 1, "modernise": 1, "both": 1, "product": 0.5, "maintenance": 0.2}, 0.4),
		"sponsorship": lookup(a.Sponsorship, map[string]float64{"offered": 1, "prior": 0.8, "none": 0}, 0.4),
	}
	s := model.Scored{A: a, Breakdown: map[string]float64{}, Flags: []string{}, Tier: t.Tier, TierBasis: t.Basis}
	for k, w := range c.CompanyWeights {
		part := w * sub[k]
		s.Breakdown[k] = part
		s.CompanyScore += part
	}
	s.CompanyScore = round1(s.CompanyScore)
	threshold, ok := c.TierThresholds[t.Tier]
	if !ok {
		threshold = c.PassThreshold
	}
	s.Outreach = s.CompanyScore >= threshold
	if a.Sponsorship == "none" {
		s.Outreach = false
		s.Flags = append(s.Flags, "no_sponsorship")
	}
	switch a.LocalEntity {
	case "no":
		s.Outreach = false
		s.Flags = append(s.Flags, "no_local_entity")
	case "yes":
	default:
		s.Flags = append(s.Flags, "local_entity_unknown")
	}
	if s.Outreach {
		s.Flags = append(s.Flags, "survival_check")
	}
	return s
}

// companySignals merges the assessment's tier signals with evidence from the
// company's ads. Research wins; an ad only fills a field research left unknown.
func companySignals(a model.Assessment, gated []model.GateResult) tier.Signals {
	s := tier.Signals{
		Agency:       a.IndustryTier == "agency_outsourcing",
		RevenueModel: orUnknown(a.RevenueModel),
		Clients:      orUnknown(a.Clients),
		Equity:       orUnknown(a.Equity),
		CrossBorder:  orUnknown(a.CrossBorder),
	}
	key, name := gate.Key(a.Company, a.Domain), gate.Key(a.Company, "")
	for _, g := range gated {
		k := gate.Key(g.Job.Company, g.Job.CompanyDomain)
		if a.Company == "" || (!gate.Same(k, key) && !gate.Same(gate.Key(g.Job.Company, ""), name)) {
			continue
		}
		js := gate.JobSignals(g.Job, g.X)
		s.SalaryMidYear = math.Max(s.SalaryMidYear, js.SalaryMidYear)
		if s.RevenueModel == "unknown" {
			s.RevenueModel = js.RevenueModel
			s.Agency = s.Agency || js.Agency // only when research didn't establish the business model
		}
		if s.Clients == "unknown" {
			s.Clients = js.Clients
		}
		if s.Equity == "unknown" || (s.Equity == "seniors" && js.Equity == "all") {
			s.Equity = js.Equity // an ad from another team may show equity for all; never downgrade
		}
		if s.CrossBorder == "unknown" {
			s.CrossBorder = js.CrossBorder
		}
	}
	return s
}

func orUnknown(v string) string {
	if v == "" {
		return "unknown"
	}
	return v
}

func tierScore(t string, c *config.Config) float64 {
	if v, ok := c.TierScores[t]; ok {
		return v
	}
	return 0.5
}

// Role scores one gated ad on level and scope, salary and platform signals.
func Role(g model.GateResult, c *config.Config) float64 {
	x := g.X
	lvl := 0.0
	switch x.Level {
	case "senior", "lead":
		lvl = 0.8
	case "em":
		lvl = 0.65
	case "unknown":
		lvl = 0.6
	}
	if lvl > 0 {
		lvl += math.Min(0.05*float64(len(x.SeniorSignals)), 0.2)
		if c.PreferredYears > 0 && x.YearsRequired >= c.PreferredYears {
			lvl += 0.1
		}
		lvl = math.Min(lvl, 1)
	}
	sal := 0.4
	switch {
	case x.SalaryHiYear >= c.SalaryTarget:
		sal = 1
	case x.SalaryHiYear >= c.SalaryFloor:
		sal = 0.6
	case x.SalaryHiYear > 0:
		sal = 0
	}
	plat := 0.3
	switch n := len(x.PlatformSignals); {
	case n >= 2:
		plat = 1
	case n == 1:
		plat = 0.7
	}
	t := g.Tier
	if t == "" {
		t = "unknown"
	}
	sub := map[string]float64{"level": lvl, "salary": sal, "platform": plat, "tier": tierScore(t, c)}
	total := 0.0
	for k, w := range c.RoleWeights {
		total += w * sub[k]
	}
	return round1(total)
}

func industry(tier string, c *config.Config) float64 {
	if v, ok := c.Industries[tier]; ok {
		return v
	}
	if v, ok := c.Industries["unknown"]; ok {
		return v
	}
	return 0.4
}

func maturity(headcount int, funding string) float64 {
	switch {
	case headcount >= 200, funding == "c_plus", funding == "public", funding == "group":
		return 1
	case headcount >= 50, funding == "b":
		return 0.6
	case headcount >= 1:
		return 0.2
	}
	return 0.4
}

func lookup(v string, m map[string]float64, unknown float64) float64 {
	if s, ok := m[v]; ok {
		return s
	}
	return unknown
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
