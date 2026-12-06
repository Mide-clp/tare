package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/mide-clp/longtail-platform/go/controls"

	"github.com/mide-clp/tare/internal/accounts"
)

type whoKey struct{}

func whoOf(r *http.Request) accounts.Who {
	w, _ := r.Context().Value(whoKey{}).(accounts.Who)
	return w
}

func (s *Server) nonce(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Address string `json:"address"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	who := whoOf(r)
	if good, after, err := s.Accounts.Take(r.Context(), "ip:"+who.IPHash, accounts.Limit{Kind: "nonce_min", N: 10, Window: 60e9}); err != nil || !good {
		send(w, http.StatusTooManyRequests, map[string]any{"error": "Too many sign-in attempts. Wait a minute.", "code": "rate_limited", "retry_after_s": int(after.Seconds()) + 1})
		return
	}
	n, msg, err := s.Accounts.Nonce(r.Context(), strings.TrimSpace(body.Address))
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_address", err.Error())
		return
	}
	ok(w, map[string]any{"nonce": n, "message": msg})
}

func (s *Server) verify(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Address   string `json:"address"`
		Message   string `json:"message"`
		Signature string `json:"signature"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "bad_body", "Send the address, message and signature as JSON.")
		return
	}
	who, err := s.Accounts.Verify(r.Context(), w, whoOf(r), strings.TrimSpace(body.Address), body.Message, strings.TrimSpace(body.Signature))
	if err != nil {
		fail(w, http.StatusUnauthorized, "bad_signature", err.Error())
		return
	}
	s.checkTheRest(r.Context(), who)
	s.meFor(w, r.WithContext(context.WithValue(r.Context(), whoKey{}, who)))
}

// checkTheRest keeps the promise "Sign in to check the other N trades":
// the reports the user now follows that a visitor's
// allowance left partly unchecked get a user's allowance and are read again,
// which prices the trades the cap left out.
func (s *Server) checkTheRest(ctx context.Context, who accounts.Who) {
	if s.Engine == nil || !who.SignedIn() {
		return
	}
	rows, err := s.DB.Query(ctx, `update wallets w set max_txs = greatest(max_txs, $2),
		max_cg_calls = case when max_cg_calls = 0 then 0 else greatest(max_cg_calls, $3) end
		where w.status in ('ready', 'error') and exists (select 1 from follows f where f.wallet_id = w.id and f.user_id = $1)
		and exists (select 1 from swaps x where x.wallet_id = w.id and x.left_out_reason = 'call_budget') returning w.id`,
		who.UserID, UserMaxTxs, UserMaxCGCalls)
	if err != nil {
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		_ = s.Engine.Refresh(ctx, id)
	}
	if len(ids) > 0 && s.Wake != nil {
		s.Wake()
	}
}

func (s *Server) signOut(w http.ResponseWriter, r *http.Request) {
	s.Accounts.SignOut(r.Context(), w, r)
	ok(w, map[string]any{"signed_in": false})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) { s.meFor(w, r) }

