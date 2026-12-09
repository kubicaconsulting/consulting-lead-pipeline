package tier

import "testing"

var th = Thresholds{Tier3Salary: 90000, Tier2Salary: 60000}

func TestDisclosedSalaryDecides(t *testing.T) {
	cases := []struct {
		mid  float64
		want string
	}{{95000, "3"}, {90000, "3"}, {70000, "2"}, {60000, "2"}, {52000, "1"}}
	for _, c := range cases {
		// Signals point to Tier 3, but disclosed pay is the clearest clue.
		r := Classify(Signals{SalaryMidYear: c.mid, RevenueModel: "own_product", Clients: "international", Equity: "all", CrossBorder: "yes"}, th)
		if r.Tier != c.want || r.Basis != "salary" {
			t.Errorf("mid %v: got %+v, want tier %s by salary", c.mid, r, c.want)
		}
	}
}

func TestAgencyIsTier1WithoutSalary(t *testing.T) {
	r := Classify(Signals{Agency: true, Clients: "international", Equity: "all", CrossBorder: "yes"}, th)
	if r.Tier != "1" || r.Basis != "agency" {
		t.Errorf("got %+v", r)
	}
}

func TestSignalsTier3(t *testing.T) {
	r := Classify(Signals{RevenueModel: "own_product", Clients: "international", Equity: "all", CrossBorder: "yes"}, th)
	if r.Tier != "3" || r.Basis != "signals" {
		t.Errorf("got %+v", r)
	}
}

func TestSignalsTier2(t *testing.T) {
	r := Classify(Signals{RevenueModel: "own_product", Clients: "international", Equity: "seniors", CrossBorder: "no"}, th)
	if r.Tier != "2" || r.Basis != "signals" {
		t.Errorf("got %+v", r)
	}
}

func TestSignalsTier1(t *testing.T) {
	r := Classify(Signals{RevenueModel: "it_support", Clients: "national", Equity: "none", CrossBorder: "no"}, th)
	if r.Tier != "1" || r.Basis != "signals" {
		t.Errorf("got %+v", r)
	}
}

func TestTooFewKnownSignalsIsUnknown(t *testing.T) {
	r := Classify(Signals{RevenueModel: "own_product", Clients: "unknown", Equity: "", CrossBorder: "unknown"}, th)
	if r.Tier != "unknown" || r.Basis != "insufficient" {
		t.Errorf("got %+v", r)
	}
}
