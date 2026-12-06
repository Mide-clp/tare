package api

import (
	"context"
	"testing"
)

// A report asked to reach a longer period reads the older history and is
// ready again with no trade lost; an unknown period is refused. A signed-in
// person's period is kept with their account; a visitor's is not.
func TestReachAndKeptPeriod(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	wl := p.add(e.world.Wallet)
	var before Wallet
	p.get("/api/wallets/"+wl.Token, &before)
	if c := p.do("POST", "/api/wallets/"+wl.Token+"/reach", map[string]string{"period": "2y"}, nil); c != 400 {
		t.Fatalf("an unknown period: %d", c)
	}
	for _, period := range []string{"3m", "1y", "1y"} {
		if c := p.do("POST", "/api/wallets/"+wl.Token+"/reach", map[string]string{"period": period}, nil); c != 200 {
			t.Fatalf("reach %s: %d", period, c)
		}
		if err := e.engine.RunUntilIdle(context.Background()); err != nil {
			t.Fatal(err)
		}
		var after Wallet
		p.get("/api/wallets/"+wl.Token, &after)
		if after.Status != "ready" || after.Extending {
			t.Fatalf("after reaching %s: status %s, extending %v", period, after.Status, after.Extending)
		}
		if after.SwapsFound < before.SwapsFound {
			t.Fatalf("after reaching %s: %d trades, had %d", period, after.SwapsFound, before.SwapsFound)
		}
		if before.WindowFrom != nil && (after.WindowFrom == nil || after.WindowFrom.After(*before.WindowFrom)) {
			t.Fatalf("after reaching %s the report starts later than before", period)
		}
	}

	if c := p.do("PUT", "/api/me/period", map[string]string{"period": "3m"}, nil); c != 403 {
		t.Fatalf("a visitor's period: %d", c)
	}
	p.signIn()
	if c := p.do("PUT", "/api/me/period", map[string]string{"period": "soon"}, nil); c != 400 {
		t.Fatalf("an unknown period kept: %d", c)
	}
	var me map[string]any
	if c := p.do("PUT", "/api/me/period", map[string]string{"period": "3m"}, &me); c != 200 || me["period"] != "3m" {
		t.Fatalf("keep 3 months: %d %v", c, me["period"])
	}
	p.get("/api/me", &me)
	if me["period"] != "3m" {
		t.Fatalf("the kept period reads back %v", me["period"])
	}
}
