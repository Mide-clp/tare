package api

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mide-clp/longtail-platform/go/sharecard"
	"github.com/mide-clp/longtail-platform/go/sharecard/themes/tare"

	"github.com/mide-clp/tare/internal/accounts"
)

// The share card (F19): a report's full cost as an image, Wide 1200 x 630
// (posts and link previews) or Square 1080 x 1080, drawn here by the
// platform's sharecard in Tare's paper theme. A card is read by people
// other than the wallet's owner, so it says "this wallet", never "you"
// (PRODUCT-VOICE). Only a finished report gets one (product review 4, C3),
// and only when its full cost is at least CardFloorSOL (C8).

// CardFloorSOL is the smallest full cost worth a card (C8).
const CardFloorSOL = 0.001

// cardPctLeadSOL: under this full cost the percent leads and SOL comes second (C8).
const cardPctLeadSOL = 0.1

// ShareLinkDays is how long a share link opens its report.
const ShareLinkDays = 30

// The card's fixed words.
const (
	cardPromise = "See what Solana trades really cost."
	cardSource  = "Prices: Data by CoinGecko API"
	cardChip    = "Sample data"
)

// The parts' names on a card, in "this wallet" words (C3), in the cost
// card's order; Tone is the theme's colour for each (themes/tare).
var cardParts = []struct {
	key, name string
	tone      int
}{
	{"impact", "Its own trade size pushed the price", 1},
	{"timing", "The price moved before its trades landed", 2},
	{"joined", "Trade size or price move, can’t tell which", 3},
	{"fees", "Fees and tips", 4},
}

var (
	cardsOnce sync.Once
	cardsMem  *sharecard.Renderer
)

// cards is the renderer: the one the app made with its folder, else one
// that keeps images in memory.
func (s *Server) cards() (*sharecard.Renderer, error) {
	if s.Cards != nil {
		return s.Cards, nil
	}
	var err error
	cardsOnce.Do(func() { cardsMem, err = sharecard.New(tare.Theme(), sharecard.Options{}) })
	if cardsMem == nil && err == nil {
		err = errors.New("the share card renderer did not start")
	}
	return cardsMem, err
}

// refusal is why a report has no card now, in plain words (409).
type refusal struct{ code, words string }

// cardView is one report's card and the words of its link preview.
type cardView struct {
	card        sharecard.Card
	title, desc string
}

// shortAddress is "5f64…ac31".
func shortAddress(a string) string {
	if len(a) <= 10 {
		return a
	}
	return a[:4] + "…" + a[len(a)-4:]
}

