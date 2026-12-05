package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// A used-up daily call ceiling: a new wallet is refused with the neutral limit line and the time to 00:00 UTC,
// never a source, a count or a budget.
func TestNewWalletWaitsForTheDailyCeiling(t *testing.T) {
	e := setup(t)
	e.api.Ceiling = func() bool { return true }
	res, err := http.Post(e.srv.URL+"/api/wallets", "application/json", strings.NewReader(`{"address":"`+e.world.Wallet+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(res.Body).Decode(&body)
	if res.StatusCode != 429 || body["error"] != LimitWords || body["code"] != "rate_limited" || body["why"] != "busy" {
		t.Fatalf("got %d %v", res.StatusCode, body)
	}
	if s, _ := body["retry_after_s"].(float64); s <= 0 || s > 86401 {
		t.Fatalf("retry_after_s = %v", body["retry_after_s"])
	}
}

// With the ceiling used up, a report already read still opens when pasted again, as it is: no new read that
// could not get prices.
func TestKnownWalletOpensAsItIsAtTheCeiling(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	wl := p.add(e.world.Wallet)
	ctx := context.Background()
	if _, err := e.api.DB.Exec(ctx, `update wallets set updated_at = now() - interval '2 hours' where token = $1`, wl.Token); err != nil {
		t.Fatal(err)
	}
	e.api.Ceiling = func() bool { return true }
	if c := p.do("POST", "/api/wallets", map[string]string{"address": e.world.Wallet}, nil); c != 200 && c != 201 {
		t.Fatalf("paste again at the ceiling: %d", c)
	}
	var status string
	if err := e.api.DB.QueryRow(ctx, `select status from wallets where token = $1`, wl.Token).Scan(&status); err != nil || status != "ready" {
		t.Fatalf("status %s %v", status, err)
	}
}
