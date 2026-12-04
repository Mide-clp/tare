package api

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/synth"
	"github.com/mide-clp/tare/internal/tokencheck"
)

type checkReply struct {
	Report tokencheck.Report `json:"report"`
	Cached bool              `json:"cached"`
	Sample bool              `json:"sample"`
}

func (e env) mintOf(t *testing.T, sym string) string {
	t.Helper()
	for _, tk := range e.world.Tokens {
		if tk.Symbol == sym {
			return tk.Mint
		}
	}
	t.Fatalf("no %s", sym)
	return ""
}

func resultOf(t *testing.T, r tokencheck.Report, id string) tokencheck.Check {
	t.Helper()
	for _, c := range r.Checks {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("%s: no check %s", r.Symbol, id)
	return tokencheck.Check{}
}

var dashes = regexp.MustCompile("[–—]")

func TestTokenCheckEveryResultWord(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	get := func(sym string) tokencheck.Report {
		t.Helper()
		var out checkReply
		p.get("/api/token-check/"+e.mintOf(t, sym), &out)
		r := out.Report
		if r.Total != 12 || r.Ran+r.Counts[tokencheck.NotKnown] != r.Total || len(r.Checks) != r.Total {
			t.Fatalf("%s: counts %d ran of %d, %v", sym, r.Ran, r.Total, r.Counts)
		}
		n := 0
		for _, v := range r.Counts {
			n += v
		}
		if n != r.Total {
			t.Fatalf("%s: counts add to %d, not %d", sym, n, r.Total)
		}
		for _, c := range r.Checks {
			if c.Says == "" || c.Found == "" || c.Word != tokencheck.Words[c.Result] {
				t.Errorf("%s %s: %+v", sym, c.ID, c)
			}
			if dashes.MatchString(c.Says + c.Found) {
				t.Errorf("a dash in %q", c.Says+c.Found)
			}
		}
		t.Logf("%s: %s | %s | %s", sym, r.Sentence, r.Tally, r.RanWords)
		return r
	}

	moss := get("MOSS")
	if moss.Verdict != "clear" || moss.VerdictWord != "No problems found" || moss.Sentence != "No problems found in the 12 checks Tare can run today on MOSS." {
		for _, c := range moss.Checks {
			t.Logf("  %s %s: %s / %s", c.ID, c.Result, c.Says, c.Found)
		}
		t.Fatalf("MOSS: %s %q", moss.Verdict, moss.Sentence)
	}
	if moss.NotYetWords != "It cannot run 18 others yet, and never counts those as passed." || moss.RanWords != "Tare ran 12 checks." {
		t.Errorf("%q %q", moss.NotYetWords, moss.RanWords)
	}
	if c := resultOf(t, moss, "top10"); !strings.Contains(c.Found, "belongs to a program such as a pool") {
		t.Errorf("top10: %s", c.Found)
	}
	if len(moss.Pools) == 0 || moss.Pools[0].Exchange == "" {
		t.Errorf("pools %+v", moss.Pools)
	}

	kelp := get("KELP")
	if c := resultOf(t, kelp, "more"); c.Result != tokencheck.Failed || c.Says != "Its maker can still create more of it, which would make yours worth less." {
		t.Errorf("KELP more: %+v", c)
	}
	if kelp.Verdict != "avoid" || kelp.Sentence != "Avoid KELP for now: its maker can still create more of it, which would make yours worth less." {
		t.Errorf("KELP: %q", kelp.Sentence)
	}

	tarn := get("TARN")
	if resultOf(t, tarn, "freeze").Result != tokencheck.Failed || resultOf(t, tarn, "top10").Result != tokencheck.Warning {
		t.Errorf("TARN: %+v %+v", resultOf(t, tarn, "freeze"), resultOf(t, tarn, "top10"))
	}
	if wren := get("WREN"); resultOf(t, wren, "top10").Result != tokencheck.Failed || resultOf(t, wren, "traders").Result != tokencheck.Warning {
		t.Errorf("WREN: %+v %+v", resultOf(t, wren, "top10"), resultOf(t, wren, "traders"))
	}

	dune := get("DUNE")
	fee := resultOf(t, dune, "transfer_fee")
	if fee.Result != tokencheck.Warning || fee.Says != "3.0% of it is taken each time it moves, so every buy and sell gives you less." {
		t.Errorf("DUNE fee: %+v", fee)
	}
	if dune.Kind != "Token-2022 (a newer kind of Solana token)" || dune.Symbol != "DUNE" || resultOf(t, dune, "burst").Result != tokencheck.Warning {
		t.Errorf("DUNE: %s %s %+v", dune.Kind, dune.Symbol, resultOf(t, dune, "burst"))
	}
	if dune.Verdict != "careful" || !strings.HasPrefix(dune.Sentence, "Be careful with DUNE: ") {
		t.Errorf("DUNE: %q", dune.Sentence)
	}
	if fern := get("FERN"); resultOf(t, fern, "transfer_rules").Result != tokencheck.Warning {
		t.Errorf("FERN hook: %+v", resultOf(t, fern, "transfer_rules"))
	}

	// a Token-2022 token no pool trades, whose holders the node will not list
	var g checkReply
	p.get("/api/token-check/"+synth.GripMint, &g)
	gr := g.Report
	for id, want := range map[string]string{"transfer_fee": tokencheck.Failed, "take": tokencheck.Failed, "freeze": tokencheck.Warning,
		"top10": tokencheck.NotKnown, "liquidity": tokencheck.Failed, "volume": tokencheck.NotKnown} {
		if c := resultOf(t, gr, id); c.Result != want {
			t.Errorf("GRIP %s: %s, want %s (%s)", id, c.Result, want, c.Says)
		}
	}
	if gr.Symbol != "GRIP" || gr.Counts[tokencheck.NotKnown] != 6 || gr.RanWords != "Tare ran 6 of the 12 checks. A check that could not run is never counted as passed." {
		t.Errorf("GRIP: %s %v %q", gr.Symbol, gr.Counts, gr.RanWords)
	}
	if !strings.HasSuffix(gr.Tally, ", from the 12 checks Tare can run today.") || !strings.Contains(gr.Tally, "6 not known") {
		t.Errorf("GRIP tally %q", gr.Tally)
	}

	// the same token again within 10 minutes is the same answer, not counted
	var again checkReply
	p.get("/api/token-check/"+e.mintOf(t, "MOSS"), &again)
	if !again.Cached || again.Report.CheckedAt != moss.CheckedAt {
		t.Errorf("not cached: %v", again.Cached)
	}

	// addresses that are no token
	for addr, code := range map[string]int{"not-an-address": 400, synth.Key("nobody"): 404, e.world.SOLPool.Address: 404} {
		if c := p.do("GET", "/api/token-check/"+addr, nil, nil); c != code {
			t.Errorf("%s: %d, want %d", addr, c, code)
		}
	}
}

func TestTokenCheckLimit(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	n := VisitorCheckLimits[0].N
	for i := 0; i < n; i++ {
		// addresses Solana has no account for still cost the calls, so they count
		addr := synth.Key("limit-" + string(rune('a'+i)))
		if c := p.do("GET", "/api/token-check/"+addr, nil, nil); c != http.StatusNotFound {
			t.Fatalf("check %d: %d", i, c)
		}
	}
	res, err := p.c.Get(e.srv.URL + "/api/token-check/" + e.mintOf(t, "LARK"))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out struct {
		Error      string `json:"error"`
		Code       string `json:"code"`
		RetryAfter int    `json:"retry_after_s"`
	}
	_ = json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != http.StatusTooManyRequests || out.Code != "rate_limited" || out.RetryAfter <= 0 {
		t.Fatalf("%d %+v", res.StatusCode, out)
	}
	if !strings.HasPrefix(out.Error, "You have checked as many tokens as this hour allows. Try again in ") {
		t.Fatalf("words %q", out.Error)
	}
	// another browser on the same address has its own hourly allowance
	q := e.person(t)
	if c := q.do("GET", "/api/token-check/"+e.mintOf(t, "LARK"), nil, nil); c != http.StatusOK {
		t.Fatalf("another visitor: %d", c)
	}
}

func TestCheckRetryWords(t *testing.T) {
	for d, want := range map[time.Duration]string{
		30 * time.Second: "You have checked as many tokens as this hour allows. Try again in 1 minute. Tokens checked in the last 10 minutes still open.",
		5 * time.Hour:    "You have checked as many tokens as today allows. Try again in 5 hours. Tokens checked in the last 10 minutes still open.",
	} {
		if got := checkRetryWords(d); got != want {
			t.Errorf("%v: %q", d, got)
		}
	}
}
