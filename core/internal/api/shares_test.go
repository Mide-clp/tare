package api

import "testing"

type sharesList struct {
	Rows  []shareRow `json:"rows"`
	Total int        `json:"total"`
	Live  int        `json:"live"`
}

// A user lists the share links made on earlier visits and turns one off by
// its share id; nobody else sees or turns off those links.
func TestMySharesListAndTurnOff(t *testing.T) {
	e := setup(t)
	u, other, visitor := e.person(t), e.person(t), e.person(t)
	_, addr := u.signIn()
	other.signIn()
	wl := u.add(addr)
	if c := u.do("PUT", "/api/wallets/"+wl.Token+"/privacy", map[string]bool{"private": true}, nil); c != 200 {
		t.Fatalf("privacy: %d", c)
	}
	var first, second struct{ Token string }
	u.do("POST", "/api/wallets/"+wl.Token+"/share", map[string]any{}, &first)
	u.do("POST", "/api/wallets/"+wl.Token+"/share", map[string]any{}, &second)

	if c := visitor.do("GET", "/api/me/shares", nil, nil); c != 401 {
		t.Fatalf("visitor list: %d", c)
	}
	// one open through the first link, by someone else; reads close together count once
	visitor.get("/api/wallets/"+wl.Token+"?share="+first.Token, nil)
	visitor.get("/api/wallets/"+wl.Token+"/summary?share="+first.Token, nil)

	var mine sharesList
	u.get("/api/me/shares", &mine)
	if mine.Total != 2 || mine.Live != 2 {
		t.Fatalf("mine %+v", mine)
	}
	var opened *shareRow
	for i, x := range mine.Rows {
		if x.ReportID != wl.Token || x.Address != addr || x.TurnedOff || len(x.ID) != 16 {
			t.Fatalf("row %+v", x)
		}
		if x.ID == first.Token[:min(16, len(first.Token))] || x.ID == second.Token[:min(16, len(second.Token))] {
			t.Fatal("the share id is the secret token")
		}
		if x.Opens == 1 {
			opened = &mine.Rows[i]
		}
	}
	if opened == nil || opened.LastOpenedAt == nil {
		t.Fatalf("no open counted: %+v", mine.Rows)
	}

	// another user sees none of them and cannot turn one off
	var theirs sharesList
	other.get("/api/me/shares", &theirs)
	if theirs.Total != 0 {
		t.Fatalf("other sees %d links", theirs.Total)
	}
	if c := other.do("DELETE", "/api/me/shares/"+opened.ID, nil, nil); c != 404 {
		t.Fatalf("other turns off: %d", c)
	}
	if c := visitor.do("DELETE", "/api/me/shares/"+opened.ID, nil, nil); c != 401 {
		t.Fatalf("visitor turns off: %d", c)
	}
	if c := visitor.do("GET", "/api/wallets/"+wl.Token+"?share="+first.Token, nil, nil); c != 200 {
		t.Fatalf("link still live after others tried: %d", c)
	}

	// the owner turns it off by its share id
	if c := u.do("DELETE", "/api/me/shares/"+opened.ID, nil, nil); c != 200 {
		t.Fatalf("turn off: %d", c)
	}
	if c := u.do("DELETE", "/api/me/shares/"+opened.ID, nil, nil); c != 200 {
		t.Fatalf("turn off again: %d", c)
	}
	if c := visitor.do("GET", "/api/wallets/"+wl.Token+"?share="+first.Token, nil, nil); c != 404 {
		t.Fatalf("turned-off link opens: %d", c)
	}
	if c := visitor.do("GET", "/api/wallets/"+wl.Token+"?share="+second.Token, nil, nil); c != 200 {
		t.Fatalf("the other link: %d", c)
	}
	if c := u.do("DELETE", "/api/me/shares/zz", nil, nil); c != 404 {
		t.Fatalf("bad id: %d", c)
	}
	u.get("/api/me/shares", &mine)
	if mine.Total != 2 || mine.Live != 1 {
		t.Fatalf("after turn off %+v", mine)
	}
	for _, x := range mine.Rows {
		if (x.ID == opened.ID) != x.TurnedOff || (x.TurnedOff && x.TurnedOffAt == nil) {
			t.Fatalf("row %+v", x)
		}
	}
}