// cardFor works out a report's card, or why it has none. showAddr puts the
// wallet's short address on it (the owner's choice); link is what the foot
// prints (the share link without its scheme, or the host).
func (s *Server) cardFor(ctx context.Context, wl Wallet, showAddr bool, link string) (cardView, *refusal, error) {
	switch wl.Status {
	case "ready":
	case "queued", "reading", "pricing":
		return cardView{}, &refusal{"reading", "This report is still being read. The card can be made once every trade is checked."}, nil
	default:
		return cardView{}, &refusal{"not_ready", "This report did not finish reading, so it has no card. Read the wallet again first."}, nil
	}
	if wl.SwapsUnchecked > 0 {
		return cardView{}, &refusal{"not_checked", fmt.Sprintf("%s in this report are not checked yet, so a card would show only part of the cost. The card can be made once every trade is checked.",
			plural(wl.SwapsUnchecked, "trade"))}, nil
	}
	rg := rangeOf(&http.Request{URL: &url.URL{}}, wl)
	rows, err := s.swapRows(ctx, `where s.wallet_id = $1 and s.block_time between $2 and $3 order by s.block_time, s.id`, wl.ID, rg.From, rg.To)
	if err != nil {
		return cardView{}, nil, err
	}
	t, err := s.fullTotals(ctx, wl.ID, rows, rg.From, rg.To, true)
	if err != nil {
		return cardView{}, nil, err
	}
	if t.Pending > 0 {
		return cardView{}, &refusal{"reading", "This report is still being read. The card can be made once every trade is checked."}, nil
	}
	if !(t.CostSOL >= CardFloorSOL) {
		return cardView{}, &refusal{"too_small", "This wallet's trades cost under 0.001 SOL, too little to put on a card."}, nil
	}

	// who, when, the count it rests on
	who := "This wallet"
	switch {
	case wl.Demo:
		who = SampleWalletLabel
	case showAddr:
		who = "Wallet " + shortAddress(wl.Address)
	}
	from := rg.From
	if from.IsZero() && len(rows) > 0 {
		from = rows[0].At
	}
	when := windowWords(from, rg.To)
	// every trade, counted once: the same count as What it cost (copy deck bug 5)
	count := plural(t.Swaps, "trade")
	// failed transactions when the line has room for them (the square card
	// holds about 68 characters at its kicker's size)
	if failed := " · " + plural(t.FailedTxs, "failed transaction"); t.FailedTxs > 0 && len([]rune(joinWords(" · ", who, when, count)+failed)) <= 68 {
		count += failed
	}

	d := solDecimals(t.CostSOL)
	sol := numAt(t.CostSOL, d)
	pct := ""
	if t.CostBps != nil {
		pct = pctAt(*t.CostBps / 100)
	}
	usd := ""
	if t.CostUSD > 0 {
		usd = usdWords(t.CostUSD)
	}
	c := sharecard.Card{Promise: cardPromise, Kicker: joinWords(" · ", who, when, count), Link: link, Source: cardSource,
		AllowAddress: showAddr && !wl.Demo}
	if wl.Demo {
		c.Chip = cardChip
	}
	var title string
	if t.CostSOL < cardPctLeadSOL && pct != "" {
		c.Figure, c.Headline, c.Sub = pct, "of the SOL this wallet traded went on trading costs", joinWords(", ", sol+" SOL", usd)
		title = pct + " of the SOL this wallet traded went on trading costs"
	} else {
		c.Figure, c.Unit, c.Headline = sol, "SOL", "in trading costs"
		if pct != "" {
			c.Sub = joinWords(", ", pct+" of the SOL this wallet traded", usd)
		} else {
			c.Sub = usd
		}
		title = "Trading cost this wallet " + sol + " SOL"
	}

	// the parts, shaped as the cost card shapes them: a size part below zero
	// folds size and waiting into "can't tell which"; a waiting part below
	// zero is not a row; zero parts are left out
	vals := map[string]float64{"impact": t.ImpactSOL, "timing": t.TimingSOL, "joined": t.ImpactTimingJoinedSOL, "fees": t.FeesSOL + t.FailedSOL}
	if vals["impact"] < 0 {
		vals["joined"] += vals["impact"] + vals["timing"]
		vals["impact"], vals["timing"] = 0, 0
	}
	if vals["timing"] < 0 {
		vals["timing"] = 0
	}
	var keep []float64
	for _, p := range cardParts {
		if v := vals[p.key]; v > 0 {
			keep = append(keep, v)
			c.Parts = append(c.Parts, sharecard.Part{Name: p.name, Unit: "SOL", Weight: v, Tone: p.tone})
			if p.key == "fees" && t.AppFeesSOL > 0 {
				c.Parts[len(c.Parts)-1].Note = partWords(t.AppFeesSOL, d) + " SOL of it trading app fees"
			}
		}
	}
	for i, w := range partsAt(keep, d) {
		c.Parts[i].Value = w
	}
	alt := "Share card: this wallet lost " + sol + " SOL to costs"
	if pct != "" {
		alt += ", " + pct + " of what it traded"
	}
	if when != "" {
		alt += ", " + when
	}
	c.Alt = alt + "."
	desc := joinWords(". ", c.Kicker, c.Sub) + ". See where the cost went, part by part, on Tare."
	return cardView{card: c, title: title, desc: desc}, nil, nil
}

// baseURL is the app's own address for absolute links: TARE_PUBLIC_URL
// when set, else the request's host (and the proxy's when trusted).
func (s *Server) baseURL(r *http.Request) string {
	if s.PublicURL != "" {
		return strings.TrimRight(s.PublicURL, "/")
	}
	scheme, host := "http", r.Host
	if r.TLS != nil {
		scheme = "https"
	}
	if s.Accounts != nil && s.Accounts.TrustProxy {
		first := func(v string) string { return strings.TrimSpace(strings.Split(v, ",")[0]) }
		if p := first(r.Header.Get("X-Forwarded-Proto")); p == "https" || p == "http" {
			scheme = p
		}
		if h := first(r.Header.Get("X-Forwarded-Host")); h != "" {
			host = h
		}
	}
	return scheme + "://" + host
}

