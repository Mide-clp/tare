package api

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/tare/internal/accounts"
	"github.com/mide-clp/tare/internal/ledger"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/sources"
)

// Wallet is the report object of the contract. Its "id" is the report's
// unguessable token; the numeric id never leaves the server.
type Wallet struct {
	ID            int64   `json:"-"`
	Token         string  `json:"id"`
	Address       string  `json:"address"`
	Label         *string `json:"label"`
	Public        bool    `json:"public"`
	Private       bool    `json:"private"`
	Yours         bool    `json:"yours"`            // the caller checked it (it is in their list)
	Saved         bool    `json:"saved"`            // the signed-in caller chose to keep it in their account
	CanPrivate    bool    `json:"can_make_private"` // the caller proved it holds this address
	Status        string  `json:"status"`
	StatusNote    *string `json:"status_note"`
	QueuePosition *int    `json:"queue_position"` // reports ahead of this one, while waiting
	TxsRead       int     `json:"txs_read"`
	TxsTotal      int     `json:"txs_total"`
	SwapsFound    int     `json:"swaps_found"`
	SwapsPriced   int     `json:"swaps_priced"`
	// SwapsUnchecked were not priced because the report used its CoinGecko
	// calls (a visitor's allowance); SwapsTooSmall were under 0.01 SOL.
	SwapsUnchecked int `json:"swaps_unchecked"`
	SwapsTooSmall  int `json:"swaps_too_small"`
	// SwapsWaiting are trades read but not checked yet. ResumeAt is set on a
	// report that stopped at a day's limit: the waiting trades are checked
	// from then on, by itself.
	SwapsWaiting int `json:"swaps_waiting"`
	// Repricing is how many of SwapsWaiting are trades priced again, once
	// SOL's price for their time came in
	Repricing  int        `json:"repricing,omitempty"`
	ResumeAt   *time.Time `json:"resume_at"`
	MaxTxs     int        `json:"max_txs"`
	WindowFrom *time.Time `json:"window_from"`
	WindowTo   *time.Time `json:"window_to"`
	// WantFrom is the start of the longest period asked for; the report's own
	// start (WindowFrom) is later when the wallet's stored history is shorter.
	WantFrom *time.Time `json:"want_from"`
	// Extending: older history is being read for a longer period; the report
	// shows what is read so far. ReadBackTo is how far back that goes.
	Extending bool `json:"extending"`
	// ReadBackTo is how far back the stored transactions go; while the
	// wallet is read, ReadTo is the date the read goes back to and EtaS
	// about how many seconds it has left.
	ReadBackTo *time.Time `json:"read_back_to"`
	ReadTo     *time.Time `json:"read_to"`
	EtaS       *int       `json:"eta_s"`
	queued     int
	listing    bool
	fetchRate  *float64
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`

	// BuyPrices is the progress of the prices after each buy (What exit would have suited you).
	// It counts the buys whose 24 hours have passed and the priced buys.
	// It says if pricing continues now.
	BuyPrices pipeline.ExitProgress `json:"buy_prices"`
	// PausedWhy is why a report with ResumeAt stopped for the day: "wallet"
	// (its own share of the day's calls, CallsCap) or "day" (the day's calls
	// for every report); PausedCalls is the CoinGecko calls it had made that day.
	PausedWhy   *string `json:"paused_why"`
	PausedCalls *int    `json:"paused_calls"`
	CallsCap    int     `json:"calls_cap"`

	// Hidden is set on a report opened by a share link made without the
	// address: the address is blanked and the page says "Shared report".
	Hidden bool `json:"address_hidden,omitempty"`

	privateOwner *int64
	// viewer is whose own settings on this wallet the request reads and writes
	// (limits, exit plans, moves marked as known): "user:<id>", "visitor:<hash>", or "".
	viewer string
}

// walletSQL selects reports with the caller's view: $1 user id (0 when
// none), $2 visitor hash ("" when none).
const walletSQL = `select w.id, coalesce(w.token, ''), w.address,
	coalesce((select f.label from follows f where f.wallet_id = w.id and ((f.user_id = $1 and $1 <> 0) or (f.visitor_hash = $2 and $2 <> '')) limit 1),
	         case when w.public then w.label end),
	w.public, w.private_owner is not null, w.private_owner,
	exists (select 1 from follows f where f.wallet_id = w.id and ((f.user_id = $1 and $1 <> 0) or (f.visitor_hash = $2 and $2 <> ''))),
	exists (select 1 from follows f where f.wallet_id = w.id and f.user_id = $1 and $1 <> 0 and f.saved),
	exists (select 1 from user_addresses ua where ua.user_id = $1 and ua.address = w.address),
	w.status, w.status_note,
	case when w.status in ('queued','reading','pricing') then
	  (select count(*) from wallets o where o.status in ('queued','reading','pricing') and (o.updated_at, o.id) < (w.updated_at, w.id))::int end,
	w.txs_read, w.txs_total, w.swaps_found,
	(select count(*) from swaps s where s.wallet_id = w.id and s.status = 'priced')::int,
	(select count(*) from swaps s where s.wallet_id = w.id and s.left_out_reason = 'call_budget')::int,
	(select count(*) from swaps s where s.wallet_id = w.id and s.left_out_reason = 'too_small')::int,
	(select count(*) from swaps s where s.wallet_id = w.id and s.status = 'pending')::int,
	(select count(*) from swaps s where s.wallet_id = w.id and s.status = 'pending' and s.repricing)::int, w.resume_at, w.max_txs,
	w.window_from, w.window_to, w.want_from, w.extending,
	(select min(t.block_time) from txs t where t.wallet_id = w.id
		and not exists (select 1 from token_sigs k where k.wallet_id = t.wallet_id and k.signature = t.signature)),
	case when w.status in ('queued', 'reading') then coalesce(w.list_stop, w.want_from, w.window_from) end,
	(select count(*) from sig_queue q where q.wallet_id = w.id)::int, w.list_before is not null,
	(select r.items::float8 * 1000 / nullif(r.ms, 0) from read_steps r where r.wallet_id = w.id and r.step = 'fetch'),
	w.created_at, w.updated_at, bp.total, bp.done, w.paused_why, w.paused_calls
	from wallets w
	left join lateral (select count(*)::int total, count(*) filter (where x.swap_id is not null and (x.status <> 'ok' or x.step_s < 3600
		or x.head_at is not null or s.block_time <= now() - interval '175 days'))::int done
		from swaps s left join exit_paths x on x.swap_id = s.id
		where s.wallet_id = w.id and s.side = 'buy' and s.quote_mint = 'So11111111111111111111111111111111111111112'
		and s.block_time + interval '24 hours' < now() and coalesce(s.left_out_reason, '') <> 'early') bp on true `

type scanner interface{ Scan(...any) error }

func scanWallet(r scanner) (Wallet, error) {
	var w Wallet
	err := r.Scan(&w.ID, &w.Token, &w.Address, &w.Label, &w.Public, &w.Private, &w.privateOwner, &w.Yours, &w.Saved, &w.CanPrivate,
		&w.Status, &w.StatusNote, &w.QueuePosition, &w.TxsRead, &w.TxsTotal, &w.SwapsFound, &w.SwapsPriced, &w.SwapsUnchecked, &w.SwapsTooSmall, &w.SwapsWaiting, &w.Repricing, &w.ResumeAt, &w.MaxTxs,
		&w.WindowFrom, &w.WindowTo, &w.WantFrom, &w.Extending, &w.ReadBackTo, &w.ReadTo, &w.queued, &w.listing, &w.fetchRate, &w.CreatedAt, &w.UpdatedAt,
		&w.BuyPrices.Total, &w.BuyPrices.Done, &w.PausedWhy, &w.PausedCalls)
	if err == nil {
		w.EtaS = readEta(w)
	}
	return w, err
}

func (s *Server) walletByID(ctx context.Context, who accounts.Who, id int64) (Wallet, error) {
	return s.labelled(scanWallet(s.DB.QueryRow(ctx, walletSQL+`where w.id = $3`, who.UserID, who.VisitorHash, id)))
}

// labelled completes a scanned report before the server sends it.
// It adds if the buys are in pricing now, and the daily share of calls.
// When some buys wait, it starts their pricing.
// After the day's limit, that run uses only stored candles and makes no call.
func (s *Server) labelled(w Wallet, err error) (Wallet, error) {
	if err != nil {
		return w, err
	}
	w.CallsCap = s.CallsCap
	if w.BuyPrices.Done < w.BuyPrices.Total && w.Status == "ready" {
		s.fillExits(w.ID)
	}
	if w.Status == "ready" {
		s.retrySOL(w.ID)
	}
	if s.Engine != nil {
		w.BuyPrices.Running = s.Engine.ExitsRunning(w.ID)
	}
	return w, nil
}

// canRead: a public report, a report nobody made private, its private
// owner, or someone holding a live share link.
func (s *Server) canRead(ctx context.Context, who accounts.Who, wl Wallet, share string) bool {
	if share != "" {
		s.countShareOpen(ctx, who, wl.ID, share)
	}
	if wl.Public || wl.privateOwner == nil {
		return true
	}
	if who.UserID != 0 && *wl.privateOwner == who.UserID {
		return true
	}
	if share != "" {
		var ok bool
		_ = s.DB.QueryRow(ctx, `select exists (select 1 from shares where token_hash = $1 and wallet_id = $2 and revoked_at is null
			and (expires_at is null or expires_at > now()))`,
			accounts.ShareHash(share), wl.ID).Scan(&ok)
		return ok
	}
	return false
}

// walletFor reads the {id} report the caller may read, or answers itself.
// A report the caller may not read is "not found", the same as one that
// does not exist.
func (s *Server) walletFor(w http.ResponseWriter, r *http.Request) (Wallet, bool) {
	ctx := r.Context()
	who := whoOf(r)
	token := r.PathValue("id")
	wl, err := s.labelled(scanWallet(s.DB.QueryRow(ctx, walletSQL+`where w.token = $3`, who.UserID, who.VisitorHash, token)))
	if errors.Is(err, pgx.ErrNoRows) {
		// A share link opens the report by its share code, never the report's
		// own token, so the link really ends when it ends or is taken back.
		if wl, err = s.walletByShare(ctx, who, token); err == nil {
			_, _ = s.DB.Exec(ctx, `update wallets set viewed_at = now() where id = $1`, wl.ID)
			wl.viewer = limitsOwner(r)
			return wl, true
		}
	}
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !s.canRead(ctx, who, wl, r.URL.Query().Get("share"))) {
		fail(w, http.StatusNotFound, "not_found", "Tare has no report for this wallet in this browser. Paste the address on Check a wallet to check it again.")
		return Wallet{}, false
	}
	if err != nil {
		s.dbFail(w, err)
		return Wallet{}, false
	}
	_, _ = s.DB.Exec(ctx, `update wallets set viewed_at = now() where id = $1`, wl.ID)
	wl.viewer = limitsOwner(r)
	return wl, true
}

// walletByShare reads the report a live share code opens. The report's id
// as the caller sees it is the code, so its own token never reaches them.
func (s *Server) walletByShare(ctx context.Context, who accounts.Who, code string) (Wallet, error) {
	sh, found, err := s.shareByCode(ctx, code)
	if err != nil {
		return Wallet{}, err
	}
	if !found {
		return Wallet{}, pgx.ErrNoRows
	}
	s.countShareOpen(ctx, who, sh.walletID, code)
	wl, err := s.walletByID(ctx, who, sh.walletID)
	if err != nil {
		return Wallet{}, err
	}
	wl.Token, wl.Yours = code, false
	// The owner chose whether the address shows: a
	// link made without it hides the address and the owner's name for it.
	if !sh.showAddr {
		wl.Address, wl.Label, wl.Hidden = "", nil, true
	}
	return wl, nil
}

// ownedFor is walletFor for changes: the caller must follow the report.
func (s *Server) ownedFor(w http.ResponseWriter, r *http.Request) (Wallet, bool) {
	wl, good := s.walletFor(w, r)
	if !good {
		return wl, false
	}
	if !wl.Yours {
		fail(w, http.StatusForbidden, "not_yours", "Only someone who added this report can change it.")
		return wl, false
	}
	return wl, true
}

func (s *Server) listWallets(w http.ResponseWriter, r *http.Request) {
	who := whoOf(r)
	rows, err := s.DB.Query(r.Context(), walletSQL+`where w.public or exists (select 1 from follows f where f.wallet_id = w.id
		and ((f.user_id = $1 and $1 <> 0) or (f.visitor_hash = $2 and $2 <> ''))) order by w.public desc, w.created_at desc`, who.UserID, who.VisitorHash)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	defer rows.Close()
	out := []listedWallet{}
	var ready []int64
	for rows.Next() {
		wl, err := s.labelled(scanWallet(rows))
		if err != nil {
			s.dbFail(w, err)
			return
		}
		out = append(out, listedWallet{Wallet: wl})
		if wl.Status == "ready" {
			ready = append(ready, wl.ID)
		}
	}
	if err := rows.Err(); err != nil {
		s.dbFail(w, err)
		return
	}
	rows.Close()
	// each ready report's full cost, the same figures as its costs totals
	for i := range out {
		if out[i].Status != "ready" {
			continue
		}
		rg := rangeOf(&http.Request{URL: &url.URL{}}, out[i].Wallet)
		rows, err := s.swapRows(r.Context(), `where s.wallet_id = $1 and s.block_time between $2 and $3 order by s.block_time, s.id`, out[i].ID, rg.From, rg.To)
		if err != nil {
			s.dbFail(w, err)
			return
		}
		t, err := s.fullTotals(r.Context(), out[i].ID, rows, rg.From, rg.To, true)
		if err != nil {
			s.dbFail(w, err)
			return
		}
		c := t.CostSOL
		out[i].CostSOL, out[i].CostBps = &c, t.CostBps
	}
	ok(w, map[string]any{"rows": out, "total": len(out)})
}

// listedWallet is a report in the list, with its cost when it is ready
// (the same figures as its costs totals: every priced swap in its window).
type listedWallet struct {
	Wallet
	CostSOL *float64 `json:"cost_sol"`
	CostBps *float64 `json:"cost_bps"`
}

func (s *Server) getWallet(w http.ResponseWriter, r *http.Request) {
	if wl, good := s.walletFor(w, r); good {
		ok(w, wl)
	}
}

// OneWalletWords is what a visitor who is not signed in reads on pasting a
// second address.
const OneWalletWords = "Sign in with your wallet to check more wallets."

// Fair use of the shared keys: a visitor who is not signed in checks one
// wallet in all; new wallets read per user and per
// network address each UTC day, and how far back each report reads. Only a
// new wallet that is read counts: a refused attempt, a bad address, opening a
// wallet already read and a read that fails on Tare's side never do.
// SetWalletLimits changes the daily numbers (TARE_USER_WALLETS_DAY,
// TARE_IP_WALLETS_DAY).
var (
	VisitorLimits = []accounts.Limit{{Kind: "report_day", N: 5, Window: 24 * time.Hour}}
	UserLimits    = []accounts.Limit{{Kind: "report_hour", N: 10, Window: time.Hour}, {Kind: "report_day", N: 40, Window: 24 * time.Hour}}
	// Per network address, above the per-visitor number: on one shared address
	// (a home network, or everyone on localhost) several browsers fit.
	IPLimits      = []accounts.Limit{{Kind: "report_day", N: 50, Window: 24 * time.Hour}}
	VisitorMaxTxs = 20000
	UserMaxTxs    = 20000
	// CoinGecko calls one read of a report may spend. The same for visitors
	// and users: a report is never stopped part way
	// for a visitor. The pool read cache keeps a 1,000-transaction wallet to
	// about 2 calls a trade; the key is protected by reports an hour and a day.
	VisitorMaxCGCalls = 3000
	UserMaxCGCalls    = 3000
)

func retryWords(time.Duration) string { return LimitWords }

// SetWalletLimits sets the new wallets a day for a visitor, a signed-in user
// and one network address; a value of 0 or less keeps the default.
func SetWalletLimits(visitor, user, ip int) {
	set := func(ls []accounts.Limit, n int) {
		for i := range ls {
			if ls[i].Kind == "report_day" && n > 0 {
				ls[i].N = n
			}
		}
	}
	set(VisitorLimits, visitor)
	set(UserLimits, user)
	set(IPLimits, ip)
}

// isTokenAddress reports whether the address is a token (its record is
// held by one of Solana's token programs and is not a holder's token
// account). When Solana does not answer, it says no and the read goes on.
func (s *Server) isTokenAddress(ctx context.Context, addr string) bool {
	return s.addressKind(ctx, addr) == "token"
}

// addressKind gives the type of a Solana address.
// "token" is a token's mint record.
// "wallet" is an account that holds SOL, or an account that Solana does not know yet.
// "" is any other account, or no answer from Solana.
func (s *Server) addressKind(ctx context.Context, addr string) string {
	if s.Engine == nil || s.Engine.Chain == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	acc, err := s.Engine.Chain.Accounts(ctx, []string{addr})
	if err != nil || len(acc) != 1 {
		return ""
	}
	a := acc[0]
	switch {
	case a == nil, a.Owner == ledger.SystemProgram:
		return "wallet"
	case a.Owner != ledger.TokenProgram && a.Owner != ledger.Token2022Program:
		return ""
	// a holder's token account is 165 bytes, or longer with its kind byte set to 2
	case len(a.Data) == 165, len(a.Data) > 165 && a.Data[165] == 2:
		return ""
	}
	return "token"
}

// addressKindOf answers GET /api/address/{address}/kind, so a page can say
// "this is a token, not a wallet" before anything is read.
func (s *Server) addressKindOf(w http.ResponseWriter, r *http.Request) {
	addr, err := pipeline.CleanAddress(r.PathValue("address"))
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_address", pipeline.ErrBadAddress.Error())
		return
	}
	ok(w, map[string]any{"kind": s.addressKind(r.Context(), addr)})
}

func (s *Server) addWallet(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	who := whoOf(r)
	var body struct {
		Address string `json:"address"`
		Label   string `json:"label"`
		// Save keeps the wallet in the signed-in caller's account. Without it
		// the wallet is only checked: it opens, and is listed as checked.
		Save bool `json:"save"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "bad_body", "Send the address as JSON.")
		return
	}
	addr, err := pipeline.CleanAddress(body.Address)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_address", pipeline.ErrBadAddress.Error())
		return
	}
	// A token's own address is not a wallet: say so before anything is read
	// or opened, and drop a report made for it before this was checked.
	if s.isTokenAddress(ctx, addr) {
		_, _ = s.DB.Exec(ctx, `delete from wallets where address = $1 and swaps_found = 0`, addr)
		fail(w, http.StatusBadRequest, "is_token", "This is a token, not a wallet.")
		return
	}
	// Not signed in, one wallet for the browser: the first address it checks.
	// Opening that wallet again is always allowed; another address asks for a
	// sign-in. The place is taken only once the wallet opens (see below), and
	// forgetting the wallet frees it.
	if !who.SignedIn() {
		var mine string
		err := s.DB.QueryRow(ctx, `select address from visitor_wallets where visitor_hash = $1`, who.VisitorHash).Scan(&mine)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			s.dbFail(w, err)
			return
		}
		if err == nil && mine != addr {
			fail(w, http.StatusForbidden, "sign_in_for_more", OneWalletWords)
			return
		}
	}
	// A report that exists: follow it, unless its owner made it private.
	var id int64
	var owner *int64
	err = s.DB.QueryRow(ctx, `select id, private_owner from wallets where address = $1`, addr).Scan(&id, &owner)
	exists := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.dbFail(w, err)
		return
	}
	// A report made outside this handler (an older one)
	// may have no token yet: give it one, so the person who pastes it can open it.
	if exists {
		if _, err := s.DB.Exec(ctx, `update wallets set token = coalesce(token, $2) where id = $1`, id, accounts.NewToken(12)); err != nil {
			s.dbFail(w, err)
			return
		}
	}
	if exists && owner != nil && *owner != who.UserID {
		fail(w, http.StatusForbidden, "private", "This wallet's owner keeps its report private.")
		return
	}
	if !exists {
		// A source's daily ceiling is used up: say when to come back rather than start a read that cannot finish.
		if s.readsFull() && s.ceilingWait(w, sources.ErrCeiling) {
			return
		}
		limits, max, calls := VisitorLimits, VisitorMaxTxs, VisitorMaxCGCalls
		if who.SignedIn() {
			limits, max, calls = UserLimits, UserMaxTxs, UserMaxCGCalls
		}
		good, after, err := s.Accounts.Take(ctx, who.Owner(), limits...)
		if err == nil && good {
			if good, after, err = s.Accounts.Take(ctx, "ip:"+who.IPHash, IPLimits...); err != nil || !good {
				s.Accounts.Give(ctx, who.Owner(), limits...) // the refused attempt is not counted
			}
		}
		if err != nil {
			s.dbFail(w, err)
			return
		}
		if !good {
			send(w, http.StatusTooManyRequests, map[string]any{"error": retryWords(after), "code": "rate_limited", "why": "yours",
				"retry_after_s": int(after.Seconds()) + 1, "signed_in": who.SignedIn()})
			return
		}
		id, err = s.Engine.AddWallet(ctx, addr, "", nil, nil)
		if err != nil {
			s.Accounts.Give(ctx, who.Owner(), limits...)
			s.Accounts.Give(ctx, "ip:"+who.IPHash, IPLimits...)
			s.dbFail(w, err)
			return
		}
		// signed in, the read goes on back a year in the background, newest
		// first, so a longer period later is already read
		var want *time.Time
		if who.SignedIn() {
			y := s.Engine.Cfg.Now().AddDate(-1, 0, 0)
			want = &y
		}
		if _, err := s.DB.Exec(ctx, `update wallets set token = coalesce(token, $2), max_txs = $3, requested_by = coalesce(requested_by, $4),
			max_cg_calls = $5, requested_ip = coalesce(requested_ip, nullif($6, '')), want_from = coalesce(want_from, $7) where id = $1`,
			id, accounts.NewToken(12), max, who.Owner(), calls, who.IPHash, want); err != nil {
			s.dbFail(w, err)
			return
		}
	} else {
		// A report pasted again an hour or more after its last read reads
		// its new transactions first (never yesterday's report for today's
		// paste). Within the refresh limit, else as is.
		// A report whose last read failed is read again at once: an earlier
		// failure never blocks the next attempt.
		var stale bool
		_ = s.DB.QueryRow(ctx, `select status = 'error' or (status = 'ready' and resume_at is null and updated_at < now() - interval '1 hour') from wallets where id = $1`, id).Scan(&stale)
		// With today's call ceiling used up a new read could not get prices and would turn a good report into an
		// error, so the report opens as it is.
		if stale && s.readsFull() {
			stale = false
		}
		if stale && s.Accounts != nil {
			if good, _, err := s.Accounts.Take(ctx, who.Owner(), RefreshLimits...); err == nil && good {
				if err := s.Engine.Refresh(ctx, id); err != nil {
					s.logf("refresh on paste: %v", err)
				}
			}
		}
	}
	if exists && who.SignedIn() {
		// a user following a report read for a visitor gets the user's depth on the next read
		_, _ = s.DB.Exec(ctx, `update wallets set max_txs = greatest(max_txs, $2),
			max_cg_calls = case when max_cg_calls = 0 then 0 else greatest(max_cg_calls, $3) end where id = $1`, id, UserMaxTxs, UserMaxCGCalls)
		// and its year is read in the background too
		if _, err := s.Engine.Reach(ctx, id, s.Engine.Cfg.Now().AddDate(-1, 0, 0), UserMaxTxs); err != nil {
			s.logf("a year for wallet %d: %v", id, err)
		}
	}
	if err := s.follow(ctx, who, id, pipeline.CleanLabel(body.Label), body.Save); err != nil {
		s.dbFail(w, err)
		return
	}
	if !who.SignedIn() && who.VisitorHash != "" {
		if _, err := s.DB.Exec(ctx, `insert into visitor_wallets (visitor_hash, address) values ($1, $2) on conflict do nothing`, who.VisitorHash, addr); err != nil {
			s.dbFail(w, err)
			return
		}
	}
	if s.Wake != nil {
		s.Wake()
	}
	wl, err := s.walletByID(ctx, who, id)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	code := http.StatusCreated
	if exists {
		code = http.StatusOK
	}
	send(w, code, wl)
}

