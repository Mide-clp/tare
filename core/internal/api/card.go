package api

import (
	"context"
	"errors"
	"fmt"
	"github.com/mide-clp/tare/internal/review"
	"html/template"
	"math"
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

// The share card shows a report's full cost as an image.
// Wide is 1200 x 630 (posts and link previews). Square is 1080 x 1080.
// The platform's sharecard draws it in Tare's paper theme.
// Other people read the card, so it says "this wallet", never "you".
// Only a finished report with a full cost of at least CardFloorSOL gets a card.

// CardFloorSOL is the smallest full cost worth a card.
const CardFloorSOL = 0.001

// cardPctLeadSOL: under this full cost the percent leads and SOL comes second.
const cardPctLeadSOL = 0.1

// ShareLinkDays is how long a share link opens its report.
const ShareLinkDays = 30

// dataCredit is the credit for the market data Tare shows: all of it comes
// from CoinGecko's on-chain endpoints, credited in the provider's words.
const dataCredit = sharecard.CreditGeckoTerminal

// The card's fixed words.
const (
	cardPromise = "Where Solana trading makes and loses money, and what it costs."
	cardSource  = dataCredit
)

// The parts' names on a card, in "this wallet" words, in the cost
// card's order; Tone is the theme's colour for each (themes/tare).
var cardParts = []struct {
	key, name string
	tone      int
}{
	{"impact", "Price impact", 1},
	{"timing", "Delay", 2},
	{"joined", "Not sure which", 3},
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

// cardFor works out a report's card, or why it has none. showAddr puts the
// wallet's short address on it (the owner's choice); link is what the foot
// prints (the share link without its scheme, or the host).
func (s *Server) cardFor(ctx context.Context, r *http.Request, wl Wallet, showAddr bool, link string) (cardView, *refusal, error) {
	switch wl.Status {
	case "ready":
	case "queued", "reading", "pricing":
		return cardView{}, &refusal{"reading", "This report is still being read. The card can be made once every trade is checked."}, nil
	default:
		return cardView{}, &refusal{"not_ready", "This report did not finish reading, so it has no card. Read the wallet again first."}, nil
	}
	if wl.SwapsUnchecked > 0 {
		return cardView{}, &refusal{"not_checked", fmt.Sprintf("%s in this report %s still to check, so a card would show only part of the picture. The card can be made once every trade is checked.",
			plural(wl.SwapsUnchecked, "trade"), isAre(wl.SwapsUnchecked))}, nil
	}
	if wl.SwapsWaiting > 0 {
		return cardView{}, &refusal{"not_checked", fmt.Sprintf("Tare is still checking %s in this report, so a card would show only part of the picture. The card can be made once every trade is checked.",
			plural(wl.SwapsWaiting, "trade"))}, nil
	}
	// The card carries the period's one result, the same headline as
	// Review, Profit and loss and Overview: sold plus still held, at today's
	// prices (figures). Under it, as a part, what the buys it has since sold
	// made or lost, the split whose two numbers make that part, and where it
	// went. Its subject is always this wallet, and it never carries an address.
	// The dates are the period asked for (from, to), else the whole report.
	crg := rangeOf(r, wl)
	v, err := s.reviewOf(ctx, wl, crg, r.URL.Query().Get("from") != "", time.UTC)
	if err != nil {
		return cardView{}, nil, err
	}
	figs := s.figuresOf(ctx, wl, crg)
	if figs == nil {
		return cardView{}, nil, fmt.Errorf("card: no figures for report %d", wl.ID)
	}
	t := v.b.Sum()
	if t.Closed == 0 {
		return cardView{}, &refusal{"nothing_sold", "This wallet has not sold any of its buys yet, so there is nothing made or lost to put on a card."}, nil
	}
	who := "This wallet"
	when := windowWords(crg.From, crg.To)
	dates := "from " + dayMonth(crg.From) + " to " + dayMonth(crg.To)
	headDates := dates + ","
	if crg.From.UTC().Year() != crg.To.UTC().Year() {
		dates = "from " + crg.From.UTC().Format("2 Jan 2006") + " to " + crg.To.UTC().Format("2 Jan 2006")
		// the kicker names both years; the headline stays short enough for the wide card
		headDates = "in these dates,"
	}
	count := plural(figs.Trades, "trade")

	total := figs.Total
	res, cost := t.ResultSOL, t.CostSOL
	before := res + cost
	d := solDecimals(math.Max(math.Abs(total), math.Abs(res)))
	if d < 2 {
		d = 2
	}
	fig := func(x float64) string { return numAt(math.Abs(x), d) }
	signed := func(x float64) string {
		switch {
		case x < 0:
			return "\u2212" + fig(x)
		case x > 0:
			return "+" + fig(x)
		}
		return fig(x)
	}
	verb, trend := "made", "up"
	if total < 0 {
		verb, trend = "lost", "down"
	}
	c := sharecard.Card{Layout: sharecard.Result, Promise: cardPromise, Kicker: joinWords(" · ", who, when, count), Link: link, Source: cardSource,
		Figure: strings.ToUpper(verb[:1]) + verb[1:] + " " + fig(total), Unit: "SOL", Trend: trend,
		Headline: "This wallet " + verb + " " + fig(total) + " SOL " + headDates + " on what it sold and what it still holds at today's prices."}
	part := "Of which, buys it has since sold: " + signed(res) + " SOL. "
	fees := sharecard.Part{Name: "Slippage, fees and tips", Value: fig(cost), Unit: "SOL", Weight: math.Max(cost, 1e-12), Tone: 1}
	switch {
	case res >= 0:
		c.Sub = part + "On them, " + fig(before) + " SOL because the tokens rose in price, less " + fig(cost) + " SOL on slippage, fees and tips."
		c.Parts = []sharecard.Part{{Name: "Sold buys kept", Value: fig(res), Unit: "SOL", Weight: math.Max(res, 1e-12), Ink: true}, fees}
	case before > 0:
		c.Sub = part + "On them, the tokens rose " + fig(before) + " SOL in price, but slippage, fees and tips took " + fig(cost) + " SOL."
		c.Parts = []sharecard.Part{{Name: "Tokens rose in price", Value: fig(before), Unit: "SOL", Weight: before, Ink: true}, fees}
	default:
		c.Sub = part + "On them, " + fig(before) + " SOL because the tokens fell in price, and " + fig(cost) + " SOL on slippage, fees and tips."
		c.Parts = []sharecard.Part{{Name: "Tokens fell in price", Value: fig(before), Unit: "SOL", Weight: math.Max(-before, 1e-12), Ink: true}, fees}
	}
	f := &sharecard.Findings{Title: "Where it went", Empty: "Too few buys to find a pattern yet."}
	for _, x := range review.WhereItWent(v.cuts, 3) {
		tr := "up"
		if x.ResultSOL < 0 {
			tr = "down"
		}
		// the short form: "Buys held under 2 minutes: 14 buys, lost 1.55 SOL"
		f.Items = append(f.Items, sharecard.Finding{Trend: tr, Lead: x.Lead, Text: strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(x.Sentence, x.Lead), ": "), ".")})
	}
	c.Findings = f
	c.SumLine = figs.SumLine()
	c.Alt = "Share card: " + strings.TrimSuffix(c.Headline, ".") + ". " + c.Sub + " " + figs.SumWords() + "."
	title := "This wallet " + verb + " " + fig(total) + " SOL " + dates
	desc := joinWords(". ", c.Kicker, strings.TrimSuffix(c.Sub, "."), figs.SumWords()) + ". See where it went on Tare."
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
func (s *Server) serveCard(w http.ResponseWriter, r *http.Request, c sharecard.Card, size sharecard.Size) {
	cards, err := s.cards()
	if err != nil {
		s.logf("share card: %v", err)
		fail(w, http.StatusInternalServerError, "card", "The share image could not be drawn. Try again.")
		return
	}
	if r.URL.Query().Get("download") == "1" {
		name := "tare-report-" + string(size) + ".png"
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
	v, ref, err := s.cardFor(r.Context(), r, wl, show, link)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	if ref != nil {
		fail(w, http.StatusConflict, ref.code, ref.words)
		return
	}
	s.serveCard(privateCache{w}, r, v.card, size)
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

// shareByCode finds a link that was not taken back and has not ended.
func (s *Server) shareByCode(ctx context.Context, code string) (liveShare, bool, error) {
	if !shareCode(code) {
		return liveShare{}, false, nil
	}
	var sh liveShare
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
	v, ref, err := s.cardFor(r.Context(), r, wl, sh.showAddr, printed(s.baseURL(r)+"/r/"+r.PathValue("code")))
	if err != nil {
		s.dbFail(w, err)
		return
	}
	if ref != nil {
		fail(w, http.StatusConflict, ref.code, ref.words)
		return
	}
	s.serveCard(w, r, v.card, size)
}

// sharePage is GET /r/{code}.
// It serves a small page with the link preview tags (Open Graph and Twitter).
// The wide card is the preview image.
// The page sends the browser to the read-only report: /r/<report>?share=<code>#/review.
// An address that already has ?share= belongs to the web app.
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
	v, ref, err := s.cardFor(r.Context(), r, wl, sh.showAddr, printed(page))
	if err != nil {
		s.dbFail(w, err)
		return
	}
	meta := sharecard.Meta{SiteName: "Tare", PageURL: page,
		Title:       "What this wallet's Solana trades cost",
		Description: "A wallet's trades checked against other people's trades in the same pools at the same moment. " + dataCredit + "."}
	if ref == nil {
		meta.Title, meta.Description = v.title, v.desc
		meta.ImageURL, meta.ImageAlt = page+"/card.png", v.card.Alt
	}
	open := "/r/" + url.PathEscape(code) + "?share=" + url.QueryEscape(code) + "#/review"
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

// dayMonth is "3 Nov", in UTC, as the review prints its dates.
func dayMonth(t time.Time) string { return t.UTC().Format("2 Jan") }
