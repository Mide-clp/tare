// Package api serves the JSON the web reads (the private API contract): the
// shell's status and sources, wallets, the wallet summary, the costs
// and swaps and the CSV exports. Every word it sends is plain;
// third-party addresses never leave the database except as hashes.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/mide-clp/tare/internal/jupiter"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/tare/internal/accounts"
	"github.com/mide-clp/tare/internal/sources"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/controls"
	"github.com/mide-clp/longtail-platform/go/sharecard"

	"github.com/mide-clp/tare/internal/app"
	"github.com/mide-clp/tare/internal/benchmark"
	"github.com/mide-clp/tare/internal/pipeline"
)

// LimitWords is the one line a visitor reads at any limit: never the
// limit, the count or the source behind it.
const LimitWords = "Try again later."

// Info is what the server knows about how it was started.
type Info struct {
	Mode       string // "live"
	PublicMode bool   // the hosted copy: read only
	RPCHost    string // host of the Solana node
	// Keys says which keys are present, yes or no, never their values
	// (nil in tests).
	Keys func() map[string]bool
}

// Server holds what the handlers need.
type Server struct {
	// marking holds the wallets whose held tokens' prices are being refreshed
	marking sync.Map
	// exitsAt holds when each wallet's buys last had their price paths asked for
	exitsAt sync.Map
	// solRetryAt holds when each ready report last had its trades without SOL's price looked at again
	solRetryAt sync.Map
	// infoAt holds when each wallet's token logos were last asked for
	infoAt sync.Map
	DB     *pgxpool.Pool
	// Jupiter is the quote API for Plan a trade's second source; nil: none
	Jupiter *jupiter.Client
	Engine  *pipeline.Engine
	Info    Info
	// Wake is called after a write that queued work (add, refresh).
	Wake func()
	// Static serves the web build for every path outside /api; nil: 404.
	Static http.Handler

	// Accounts knows who is asking and keeps the allowances.
	Accounts *accounts.Service
	// AdminToken is a bearer token for the admin routes from scripts, read
	// before each use ("" means no token opens them).
	AdminToken func() string

	// Cards draws share cards (nil: a renderer that keeps them in memory).
	Cards *sharecard.Renderer
	// PublicURL is the app's own address for absolute links
	// (TARE_PUBLIC_URL, "https://tare.example"); "": the request's host.
	PublicURL string
	// Ceiling reports that a source's daily call ceiling is used up (nil: none). Answers that need a fresh call
	// then wait for 00:00 UTC with the neutral limit line; nothing says which source or how many calls.
	Ceiling func() bool
	// ReadsFull reports that wallet reads have used their share of today (nil: Ceiling decides). New wallets then
	// wait for 00:00 UTC, while plans and token checks go on from the part kept for them.
	ReadsFull func() bool
	// CallsCap is one wallet's CoinGecko calls a day (0: no cap).
	CallsCap int
}

// readsFull reports whether a new wallet could not be read today.
func (s *Server) readsFull() bool {
	if s.ReadsFull != nil {
		return s.ReadsFull()
	}
	return s.Ceiling != nil && s.Ceiling()
}

// ceilingWait answers 429 with the limit line and the time to 00:00 UTC when err came from a used-up ceiling.
func (s *Server) ceilingWait(w http.ResponseWriter, err error) bool {
	if err == nil || !(errors.Is(err, sources.ErrCeiling) || (s.Ceiling != nil && s.Ceiling())) {
		return false
	}
	// why "busy": Tare as a whole has read all it may today, not this person's own allowance.
	send(w, http.StatusTooManyRequests, map[string]any{"error": LimitWords, "code": "rate_limited", "why": "busy",
		"retry_after_s": int(sources.UntilReset(time.Now()).Seconds()) + 1})
	return true
}

