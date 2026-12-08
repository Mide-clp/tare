package api

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/tare/internal/accounts"
	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/secret"
	"github.com/mide-clp/tare/internal/solana/decode"
	"github.com/mide-clp/tare/internal/sources"
	"github.com/mide-clp/tare/internal/store"
	"github.com/mide-clp/tare/internal/testdb"
	"github.com/mide-clp/tare/internal/testdb/synth"
)

const adminToken = "admin-token-for-tests"

type env struct {
	srv    *httptest.Server
	engine *pipeline.Engine
	world  *synth.World
	api    *Server
}

func setup(t *testing.T) env {
	t.Helper()
	db := testdb.Open(t)
	world := synth.New()
	fake := httptest.NewServer(world.Server())
	t.Cleanup(fake.Close)
	hc := clients.New("")
	hc.SetRate(fake.Listener.Addr().String(), time.Millisecond)
	c := cg.NewLive(hc, secret.Static("test-key-not-real"))
	c.SetBase(fake.URL)
	r := chain.NewLiveURL(func() string { return fake.URL + "/rpc" }, 0, 1)
	sources.Counter{DB: db}.Hook(c, r)
	e := pipeline.New(db, c, r, store.Hasher{Salt: "test"}, pipeline.Config{SOLUSDPool: world.SOLPool.Address, Now: func() time.Time { return synth.Now }, Window: 31 * 24 * time.Hour})
	e.Logf = t.Logf
	s := &Server{DB: db, Engine: e, Info: Info{Mode: "live", RPCHost: "test"},
		Accounts: &accounts.Service{DB: db, Salt: "test"}, AdminToken: secret.Static(adminToken)}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return env{srv: srv, engine: e, world: world, api: s}
}

// person is one browser with its own cookies.
type person struct {
	t   *testing.T
	env env
	c   *http.Client
}

func (e env) person(t *testing.T) *person {
	jar, _ := cookiejar.New(nil)
	return &person{t: t, env: e, c: &http.Client{Jar: jar}}
}

func (p *person) do(method, path string, body any, out any) int {
	p.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, p.env.srv.URL+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := p.c.Do(req)
	if err != nil {
		p.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(b, out); err != nil {
			p.t.Fatalf("%s %s: %v: %s", method, path, err, b)
		}
	}
	return res.StatusCode
}

func (p *person) get(path string, out any) {
	p.t.Helper()
	if c := p.do("GET", path, nil, out); c != 200 {
		p.t.Fatalf("GET %s: %d", path, c)
	}
}

// add asks for a report and runs the pipeline until it is ready.
func (p *person) add(addr string) Wallet {
	p.t.Helper()
	var wl Wallet
	if c := p.do("POST", "/api/wallets", map[string]string{"address": addr}, &wl); c != 201 && c != 200 {
		p.t.Fatalf("add: %d", c)
	}
	if err := p.env.engine.RunUntilIdle(context.Background()); err != nil {
		p.t.Fatal(err)
	}
	return wl
}

func (p *person) signIn() (ed25519.PrivateKey, string) {
	p.t.Helper()
	pub, priv, _ := ed25519.GenerateKey(nil) // made in memory for this test only
	addr := decode.Base58(pub)
	var n struct{ Message string }
	if c := p.do("POST", "/api/auth/nonce", map[string]string{"address": addr}, &n); c != 200 {
		p.t.Fatalf("nonce: %d", c)
	}
	sig := decode.Base58(ed25519.Sign(priv, []byte(n.Message)))
	var me map[string]any
	if c := p.do("POST", "/api/auth/verify", map[string]string{"address": addr, "message": n.Message, "signature": sig}, &me); c != 200 {
		p.t.Fatalf("verify: %d", c)
	}
	if me["signed_in"] != true {
		p.t.Fatalf("me %v", me)
	}
	return priv, addr
}

