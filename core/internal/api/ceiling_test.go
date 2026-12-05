package api

import (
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
	if res.StatusCode != 429 || body["error"] != LimitWords || body["code"] != "rate_limited" {
		t.Fatalf("got %d %v", res.StatusCode, body)
	}
	if s, _ := body["retry_after_s"].(float64); s <= 0 || s > 86401 {
		t.Fatalf("retry_after_s = %v", body["retry_after_s"])
	}
}
