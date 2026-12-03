package tokencheck

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// The number rules of PRODUCT-VOICE.md section 3, for the sentences the
// checks send.

// count prints a whole number with thousands commas.
func count(n int) string {
	s := strconv.Itoa(n)
	if n < 0 {
		return "−" + count(-n)
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// usd prints dollars: whole from $100, cents below, one decimal and a word
// from a million.
func usd(x float64) string {
	switch {
	case x >= 1e9:
		return "$" + strconv.FormatFloat(math.Round(x/1e8)/10, 'f', 1, 64) + " billion"
	case x >= 1e6:
		return "$" + strconv.FormatFloat(math.Round(x/1e5)/10, 'f', 1, 64) + " million"
	case x >= 100:
		return "$" + count(int(math.Round(x)))
	case x == 0:
		return "$0"
	case x < 0.01:
		return "under $0.01"
	}
	return "$" + strconv.FormatFloat(x, 'f', 2, 64)
}

// pct prints a percent for a sentence: whole from 10%, one decimal from
// 1%, two below, words under 0.01%.
func pct(x float64) string {
	a := math.Abs(x)
	switch {
	case a == 0:
		return "0%"
	case a < 0.01:
		return "under 0.01%"
	case a < 1:
		return strconv.FormatFloat(a, 'f', 2, 64) + "%"
	case a < 10:
		return strconv.FormatFloat(a, 'f', 1, 64) + "%"
	}
	return strconv.FormatFloat(math.Round(a), 'f', 0, 64) + "%"
}

// amount prints a token amount: whole numbers from 1,000, up to 4
// significant figures below.
func amount(x float64) string {
	if x >= 1000 {
		if x >= 1e15 {
			return strconv.FormatFloat(x, 'f', 0, 64)
		}
		return count(int(math.Round(x)))
	}
	if x == 0 {
		return "0"
	}
	return strconv.FormatFloat(x, 'g', 4, 64)
}

// age prints how long ago: hours under two days, then days.
func age(d time.Duration) string {
	switch {
	case d < time.Hour:
		return "under an hour"
	case d < 2*time.Hour:
		return "1 hour"
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	}
	return fmt.Sprintf("%s days", count(int(d.Hours()/24)))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return count(n) + " " + many
}

// lowerFirst lowers a sentence's first letter to follow a colon, unless the
// first word is a name or a symbol (a second capital, a digit or a sign).
func lowerFirst(s string) string {
	r := []rune(s)
	if len(r) < 2 || !unicode.IsUpper(r[0]) || !(unicode.IsLower(r[1]) || r[1] == ' ') {
		return s
	}
	if i := strings.IndexAny(s, " ,"); i > 0 {
		for _, c := range s[1:i] {
			if unicode.IsUpper(c) {
				return s
			}
		}
	}
	r[0] = unicode.ToLower(r[0])
	return string(r)
}

// short is an address as a person reads it: the first and last four.
func short(a string) string {
	if len(a) <= 10 {
		return a
	}
	return a[:4] + "…" + a[len(a)-4:]
}