func (s *Server) meFor(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	who := whoOf(r)
	out := map[string]any{"signed_in": who.SignedIn(), "address": nil, "addresses": []string{}, "practice": !who.SignedIn() || who.Practice}
	var reports, callsToday int
	_ = s.DB.QueryRow(ctx, `select count(*) from follows where (user_id = $1 and $1 <> 0) or (visitor_hash = $2 and $2 <> '')`,
		who.UserID, who.VisitorHash).Scan(&reports)
	_ = s.DB.QueryRow(ctx, `select coalesce(sum(c.calls), 0) from wallet_calls c where c.day = current_date and c.wallet_id in
		(select wallet_id from follows where (user_id = $1 and $1 <> 0) or (visitor_hash = $2 and $2 <> ''))`, who.UserID, who.VisitorHash).Scan(&callsToday)
	limits, max, lookups := VisitorLimits, VisitorMaxTxs, VisitorMaxCGCalls
	if who.SignedIn() {
		limits, max, lookups = UserLimits, UserMaxTxs, UserMaxCGCalls
		out["address"] = who.Address
		var period *string
		_ = s.DB.QueryRow(ctx, `select period from users where id = $1`, who.UserID).Scan(&period)
		if period != nil {
			out["period"] = *period
		}
		var addrs []string
		if rows, err := s.DB.Query(ctx, `select address from user_addresses where user_id = $1 order by proved_at`, who.UserID); err == nil {
			for rows.Next() {
				var a string
				if rows.Scan(&a) == nil {
					addrs = append(addrs, a)
				}
			}
			rows.Close()
		}
		if addrs != nil {
			out["addresses"] = addrs
		}
	}
	allow := []map[string]any{}
	for _, l := range limits {
		var used int
		_ = s.DB.QueryRow(ctx, `select coalesce((select n from allowances where owner = $1 and kind = $2 and window_start = date_bin(make_interval(secs => $3), now(), 'epoch'::timestamptz)), 0)`,
			who.Owner(), l.Kind, l.Window.Seconds()).Scan(&used)
		allow = append(allow, map[string]any{"kind": l.Kind, "limit": l.N, "used": used, "window_s": int(l.Window.Seconds())})
	}
	if s.isAdmin(r) {
		out["admin"] = true
	}
	out["reports"] = reports
	out["calls_today"] = callsToday
	out["allowances"] = allow
	out["max_txs_per_report"] = max
	out["price_lookups_per_report"] = lookups
	ok(w, out)
}

// deleteMe deletes the signed-in user and every row they own; reports
// nobody else follows go with them. A visitor's own reports go too.
func (s *Server) deleteMe(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	who := whoOf(r)
	if who.SignedIn() {
		if _, err := s.DB.Exec(ctx, `update wallets set private_owner = null where private_owner = $1`, who.UserID); err != nil {
			s.dbFail(w, err)
			return
		}
		for _, t := range []string{"wallet_limits", "exit_plans", "known_moves"} {
			_, _ = s.DB.Exec(ctx, `delete from `+t+` where owner = $1`, who.Owner())
		}
		if _, err := s.DB.Exec(ctx, `delete from users where id = $1`, who.UserID); err != nil {
			s.dbFail(w, err)
			return
		}
		s.Accounts.SignOut(ctx, w, r)
	}
	if who.VisitorHash != "" {
		_, _ = s.DB.Exec(ctx, `delete from follows where visitor_hash = $1`, who.VisitorHash)
		for _, t := range []string{"wallet_limits", "exit_plans", "known_moves"} {
			_, _ = s.DB.Exec(ctx, `delete from `+t+` where owner = $1`, "visitor:"+who.VisitorHash)
		}
	}
	if err := s.dropOrphans(ctx); err != nil {
		s.dbFail(w, err)
		return
	}
	ok(w, map[string]any{"deleted": true})
}

// userStop is the user's own stop: their planner never signs while it is
// on. It does not touch anyone else.
// practiceSet turns the user's practice mode on or off ({"on": bool}).
// Turning it off needs {"confirm": true}: it lets Plan a trade open the wallet.
func (s *Server) practiceSet(w http.ResponseWriter, r *http.Request) {
	who := whoOf(r)
	if !who.SignedIn() {
		fail(w, http.StatusForbidden, "sign_in", "Sign in to change practice mode.")
		return
	}
	var body struct {
		On      *bool `json:"on"`
		Confirm bool  `json:"confirm"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || body.On == nil {
		fail(w, http.StatusBadRequest, "bad_request", "Say whether practice mode is on or off.")
		return
	}
	if !*body.On && !body.Confirm {
		fail(w, http.StatusBadRequest, "confirm", "Turning practice mode off needs a confirmation.")
		return
	}
	if _, err := s.DB.Exec(r.Context(), `update users set practice = $2 where id = $1`, who.UserID, *body.On); err != nil {
		s.dbFail(w, err)
		return
	}
	who.Practice = *body.On
	s.meFor(w, r.WithContext(context.WithValue(r.Context(), whoKey{}, who)))
}

// periodSet keeps the signed-in person's chosen period with their account
// (PUT /api/me/period {"period": "3m"}), so pages open on it anywhere.
func (s *Server) periodSet(w http.ResponseWriter, r *http.Request) {
	who := whoOf(r)
	if !who.SignedIn() {
		fail(w, http.StatusForbidden, "sign_in", "Sign in to keep a period with your account.")
		return
	}
	var body struct {
		Period string `json:"period"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "bad_body", "Send the period as JSON.")
		return
	}
	if _, known := PeriodDays[body.Period]; !known {
		fail(w, http.StatusBadRequest, "bad_period", "Choose 7 days, 1 month, 3 months, 6 months or 1 year.")
		return
	}
	if _, err := s.DB.Exec(r.Context(), `update users set period = $2 where id = $1`, who.UserID, body.Period); err != nil {
		s.dbFail(w, err)
		return
	}
	s.meFor(w, r)
}