// Handler is the whole HTTP surface.
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", s.healthz)
	m.HandleFunc("GET /api/status", s.status)
	m.HandleFunc("GET /api/sources", s.sources)
	m.HandleFunc("GET /api/guide/live", s.guideLive)
	m.HandleFunc("POST /api/auth/nonce", s.nonce)
	m.HandleFunc("POST /api/auth/verify", s.verify)
	m.HandleFunc("DELETE /api/auth", s.signOut)
	m.HandleFunc("GET /api/me", s.me)
	m.HandleFunc("DELETE /api/me", s.deleteMe)
	m.HandleFunc("GET /api/me/shares", s.myShares)
	m.HandleFunc("DELETE /api/me/shares/{share_id}", s.turnOffShare)
	m.HandleFunc("PUT /api/me/period", s.periodSet)
	m.HandleFunc("GET /api/admin/usage", s.admin(s.adminUsage))
	m.HandleFunc("GET /api/admin/service", s.admin(s.adminService))
	m.HandleFunc("POST /api/admin/stop", s.admin(s.adminStop(true)))
	m.HandleFunc("POST /api/admin/resume", s.admin(s.adminStop(false)))
	m.HandleFunc("POST /api/admin/block", s.admin(s.adminBlock))
	m.HandleFunc("POST /api/admin/wallets/{id}/sol-price", s.admin(s.adminSOLPrice))

	m.HandleFunc("POST /api/plan/estimate", s.planEstimate)
	m.HandleFunc("GET /api/plan/jupiter", s.planRoute)
	m.HandleFunc("GET /api/token-check/{mint}", s.tokenCheck)
	m.HandleFunc("GET /api/wallets", s.listWallets)
	m.HandleFunc("POST /api/wallets", s.addWallet)
	m.HandleFunc("GET /api/wallets/{id}", s.getWallet)
	m.HandleFunc("DELETE /api/wallets/{id}", s.removeWallet)
	m.HandleFunc("POST /api/wallets/{id}/reach", s.reachWallet)
	m.HandleFunc("GET /api/address/{address}/kind", s.addressKindOf)
	m.HandleFunc("PUT /api/wallets/{id}/label", s.labelWallet)
	m.HandleFunc("PUT /api/wallets/{id}/saved", s.saveWallet)
	m.HandleFunc("PUT /api/wallets/{id}/privacy", s.privacy)
	m.HandleFunc("POST /api/wallets/{id}/share", s.share)
	m.HandleFunc("DELETE /api/wallets/{id}/share/{token}", s.unshare)
	m.HandleFunc("POST /api/wallets/{id}/refresh", s.refreshWallet)
	m.HandleFunc("GET /api/wallets/{id}/swaps/{sig}", s.swapDetail)
	m.HandleFunc("GET /api/wallets/{id}/summary", s.summary)
	m.HandleFunc("GET /api/wallets/{id}/pnl", s.walletPnL)
	m.HandleFunc("GET /api/wallets/{id}/export.csv", s.txsCSV)
	m.HandleFunc("GET /api/wallets/{id}/costs", s.costs)
	m.HandleFunc("GET /api/wallets/{id}/plan-pick", s.planPick)
	m.HandleFunc("GET /api/wallets/{id}/failed", s.failedTxs)
	m.HandleFunc("GET /api/wallets/{id}/swaps", s.swaps)
	m.HandleFunc("GET /api/wallets/{id}/costs.csv", s.costsCSV)
	m.HandleFunc("GET /api/wallets/{id}/tokens/{mint}", s.tokenView)
	m.HandleFunc("GET /api/wallets/{id}/cross-check", s.crossCheck)
	m.HandleFunc("GET /api/wallets/{id}/pnl-check", s.pnlCheck)
	m.HandleFunc("GET /api/wallets/{id}/trips", s.trips)
	m.HandleFunc("GET /api/wallets/{id}/moves", s.moves)
	m.HandleFunc("POST /api/wallets/{id}/moves/{sig}/known", s.markMove)
	m.HandleFunc("GET /api/wallets/{id}/card.png", s.walletCard)
	m.HandleFunc("GET /api/wallets/{id}/exits", s.exitsList)
	m.HandleFunc("GET /api/wallets/{id}/exits/{mint}", s.exitsOne)
	m.HandleFunc("PUT /api/wallets/{id}/exits/{mint}", s.exitsPut)
	m.HandleFunc("GET /api/wallets/{id}/limits", s.limitsGet)
	m.HandleFunc("PUT /api/wallets/{id}/limits", s.limitsPut)
	m.HandleFunc("GET /api/wallets/{id}/ready", s.ready)
	m.HandleFunc("GET /r/{code}", s.sharePage)
	m.HandleFunc("GET /r/{code}/card.png", s.shareCard)
	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		fail(w, http.StatusNotFound, "not_found", "There is nothing at this address.")
	})
	if s.Static != nil {
		m.Handle("/", s.Static)
	}
	return s.guard(m)
}