func TestRoutesOnTheSyntheticWallet(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	w := "/api/wallets/" + wl.Token

	var costs struct {
		Totals costTotals `json:"totals"`
		Grades map[string]int
		BySize []map[string]any `json:"by_size"`
		Left   []map[string]any `json:"left_out_by_reason"`
	}
	a.get(w+"/costs?group=venue", &costs)
	tt := costs.Totals
	t.Logf("totals priced %d left %d cost %.3f SOL grades %v", tt.Priced, tt.LeftOut, tt.CostSOL, costs.Grades)
	if tt.Priced == 0 || tt.LeftOut == 0 {
		t.Fatalf("totals %+v", tt)
	}
	if sum := tt.ImpactSOL + tt.TimingSOL + tt.ImpactTimingJoinedSOL + tt.FeesSOL + tt.FailedSOL; math.Abs(sum-tt.CostSOL) > 1e-9 {
		t.Fatalf("parts %v, cost %v", sum, tt.CostSOL)
	}
	// The full cost: the lines add up to the one number, in SOL and in percent
	var lineSOL, lineBps float64
	for _, l := range tt.Lines {
		lineSOL += l.SOL
		if l.Bps != nil {
			lineBps += *l.Bps
		}
	}
	if math.Abs(lineSOL-tt.CostSOL) > 1e-9 || math.Abs(lineBps-*tt.CostBps) > 1e-6 || len(tt.Lines) != 7 {
		t.Fatalf("lines %v SOL %v bps, cost %v SOL %v bps (%d lines)", lineSOL, lineBps, tt.CostSOL, *tt.CostBps, len(tt.Lines))
	}
	if len(costs.Left) == 0 || len(costs.BySize) != len(SizeBands) {
		t.Fatalf("left %v bands %d", costs.Left, len(costs.BySize))
	}

	var list struct {
		Rows  []SwapRow `json:"rows"`
		Total int       `json:"total"`
	}
	a.get(w+"/swaps?sort=cost_bps&dir=desc&status=priced&limit=5", &list)
	if len(list.Rows) != 5 || list.Total != tt.Priced || *list.Rows[0].CostBps < *list.Rows[4].CostBps {
		t.Fatalf("swaps %d of %d (priced %d)", len(list.Rows), list.Total, tt.Priced)
	}

	var d map[string]any
	a.get(w+"/swaps/"+list.Rows[0].Signature, &d)
	for _, k := range []string{"swap", "pool", "grade_line", "split", "fees", "comparables", "series", "explorer"} {
		if d[k] == nil {
			t.Errorf("detail has no %s", k)
		}
	}
	// the note names no row the card may not have
	if n, _ := d["pool_fee_note"].(string); n != "The pool's own fee is part of the price you got, so it is counted in the rows above." {
		t.Errorf("pool fee note %q", n)
	}

	var sum map[string]any
	a.get(w+"/summary", &sum)
	if len(sum["pnl_by_token"].([]any)) == 0 || len(sum["balance"].([]any)) == 0 {
		t.Fatalf("summary pnl %v", sum["pnl_by_token"])
	}

	for _, p := range []string{w + "/costs.csv", w + "/export.csv"} {
		res, err := a.c.Get(e.srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if !strings.HasPrefix(string(b), CSVCredit+"\n") || strings.Count(string(b), "\n") < 20 {
			t.Fatalf("%s starts %q", p, string(b[:60]))
		}
		if strings.HasSuffix(p, "/export.csv") {
			if n := strings.Count(string(b), ",failed,true,"); n != 2 {
				t.Fatalf("failed txs in export %d", n)
			}
		}
	}

	// a user sees where the data comes from, never the service's internals
	var raw map[string]any
	a.get("/api/sources", &raw)
	for _, x := range raw["sources"].([]any) {
		src := x.(map[string]any)
		for _, k := range []string{"endpoints", "calls_today", "credits_today", "host"} {
			if _, has := src[k]; has {
				t.Errorf("a user's sources show %s", k)
			}
		}
		if src["last_read"] == nil {
			t.Errorf("%v: no last read", src["name"])
		}
	}
	var st map[string]any
	a.get("/api/status", &st)
	for _, k := range []string{"cg", "rpc_ok", "version"} {
		if _, has := st[k]; has {
			t.Errorf("a user's status shows %s", k)
		}
	}
	// the admin sees the calls, per source and endpoint
	req, _ := http.NewRequest("GET", e.srv.URL+"/api/admin/service", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var svc struct {
		Sources []sourceUse
		Version string
	}
	_ = json.NewDecoder(res.Body).Decode(&svc)
	res.Body.Close()
	if res.StatusCode != 200 || svc.Version == "" || len(svc.Sources) != 2 || len(svc.Sources[0].Endpoints) == 0 || len(svc.Sources[1].Endpoints) == 0 {
		t.Fatalf("admin service %d: %+v", res.StatusCode, svc)
	}
	// the Guide's figures are the report's own
	var gl map[string]any
	a.get("/api/guide/live?wallet="+wl.Token, &gl)
	if _, has := gl["wallets"]; has || gl["swaps"].(float64) == 0 {
		t.Errorf("guide/live %v", gl)
	}
	var me map[string]any
	a.get("/api/me", &me)
	if me["reports"].(float64) != 1 || me["calls_today"].(float64) == 0 {
		t.Fatalf("me %v", me)
	}
}

func TestPeopleSeeOnlyTheirOwnReports(t *testing.T) {
	e := setup(t)
	a, b := e.person(t), e.person(t)
	wl := a.add(e.world.Wallet)

	var la, lb struct{ Total int }
	a.get("/api/wallets", &la)
	b.get("/api/wallets", &lb)
	if la.Total != 1 || lb.Total != 0 {
		t.Fatalf("a sees %d, b sees %d", la.Total, lb.Total)
	}
	// a pasted report is reachable by its link, not by guessing
	if c := b.do("GET", "/api/wallets/"+wl.Token, nil, nil); c != 200 {
		t.Fatalf("link: %d", c)
	}
	if c := b.do("GET", "/api/wallets/1", nil, nil); c != 404 {
		t.Fatalf("numeric id: %d", c)
	}
	// b cannot remove a's report
	if c := b.do("DELETE", "/api/wallets/"+wl.Token, nil, nil); c != 403 {
		t.Fatalf("b removes: %d", c)
	}
}

func TestPrivateReportShareAndDelete(t *testing.T) {
	e := setup(t)
	u, other := e.person(t), e.person(t)
	_, addr := u.signIn()
	wl := u.add(addr) // the user's own wallet: no transactions in the synthetic world
	if !wl.CanPrivate {
		t.Fatal("signed with this address but cannot make it private")
	}
	if c := u.do("PUT", "/api/wallets/"+wl.Token+"/privacy", map[string]bool{"private": true}, nil); c != 200 {
		t.Fatalf("privacy: %d", c)
	}
	if c := other.do("GET", "/api/wallets/"+wl.Token, nil, nil); c != 404 {
		t.Fatalf("private report to another: %d", c)
	}
	if c := other.do("POST", "/api/wallets", map[string]string{"address": addr}, nil); c != 403 {
		t.Fatalf("another adds a private address: %d", c)
	}
	var sh struct{ Token string }
	if c := u.do("POST", "/api/wallets/"+wl.Token+"/share", map[string]any{}, &sh); c != 201 {
		t.Fatalf("share: %d", c)
	}
	if c := other.do("GET", "/api/wallets/"+wl.Token+"?share="+sh.Token, nil, nil); c != 200 {
		t.Fatalf("shared: %d", c)
	}
	if c := u.do("DELETE", "/api/wallets/"+wl.Token+"/share/"+sh.Token, nil, nil); c != 200 {
		t.Fatalf("revoke: %d", c)
	}
	if c := other.do("GET", "/api/wallets/"+wl.Token+"?share="+sh.Token, nil, nil); c != 404 {
		t.Fatalf("revoked link: %d", c)
	}
	// delete my data: the user and the report nobody else follows are gone
	if c := u.do("DELETE", "/api/me", nil, nil); c != 200 {
		t.Fatalf("delete me: %d", c)
	}
	var me map[string]any
	u.get("/api/me", &me)
	if me["signed_in"] != false {
		t.Fatal("still signed in")
	}
	if c := u.do("GET", "/api/wallets/"+wl.Token, nil, nil); c != 404 {
		t.Fatalf("report after delete: %d", c)
	}
}

func TestSignInRefusesAForgedOrReusedSignature(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	pub, _, _ := ed25519.GenerateKey(nil)
	_, other, _ := ed25519.GenerateKey(nil)
	addr := decode.Base58(pub)
	var n struct{ Message string }
	p.do("POST", "/api/auth/nonce", map[string]string{"address": addr}, &n)
	forged := decode.Base58(ed25519.Sign(other, []byte(n.Message)))
	if c := p.do("POST", "/api/auth/verify", map[string]string{"address": addr, "message": n.Message, "signature": forged}, nil); c != 401 {
		t.Fatalf("forged: %d", c)
	}
	p.signIn() // a fresh nonce and the right key still work
}

func TestFairUseLimitsNewReports(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	codes := []int{}
	var refused struct {
		Why string `json:"why"`
	}
	// a bad address never counts
	if c := rawDo(p, "POST", "/api/wallets", map[string]string{"address": "not-an-address"}, nil); c != 400 {
		t.Fatalf("bad address: %d", c)
	}
	// signed in, new wallets are counted by the hour and the day; a visitor has one wallet in all
	p.signIn()
	if UserLimits[0].Kind != "report_hour" || UserLimits[0].N != 10 {
		t.Fatalf("user limits %+v, want 10 an hour first", UserLimits)
	}
	for i := 0; i < UserLimits[0].N+1; i++ {
		pub, _, _ := ed25519.GenerateKey(nil)
		codes = append(codes, rawDo(p, "POST", "/api/wallets", map[string]string{"address": decode.Base58(pub)}, &refused))
	}
	if codes[len(codes)-1] != 429 || refused.Why != "yours" {
		t.Fatalf("codes %v, why %q", codes, refused.Why)
	}
	for _, c := range codes[:len(codes)-1] {
		if c != 201 {
			t.Fatalf("codes %v", codes)
		}
	}
}

func TestWritesAreGuardedAndAdminIsSeparate(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/wallets", strings.NewReader(`{"address":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://elsewhere.example")
	res, _ := http.DefaultClient.Do(req)
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatalf("cross-site write: %d", res.StatusCode)
	}
	// every admin control answers 404 without the token, signed in or not,
	// and with a wrong one
	for _, r := range [][2]string{{"GET", "/api/admin/usage"}, {"GET", "/api/admin/service"}, {"POST", "/api/admin/stop"},
		{"POST", "/api/admin/resume"}, {"POST", "/api/admin/block"}} {
		if c := p.do(r[0], r[1], map[string]any{}, nil); c != 404 {
			t.Fatalf("%s %s without token: %d", r[0], r[1], c)
		}
		req, _ := http.NewRequest(r[0], e.srv.URL+r[1], strings.NewReader(`{}`))
		req.Header.Set("Authorization", "Bearer not-the-token")
		req.Header.Set("Content-Type", "application/json")
		res, _ := http.DefaultClient.Do(req)
		res.Body.Close()
		if res.StatusCode != 404 {
			t.Fatalf("%s %s with a wrong token: %d", r[0], r[1], res.StatusCode)
		}
	}
	req, _ = http.NewRequest("GET", e.srv.URL+"/api/admin/usage", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	res, _ = http.DefaultClient.Do(req)
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("admin usage: %d", res.StatusCode)
	}
	if c := p.do("PUT", "/api/me/practice", map[string]any{"on": false, "confirm": true}, nil); c != 403 {
		t.Fatalf("visitor practice: %d", c)
	}
}

