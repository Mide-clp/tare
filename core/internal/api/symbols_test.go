package api

import (
	"context"
	"strings"
	"testing"
)

// Symbols stored HTML-escaped or blank come back as plain text or null.
func TestSymbolsArePlainText(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	w := "/api/wallets/" + wl.Token
	var list struct {
		Rows []SwapRow `json:"rows"`
	}
	a.get(w+"/swaps?limit=500", &list)
	var escaped, blank string
	for _, x := range list.Rows {
		if escaped == "" {
			escaped = x.Mint
		} else if x.Mint != escaped {
			blank = x.Mint
			break
		}
	}
	if blank == "" {
		t.Fatal("fewer than two tokens")
	}
	ctx := context.Background()
	if _, err := e.api.DB.Exec(ctx, `update tokens set symbol = 'Donbei&amp;Otsuyu', name = 'Donbei&amp;Otsuyu' where mint = $1`, escaped); err != nil {
		t.Fatal(err)
	}
	if _, err := e.api.DB.Exec(ctx, `update tokens set symbol = $2, name = ' ' where mint = $1`, blank, "\u3164 "); err != nil {
		t.Fatal(err)
	}
	a.get(w+"/swaps?limit=500", &list)
	for _, x := range list.Rows {
		switch x.Mint {
		case escaped:
			if x.Symbol == nil || *x.Symbol != "Donbei&Otsuyu" {
				t.Fatalf("escaped symbol %v", x.Symbol)
			}
		case blank:
			if x.Symbol != nil {
				t.Fatalf("blank symbol %q", *x.Symbol)
			}
		}
	}
	var sum struct {
		PnL []struct {
			Mint   *string `json:"mint"`
			Symbol *string `json:"symbol"`
			Name   *string `json:"name"`
		} `json:"pnl_by_token"`
	}
	a.get(w+"/summary", &sum)
	seen := 0
	for _, p := range sum.PnL {
		if p.Mint == nil {
			continue
		}
		switch *p.Mint {
		case escaped:
			seen++
			if p.Symbol == nil || *p.Symbol != "Donbei&Otsuyu" || p.Name == nil || *p.Name != "Donbei&Otsuyu" {
				t.Fatalf("summary escaped %v %v", p.Symbol, p.Name)
			}
		case blank:
			seen++
			if p.Symbol != nil || p.Name != nil {
				t.Fatalf("summary blank %v %v", p.Symbol, p.Name)
			}
		}
	}
	if seen != 2 {
		t.Fatalf("summary has %d of the two tokens", seen)
	}
	var tok struct {
		Symbol *string `json:"symbol"`
	}
	a.get(w+"/tokens/"+escaped, &tok)
	if tok.Symbol == nil || *tok.Symbol != "Donbei&Otsuyu" {
		t.Fatalf("token view %v", tok.Symbol)
	}
	var costs struct {
		Groups []group `json:"groups"`
	}
	a.get(w+"/costs?group=token", &costs)
	for _, g := range costs.Groups {
		if strings.Contains(g.Key, "&amp;") || strings.TrimSpace(g.Key) == "" {
			t.Fatalf("group key %q", g.Key)
		}
	}
}
