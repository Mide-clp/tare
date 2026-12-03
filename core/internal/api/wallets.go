package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/tare/internal/accounts"
	"github.com/mide-clp/tare/internal/pipeline"
)

// Wallet is the report object of the contract. Its "id" is the report's
// unguessable token; the numeric id never leaves the server.
type Wallet struct {
	ID            int64   `json:"-"`
	Token         string  `json:"id"`
	Address       string  `json:"address"`
	Label         *string `json:"label"`
	Demo          bool    `json:"demo"`
	DataLabel     *string `json:"data_label"` // "Recorded on …" / "Synthetic data" for a report served from recorded data; null when live
	Public        bool    `json:"public"`
	Private       bool    `json:"private"`
	Yours         bool    `json:"yours"`            // the caller follows it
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
	SwapsUnchecked int        `json:"swaps_unchecked"`
	SwapsTooSmall  int        `json:"swaps_too_small"`
	MaxTxs         int        `json:"max_txs"`
	WindowFrom     *time.Time `json:"window_from"`
	WindowTo       *time.Time `json:"window_to"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`

	privateOwner *int64
	source       string
}

// walletSQL selects reports with the caller's view: $1 user id (0 when
// none), $2 visitor hash ("" when none).
const walletSQL = `select w.id, coalesce(w.token, ''), w.address,
	coalesce((select f.label from follows f where f.wallet_id = w.id and ((f.user_id = $1 and $1 <> 0) or (f.visitor_hash = $2 and $2 <> '')) limit 1),
	         case when w.public then w.label end),
	w.demo, w.public, w.private_owner is not null, w.private_owner,
	exists (select 1 from follows f where f.wallet_id = w.id and ((f.user_id = $1 and $1 <> 0) or (f.visitor_hash = $2 and $2 <> ''))),
	exists (select 1 from user_addresses ua where ua.user_id = $1 and ua.address = w.address),
	w.status, w.status_note,
	case when w.status in ('queued','reading','pricing') then
	  (select count(*) from wallets o where o.status in ('queued','reading','pricing') and (o.updated_at, o.id) < (w.updated_at, w.id))::int end,
	w.txs_read, w.txs_total, w.swaps_found,
	(select count(*) from swaps s where s.wallet_id = w.id and s.status = 'priced')::int,
	(select count(*) from swaps s where s.wallet_id = w.id and s.left_out_reason = 'call_budget')::int,
	(select count(*) from swaps s where s.wallet_id = w.id and s.left_out_reason = 'too_small')::int, w.max_txs,
	w.window_from, w.window_to, w.created_at, w.updated_at, w.source
	from wallets w `

type scanner interface{ Scan(...any) error }

func scanWallet(r scanner) (Wallet, error) {
	var w Wallet
	err := r.Scan(&w.ID, &w.Token, &w.Address, &w.Label, &w.Demo, &w.Public, &w.Private, &w.privateOwner, &w.Yours, &w.CanPrivate,
		&w.Status, &w.StatusNote, &w.QueuePosition, &w.TxsRead, &w.TxsTotal, &w.SwapsFound, &w.SwapsPriced, &w.SwapsUnchecked, &w.SwapsTooSmall, &w.MaxTxs,
		&w.WindowFrom, &w.WindowTo, &w.CreatedAt, &w.UpdatedAt, &w.source)
	return w, err
}

func (s *Server) walletByID(ctx context.Context, who accounts.Who, id int64) (Wallet, error) {
	return s.labelled(scanWallet(s.DB.QueryRow(ctx, walletSQL+`where w.id = $3`, who.UserID, who.VisitorHash, id)))
}

// SampleWalletLabel is the sample wallet's name (PRODUCT-VOICE: "sample wallet").
const SampleWalletLabel = "Sample wallet"