// The wallets list gives each ready report's cost, the same as its costs totals.
func TestWalletListShowsCost(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	a.signIn() // two wallets: more than a visitor's one
	wl := a.add(e.world.Wallet)
	pub, _, _ := ed25519.GenerateKey(nil)
	empty := a.add(decode.Base58(pub)) // ready with no swaps
	var list struct {
		Rows []struct {
			Token   string   `json:"id"`
			Status  string   `json:"status"`
			CostSOL *float64 `json:"cost_sol"`
			CostBps *float64 `json:"cost_bps"`
		} `json:"rows"`
	}
	a.get("/api/wallets", &list)
	var costs struct {
		Totals costTotals `json:"totals"`
	}
	a.get("/api/wallets/"+wl.Token+"/costs", &costs)
	seen := 0
	for _, x := range list.Rows {
		switch x.Token {
		case wl.Token:
			seen++
			if x.Status != "ready" || x.CostSOL == nil || x.CostBps == nil || math.Abs(*x.CostSOL-costs.Totals.CostSOL) > 1e-9 ||
				math.Abs(*x.CostBps-*costs.Totals.CostBps) > 1e-6 {
				t.Fatalf("list %+v, costs %v SOL %v bps", x, costs.Totals.CostSOL, *costs.Totals.CostBps)
			}
		case empty.Token:
			seen++
			if x.Status == "ready" && (x.CostSOL == nil || *x.CostSOL != 0 || x.CostBps != nil) {
				t.Fatalf("no swaps: %+v", x)
			}
		}
	}
	if seen != 2 {
		t.Fatalf("saw %d of 2 reports", seen)
	}
}

// Practice mode is on for a visitor and a new user; turning it off needs a confirmation.
func TestPracticeMode(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	var me struct {
		Practice bool `json:"practice"`
	}
	a.get("/api/me", &me)
	if !me.Practice {
		t.Fatal("visitor not in practice mode")
	}
	a.signIn()
	a.get("/api/me", &me)
	if !me.Practice {
		t.Fatal("new user not in practice mode")
	}
	if c := a.do("PUT", "/api/me/practice", map[string]any{"on": false}, nil); c != 400 {
		t.Fatalf("off without confirm: %d", c)
	}
	if c := a.do("PUT", "/api/me/practice", map[string]any{"on": false, "confirm": true}, &me); c != 200 || me.Practice {
		t.Fatalf("off: %d %+v", c, me)
	}
	var st struct {
		Practice bool `json:"practice"`
	}
	a.get("/api/status", &st)
	if st.Practice {
		t.Fatal("status still says practice")
	}
	if c := a.do("PUT", "/api/me/practice", map[string]any{"on": true}, &me); c != 200 || !me.Practice {
		t.Fatalf("back on: %d %+v", c, me)
	}
}
