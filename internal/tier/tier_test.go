package tier

import (
	"strings"
	"testing"
)

var th = Thresholds{Tier3Salary: 90000, Tier2Salary: 60000}

func sig(mods ...func(*Signals)) Signals {
	s := Signals{RevenueModel: "unknown", Clients: "unknown", Equity: "unknown", CrossBorder: "unknown"}
	for _, m := range mods {
		m(&s)
	}
	return s
}

func salary(v float64) func(*Signals) { return func(s *Signals) { s.SalaryMidYear = v } }
func product(s *Signals)              { s.RevenueModel = "own_product" }
func itSupport(s *Signals)            { s.RevenueModel = "it_support" }
func consulting(s *Signals)           { s.RevenueModel = "consulting" }
func intl(s *Signals)                 { s.Clients = "international" }
func national(s *Signals)             { s.Clients = "national" }
func equity(v string) func(*Signals) {
	return func(s *Signals) { s.Equity = v }
}
func cross(v string) func(*Signals) { return func(s *Signals) { s.CrossBorder = v } }

func check(t *testing.T, name string, s Signals, want string) Result {
	t.Helper()
	r := Classify(s, th)
	if r.Tier != want {
		t.Errorf("%s: tier %q, want %q (score %v, basis %q)", name, r.Tier, want, r.Score, r.Basis)
	}
	return r
}

// Salary is one signal among several: it never decides alone.
func TestSalaryAloneIsNotEnoughForTier3(t *testing.T) {
	check(t, "95k only", sig(salary(95000)), "2")
}

func TestHighSalaryPlusGlobalSignalsIsTier3(t *testing.T) {
	check(t, "Affirm-like", sig(salary(104000), product, intl, equity("all"), cross("yes")), "3")
	check(t, "95k, product, intl, seniors equity", sig(salary(95000), product, intl, equity("seniors")), "3")
}

func TestTier2SalaryWithStrongSignalsStaysTier2(t *testing.T) {
	// 65k is Tier 2 pay; equity for seniors only is the Tier 2 structure.
	check(t, "65k scaleup", sig(salary(65000), product, intl, equity("seniors"), cross("yes")), "2")
}

func TestSignalsWithoutSalary(t *testing.T) {
	check(t, "global", sig(product, intl, equity("all"), cross("yes")), "3")
	check(t, "scaleup", sig(product, intl, equity("seniors"), cross("no")), "2")
	check(t, "bank IT", sig(itSupport, national, equity("none"), cross("no")), "1")
}

func TestLowSalaryPullsDown(t *testing.T) {
	check(t, "bank at 50k", sig(salary(50000), itSupport, national), "1")
	check(t, "product at 55k", sig(salary(55000), product, intl, equity("seniors")), "1")
}

func TestConsultancyIsTier1EvenWithGoodSignals(t *testing.T) {
	check(t, "consultancy", sig(consulting, intl, equity("all"), cross("yes")), "1")
	check(t, "Agency flag", Signals{Agency: true, Clients: "international", Equity: "all", CrossBorder: "yes"}, "1")
}

func TestTooFewSignalsIsUnknown(t *testing.T) {
	r := check(t, "one signal", sig(product), "unknown")
	if !strings.HasPrefix(r.Basis, "insufficient") {
		t.Errorf("basis = %q", r.Basis)
	}
}

func TestBasisNamesTheSignalsUsed(t *testing.T) {
	r := Classify(sig(salary(74000), product, intl, equity("seniors")), th)
	want := "auto 2: salary €74k, own product, international clients, equity for seniors"
	if r.Basis != want {
		t.Errorf("basis = %q, want %q", r.Basis, want)
	}
}

func TestAutoTierReadsBasis(t *testing.T) {
	cases := map[string]string{
		"auto 2: salary €74k, own product": "2",
		"manual; auto 3: own product":      "3",
		"insufficient: own product":        "unknown",
		"":                                 "",
	}
	for basis, want := range cases {
		if got := AutoTier(basis); got != want {
			t.Errorf("AutoTier(%q) = %q, want %q", basis, got, want)
		}
	}
}

func TestConsultancyAloneIsEnoughForTier1(t *testing.T) {
	// Consultancies are Tier 1 as employers (Manfred): strong enough to count as two signals.
	check(t, "agency only", Signals{Agency: true}, "1")
}

func TestTier2SalaryAloneIsTier2(t *testing.T) {
	check(t, "65k only", sig(salary(65000)), "2")
}