// follow lists a report as one the caller checked; save keeps it in a
// signed-in caller's account (a wallet once saved stays saved).
func (s *Server) follow(ctx context.Context, who accounts.Who, id int64, label string, save bool) error {
	var lab *string
	if label != "" {
		lab = &label
	}
	if who.SignedIn() {
		_, err := s.DB.Exec(ctx, `insert into follows (wallet_id, user_id, label, saved) values ($1, $2, $3, $4)
			on conflict (user_id, wallet_id) where user_id is not null do update set label = coalesce(excluded.label, follows.label),
			saved = follows.saved or excluded.saved`, id, who.UserID, lab, save)
		return err
	}
	if who.VisitorHash == "" {
		return errors.New("no visitor cookie")
	}
	_, err := s.DB.Exec(ctx, `insert into follows (wallet_id, visitor_hash, label) values ($1, $2, $3)
		on conflict (visitor_hash, wallet_id) where visitor_hash is not null do update set label = coalesce(excluded.label, follows.label)`,
		id, who.VisitorHash, lab)
	return err
}

// removeWallet stops following a report; one nobody follows any more is
// deleted with all its rows at once (not a public one).
// PeriodDays are the periods a report can cover.
var PeriodDays = map[string]int{"7d": 7, "1m": 30, "3m": 90, "6m": 180, "1y": 365}

