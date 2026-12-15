// Package sheet turns pipeline results into rows for the Google Sheet tracker.
// Column order must match docs/sheet-schema.md.
package sheet

import (
	"math"
	"strings"
	"time"

	"github.com/kubicaconsulting/consulting-lead-pipeline/internal/model"
)

// CompanyColumns is the Companies tab header, most-scanned columns first.
// status and notes are edited by hand. tier_rank and status_rank are hidden sort keys.
var CompanyColumns = []string{
	"company", "tier", "company_score", "status", "outreach", "industry_tier", "reason",
	"open_roles", "last_assessed", "notes", "sponsorship", "local_entity", "headcount", "funding",
	"platform", "flags", "tier_basis", "domain", "website", "sources", "market", "tier_rank", "status_rank",
}

// LeadColumns is the Leads tab header, most-scanned columns first.
// status and notes are edited by hand. tier_rank and status_rank are hidden sort keys.
var LeadColumns = []string{
	"company", "title", "tier", "role_score", "status", "level", "salary_lo", "salary_hi",
	"mode", "city", "main_stack", "posted", "url", "notes", "flags", "source", "market", "tier_rank", "status_rank",
}

// OtherRoleColumns is the "Other senior roles" tab header: the Leads columns
// with the role track (staff, solutions, consulting) after the title.
var OtherRoleColumns = []string{
	"company", "title", "track", "tier", "role_score", "status", "level", "salary_lo", "salary_hi",
	"mode", "city", "main_stack", "posted", "url", "notes", "flags", "source", "market", "tier_rank", "status_rank",
}

// CompanyRows builds one Companies row per scored assessment.
func CompanyRows(scored []model.Scored, assessedOn time.Time) [][]any {
	rows := make([][]any, 0, len(scored))
	for _, s := range scored {
		a := s.A
		rows = append(rows, ordered(CompanyColumns, map[string]any{
			"market": a.Market, "company": a.Company, "domain": a.Domain, "website": a.Website,
			"industry_tier": a.IndustryTier, "headcount": a.Headcount, "funding": a.Funding, "platform": a.Platform,
			"sponsorship": a.Sponsorship, "local_entity": a.LocalEntity, "company_score": round1(s.CompanyScore),
			"outreach": yesNo(s.Outreach), "flags": strings.Join(s.Flags, ", "), "reason": a.Reason,
			"sources": a.Sources, "open_roles": strings.Join(a.OpenRoleURLs, "\n"),
			"last_assessed": assessedOn.Format("2006-01-02"), "status": "new", "notes": "",
			"tier": s.Tier, "tier_basis": s.TierBasis,
			"tier_rank": tierRank(letter(CompanyColumns, "tier")), "status_rank": statusRank(letter(CompanyColumns, "status")),
		}))
	}
	return rows
}

// LeadRows builds one Leads row per gated ad, with its role score.
func LeadRows(gated []model.GateResult, roleScores []float64) [][]any {
	return adRows(LeadColumns, gated, roleScores)
}

// OtherRoleRows builds one "Other senior roles" row per gated ad, with its
// role score. Scoring and columns match Leads, plus the track.
func OtherRoleRows(gated []model.GateResult, roleScores []float64) [][]any {
	return adRows(OtherRoleColumns, gated, roleScores)
}

func adRows(cols []string, gated []model.GateResult, roleScores []float64) [][]any {
	rows := make([][]any, 0, len(gated))
	for i, g := range gated {
		j, x := g.Job, g.X
		score := 0.0
		if i < len(roleScores) {
			score = round1(roleScores[i])
		}
		posted := ""
		if !j.Posted.IsZero() {
			posted = j.Posted.Format("2006-01-02")
		}
		track := g.Track
		if track == "" {
			track = "core"
		}
		v := map[string]any{
			"market": j.Market, "posted": posted, "company": j.Company, "title": j.Title, "city": x.City,
			"mode": x.Mode, "salary_lo": x.SalaryLoYear, "salary_hi": x.SalaryHiYear, "main_stack": x.MainStack,
			"level": x.Level, "role_score": score, "flags": strings.Join(g.Flags, ", "), "url": j.URL,
			"source": j.Source, "status": "new", "notes": "", "tier": g.Tier, "track": track,
			"tier_rank": tierRank(letter(cols, "tier")), "status_rank": statusRank(letter(cols, "status")),
		}
		rows = append(rows, ordered(cols, v))
	}
	return rows
}

// ordered lays out a row's values in header order.
func ordered(cols []string, v map[string]any) []any {
	row := make([]any, len(cols))
	for i, c := range cols {
		val, ok := v[c]
		if !ok {
			panic("sheet: no value for column " + c)
		}
		row[i] = val
	}
	return row
}

// letter is the sheet column letter (A–Z) of a named column.
func letter(cols []string, name string) string {
	for i, c := range cols {
		if c == name {
			return string(rune('A' + i))
		}
	}
	panic("sheet: unknown column " + name)
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// tierRank and statusRank are sheet formulas for the hidden sort-key columns.
// INDEX on a whole column reads the formula's own row, and the reference
// follows the column if it is moved, so the keys stay right after sorting:
// Tier 3, 2, unknown, 1; then status interviewing, applied, watching, new,
// rejected, closed.
func tierRank(col string) string {
	return `=SWITCH(TO_TEXT(INDEX(` + col + `:` + col + `,ROW())),"3",4,"2",3,"unknown",2,"1",1,0)`
}

func statusRank(col string) string {
	return `=SWITCH(INDEX(` + col + `:` + col + `,ROW()),"interviewing",6,"applied",5,"watching",4,"new",3,"rejected",2,"closed",1,3)`
}