// labelled names the sample wallet and says when a report is served from
// recorded data.
func (s *Server) labelled(w Wallet, err error) (Wallet, error) {
	if err == nil && w.Demo {
		// one name for it on every screen, whatever the recording called it
		l := SampleWalletLabel
		w.Label = &l
	}
	if err == nil && w.source == "replay" && s.Info.DemoLabel != "" {
		l := s.Info.DemoLabel
		w.DataLabel = &l
	}
	return w, err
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
		_ = s.DB.QueryRow(ctx, `select exists (select 1 from shares where token_hash = $1 and wallet_id = $2 and revoked_at is null)`,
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
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !s.canRead(ctx, who, wl, r.URL.Query().Get("share"))) {
		fail(w, http.StatusNotFound, "not_found", "There is no such report, or it is private.")
		return Wallet{}, false
	}
	if err != nil {
		s.dbFail(w, err)
		return Wallet{}, false
	}
	_, _ = s.DB.Exec(ctx, `update wallets set viewed_at = now() where id = $1`, wl.ID)
	return wl, true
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
	if len(ready) > 0 {
		costs, err := s.reportCosts(r.Context(), ready)
		if err != nil {
			s.dbFail(w, err)
			return
		}
		for i := range out {
			if out[i].Status == "ready" {
				c := costs[out[i].ID]
				out[i].CostSOL, out[i].CostBps = &c.sol, bpsOf(c.usd, c.notional)
			}
		}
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

type reportCost struct{ sol, usd, notional float64 }

// reportCosts adds up the priced swaps of several reports in one query.
func (s *Server) reportCosts(ctx context.Context, ids []int64) (map[int64]reportCost, error) {
	rows, err := s.DB.Query(ctx, `select s.wallet_id, sum(b.total_usd / sol.p), sum(b.total_usd), sum(b.notional_usd)
		from swaps s join wallets w on w.id = s.wallet_id join benchmarks b on b.swap_id = s.id
		cross join lateral (select coalesce(b.sol_usd, (select u.price from sol_usd u where u.minute <= date_trunc('minute', s.block_time)
			order by u.minute desc limit 1)) p) sol
		where s.wallet_id = any($1) and s.status = 'priced' and b.total_usd is not null and b.notional_usd is not null
			and b.grade is distinct from 'none' and sol.p > 0
			and s.block_time between coalesce(w.window_from, '-infinity') and coalesce(w.window_to, now())
		group by s.wallet_id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]reportCost{}
	for rows.Next() {
		var id int64
		var c reportCost
		if err := rows.Scan(&id, &c.sol, &c.usd, &c.notional); err != nil {
			return nil, err
		}
		out[id] = c
	}
	return out, rows.Err()
}

func (s *Server) getWallet(w http.ResponseWriter, r *http.Request) {
	if wl, good := s.walletFor(w, r); good {
		ok(w, wl)
	}
}

// Fair use of the shared keys (PRODUCT-PRINCIPLES.md): new reports per
// owner and per network address, and how far back each report reads.
var (
	VisitorLimits = []accounts.Limit{{Kind: "report_hour", N: 3, Window: time.Hour}, {Kind: "report_day", N: 10, Window: 24 * time.Hour}}
	UserLimits    = []accounts.Limit{{Kind: "report_hour", N: 10, Window: time.Hour}, {Kind: "report_day", N: 40, Window: 24 * time.Hour}}
	IPLimits      = []accounts.Limit{{Kind: "report_day", N: 30, Window: 24 * time.Hour}}
	VisitorMaxTxs = 1000
	UserMaxTxs    = 3000
	// CoinGecko calls one read of a report may spend (a busy pool costs
	// several calls an hour; a bot wallet can ask for thousands).
	VisitorMaxCGCalls = 300
	UserMaxCGCalls    = 1500
)

func retryWords(d time.Duration) string {
	m := int(d.Minutes()) + 1
	if m < 60 {
		return fmt.Sprintf("You have added as many reports as the fair-use limit allows for now. Try again in %d minutes.", m)
	}
	return fmt.Sprintf("You have added as many reports as the fair-use limit allows today. Try again in %d hours.", m/60+1)
}

func (s *Server) addWallet(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	who := whoOf(r)
	if s.Info.Mode != "live" {
		fail(w, http.StatusConflict, "replay", "Tare is showing sample data here, so it cannot check your own wallet yet.")
		return
	}
	var body struct {
		Address string `json:"address"`
		Label   string `json:"label"`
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
	// A report that exists: follow it, unless its owner made it private.
	var id int64
	var owner *int64
	err = s.DB.QueryRow(ctx, `select id, private_owner from wallets where address = $1`, addr).Scan(&id, &owner)
	exists := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.dbFail(w, err)
		return
	}
	if exists && owner != nil && *owner != who.UserID {
		fail(w, http.StatusForbidden, "private", "This wallet's owner keeps its report private.")
		return
	}
	if !exists {
		limits, max, calls := VisitorLimits, VisitorMaxTxs, VisitorMaxCGCalls
		if who.SignedIn() {
			limits, max, calls = UserLimits, UserMaxTxs, UserMaxCGCalls
		}
		good, after, err := s.Accounts.Take(ctx, who.Owner(), limits...)
		if err == nil && good {
			good, after, err = s.Accounts.Take(ctx, "ip:"+who.IPHash, IPLimits...)
		}
		if err != nil {
			s.dbFail(w, err)
			return
		}
		if !good {
			send(w, http.StatusTooManyRequests, map[string]any{"error": retryWords(after), "code": "rate_limited",
				"retry_after_s": int(after.Seconds()) + 1, "signed_in": who.SignedIn()})
			return
		}
		id, err = s.Engine.AddWallet(ctx, addr, "", false, nil, nil)
		if err != nil {
			s.dbFail(w, err)
			return
		}
		if _, err := s.DB.Exec(ctx, `update wallets set token = coalesce(token, $2), max_txs = $3, requested_by = coalesce(requested_by, $4),
			max_cg_calls = $5 where id = $1`, id, accounts.NewToken(12), max, who.Owner(), calls); err != nil {
			s.dbFail(w, err)
			return
		}
	} else if who.SignedIn() {
		// a user following a report read for a visitor gets the user's depth on the next read
		_, _ = s.DB.Exec(ctx, `update wallets set max_txs = greatest(max_txs, $2),
			max_cg_calls = case when max_cg_calls = 0 then 0 else greatest(max_cg_calls, $3) end where id = $1`, id, UserMaxTxs, UserMaxCGCalls)
	}
	if err := s.follow(ctx, who, id, pipeline.CleanLabel(body.Label)); err != nil {
		s.dbFail(w, err)
		return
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

func (s *Server) follow(ctx context.Context, who accounts.Who, id int64, label string) error {
	var lab *string
	if label != "" {
		lab = &label
	}
	if who.SignedIn() {
		_, err := s.DB.Exec(ctx, `insert into follows (wallet_id, user_id, label) values ($1, $2, $3)
			on conflict (user_id, wallet_id) where user_id is not null do update set label = coalesce(excluded.label, follows.label)`, id, who.UserID, lab)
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
// deleted with all its rows at once (not the public demo).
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
		_ = s.follow(r.Context(), who, wl.ID, "")
	}
	if _, err := s.DB.Exec(r.Context(), `update wallets set private_owner = $2 where id = $1`, wl.ID, owner); err != nil {
		s.dbFail(w, err)
		return
	}
	if body.Private {
		// nobody else keeps a private report in their list
		_, _ = s.DB.Exec(r.Context(), `delete from follows where wallet_id = $1 and (user_id is null or user_id <> $2)`, wl.ID, who.UserID)
		_, _ = s.DB.Exec(r.Context(), `update shares set revoked_at = now() where wallet_id = $1 and user_id <> $2 and revoked_at is null`, wl.ID, who.UserID)
	}
	wl, _ = s.walletByID(r.Context(), who, wl.ID)
	ok(w, wl)
}

func (s *Server) share(w http.ResponseWriter, r *http.Request) {
	wl, good := s.ownedFor(w, r)
	if !good {
		return
	}
	who := whoOf(r)
	if !who.SignedIn() {
		fail(w, http.StatusForbidden, "sign_in", "Sign in to make a share link.")
		return
	}
	tok := accounts.NewToken(18)
	if _, err := s.DB.Exec(r.Context(), `insert into shares (token_hash, wallet_id, user_id) values ($1, $2, $3)`,
		accounts.ShareHash(tok), wl.ID, who.UserID); err != nil {
		s.dbFail(w, err)
		return
	}
	send(w, http.StatusCreated, map[string]any{"token": tok, "url": "/r/" + wl.Token + "?share=" + tok, "expires_at": nil})
}

func (s *Server) unshare(w http.ResponseWriter, r *http.Request) {
	wl, good := s.ownedFor(w, r)
	if !good {
		return
	}
	who := whoOf(r)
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
	if s.Info.Mode != "live" {
		fail(w, http.StatusConflict, "replay", "Reading new transactions needs live mode.")
		return
	}
	who := whoOf(r)
	limits := []accounts.Limit{{Kind: "refresh_hour", N: 6, Window: time.Hour}}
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
