// Package gate applies the market's hard filters and removes duplicate companies.
package gate

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/kubicaconsulting/consulting-lead-pipeline/internal/config"
	"github.com/kubicaconsulting/consulting-lead-pipeline/internal/extract"
	"github.com/kubicaconsulting/consulting-lead-pipeline/internal/model"
	"github.com/kubicaconsulting/consulting-lead-pipeline/internal/tier"
)

var (
	legalRe  = regexp.MustCompile(`(?i)\b(s\.?l\.?u?|s\.?a\.?u?|s\.?l\.?l|inc|ltd|llc|gmbh|bv|b\.v\.|plc|corp|group|grupo)\b\.?`)
	nonAlpha = regexp.MustCompile(`[^a-z]`)
	schemeRe = regexp.MustCompile(`^(https?://)?(www\.)?`)
)

// Key is the dedupe key: the bare domain when known, else the company name
// lowercased without legal suffixes, digits, spaces or punctuation.
func Key(company, domain string) string {
	if d := strings.TrimSpace(domain); d != "" {
		d = schemeRe.ReplaceAllString(strings.ToLower(d), "")
		if i := strings.IndexAny(d, "/?#"); i >= 0 {
			d = d[:i]
		}
		return d
	}
	n := legalRe.ReplaceAllString(company, " ")
	return nonAlpha.ReplaceAllString(strings.ToLower(n), "")
}

