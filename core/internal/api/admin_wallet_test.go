package api

import "testing"

// A person signed in with an admin wallet opens the admin routes and is
// told so by /api/me; everyone else gets the not-found answer and no hint.
func TestAdminByWallet(t *testing.T) {
	e := setup(t)
	boss, other, visitor := e.person(t), e.person(t), e.person(t)
	_, bossAddr := boss.signIn()
	other.signIn()
	e.api.AdminWallets = AdminWalletsFrom(" " + bossAddr + ", SomeOtherAddress ")

	var me map[string]any
	boss.get("/api/me", &me)
	if me["admin"] != true {
		t.Fatalf("admin wallet's /api/me: %v", me["admin"])
	}
	for _, path := range []string{"/api/admin/service", "/api/admin/usage"} {
		if c := boss.do("GET", path, nil, nil); c != 200 {
			t.Errorf("admin wallet GET %s: %d", path, c)
		}
	}
	if c := boss.do("POST", "/api/admin/stop", map[string]any{}, nil); c != 200 {
		t.Errorf("admin wallet stop: %d", c)
	}
	if c := boss.do("POST", "/api/admin/resume", map[string]any{}, nil); c != 200 {
		t.Errorf("admin wallet resume: %d", c)
	}

	for name, p := range map[string]*person{"signed-in": other, "visitor": visitor} {
		me = map[string]any{}
		p.get("/api/me", &me)
		if _, has := me["admin"]; has {
			t.Errorf("%s /api/me names admin: %v", name, me["admin"])
		}
		if c := p.do("GET", "/api/admin/service", nil, nil); c != 404 {
			t.Errorf("%s GET admin: %d", name, c)
		}
		if c := p.do("POST", "/api/admin/stop", map[string]any{}, nil); c != 404 {
			t.Errorf("%s stop: %d", name, c)
		}
	}

	// with no admin wallets set, a signed-in person is never admin
	e.api.AdminWallets = AdminWalletsFrom("")
	if c := boss.do("GET", "/api/admin/service", nil, nil); c != 404 {
		t.Errorf("no admin wallets set: %d", c)
	}
}