// reachWallet asks for a report that covers a longer period:
// POST /api/wallets/{id}/reach {"period": "3m"}. Only the part of the
// wallet's history not stored yet is read. The answer is the report, and
// whether anything new was asked for.
func (s *Server) reachWallet(w http.ResponseWriter, r *http.Request) {
	wl, good := s.ownedFor(w, r)
	if !good {
		return
	}
	var body struct {
		Period string `json:"period"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "bad_body", "Send the period as JSON.")
		return
	}
	days, known := PeriodDays[body.Period]
	if !known {
		fail(w, http.StatusBadRequest, "bad_period", "Choose 7 days, 1 month, 3 months, 6 months or 1 year.")
		return
	}
	max := VisitorMaxTxs
	if whoOf(r).SignedIn() {
		max = UserMaxTxs
	}
	asked, err := s.Engine.Reach(r.Context(), wl.ID, s.Engine.Cfg.Now().Add(-time.Duration(days)*24*time.Hour), max)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	if asked && s.Wake != nil {
		s.Wake()
	}
	ok(w, map[string]any{"asked": asked})
}

func (s *Server) removeWallet(w http.ResponseWriter, r *http.Request) {
	wl, good := s.ownedFor(w, r)
	if !good {
		return
	}
	who := whoOf(r)
	ctx := r.Context()
	if _, err := s.DB.Exec(ctx, `delete from follows where wallet_id = $1 and ((user_id = $2 and $2 <> 0) or (visitor_hash = $3 and $3 <> ''))`,
		wl.ID, who.UserID, who.VisitorHash); err != nil {
		s.dbFail(w, err)
		return
	}
	// A visitor who forgets their one wallet may check a different one.
	if !who.SignedIn() && who.VisitorHash != "" {
		if _, err := s.DB.Exec(ctx, `delete from visitor_wallets where visitor_hash = $1 and address = $2`, who.VisitorHash, wl.Address); err != nil {
			s.dbFail(w, err)
			return
		}
	}
	if err := s.dropOrphans(ctx); err != nil {
		s.dbFail(w, err)
		return
	}
	ok(w, map[string]any{"removed": true})
}

// dropOrphans deletes the reports nobody follows (not the public ones).
func (s *Server) dropOrphans(ctx context.Context) error {
	_, err := s.DB.Exec(ctx, `delete from wallets w where not w.public and not exists (select 1 from follows f where f.wallet_id = w.id)`)
	return err
}

func (s *Server) labelWallet(w http.ResponseWriter, r *http.Request) {
	wl, good := s.ownedFor(w, r)
	if !good {
		return
	}
	var body struct {
		Label string `json:"label"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	who := whoOf(r)
	lab := pipeline.CleanLabel(body.Label)
	if _, err := s.DB.Exec(r.Context(), `update follows set label = nullif($4, '') where wallet_id = $1
		and ((user_id = $2 and $2 <> 0) or (visitor_hash = $3 and $3 <> ''))`, wl.ID, who.UserID, who.VisitorHash, lab); err != nil {
		s.dbFail(w, err)
		return
	}
	wl, _ = s.walletByID(r.Context(), who, wl.ID)
	ok(w, wl)
}

// saveWallet is PUT /api/wallets/{id}/saved {"saved": true|false}: a
// signed-in user keeps a wallet they checked in their account, or stops
// keeping it (it stays in their list of wallets checked).
func (s *Server) saveWallet(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	who := whoOf(r)
	if !who.SignedIn() {
		fail(w, http.StatusUnauthorized, "sign_in", "Sign in to save a wallet to your account.")
		return
	}
	var body struct {
		Saved bool `json:"saved"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "bad_body", "Send saved as JSON.")
		return
	}
	if _, err := s.DB.Exec(r.Context(), `insert into follows (wallet_id, user_id, saved) values ($1, $2, $3)
		on conflict (user_id, wallet_id) where user_id is not null do update set saved = excluded.saved`, wl.ID, who.UserID, body.Saved); err != nil {
		s.dbFail(w, err)
		return
	}
	wl, _ = s.walletByID(r.Context(), who, wl.ID)
	ok(w, wl)
}

// privacy makes a report private to its proven owner, or open again.
func (s *Server) privacy(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	who := whoOf(r)
	if !who.SignedIn() || !s.Accounts.Proved(r.Context(), who.UserID, wl.Address) {
		fail(w, http.StatusForbidden, "prove_wallet", "Sign in with this wallet to make its report private.")
		return
	}
	var body struct {
		Private bool `json:"private"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	var owner *int64
	if body.Private {
		owner = &who.UserID
		_ = s.follow(r.Context(), who, wl.ID, "", true)
	}
	if _, err := s.DB.Exec(r.Context(), `update wallets set private_owner = $2 where id = $1`, wl.ID, owner); err != nil {
		s.dbFail(w, err)
		return
	}
	if body.Private {
		// nobody else keeps a private report in their list
		_, _ = s.DB.Exec(r.Context(), `delete from follows where wallet_id = $1 and (user_id is null or user_id <> $2)`, wl.ID, who.UserID)
		_, _ = s.DB.Exec(r.Context(), `update shares set revoked_at = now() where wallet_id = $1 and (user_id is null or user_id <> $2) and revoked_at is null`, wl.ID, who.UserID)
	}
	wl, _ = s.walletByID(r.Context(), who, wl.ID)
	ok(w, wl)
}

// RefreshLimits keep reading a report again to a fair number per person.
var RefreshLimits = []accounts.Limit{{Kind: "refresh_hour", N: 6, Window: time.Hour}}

// ShareLimits keep share links to a fair number per person.
var ShareLimits = []accounts.Limit{{Kind: "share_hour", N: 30, Window: time.Hour}}

// share is POST /api/wallets/{id}/share {"show_address": false}: a share
// link for a report the caller follows, signed in or not. It opens the report read only for 30 days; a signed-in user can take
// it back sooner on Account, a visitor cannot. show_address puts the
// wallet's short address on the link's card.
func (s *Server) share(w http.ResponseWriter, r *http.Request) {
	wl, good := s.ownedFor(w, r)
	if !good {
		return
	}
	who := whoOf(r)
	if !who.SignedIn() && who.VisitorHash == "" {
		fail(w, http.StatusForbidden, "no_cookie", "Tare could not tell this browser apart. Allow cookies for this site, then try again.")
		return
	}
	var body struct {
		ShowAddress bool `json:"show_address"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	if s.Accounts != nil {
		good, after, err := s.Accounts.Take(r.Context(), who.Owner(), ShareLimits...)
		if err != nil {
			s.dbFail(w, err)
			return
		}
		if !good {
			send(w, http.StatusTooManyRequests, map[string]any{"error": LimitWords,
				"code": "rate_limited", "retry_after_s": int(after.Seconds()) + 1})
			return
		}
	}
	code := accounts.NewToken(9)
	ends := shareEnds()
	var userID *int64
	var visitor *string
	if who.SignedIn() {
		userID = &who.UserID
	} else {
		visitor = &who.VisitorHash
	}
	if _, err := s.DB.Exec(r.Context(), `insert into shares (token_hash, wallet_id, user_id, visitor_hash, expires_at, show_address)
		values ($1, $2, $3, $4, $5, $6)`, accounts.ShareHash(code), wl.ID, userID, visitor, ends, body.ShowAddress); err != nil {
		s.dbFail(w, err)
		return
	}
	link := s.baseURL(r) + "/r/" + code
	send(w, http.StatusCreated, map[string]any{"code": code, "token": code, "url": link, "card_url": link + "/card.png",
		"expires_at": ends, "can_take_back": who.SignedIn(), "show_address": body.ShowAddress})
}

func (s *Server) unshare(w http.ResponseWriter, r *http.Request) {
	wl, good := s.ownedFor(w, r)
	if !good {
		return
	}
	who := whoOf(r)
	if !who.SignedIn() {
		fail(w, http.StatusForbidden, "sign_in", "A link made without signing in cannot be turned off. It stops working 30 days after it was made.")
		return
	}
	ct, err := s.DB.Exec(r.Context(), `update shares set revoked_at = now() where token_hash = $1 and wallet_id = $2 and user_id = $3 and revoked_at is null`,
		accounts.ShareHash(r.PathValue("token")), wl.ID, who.UserID)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	if ct.RowsAffected() == 0 {
		fail(w, http.StatusNotFound, "not_found", "There is no such link.")
		return
	}
	ok(w, map[string]any{"revoked": true})
}

func (s *Server) refreshWallet(w http.ResponseWriter, r *http.Request) {
	wl, good := s.ownedFor(w, r)
	if !good {
		return
	}
	who := whoOf(r)
	limits := RefreshLimits
	if good, after, err := s.Accounts.Take(r.Context(), who.Owner(), limits...); err != nil || !good {
		send(w, http.StatusTooManyRequests, map[string]any{"error": retryWords(after), "code": "rate_limited", "retry_after_s": int(after.Seconds()) + 1})
		return
	}
	if err := s.Engine.Refresh(r.Context(), wl.ID); err != nil {
		s.dbFail(w, err)
		return
	}
	if s.Wake != nil {
		s.Wake()
	}
	wl, err := s.walletByID(r.Context(), who, wl.ID)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	ok(w, wl)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// DefaultFetchRate is the transactions a second a read is taken to fetch
// before its own pace is known.
const DefaultFetchRate = 8.0

// readEta is the approximate number of seconds left in a wallet's read.
// It counts the listed signatures that are not fetched yet.
// While older pages wait, it adds an estimate for each day left, from the part read so far.
// The estimate stays within the cap and uses the wallet's fetch pace.
// It is nil when the wallet is not in a read.
func readEta(w Wallet) *int {
	if (w.Status != "queued" && w.Status != "reading") || w.ReadTo == nil {
		return nil
	}
	left := float64(w.queued)
	if w.listing && w.ReadBackTo != nil && w.WindowTo != nil {
		got := w.WindowTo.Sub(*w.ReadBackTo).Hours()
		togo := w.ReadBackTo.Sub(*w.ReadTo).Hours()
		if got > 1 && togo > 0 {
			more := float64(w.TxsRead+w.queued) / got * togo
			if w.MaxTxs > 0 {
				more = math.Min(more, math.Max(0, float64(w.MaxTxs-w.TxsRead-w.queued)))
			}
			left += more
		}
	}
	rate := DefaultFetchRate
	if w.fetchRate != nil && *w.fetchRate > 0.5 {
		rate = *w.fetchRate
	}
	s := int(math.Ceil(left / rate))
	return &s
}