// Same reports whether two keys name the same company: equal, or one name key
// starts with the other and the shorter is at least 4 letters ("glovo" / "glovoapp").
func Same(a, b string) bool {
	if a == b {
		return a != ""
	}
	if strings.Contains(a, ".") || strings.Contains(b, ".") {
		return false
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	return len(a) >= 4 && strings.HasPrefix(b, a)
}

// Run extracts fields and applies, in order: work rights, seniority, stack,
// location/mode, salary, recently assessed. The first failure is the reason;
// flags are collected either way. Duplicate company+title pairs in the batch
// keep only the job with the longest description.
func Run(jobs []model.Job, seen []model.SeenCompany, now time.Time, c *config.Config) (passed, excluded []model.GateResult) {
	for _, j := range dedupeBatch(jobs) {
		g := model.GateResult{Job: j, X: extract.Run(j, c), DedupeKey: Key(j.Company, j.CompanyDomain), Track: extract.Track(j, c), Reasons: []string{}}
		g.Flags = append([]string{}, g.X.Flags...)
		fail := func(r string) {
			if len(g.Reasons) == 0 {
				g.Reasons = append(g.Reasons, r)
			}
		}
		x := g.X

		if x.Rights == "required" {
			fail("requires_work_rights")
		} else if x.Rights == "based_in" {
			g.Flags = append(g.Flags, "based_in_wording")
		}
		if x.Sponsorship == "refused" {
			fail("sponsorship_refused")
		}

		switch x.Level {
		case "junior", "mid":
			fail("seniority")
		case "unknown":
			g.Flags = append(g.Flags, "level_unknown")
		}

		switch {
		case x.YearsRequired > 0 && x.YearsRequired < c.SeniorYears:
			fail("experience_below_min")
		case c.PreferredYears > 0 && x.YearsRequired >= c.PreferredYears:
			g.Flags = append(g.Flags, "experience_10_plus")
		}

		if !stackOK(x, c) {
			if t := c.TrackByName(g.Track); t != nil && t.SkipStackGate && !otherMainStack(x, c) {
				g.Flags = append(g.Flags, "stack_not_required")
			} else {
				fail("stack")
			}
		}

		allowed, ok := c.Cities[x.City]
		if !ok || x.City == "" {
			allowed = c.Cities["*"]
		}
		if x.Mode == "unknown" {
			if !slices.Contains(allowed, "onsite") {
				g.Flags = append(g.Flags, "mode_unknown")
			}
		} else if !slices.Contains(allowed, x.Mode) {
			fail("location_mode")
		}

		switch {
		case x.SalaryHiYear == 0 && x.SalaryLoYear == 0:
			g.Flags = append(g.Flags, "salary_unknown")
		case x.SalaryHiYear == 0:
			g.Flags = append(g.Flags, "salary_min_only") // "from X": the top of the range is unknown
		case x.SalaryHiYear < c.SalaryFloor:
			fail("salary_below_floor")
		case x.SalaryHiYear < c.SalaryTarget:
			g.Flags = append(g.Flags, "salary_below_target")
		}

		t := tier.Classify(JobSignals(j, x), tier.Thresholds{Tier3Salary: c.Tier3Salary, Tier2Salary: c.Tier2Salary})
		g.Tier, g.TierBasis = t.Tier, t.Basis
		if hollowTitle(x) {
			g.Flags = append(g.Flags, "hollow_title")
		}

		if s := seenCompany(j, seen); s != nil && strings.EqualFold(strings.TrimSpace(s.Status), "closed") {
			fail("company_closed")
		} else if recentlyAssessed(j, seen, now, c.ReassessDays) {
			fail("recently_assessed")
		}

		g.Pass = len(g.Reasons) == 0
		if g.Pass {
			passed = append(passed, g)
		} else {
			excluded = append(excluded, g)
		}
	}
	return passed, excluded
}

func stackOK(x model.Extracted, c *config.Config) bool {
	hasTarget := false
	for _, s := range x.Stacks {
		if slices.Contains(c.TargetStacks, s) {
			hasTarget = true
		}
	}
	if !hasTarget {
		return false
	}
	return x.MainStack == "mixed" || x.MainStack == "unknown" || slices.Contains(c.TargetStacks, x.MainStack)
}

// otherMainStack: the ad is mainly about a tracked stack that is not a target.
// Untracked languages (Java, .NET) read as no stack.
func otherMainStack(x model.Extracted, c *config.Config) bool {
	return x.MainStack != "" && x.MainStack != "mixed" && x.MainStack != "unknown" && !slices.Contains(c.TargetStacks, x.MainStack)
}

// seenCompany matches the job's company against tracker rows by domain key,
// by name key, or by the tracker's stored name, since ads rarely carry a domain.
func seenCompany(j model.Job, seen []model.SeenCompany) *model.SeenCompany {
	key, name := Key(j.Company, j.CompanyDomain), Key(j.Company, "")
	for i, s := range seen {
		if Same(s.Key, key) || Same(s.Key, name) || (s.Name != "" && Same(Key(s.Name, ""), name)) {
			return &seen[i]
		}
	}
	return nil
}

// recentlyAssessed: the company was assessed within the window and this ad is not new.
func recentlyAssessed(j model.Job, seen []model.SeenCompany, now time.Time, days int) bool {
	s := seenCompany(j, seen)
	if s == nil || now.Sub(s.LastAssessed) > time.Duration(days)*24*time.Hour {
		return false
	}
	return slices.Contains(s.RoleURLs, j.URL)
}

func dedupeBatch(jobs []model.Job) []model.Job {
	out := []model.Job{}
	for _, j := range jobs {
		k := Key(j.Company, j.CompanyDomain)
		t := strings.ToLower(strings.TrimSpace(j.Title))
		dup := false
		for i, o := range out {
			if Same(Key(o.Company, o.CompanyDomain), k) && strings.ToLower(strings.TrimSpace(o.Title)) == t {
				if len(j.Desc) > len(o.Desc) {
					out[i] = j
				}
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, j)
		}
	}
	return out
}

// JobSignals reads tier signals from one ad. An ad can prove a signal but
// rarely its absence, so missing evidence stays "unknown" rather than "no".
func JobSignals(j model.Job, x model.Extracted) tier.Signals {
	s := tier.Signals{RevenueModel: "unknown", Clients: "unknown", Equity: "unknown", CrossBorder: "unknown"}
	switch lo, hi := x.SalaryLoYear, x.SalaryHiYear; {
	case lo > 0 && hi > 0:
		s.SalaryMidYear = (lo + hi) / 2
	case hi > 0:
		s.SalaryMidYear = hi
	case lo > 0:
		s.SalaryMidYear = lo
	}
	has := func(k string) bool { return slices.Contains(x.TierHints, k) }
	if has("consulting") {
		s.Agency, s.RevenueModel = true, "consulting"
	} else if has("own_product") {
		s.RevenueModel = "own_product"
	}
	if has("international") {
		s.Clients = "international"
	}
	switch {
	case has("equity_all"):
		s.Equity = "all"
	case has("equity"):
		s.Equity = "seniors"
	}
	if x.Sponsorship == "offered" || strings.EqualFold(j.Lang, "en") {
		s.CrossBorder = "yes"
	}
	return s
}

// hollowTitle: a lead-level title on a maintenance-only role with no seniority
// signals in the ad (Lesson 2). It is a flag to check, not a gate.
func hollowTitle(x model.Extracted) bool {
	return x.Level == "lead" && len(x.SeniorSignals) == 0 && slices.Contains(x.ScopeSignals, "maintenance")
}
