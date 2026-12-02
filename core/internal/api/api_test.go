package api

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/secret"
	"github.com/mide-clp/tare/internal/sources"
	"github.com/mide-clp/tare/internal/store"
	"github.com/mide-clp/tare/internal/synth"
	"github.com/mide-clp/tare/internal/testdb"
)

func setup(t *testing.T) (*httptest.Server, int64) {
	t.Helper()
	db := testdb.Open(t)
	world := synth.New()
	fake := httptest.NewServer(world.Server())
	t.Cleanup(fake.Close)
	hc := clients.New("")
	hc.SetRate(fake.Listener.Addr().String(), time.Millisecond)
	c := cg.NewLive(hc, secret.Static("test-key-not-real"))
	c.SetBase(fake.URL)
	r := chain.NewLive(fake.URL + "/rpc")
	sources.Counter{DB: db}.Hook(c, r)
	e := pipeline.New(db, c, r, store.Hasher{Salt: "test"}, pipeline.Config{SOLUSDPool: world.SOLPool.Address, Now: func() time.Time { return synth.Now }})
	e.Logf = t.Logf
	ctx := context.Background()
	from, to := synth.Start, synth.End
	id, err := e.AddWallet(ctx, world.Wallet, "Synthetic wallet", true, &from, &to)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	s := &Server{DB: db, Engine: e, Info: Info{Mode: "replay", DataLabel: "Synthetic data", Synthetic: true, RPCHost: "replay"}}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return srv, id
}

func get(t *testing.T, srv *httptest.Server, path string, out any) {
	t.Helper()
	res, err := http.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 {
		t.Fatalf("%s: %d %s", path, res.StatusCode, b)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
}

func TestRoutesOnTheSyntheticWallet(t *testing.T) {
	srv, id := setup(t)
	w := "/api/wallets/" + itoa(id)

	var st map[string]any
	get(t, srv, "/api/status", &st)
	if st["data_label"] != "Synthetic data" || st["can_add_wallet"] != false {
		t.Fatalf("status %v", st)
	}

	var costs struct {
		Totals costTotals `json:"totals"`
		Grades map[string]int
		BySize []map[string]any `json:"by_size"`
		Left   []map[string]any `json:"left_out_by_reason"`
	}
	get(t, srv, w+"/costs?group=venue", &costs)
	tt := costs.Totals
	t.Logf("totals %+v grades %v", tt, costs.Grades)
	if tt.Priced == 0 || tt.LeftOut == 0 {
		t.Fatalf("totals %+v", tt)
	}
	// F5: the parts add up to the cost exactly
	if sum := tt.ImpactSOL + tt.TimingSOL + tt.ImpactTimingJoinedSOL + tt.FeesSOL; math.Abs(sum-tt.CostSOL) > 1e-9 {
		t.Fatalf("parts %v, cost %v", sum, tt.CostSOL)
	}
	if bp := *tt.ImpactBps + *tt.TimingBps + *tt.ImpactTimingJoinedBps + *tt.FeesBps; math.Abs(bp-*tt.CostBps) > 1e-6 {
		t.Fatalf("bps parts %v, cost %v", bp, *tt.CostBps)
	}
	if len(costs.Left) == 0 || len(costs.BySize) != len(SizeBands) {
		t.Fatalf("left %v bands %d", costs.Left, len(costs.BySize))
	}

	var list struct {
		Rows  []SwapRow `json:"rows"`
		Total int       `json:"total"`
	}
	get(t, srv, w+"/swaps?sort=cost_bps&dir=desc&status=priced&limit=5", &list)
	if len(list.Rows) != 5 || list.Total != tt.Priced {
		t.Fatalf("swaps %d of %d (priced %d)", len(list.Rows), list.Total, tt.Priced)
	}
	if *list.Rows[0].CostBps < *list.Rows[4].CostBps {
		t.Fatal("not sorted by cost")
	}

	var d map[string]any
	get(t, srv, "/api/swaps/"+list.Rows[0].Signature+"?wallet="+itoa(id), &d)
	for _, k := range []string{"swap", "pool", "grade_line", "split", "fees", "comparables", "series", "explorer"} {
		if d[k] == nil {
			t.Errorf("detail has no %s", k)
		}
	}

	var sum map[string]any
	get(t, srv, w+"/summary", &sum)
	if len(sum["pnl_by_token"].([]any)) == 0 || len(sum["balance"].([]any)) == 0 {
		t.Fatalf("summary pnl %v", sum["pnl_by_token"])
	}

	var txs struct {
		Rows  []txRow `json:"rows"`
		Total int     `json:"total"`
	}
	get(t, srv, w+"/txs?kind=failed", &txs)
	if txs.Total != 2 {
		t.Fatalf("failed txs %d", txs.Total)
	}

	for _, p := range []string{w + "/costs.csv", w + "/export.csv"} {
		res, err := http.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if !strings.HasPrefix(string(b), CSVCredit+"\n") || strings.Count(string(b), "\n") < 20 {
			t.Fatalf("%s starts %q", p, string(b[:60]))
		}
	}

	var src struct {
		Sources []sourceUse `json:"sources"`
	}
	get(t, srv, "/api/sources", &src)
	if src.Sources[0].CallsToday == 0 && len(src.Sources[0].Endpoints) == 0 {
		t.Fatalf("no CoinGecko calls counted")
	}
	if len(src.Sources[1].Endpoints) == 0 {
		t.Fatalf("no node calls counted")
	}
}

func TestWritesAreGuarded(t *testing.T) {
	srv, _ := setup(t)
	post := func(path, origin, body string) int {
		req, _ := http.NewRequest("POST", srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if c := post("/api/wallets", "https://elsewhere.example", `{"address":"x"}`); c != 403 {
		t.Fatalf("cross-site write: %d", c)
	}
	if c := post("/api/wallets", "", `{"address":"x"}`); c != 409 {
		t.Fatalf("add in replay: %d", c)
	}
	if c := post("/api/resume", "", `{}`); c != 400 {
		t.Fatalf("resume without confirm: %d", c)
	}
	if c := post("/api/stop", srv.URL, `{"reason":"test"}`); c != 200 {
		t.Fatalf("stop: %d", c)
	}
}
