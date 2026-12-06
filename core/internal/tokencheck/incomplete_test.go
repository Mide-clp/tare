package tokencheck

import (
	"strings"
	"testing"
)

// With half the checks missing the result is "Not complete", never "No
// problems found"; with one missing it still says how many ran.
func TestVerdictIsNotCompleteWhenTooFewChecksRan(t *testing.T) {
	report := func(passed, unknown int) Report {
		r := Report{Symbol: "JUP", Counts: map[string]int{Passed: 0, Warning: 0, Failed: 0, NotKnown: 0}}
		for i := 0; i < passed; i++ {
			r.Checks = append(r.Checks, Check{Result: Passed})
		}
		for i := 0; i < unknown; i++ {
			r.Checks = append(r.Checks, Check{Result: NotKnown})
		}
		r.verdict()
		return r
	}
	half := report(6, 6)
	if half.VerdictWord != "Not complete" || !half.Incomplete || half.Verdict == "clear" {
		t.Fatalf("6 of 12 ran: verdict %q (%s), incomplete %v", half.VerdictWord, half.Verdict, half.Incomplete)
	}
	if !strings.Contains(half.Sentence, "only 6 of 12 things") || !strings.Contains(half.Sentence, "not complete") || strings.Contains(half.Sentence, "No problems found") {
		t.Errorf("sentence: %s", half.Sentence)
	}
	most := report(11, 1)
	if most.VerdictWord != "No problems found" || most.Incomplete || !strings.Contains(most.Sentence, "11 of 12") {
		t.Errorf("11 of 12 ran: %q, %s", most.VerdictWord, most.Sentence)
	}
	// a problem found is still a problem, however few checks ran
	bad := Report{Symbol: "JUP", Counts: map[string]int{Passed: 0, Warning: 0, Failed: 0, NotKnown: 0},
		Checks: []Check{{Result: Warning, Says: "A few traders make most of its trades."}, {Result: NotKnown}, {Result: NotKnown}, {Result: NotKnown}}}
	bad.verdict()
	if bad.Verdict != "careful" {
		t.Errorf("a warning with checks missing: verdict %s", bad.Verdict)
	}
	if got := symbolOf("JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN", nil, nil, "JUP"); got != "JUP" {
		t.Errorf("symbol with no source answering = %q, want the one Tare holds", got)
	}
}
