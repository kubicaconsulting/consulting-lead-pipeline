// Package tier estimates which pay market a company benchmarks against, using
// the trimodal model (Orosz; Manfred for Spain): Tier 1 local, Tier 2 national
// leaders, Tier 3 regional/global.
//
// Every signal adds or removes points, and disclosed salary is one signal
// among them: the clearest single clue, but never decisive alone. Companies
// tend to rate themselves one tier too high, so slogans are never a signal.
package tier

import (
	"fmt"
	"regexp"
	"strings"
)

// Signals are the facts a tier is estimated from. String fields take
// "unknown" (or "") when there is no evidence.
type Signals struct {
	SalaryMidYear float64 // highest disclosed yearly salary midpoint, 0 if none
	Agency        bool    // consultancy, staffing or outsourcing (same as RevenueModel consulting)
	RevenueModel  string  // own_product|consulting|it_support|unknown
	Clients       string  // international|national|unknown
	Equity        string  // all|seniors|none|unknown
	CrossBorder   string  // yes|no|unknown: hires across borders, English working language, relocation
}

// Thresholds are the market's senior base-salary medians that open Tier 2 and Tier 3.
type Thresholds struct {
	Tier3Salary float64
	Tier2Salary float64
}

// Result is a tier ("1", "2", "3" or "unknown"), its points, and a readable
// basis: "auto 2: salary €74k, own product, …", or "insufficient: …".
type Result struct {
	Tier  string  `json:"tier"`
	Score float64 `json:"tier_score"`
	Basis string  `json:"tier_basis"`
}

// Points per signal, and the tier cut-offs.
const (
	tier3Points = 7
	tier2Points = 2
)

// Classify adds up the points of every known signal:
//
//	salary ≥ Tier 3 median +4, ≥ Tier 2 median +2, below −2 (counts as two signals)
//	own product +1 · consultancy −5 (counts as two) · IT for a non-tech business 0
//	international clients +1 · national 0
//	equity for all +4 · for seniors +1 · none 0
//	cross-border hiring +1 · local only 0
//
// Salary alone gives at most Tier 2; Tier 3 needs pay plus global structure,
// or equity for every engineer plus global signals.
// 7 or more is Tier 3, 2 or more Tier 2, anything lower Tier 1. Fewer than two
// known signals give "unknown" rather than a guess.
func Classify(s Signals, th Thresholds) Result {
	known, score := 0, 0.0
	var used []string
	add := func(pts float64, label string) {
		known++
		score += pts
		used = append(used, label)
	}

	if v := s.SalaryMidYear; v > 0 {
		known++ // pay is the clearest clue: it counts as two signals
		label := fmt.Sprintf("salary €%.0fk", v/1000)
		switch {
		case v >= th.Tier3Salary:
			add(4, label)
		case v >= th.Tier2Salary:
			add(2, label)
		default:
			add(-2, label)
		}
	}
	rev := s.RevenueModel
	if s.Agency {
		rev = "consulting"
	}
	switch rev {
	case "own_product":
		add(1, "own product")
	case "consulting":
		known++ // consultancies are Tier 1 as employers: counts as two signals
		add(-5, "consultancy")
	case "it_support":
		add(0, "IT for a non-tech business")
	}
	switch s.Clients {
	case "international":
		add(1, "international clients")
	case "national":
		add(0, "national clients")
	}
	switch s.Equity {
	case "all":
		add(4, "equity for all")
	case "seniors":
		add(1, "equity for seniors")
	case "none":
		add(0, "no equity")
	}
	switch s.CrossBorder {
	case "yes":
		add(1, "cross-border hiring")
	case "no":
		add(0, "local hiring only")
	}

	list := strings.Join(used, ", ")
	if known < 2 {
		if list == "" {
			list = "no signals"
		}
		return Result{Tier: "unknown", Score: score, Basis: "insufficient: " + list}
	}
	t := "1"
	switch {
	case score >= tier3Points:
		t = "3"
	case score >= tier2Points:
		t = "2"
	}
	return Result{Tier: t, Score: score, Basis: fmt.Sprintf("auto %s: %s", t, list)}
}

var autoRe = regexp.MustCompile(`\bauto ([123])\b`)

// AutoTier reads the pipeline's own tier back from a tier_basis cell: the number
// after "auto", "unknown" for an insufficient basis, "" when there is none.
// A tier cell that differs from it was changed by hand.
func AutoTier(basis string) string {
	if m := autoRe.FindStringSubmatch(basis); m != nil {
		return m[1]
	}
	if strings.HasPrefix(basis, "insufficient") {
		return "unknown"
	}
	return ""
}