// printed is an address as the card prints it: no scheme.
func printed(u string) string {
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	return strings.TrimRight(u, "/")
}

func sizeParam(r *http.Request) (sharecard.Size, bool) {
	switch v := r.URL.Query().Get("size"); v {
	case "", "wide":
		return sharecard.Wide, true
	case "square":
		return sharecard.Square, true
	}
	return "", false
}

// privateCache keeps a report's own card out of shared caches.
type privateCache struct{ http.ResponseWriter }

func (p privateCache) WriteHeader(code int) {
	p.Header().Set("Cache-Control", "private, max-age=60")
	p.ResponseWriter.WriteHeader(code)
}

func (p privateCache) Write(b []byte) (int, error) {
	if p.Header().Get("Cache-Control") != "private, max-age=60" {
		p.Header().Set("Cache-Control", "private, max-age=60")
	}
	return p.ResponseWriter.Write(b)
}

// serveCard draws and sends the card; download=1 saves it as a file.
func (s *Server) serveCard(w http.ResponseWriter, r *http.Request, c sharecard.Card, size sharecard.Size, demo bool) {
	cards, err := s.cards()
	if err != nil {
		s.logf("share card: %v", err)
		fail(w, http.StatusInternalServerError, "card", "The share image could not be drawn. Try again.")
		return
	}
	if r.URL.Query().Get("download") == "1" {
		name := "tare-report-" + string(size) + ".png"
		if demo {
			name = "tare-sample-" + string(size) + ".png"
		}
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	}
	cards.Serve(w, r, c, size)
}

func (s *Server) logf(format string, v ...any) {
	if s.Engine != nil && s.Engine.Logf != nil {
		s.Engine.Logf(format, v...)
	}
}

// walletCard is GET /api/wallets/{id}/card.png?size=wide|square: the card
// of a report the caller can open. address=show puts the short address on
// it, for someone who follows the report; code=<share code> prints that
// link (one of this report's live links) in the foot, else the host.
func (s *Server) walletCard(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	size, okSize := sizeParam(r)
	if !okSize {
		fail(w, http.StatusBadRequest, "bad_size", "The size is wide or square.")
		return
	}
	q := r.URL.Query()
	show := wl.Yours && (q.Get("address") == "show" || q.Get("address") == "1")
	base := s.baseURL(r)
	link := printed(base)
	if code := q.Get("code"); code != "" {
		if sh, found, err := s.shareByCode(r.Context(), code); err == nil && found && sh.walletID == wl.ID {
			link = printed(base + "/r/" + code)
		}
	}
	v, ref, err := s.cardFor(r.Context(), wl, show, link)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	if ref != nil {
		fail(w, http.StatusConflict, ref.code, ref.words)
		return
	}
	s.serveCard(privateCache{w}, r, v.card, size, wl.Demo)
}

// liveShare is a share link that still opens its report.
type liveShare struct {
	walletID int64
	showAddr bool
}

