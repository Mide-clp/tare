package api

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// The number rules of PRODUCT-VOICE section 3, for the words the server
// prints itself (the share card and its link preview); web/src/lib/format.ts
// holds the same rules for the screens.

// solDecimals is the SOL rule: none from 1,000, 2 from 1, 3 below.
func solDecimals(x float64) int {
	a := math.Abs(x)
	switch {
	case a >= 1000:
		return 0
	case a >= 1:
		return 2
	}
	return 3
}

// numAt is a figure at d decimals with thousands commas and a real minus.
func numAt(x float64, d int) string {
	s := strconv.FormatFloat(x, 'f', d, 64)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	intPart, frac, _ := strings.Cut(s, ".")
	for i := len(intPart) - 3; i > 0; i -= 3 {
		intPart = intPart[:i] + "," + intPart[i:]
	}
	if frac != "" {
		intPart += "." + frac
	}
	if neg {
		intPart = "−" + intPart
	}
	return intPart
}

// partWords is a part at d decimals; one too small to show reads "under 0.01".
func partWords(x float64, d int) string {
	if x != 0 && math.Abs(x) < math.Pow10(-d)/2 {
		return "under " + numAt(math.Pow10(-d), d)
	}
	return numAt(x, d)
}

// partsAt prints parts at d decimals, rounded by largest remainder so the
// printed parts add up to their printed sum; a part too small to show reads
// "under 0.01" and takes no share of the rounding (web: format partsAt).
func partsAt(vals []float64, d int) []string {
	unit := math.Pow10(d)
	var sum float64
	for _, v := range vals {
		sum += v
	}
	total := int64(math.Round(sum * unit))
	tiny := make([]bool, len(vals))
	r := make([]int64, len(vals))
	var got int64
	for i, v := range vals {
		tiny[i] = v != 0 && math.Abs(v)*unit < 0.5
		if !tiny[i] {
			r[i] = int64(math.Trunc(v * unit))
		}
		got += r[i]
	}
	left := total - got
	step := int64(1)
	if left < 0 {
		step = -1
	}
	var order []int
	for i, v := range vals {
		if !tiny[i] && v != 0 {
			order = append(order, i)
		}
	}
	rem := func(i int) float64 { return (vals[i]*unit - float64(r[i])) * float64(step) }
	for a := 1; a < len(order); a++ {
		for b := a; b > 0 && rem(order[b]) > rem(order[b-1]); b-- {
			order[b], order[b-1] = order[b-1], order[b]
		}
	}
	for k := 0; left != 0 && len(order) > 0; k = (k + 1) % len(order) {
		r[order[k]] += step
		left -= step
	}
	out := make([]string, len(vals))
	for i := range vals {
		if tiny[i] {
			out[i] = "under " + numAt(1/unit, d)
		} else {
			out[i] = numAt(float64(r[i])/unit, d)
		}
	}
	return out
}

// pctAt is a percent in a sentence: whole from 10%, 1 decimal from 1%, 2
// below, "under 0.01%".
func pctAt(p float64) string {
	a := math.Abs(p)
	switch {
	case a == 0:
		return "0%"
	case a < 0.01:
		return "under 0.01%"
	case a >= 10:
		return numAt(p, 0) + "%"
	case a >= 1:
		return numAt(p, 1) + "%"
	}
	return numAt(p, 2) + "%"
}

// usdWords is dollars: "$1.2 million", whole from 100, cents below.
func usdWords(x float64) string {
	a := math.Abs(x)
	switch {
	case a >= 1e6:
		return "$" + numAt(a/1e6, 1) + " million"
	case a >= 100:
		return "$" + numAt(a, 0)
	}
	return "$" + numAt(a, 2)
}

var monthNames = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}

func dayMon(t time.Time) string { return strconv.Itoa(t.Day()) + " " + monthNames[t.Month()-1][:3] }

// windowWords is a report's window in its own dates, UTC (web: format
// windowWords): "3 Nov to 3 Dec"; "3 Dec" within a day; "November 2026"
// when it covers that month nearly whole.
func windowWords(from, to time.Time) string {
	if from.IsZero() || to.IsZero() {
		return ""
	}
	a, b := from.UTC(), to.UTC()
	span := b.Sub(a)
	if dayMon(a) == dayMon(b) && span < 48*time.Hour {
		return dayMon(a)
	}
	if a.Year() == b.Year() && a.Month() == b.Month() && span >= 27*24*time.Hour {
		return monthNames[a.Month()-1] + " " + strconv.Itoa(a.Year())
	}
	return dayMon(a) + " to " + dayMon(b)
}

func joinWords(sep string, v ...string) string {
	var keep []string
	for _, s := range v {
		if s != "" {
			keep = append(keep, s)
		}
	}
	return strings.Join(keep, sep)
}
