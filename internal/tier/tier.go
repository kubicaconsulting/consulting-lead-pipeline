// Package tier estimates which pay market a company benchmarks against, using
// the trimodal model (Orosz; Manfred for Spain): Tier 1 local, Tier 2 national
// leaders, Tier 3 regional/global. Disclosed pay is the clearest clue; when it
// is missing, behaviour signals decide. Companies tend to rate themselves one
// tier too high, so slogans are never a signal.
package tier

// Signals are the facts a tier is estimated from. String fields take
// "unknown" (or "") when there is no evidence.
type Signals struct {
	SalaryMidYear float64 // highest disclosed yearly salary midpoint, 0 if none
	Agency        bool    // consultancy, staffing or outsourcing: Tier 1 as an employer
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

// Result is a tier ("1", "2", "3" or "unknown") and what decided it
// (salary|agency|signals|insufficient).
type Result struct {
	Tier  string `json:"tier"`
	Basis string `json:"tier_basis"`
}

// Classify applies, in order: disclosed salary, agency, behaviour signals.
// Fewer than two known signals give "unknown" rather than a guess.
func Classify(s Signals, th Thresholds) Result {
	if s.SalaryMidYear > 0 {
		switch {
		case s.SalaryMidYear >= th.Tier3Salary:
			return Result{"3", "salary"}
		case s.SalaryMidYear >= th.Tier2Salary:
			return Result{"2", "salary"}
		default:
			return Result{"1", "salary"}
		}
	}
	if s.Agency {
		return Result{"1", "agency"}
	}
	known, score := 0, 0
	note := func(v string, pts map[string]int) {
		if v == "" || v == "unknown" {
			return
		}
		known++
		score += pts[v]
	}
	note(s.RevenueModel, map[string]int{"own_product": 1})
	note(s.Clients, map[string]int{"international": 1})
	note(s.Equity, map[string]int{"seniors": 1, "all": 3})
	note(s.CrossBorder, map[string]int{"yes": 1})
	if known < 2 {
		return Result{"unknown", "insufficient"}
	}
	switch {
	case score >= 5:
		return Result{"3", "signals"}
	case score >= 2:
		return Result{"2", "signals"}
	}
	return Result{"1", "signals"}
}