// shareCode is the form of a share code (URL-safe base64), so nothing else
// reaches the database.
func shareCode(c string) bool {
	if len(c) < 8 || len(c) > 64 {
		return false
	}
	for _, r := range c {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// SampleShareCode is the sample wallet's standing share link (/r/sample-wallet).
const SampleShareCode = "sample-wallet"

// shareByCode finds a link that was not taken back and has not ended.
func (s *Server) shareByCode(ctx context.Context, code string) (liveShare, bool, error) {
	if !shareCode(code) {
		return liveShare{}, false, nil
	}
	var sh liveShare
	if code == SampleShareCode {
		err := s.DB.QueryRow(ctx, `select id from wallets where demo order by id desc limit 1`).Scan(&sh.walletID)
		if errors.Is(err, pgx.ErrNoRows) {
			return liveShare{}, false, nil
		}
		return sh, err == nil, err
	}
	err := s.DB.QueryRow(ctx, `select wallet_id, show_address from shares where token_hash = $1 and revoked_at is null
		and (expires_at is null or expires_at > now())`, accounts.ShareHash(code)).Scan(&sh.walletID, &sh.showAddr)
	if errors.Is(err, pgx.ErrNoRows) {
		return liveShare{}, false, nil
	}
	return sh, err == nil, err
}

// sharedReport is the report behind a share link, or a 404 already sent.
func (s *Server) sharedReport(w http.ResponseWriter, r *http.Request, page bool) (Wallet, liveShare, bool) {
	sh, found, err := s.shareByCode(r.Context(), r.PathValue("code"))
	if err != nil {
		s.dbFail(w, err)
		return Wallet{}, sh, false
	}
	if found {
		wl, err := s.walletByID(r.Context(), accounts.Who{}, sh.walletID)
		if err == nil {
			return wl, sh, true
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			s.dbFail(w, err)
			return Wallet{}, sh, false
		}
	}
	if page {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNotFound)
		_ = goneTpl.Execute(w, nil)
		return Wallet{}, sh, false
	}
	fail(w, http.StatusNotFound, "not_found", "This link was turned off or has ended.")
	return Wallet{}, sh, false
}

// shareCard is GET /r/{code}/card.png?size=wide|square: the card a share
// link shows, the link preview's image.
func (s *Server) shareCard(w http.ResponseWriter, r *http.Request) {
	size, okSize := sizeParam(r)
	if !okSize {
		fail(w, http.StatusBadRequest, "bad_size", "The size is wide or square.")
		return
	}
	wl, sh, good := s.sharedReport(w, r, false)
	if !good {
		return
	}
	v, ref, err := s.cardFor(r.Context(), wl, sh.showAddr, printed(s.baseURL(r)+"/r/"+r.PathValue("code")))
	if err != nil {
		s.dbFail(w, err)
		return
	}
	if ref != nil {
		fail(w, http.StatusConflict, ref.code, ref.words)
		return
	}
	s.serveCard(w, r, v.card, size, wl.Demo)
}

// sharePage is GET /r/{code}: a small page with the link preview's tags
// (Open Graph and Twitter, the wide card as the image) that sends the
// browser on to the report, read only, through the share link
// (/r/<report>?share=<code>#/costs, which the web app opens as a shared
// report). An address that already carries ?share= is the web app's own.
func (s *Server) sharePage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("share") {
		if s.Static != nil {
			s.Static.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
		return
	}
	wl, sh, good := s.sharedReport(w, r, true)
	if !good {
		return
	}
	code := r.PathValue("code")
	page := s.baseURL(r) + "/r/" + code
	v, ref, err := s.cardFor(r.Context(), wl, sh.showAddr, printed(page))
	if err != nil {
		s.dbFail(w, err)
		return
	}
	meta := sharecard.Meta{SiteName: "Tare", PageURL: page,
		Title:       "What this wallet's Solana trades cost",
		Description: "A wallet's trades checked against other people's trades in the same pools at the same moment. Data by CoinGecko API."}
	if ref == nil {
		meta.Title, meta.Description = v.title, v.desc
		meta.ImageURL, meta.ImageAlt = page+"/card.png", v.card.Alt
	}
	open := "/r/" + url.PathEscape(code) + "?share=" + url.QueryEscape(code) + "#/costs"
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_ = pageTpl.Execute(w, map[string]any{"Title": meta.Title, "Tags": template.HTML(meta.Tags()), "Open": open,
		"Refresh": "0; url=" + open})
}

var pageTpl = template.Must(template.New("share").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{.Title}}</title>
{{.Tags}}<meta http-equiv="refresh" content="{{.Refresh}}">
</head>
<body>
<p><a href="{{.Open}}">Open this wallet's report</a></p>
<script>location.replace({{.Open}})</script>
</body>
</html>
`))

var goneTpl = template.Must(template.New("gone").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>This link has ended</title>
</head>
<body>
<p>This link was turned off or has ended. <a href="/">Check a wallet on Tare</a></p>
</body>
</html>
`))

// shareEnds is when a link made now stops opening its report.
func shareEnds() time.Time { return time.Now().Add(ShareLinkDays * 24 * time.Hour).UTC() }
