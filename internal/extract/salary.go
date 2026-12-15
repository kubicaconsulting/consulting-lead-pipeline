package extract

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	amountRe  = regexp.MustCompile(`(\d{1,3}(?:[.,]\d{3})+|\d+)(?:[.,]\d{1,2})?\s?([kK])?\b`)
	monthRe   = regexp.MustCompile(`(?i)\bmes\b|/\s?mes|month|mensual|monthly|/\s?mo\b`)
	dayRe     = regexp.MustCompile(`(?i)/\s?(day|d[ií]a)\b|\bper day\b|\b(por|al) d[ií]a\b|\b(day|daily) rate\b|tarifa diaria`)
	upToRe    = regexp.MustCompile(`(?i)up to|hasta|max(imum)?\.?\s|m[aá]ximo`)
	fromRe    = regexp.MustCompile(`(?i)\bfrom\b|desde|a partir de|starting (at|from)|min(imum)?\.?\s|m[ií]nimo`)
	keywordRe = regexp.MustCompile(`(?i)salary|salario|rango salarial|banda salarial|retribuci[oó]n|compensation|pay range|sueldo|remuneraci[oó]n|brutos?/a[ñn]o|gross|(day|daily) rate|tarifa diaria`)
)

// DaysPerYear turns a contractor day rate into a yearly figure, so day rates
// meet the same salary floor and tier thresholds as yearly salaries.
const DaysPerYear = 220

// Salary reads an amount or range from a short salary text.
// It returns 0, 0, "unknown" when no plausible amount is found.
func Salary(text string) (lo, hi float64, period string) {
	if dayRe.MatchString(text) {
		if lo, hi, p := amounts(text, true); p != "unknown" {
			return lo, hi, p
		}
	}
	return amounts(text, false)
}

// amounts reads the figures in text as a day rate (daily) or as a yearly or
// monthly salary.
func amounts(text string, daily bool) (lo, hi float64, period string) {
	monthly := !daily && monthRe.MatchString(text)
	var amts []float64
	for _, m := range amountRe.FindAllStringSubmatchIndex(text, -1) {
		digits := text[m[2]:m[3]]
		hasK := m[4] >= 0
		hasSep := strings.ContainsAny(digits, ".,")
		v, err := strconv.ParseFloat(strings.NewReplacer(".", "", ",", "").Replace(digits), 64)
		if err != nil {
			continue
		}
		if hasK {
			v *= 1000
		} else if !hasSep && v >= 1900 && v <= 2099 {
			continue // a year, not a salary
		}
		if daily {
			if v < 100 || v > 3000 {
				continue
			}
		} else if monthly {
			if v < 500 || v > 20000 {
				continue
			}
		} else if v < 15000 || v > 400000 {
			continue
		}
		amts = append(amts, v)
	}
	if len(amts) == 0 {
		return 0, 0, "unknown"
	}
	period = "year"
	if monthly {
		period = "month"
	} else if daily {
		period = "day"
	}
	if len(amts) == 1 {
		if upToRe.MatchString(text) {
			return 0, amts[0], period
		}
		if fromRe.MatchString(text) {
			return amts[0], 0, period
		}
		return amts[0], amts[0], period
	}
	return amts[0], amts[1], period
}

// salaryFromDesc looks for a salary keyword and reads the 120 characters after it.
func salaryFromDesc(desc string) (lo, hi float64, period string) {
	for _, k := range keywordRe.FindAllStringIndex(desc, -1) {
		end := min(len(desc), k[0]+120)
		if lo, hi, p := Salary(desc[k[0]:end]); p != "unknown" {
			return lo, hi, p
		}
	}
	return 0, 0, "unknown"
}