// --- admin: a person signed in with an admin wallet, or a script with the
// admin token; everyone else gets the not-found answer

func (s *Server) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := ""
		if s.AdminToken != nil {
			tok = s.AdminToken()
		}
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		byToken := tok != "" && subtle.ConstantTimeCompare([]byte(got), []byte(tok)) == 1
		if !byToken && !s.isAdmin(r) {
			fail(w, http.StatusNotFound, "not_found", "There is nothing at this address.")
			return
		}
		next(w, r)
	}
}

// isAdmin reports whether the caller is signed in and has proved an admin
// wallet (TARE_ADMIN_WALLETS).
func (s *Server) isAdmin(r *http.Request) bool {
	who := whoOf(r)
	if len(s.AdminWallets) == 0 || !who.SignedIn() {
		return false
	}
	if s.AdminWallets[who.Address] {
		return true
	}
	rows, err := s.DB.Query(r.Context(), `select address from user_addresses where user_id = $1`, who.UserID)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var a string
		if rows.Scan(&a) == nil && s.AdminWallets[a] {
			return true
		}
	}
	return false
}

// AdminWalletsFrom reads a comma-separated list of wallet addresses.
func AdminWalletsFrom(list string) map[string]bool {
	out := map[string]bool{}
	for _, a := range strings.Split(list, ",") {
		if a = strings.TrimSpace(a); a != "" {
			out[a] = true
		}
	}
	return out
}

func (s *Server) adminUsage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	out := map[string]any{}
	var users, sessions, reports, queued, calls int
	_ = s.DB.QueryRow(ctx, `select (select count(*) from users), (select count(*) from sessions where expires_at > now()),
		(select count(*) from wallets), (select count(*) from wallets where status in ('queued','reading','pricing')),
		(select coalesce(sum(calls), 0) from source_calls where day = current_date)`).Scan(&users, &sessions, &reports, &queued, &calls)
	out["users"], out["sessions"], out["reports"], out["working"], out["calls_today"] = users, sessions, reports, queued, calls
	top := []map[string]any{}
	if rows, err := s.DB.Query(ctx, `select coalesce(w.requested_by, ''), sum(c.calls)::int from wallet_calls c join wallets w on w.id = c.wallet_id
		where c.day = current_date group by 1 order by 2 desc limit 20`); err == nil {
		for rows.Next() {
			var o string
			var n int
			if rows.Scan(&o, &n) == nil {
				top = append(top, map[string]any{"owner": o, "calls": n})
			}
		}
		rows.Close()
	}
	out["top_owners_today"] = top
	out["stopped"] = controls.Killed(ctx, s.DB)
	ok(w, out)
}

// adminStop pauses reading and pricing for everyone (the platform kill switch).
func (s *Server) adminStop(on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := controls.SetKill(r.Context(), s.DB, on); err != nil {
			s.dbFail(w, err)
			return
		}
		ok(w, s.statusObj(r.Context(), whoOf(r)))
	}
}

func (s *Server) adminBlock(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Address string `json:"address"`
		Blocked bool   `json:"blocked"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "bad_body", "Send the user's address.")
		return
	}
	ct, err := s.DB.Exec(r.Context(), `update users set blocked = $2 where address = $1`, body.Address, body.Blocked)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	if body.Blocked {
		_, _ = s.DB.Exec(r.Context(), `delete from sessions where user_id = (select id from users where address = $1)`, body.Address)
	}
	ok(w, map[string]any{"changed": ct.RowsAffected()})
}
