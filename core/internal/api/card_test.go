package api

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// raw fetches a path and returns its status, body and content type.
func (p *person) raw(method, path string, body any) (int, []byte, http.Header) {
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
	return res.StatusCode, b, res.Header
}

func wantPNG(t *testing.T, what string, code int, b []byte, h http.Header, w, hgt int) {
	t.Helper()
	if code != 200 || h.Get("Content-Type") != "image/png" {
		t.Fatalf("%s: %d %s %s", what, code, h.Get("Content-Type"), b)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if img.Bounds().Dx() != w || img.Bounds().Dy() != hgt {
		t.Fatalf("%s: %v", what, img.Bounds())
	}
}

type madeLink struct {
	Code        string    `json:"code"`
	URL         string    `json:"url"`
	CardURL     string    `json:"card_url"`
	ExpiresAt   time.Time `json:"expires_at"`
	CanTakeBack bool      `json:"can_take_back"`
}

// The card of a finished report, both sizes; the share link a visitor makes
// opens a page with the preview tags that sends the browser on to the
// report; a link taken back or ended is 404 for the page and the image.
func TestShareCardAndLink(t *testing.T) {
	e := setup(t)
	v := e.person(t)
	wl := v.add(e.world.Wallet)
	base := "/api/wallets/" + wl.Token

	code, b, h := v.raw("GET", base+"/card.png", nil)
	wantPNG(t, "wide", code, b, h, 1200, 630)
	code, b, h = v.raw("GET", base+"/card.png?size=square", nil)
	wantPNG(t, "square", code, b, h, 1080, 1080)
	if c, _, _ := v.raw("GET", base+"/card.png?size=huge", nil); c != 400 {
		t.Fatalf("bad size: %d", c)
	}
	// someone with no link to a report that is not theirs reads it like the costs (open reports are open)
	other := e.person(t)
	if c, _, _ := other.raw("GET", "/api/wallets/nope/card.png", nil); c != 404 {
		t.Fatalf("unknown report: %d", c)
	}

	// C5: a visitor makes a link; it ends in 30 days and cannot be taken back
	var link madeLink
	if c := v.do("POST", base+"/share", map[string]any{}, &link); c != 201 {
		t.Fatalf("visitor share: %d", c)
	}
	if link.Code == "" || !strings.HasSuffix(link.URL, "/r/"+link.Code) || !strings.HasPrefix(link.URL, "http") || link.CanTakeBack {
		t.Fatalf("link %+v", link)
	}
	if d := time.Until(link.ExpiresAt); d < 29*24*time.Hour || d > 31*24*time.Hour {
		t.Fatalf("ends %v", link.ExpiresAt)
	}
	if c := v.do("DELETE", base+"/share/"+link.Code, nil, nil); c != 403 {
		t.Fatalf("visitor takes back: %d", c)
	}

	// the page: preview tags, then on to the report read only
	code, b, h = other.raw("GET", "/r/"+link.Code, nil)
	page := string(b)
	if code != 200 || !strings.HasPrefix(h.Get("Content-Type"), "text/html") {
		t.Fatalf("page: %d %s", code, page)
	}
	for _, want := range []string{`property="og:image" content="` + e.srv.URL + `/r/` + link.Code + `/card.png"`, `name="twitter:card" content="summary_large_image"`,
		`property="og:title"`, `property="og:description"`, "/r/" + link.Code + "?share=" + link.Code + "#/costs"} {
		if !strings.Contains(page, want) {
			t.Fatalf("page has no %s:\n%s", want, page)
		}
	}
	// The link never hands out the report's own token: it opens by the code, and the code stops working with the link.
	if strings.Contains(page, wl.Token) {
		t.Fatalf("share page carries the report token")
	}
	if code, b, _ := other.raw("GET", "/api/wallets/"+link.Code+"/costs", nil); code != 200 || strings.Contains(string(b), wl.Token) {
		t.Fatalf("costs by share code: %d, token leaked %v", code, strings.Contains(string(b), wl.Token))
	}
	// D2: a link made without the address hides it from the report it opens
	if code, b, _ := other.raw("GET", "/api/wallets/"+link.Code, nil); code != 200 || strings.Contains(string(b), e.world.Wallet) || !strings.Contains(string(b), `"address_hidden":true`) {
		t.Fatalf("report by a link without the address: %d %s", code, b)
	}
	for _, never := range []string{" you ", " your ", e.world.Wallet} {
		if strings.Contains(strings.ToLower(page), strings.ToLower(never)) {
			t.Fatalf("page says %q", never)
		}
	}
	code, b, h = other.raw("GET", "/r/"+link.Code+"/card.png", nil)
	wantPNG(t, "link card", code, b, h, 1200, 630)
	code, b, h = other.raw("GET", "/r/"+link.Code+"/card.png?size=square", nil)
	wantPNG(t, "link card square", code, b, h, 1080, 1080)
	// the report opens through the link
	if c := other.do("GET", base+"?share="+link.Code, nil, nil); c != 200 {
		t.Fatalf("report through the link: %d", c)
	}

	// unknown, ended and taken back: 404
	for _, p := range []string{"/r/AAAAAAAAAAAA", "/r/AAAAAAAAAAAA/card.png", "/r/bad%20code/card.png"} {
		if c, _, _ := other.raw("GET", p, nil); c != 404 {
			t.Fatalf("%s: %d", p, c)
		}
	}
	if _, err := e.api.DB.Exec(context.Background(), `update shares set expires_at = now() - interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/r/" + link.Code, "/r/" + link.Code + "/card.png"} {
		if c, _, _ := other.raw("GET", p, nil); c != 404 {
			t.Fatalf("ended %s: %d", p, c)
		}
	}

	// a signed-in user's link can be taken back; then 404
	u := e.person(t)
	u.signIn()
	u.add(e.world.Wallet)
	var mine madeLink
	if c := u.do("POST", base+"/share", map[string]any{"show_address": true}, &mine); c != 201 || !mine.CanTakeBack {
		t.Fatalf("user share: %d %+v", c, mine)
	}
	if c, _, _ := other.raw("GET", "/r/"+mine.Code, nil); c != 200 {
		t.Fatalf("user link: %d", c)
	}
	if code, b, _ := other.raw("GET", "/api/wallets/"+mine.Code, nil); code != 200 || !strings.Contains(string(b), e.world.Wallet) {
		t.Fatalf("report by a link with the address: %d %s", code, b)
	}
	code, b, h = other.raw("GET", "/r/"+mine.Code+"/card.png", nil)
	wantPNG(t, "card with the short address", code, b, h, 1200, 630)
	if dir := os.Getenv("TARE_CARD_OUT"); dir != "" { // to look at the cards
		_ = os.WriteFile(filepath.Join(dir, "synthetic-wide.png"), b, 0o644)
		_, sq, _ := other.raw("GET", "/r/"+mine.Code+"/card.png?size=square", nil)
		_ = os.WriteFile(filepath.Join(dir, "synthetic-square.png"), sq, 0o644)
	}
	if c := u.do("DELETE", base+"/share/"+mine.Code, nil, nil); c != 200 {
		t.Fatalf("take back: %d", c)
	}
	for _, p := range []string{"/r/" + mine.Code, "/r/" + mine.Code + "/card.png"} {
		if c, _, _ := other.raw("GET", p, nil); c != 404 {
			t.Fatalf("taken back %s: %d", p, c)
		}
	}
}

// No card while the report is still being read (product review 4, C3).
func TestShareCardRefusedWhileReading(t *testing.T) {
	e := setup(t)
	v := e.person(t)
	var wl Wallet
	if c := v.do("POST", "/api/wallets", map[string]string{"address": e.world.Wallet}, &wl); c != 201 {
		t.Fatalf("add: %d", c)
	}
	code, b, _ := v.raw("GET", "/api/wallets/"+wl.Token+"/card.png", nil)
	var f struct{ Error, Code string }
	_ = json.Unmarshal(b, &f)
	if code != 409 || f.Code != "reading" || !strings.Contains(f.Error, "still being read") {
		t.Fatalf("%d %s", code, b)
	}
	// a link can be made, but its page has no image until the report is read
	var link madeLink
	if c := v.do("POST", "/api/wallets/"+wl.Token+"/share", map[string]any{}, &link); c != 201 {
		t.Fatalf("share: %d", c)
	}
	code, b, _ = v.raw("GET", "/r/"+link.Code, nil)
	if code != 200 || strings.Contains(string(b), "og:image") {
		t.Fatalf("page while reading: %d %s", code, b)
	}
	if c, _, _ := v.raw("GET", "/r/"+link.Code+"/card.png", nil); c != 409 {
		t.Fatalf("link card while reading: %d", c)
	}

	// trades left unchecked by the call allowance: no card either
	if err := v.env.engine.RunUntilIdle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.api.DB.Exec(context.Background(), `update swaps set status = 'left_out', left_out_reason = 'call_budget'
		where id = (select min(id) from swaps where wallet_id = (select id from wallets where token = $1))`, wl.Token); err != nil {
		t.Fatal(err)
	}
	code, b, _ = v.raw("GET", "/api/wallets/"+wl.Token+"/card.png", nil)
	if code != 409 || !strings.Contains(string(b), "not_checked") {
		t.Fatalf("unchecked: %d %s", code, b)
	}
}
