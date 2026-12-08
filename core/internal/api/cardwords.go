package api

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// The number rules for the words the server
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
	if a.Year() != b.Year() {
		// a year apart: "7 Dec 2025 to 7 Dec 2026", never "7 Dec to 7 Dec"
		return dayMon(a) + " " + strconv.Itoa(a.Year()) + " to " + dayMon(b) + " " + strconv.Itoa(b.Year())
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