// guard refuses writes from another site (the Origin must be this server)
// and every write in public mode.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if s.Accounts != nil && strings.HasPrefix(r.URL.Path, "/api/") {
			r = r.WithContext(context.WithValue(r.Context(), whoKey{}, s.Accounts.Identify(w, r)))
		}
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		// the hosted read-only copy refuses every change; Plan a trade's
		// estimate is a POST that only reads, so it stays open
		if s.Info.PublicMode && !readOnlyPost(r) {
			fail(w, http.StatusForbidden, "public_mode", "Nothing can be changed here.")
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			if err != nil || u.Host != r.Host {
				fail(w, http.StatusForbidden, "origin", "Changes must come from this app's own page.")
				return
			}
		}
		if ct := r.Header.Get("Content-Type"); r.ContentLength > 0 && !strings.HasPrefix(ct, "application/json") {
			fail(w, http.StatusUnsupportedMediaType, "json_only", "Send JSON.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// --- helpers

func send(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func ok(w http.ResponseWriter, v any) { send(w, http.StatusOK, v) }

func fail(w http.ResponseWriter, code int, c, words string) {
	send(w, code, map[string]any{"error": words, "code": c})
}

func (s *Server) dbFail(w http.ResponseWriter, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusNotFound, "not_found", "There is no such wallet or swap.")
		return
	}
	if s.Engine != nil && s.Engine.Logf != nil {
		s.Engine.Logf("api: %v", err)
	}
	fail(w, http.StatusInternalServerError, "database", "Tare is not answering right now. Try again in a minute.")
}

func intParam(r *http.Request, name string, def, lo, hi int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil {
		return def
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func parseTime(s string, end bool) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC(), true
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		if end {
			t = t.Add(24*time.Hour - time.Nanosecond)
		}
		return t, true
	}
	return time.Time{}, false
}

// Range is the window a wallet read covers.
type Range struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// rangeOf takes the wallet's window, narrowed by from, to or day.
func rangeOf(r *http.Request, w Wallet) Range {
	var rg Range
	if w.WindowFrom != nil {
		rg.From = *w.WindowFrom
	}
	if w.WindowTo != nil {
		rg.To = *w.WindowTo
	} else {
		rg.To = time.Now().UTC()
	}
	q := r.URL.Query()
	// all=1: the wallet's whole stored history (a token's page), up to the
	// report's last read; the page prints it from the first trade on
	if q.Get("all") == "1" {
		rg.From = time.Unix(0, 0).UTC()
	}
	// period=7d|1m|3m|6m|1y: the page's period (web/src/lib/period.ts),
	// its days back from the report's last read, from the report's start
	// when that is later; so the API and the page give one figure
	if from, ok := periodFrom(q.Get("period"), rg.To); ok && from.After(rg.From) {
		rg.From = from
	}
	if d, ok := parseTime(q.Get("day"), false); ok {
		return Range{From: d, To: d.Add(24*time.Hour - time.Nanosecond)}
	}
	if t, ok := parseTime(q.Get("from"), false); ok {
		rg.From = t
	}
	if t, ok := parseTime(q.Get("to"), true); ok {
		rg.To = t
	}
	return rg
}

// periodFrom is the start of a period of the page that ends at to.
func periodFrom(p string, to time.Time) (time.Time, bool) {
	days, ok := PeriodDays[p]
	if !ok {
		return time.Time{}, false
	}
	return to.Add(-time.Duration(days) * 24 * time.Hour), true
}

// shownRange is the range that a page prints.
// It starts at the wallet's first trade in the range, if that is later than the range's start.
// Thus all pages show the same first day.
// A range from the request (from, day) prints as requested.
func (s *Server) shownRange(ctx context.Context, r *http.Request, wl Wallet, rg Range) Range {
	q := r.URL.Query()
	if _, isPeriod := PeriodDays[q.Get("period")]; isPeriod || q.Get("from") != "" || q.Get("day") != "" {
		return rg
	}
	var first *time.Time
	if err := s.DB.QueryRow(ctx, `select min(block_time) from swaps where wallet_id = $1 and block_time between $2 and $3`, wl.ID, rg.From, rg.To).Scan(&first); err != nil || first == nil {
		return rg
	}
	if first.After(rg.From) {
		rg.From = first.UTC()
	}
	return rg
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.DB.Ping(ctx); err != nil {
		fail(w, http.StatusServiceUnavailable, "database", "Tare is not answering right now.")
		return
	}
	ok(w, map[string]any{"ok": true, "app": app.DisplayName, "version": app.Version})
}

// --- shell

type cgStatus struct {
	Plan         *string `json:"plan"`
	CallsToday   int     `json:"calls_today"`
	CreditsToday int     `json:"credits_today"`
	MonthlyLimit *int64  `json:"monthly_limit"`
	Used         *int64  `json:"used"`
	Remaining    *int64  `json:"remaining"`
	Analyst      bool    `json:"analyst"`
}

// statusObj is what any user may see about the service.
func (s *Server) statusObj(ctx context.Context, who accounts.Who) map[string]any {
	var lastRead *time.Time
	_ = s.DB.QueryRow(ctx, `select max(finished_at) from reader_runs where error is null`).Scan(&lastRead)
	return map[string]any{
		"keys": s.keys(), "stopped": controls.Killed(ctx, s.DB), "signed_in": who.SignedIn(),
		"public_mode":    s.Info.PublicMode,
		"can_add_wallet": !s.Info.PublicMode,
		"last_read":      lastRead,
	}
}

func (s *Server) keys() map[string]bool {
	if s.Info.Keys == nil {
		return map[string]bool{"coingecko": true, "solana_rpc": true}
	}
	return s.Info.Keys()
}

// adminService gives the service's own figures, for the admin only:
// GET /api/admin/service.
func (s *Server) adminService(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var c cgStatus
	_ = s.DB.QueryRow(ctx, `select coalesce(sum(calls), 0) from source_calls where day = current_date and source = 'coingecko'`).Scan(&c.CallsToday)
	c.CreditsToday = c.CallsToday // one credit a call on the Pro API
	_ = s.DB.QueryRow(ctx, `select plan, monthly_limit, used, remaining from cg_usage order by read_at desc limit 1`).
		Scan(&c.Plan, &c.MonthlyLimit, &c.Used, &c.Remaining)
	c.Analyst = s.Engine == nil || s.Engine.CG == nil || !s.Engine.CG.NoAnalyst()
	var rpcErrs, rpcCalls int
	_ = s.DB.QueryRow(ctx, `select coalesce(sum(errors), 0), coalesce(sum(calls), 0) from source_calls
		where source = 'rpc' and last_at > now() - interval '10 minutes'`).Scan(&rpcErrs, &rpcCalls)
	sources := []sourceUse{}
	for _, k := range []string{"coingecko", "rpc"} {
		u, err := s.sourceUse(ctx, k)
		if err != nil {
			s.dbFail(w, err)
			return
		}
		if k == "rpc" {
			u.Host = s.Info.RPCHost
		}
		sources = append(sources, u)
	}
	snaps := []map[string]any{}
	if rows, err := s.DB.Query(ctx, `select hash, url, fetched_at, source from snapshots order by fetched_at desc limit 50`); err == nil {
		for rows.Next() {
			var h, u, src string
			var at time.Time
			if rows.Scan(&h, &u, &at, &src) == nil {
				snaps = append(snaps, map[string]any{"hash": h, "url": u, "fetched_at": at, "source": src})
			}
		}
		rows.Close()
	}
	ok(w, map[string]any{"mode": s.Info.Mode, "cg": c, "rpc_ok": rpcCalls == 0 || rpcErrs < rpcCalls, "rpc_host": s.Info.RPCHost,
		"version": app.Version, "stopped": controls.Killed(ctx, s.DB), "sources": sources, "snapshots": snaps})
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	ok(w, s.statusObj(r.Context(), whoOf(r)))
}

type endpointUse struct {
	Path   string     `json:"path"`
	Calls  int        `json:"calls"`
	Last   *time.Time `json:"last"`
	Errors int        `json:"errors"`
}

type sourceUse struct {
	Name         string        `json:"name"`
	Kind         string        `json:"kind"`
	Provides     string        `json:"provides"`
	Host         string        `json:"host,omitempty"`
	LastRead     *time.Time    `json:"last_read"`
	CallsToday   int           `json:"calls_today"`
	CreditsToday *int          `json:"credits_today,omitempty"`
	ErrorsToday  int           `json:"errors_today"`
	LastError    *string       `json:"last_error"`
	OK           bool          `json:"ok"`
	Endpoints    []endpointUse `json:"endpoints"`
}

func (s *Server) sourceUse(ctx context.Context, kind string) (sourceUse, error) {
	u := sourceUse{Kind: kind, Endpoints: []endpointUse{}}
	rows, err := s.DB.Query(ctx, `select endpoint, sum(calls)::int, max(last_at), sum(errors)::int,
		sum(calls) filter (where day = current_date), sum(errors) filter (where day = current_date)
		from source_calls where source = $1 group by endpoint order by endpoint`, kind)
	if err != nil {
		return u, err
	}
	defer rows.Close()
	for rows.Next() {
		var e endpointUse
		var today, errsToday *int64
		if err := rows.Scan(&e.Path, &e.Calls, &e.Last, &e.Errors, &today, &errsToday); err != nil {
			return u, err
		}
		if today != nil {
			u.CallsToday += int(*today)
		}
		if errsToday != nil {
			u.ErrorsToday += int(*errsToday)
		}
		if e.Last != nil && (u.LastRead == nil || e.Last.After(*u.LastRead)) {
			u.LastRead = e.Last
		}
		u.Endpoints = append(u.Endpoints, e)
	}
	_ = s.DB.QueryRow(ctx, `select last_error from source_calls where source = $1 and last_error is not null order by last_at desc limit 1`, kind).Scan(&u.LastError)
	u.OK = u.CallsToday == 0 || u.ErrorsToday < u.CallsToday
	return u, rows.Err()
}

// userSource is one data source as a user sees it.
type userSource struct {
	Name     string     `json:"name"`
	Kind     string     `json:"kind"`
	Provides string     `json:"provides"`
	LastRead *time.Time `json:"last_read"`
	OK       bool       `json:"ok"`
}

// sources is GET /api/sources: where the data comes from, in a user's terms.
// Call counts, credits, endpoints and hosts are for the admin only (admin/service).
func (s *Server) sources(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cgu, err := s.sourceUse(ctx, "coingecko")
	if err != nil {
		s.dbFail(w, err)
		return
	}
	rpc, err := s.sourceUse(ctx, "rpc")
	if err != nil {
		s.dbFail(w, err)
		return
	}
	ok(w, map[string]any{
		"sources": []userSource{
			{Name: "CoinGecko API", Kind: "coingecko", LastRead: cgu.LastRead, OK: cgu.OK,
				Provides: "Prices from CoinGecko: by the minute for recent trades, by the hour for older ones. Every trade in the pools you traded in, and each token's pools, from GeckoTerminal."},
			{Name: "Solana", Kind: "rpc", LastRead: rpc.LastRead, OK: rpc.OK,
				Provides: "Your wallet's own record: what you traded, on which exchange, and every fee and tip."},
		},
		"cross_check": map[string]any{"status": "per_report", "reason": "Each report compares its swaps with GeckoTerminal's own list of the wallet's trades."},
		"pnl_check":   map[string]any{"status": "per_report", "reason": "Each live report compares what it made on what it sold with CoinGecko's, token by token."},
	})
}

// guideLive is GET /api/guide/live?wallet=<id>: the figures the Guide
// shows, from one report the caller may read.
func (s *Server) guideLive(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r.SetPathValue("id", r.URL.Query().Get("wallet"))
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	var swaps, priced, left, gradeA int
	_ = s.DB.QueryRow(ctx, `select count(*), count(*) filter (where s.status = 'priced'), count(*) filter (where s.status = 'left_out'),
		count(*) filter (where b.grade = 'A') from swaps s left join benchmarks b on b.swap_id = s.id where s.wallet_id = $1 and coalesce(s.left_out_reason, '') <> 'early'`, wl.ID).
		Scan(&swaps, &priced, &left, &gradeA)
	var share any
	if priced > 0 {
		share = float64(gradeA) / float64(priced)
	}
	st := s.statusObj(ctx, whoOf(r))
	rg := rangeOf(r, wl)
	rows, err := s.swapRows(ctx, `where s.wallet_id = $1 and s.block_time between $2 and $3 order by s.block_time, s.id`, wl.ID, rg.From, rg.To)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	ft, err := s.fullTotals(ctx, wl.ID, rows, rg.From, rg.To, true)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	fullCost := ft.CostSOL
	var trade, next any
	if x, found := tracedTrade(rows); found {
		trade = map[string]any{"signature": x.Signature, "mint": x.Mint, "symbol": x.Symbol, "side": x.Side, "size_sol": *x.SizeSOL,
			"at": x.At, "cost_bps": x.CostBps, "impact_bps": x.ImpactBps, "timing_bps": x.TimingBps, "fees_bps": x.FeesBps, "grade": x.Grade}
		// the Guide's own estimate: not counted against the visitor's plans
		if c, split, err := s.planCost(ctx, x.Mint, benchmark.Side(x.Side), *x.SizeSOL); err == nil {
			next = map[string]any{"mint": x.Mint, "side": x.Side, "size_sol": *x.SizeSOL, "cost_sol": c, "split_cost_sol": split, "split_trades": 3}
		}
	}
	ok(w, map[string]any{
		"trade": trade, "cost_sol": fullCost, "next": next,
		"wallet": wl.Token, "label": wl.Label, "swaps": swaps, "swaps_priced": priced, "swaps_left_out": left, "share_grade_a": share,
		"txs_read": wl.TxsRead, "window_from": wl.WindowFrom, "window_to": wl.WindowTo,
		"stopped": st["stopped"],
	})
}

// tracedTrade is the swap the Guide follows: priced, sized, with impact and
// timing apart; it prefers all three parts costs, grade A, a sell, then the
// largest.
func tracedTrade(rows []SwapRow) (SwapRow, bool) {
	var best SwapRow
	var bestKey [4]float64
	found := false
	for _, x := range rows {
		if !x.priced() || x.SizeSOL == nil || x.Joined || x.CostBps == nil {
			continue
		}
		b := func(v bool) float64 {
			if v {
				return 1
			}
			return 0
		}
		k := [4]float64{b(f0(x.ImpactBps) > 0 && f0(x.TimingBps) > 0 && f0(x.FeesBps) > 0), b(x.Grade != nil && *x.Grade == "A"), b(x.Side == "sell"), *x.SizeSOL}
		better := !found
		for i := 0; i < len(k) && !better; i++ {
			if k[i] != bestKey[i] {
				better = k[i] > bestKey[i]
				break
			}
		}
		if better {
			best, bestKey, found = x, k, true
		}
	}
	return best, found
}

// mkt is the connection for a wallet's market data (pool trades, candles,
// pools, SOL prices).
func (s *Server) mkt(Wallet) *pgxpool.Pool { return s.DB }

// readOnlyPost is a POST that changes nothing: Plan a trade's estimate.
func readOnlyPost(r *http.Request) bool {
	return r.Method == http.MethodPost && r.URL.Path == "/api/plan/estimate"
}
