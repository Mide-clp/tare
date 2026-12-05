package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

type exitStep struct {
	AtMultiple float64  `json:"at_multiple"`
	Sell       string   `json:"sell"`
	SharePct   *float64 `json:"share_pct"`
}

type exitOne struct {
	Token struct {
		Mint string `json:"mint"`
		Plan *struct {
			Version  int        `json:"version"`
			Steps    []exitStep `json:"steps"`
			Sentence string     `json:"sentence"`
		} `json:"plan"`
		Match struct {
			Bought bool `json:"bought"`
			Steps  []struct {
				Status string `json:"status"`
			} `json:"steps"`
		} `json:"match"`
	} `json:"token"`
	History []struct {
		Version    int     `json:"version"`
		ReplacedAt *string `json:"replaced_at"`
		Sentence   string  `json:"sentence"`
	} `json:"history"`
	CanEdit bool `json:"can_edit"`
}

func share(v float64) *float64 { return &v }

// H7: a plan over 100% is refused with the sum; a saved plan replaces the
// one in force, which is kept with its dates; only the person who added the
// wallet may write; the sample wallet is read only.
func TestExitPlansVersionedAndGuarded(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	var list struct {
		Tokens []struct {
			Mint string `json:"mint"`
		} `json:"tokens"`
		CanEdit bool `json:"can_edit"`
	}
	a.get("/api/wallets/"+wl.Token+"/exits", &list)
	if len(list.Tokens) == 0 || !list.CanEdit {
		t.Fatalf("list %+v", list)
	}
	path := "/api/wallets/" + wl.Token + "/exits/" + list.Tokens[0].Mint

	// check 1, through the route: over 100% is refused, with the sum
	var refused struct {
		Error  string  `json:"error"`
		SumPct float64 `json:"sum_pct"`
	}
	over := map[string]any{"steps": []exitStep{{2, "share", share(70)}, {3, "share", share(40)}}}
	if c := rawDo(a, "PUT", path, over, &refused); c != 422 || refused.SumPct != 110 || refused.Error == "" {
		t.Fatalf("refused %d %+v", c, refused)
	}

	// version 1, then version 2 replaces it and keeps it
	var one exitOne
	if c := a.do("PUT", path, map[string]any{"steps": []exitStep{{1.5, "stake", nil}, {3, "share", share(25)}}}, &one); c != 200 {
		t.Fatalf("save 1: %d", c)
	}
	if one.Token.Plan == nil || one.Token.Plan.Version != 1 || len(one.Token.Match.Steps) != 2 || one.Token.Plan.Sentence != "Take your stake back at 1.5×, then sell 25% at 3×." {
		t.Fatalf("v1 %+v", one)
	}
	if c := a.do("PUT", path, map[string]any{"steps": []exitStep{{2, "share", share(50)}}}, &one); c != 200 {
		t.Fatalf("save 2: %d", c)
	}
	if one.Token.Plan == nil || one.Token.Plan.Version != 2 || len(one.History) != 2 {
		t.Fatalf("v2 %+v", one)
	}
	if one.History[0].Version != 2 || one.History[0].ReplacedAt != nil || one.History[1].Version != 1 || one.History[1].ReplacedAt == nil {
		t.Fatalf("history %+v", one.History)
	}
	var n int
	if err := e.api.DB.QueryRow(context.Background(), `select count(*) from exit_plans where replaced_at is null`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("plans in force %d %v", n, err)
	}
	// no steps takes the plan off, as a version of its own
	if c := a.do("PUT", path, map[string]any{"steps": []exitStep{}}, &one); c != 200 || one.Token.Plan != nil || len(one.History) != 3 {
		t.Fatalf("taken off %d %+v", c, one)
	}

	// someone else, who never added this wallet, may not write
	b := e.person(t)
	if c := b.do("PUT", path, map[string]any{"steps": []exitStep{{2, "share", share(50)}}}, nil); c != 404 && c != 403 {
		t.Fatalf("stranger: %d", c)
	}

	// the sample wallet: the example plan, and no changes
	if _, err := e.api.DB.Exec(context.Background(), `update wallets set demo = true, public = true where token = $1`, wl.Token); err != nil {
		t.Fatal(err)
	}
	var sample struct {
		Example bool `json:"example"`
		CanEdit bool `json:"can_edit"`
	}
	a.get("/api/wallets/"+wl.Token+"/exits", &sample)
	if !sample.Example || sample.CanEdit {
		t.Fatalf("sample %+v", sample)
	}
	var no struct{ Code string }
	if c := rawDo(a, "PUT", path, map[string]any{"steps": []exitStep{{2, "share", share(50)}}}, &no); c != 403 || no.Code != "sample" {
		t.Fatalf("sample write: %d %+v", c, no)
	}
}

// rawDo is do, reading the body whatever the status.
func rawDo(p *person, method, path string, body, out any) int {
	p.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, p.env.srv.URL+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	res, err := p.c.Do(req)
	if err != nil {
		p.t.Fatal(err)
	}
	defer res.Body.Close()
	_ = json.NewDecoder(res.Body).Decode(out)
	return res.StatusCode
}
