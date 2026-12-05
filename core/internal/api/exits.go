package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/mide-clp/tare/internal/exits"
)

// H7 Plan your exits. A plan is the wallet's own steps for selling a token;
// each sell of the token is matched to a step. Every price here is the
// wallet's own (SOL over tokens of its trades), so this page makes no
// CoinGecko call. The sample wallet is read only: it shows the example plan
// on its tokens and refuses changes.

// exitsListMax is how many tokens the page lists: every token with a plan,
// then the latest traded.
const exitsListMax = 12

// exitToken is one token with its plan (nil without one) matched to the
// wallet's trades of it.
type exitToken struct {
	Mint   string       `json:"mint"`
	Symbol string       `json:"symbol"`
	Held   bool         `json:"held"`
	Plan   *exits.Plan  `json:"plan"`
	Match  exits.Result `json:"match"`
	last   time.Time
}

// exitAccess says whether the caller may change this wallet's plans, and
// why not in plain words.
func (s *Server) exitAccess(wl Wallet) (bool, string) {
	switch {
	case wl.Demo:
		return false, "This is the sample wallet, so its plan is an example and cannot be changed. Check your own wallet to write a plan."
	case s.Info.PublicMode:
		return false, "This copy of Tare is read only, so plans cannot be saved here."
	case !wl.Yours:
		return false, "Only someone who added this wallet can write its plans."
	}
	return true, ""
}

// exitTrades reads the wallet's trades quoted in SOL, by token, oldest
// first, with each token's symbol.
func (s *Server) exitTrades(ctx context.Context, wl Wallet, mint string) (map[string][]exits.Trade, map[string]string, error) {
	where, args := `where s.wallet_id = $1 order by s.block_time, s.id`, []any{wl.ID}
	if mint != "" {
		where, args = `where s.wallet_id = $1 and s.mint = $2 order by s.block_time, s.id`, []any{wl.ID, mint}
	}
	rows, err := s.swapRows(ctx, where, args...)
	if err != nil {
		return nil, nil, err
	}
	by, sym := map[string][]exits.Trade{}, map[string]string{}
	for _, x := range rows {
		if !isSOL(x.quoteMint) || (x.Side != "buy" && x.Side != "sell") {
			continue
		}
		t := exits.Trade{Signature: x.Signature, At: x.At, Side: x.Side, Tokens: x.TokenAmount, SOL: x.quoteAmt}
		if x.priced() && x.CostBps != nil {
			c := *x.CostBps
			t.CostBps = &c
		}
		by[x.Mint] = append(by[x.Mint], t)
		if x.Symbol != nil && *x.Symbol != "" {
			sym[x.Mint] = *x.Symbol
		}
	}
	return by, sym, nil
}

// exitTokens matches each token's plan (the example on the sample) to its
// trades.
func (s *Server) exitTokens(ctx context.Context, wl Wallet, mint string) ([]exitToken, error) {
	return s.exitTokensOf(ctx, wl, mint, mint == "")
}

// exitTokensOf is exitTokens; trim keeps the list to exitsListMax tokens
// (every token with a plan stays).
func (s *Server) exitTokensOf(ctx context.Context, wl Wallet, mint string, trim bool) ([]exitToken, error) {
	by, sym, err := s.exitTrades(ctx, wl, mint)
	if err != nil {
		return nil, err
	}
	plans := map[string]exits.Plan{}
	if !wl.Demo {
		if plans, err = exits.Current(ctx, s.DB, wl.ID); err != nil {
			return nil, err
		}
	}
	out := make([]exitToken, 0, len(by))
	for m, ts := range by {
		x := exitToken{Mint: m, Symbol: sym[m], last: ts[len(ts)-1].At}
		var steps []exits.Step
		if p, found := plans[m]; found {
			x.Plan = &p
			steps = p.Steps
		} else if wl.Demo {
			ex := exits.Example()
			x.Plan = &exits.Plan{Mint: m, Steps: ex, Sentence: exits.Describe(ex)}
			steps = ex
		}
		x.Match = exits.Match(steps, ts)
		if !x.Match.Bought {
			continue // sold with no buy Tare can see: no price to measure from
		}
		x.Held = x.Match.SoldOutAt == nil
		out = append(out, x)
	}
	rank := func(x exitToken) int {
		if x.Plan != nil && !wl.Demo {
			return 0
		}
		return 1
	}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := rank(out[i]), rank(out[j]); a != b {
			return a < b
		}
		return out[i].last.After(out[j].last)
	})
	if trim {
		keep := out[:0]
		for _, x := range out {
			if len(keep) < exitsListMax || (x.Plan != nil && !wl.Demo) {
				keep = append(keep, x)
			}
		}
		out = keep
	}
	return out, nil
}

// exitsList is GET /api/wallets/{id}/exits: the tokens with their plans and
// how each step went, and the count of steps by how they went over every
// token with a plan.
func (s *Server) exitsList(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	toks, err := s.exitTokens(r.Context(), wl, "")
	if err != nil {
		s.dbFail(w, err)
		return
	}
	count := map[string]int{exits.Filled: 0, exits.Waiting: 0, exits.SoldEarly: 0, exits.Missed: 0}
	planned := 0
	for _, x := range toks {
		if x.Plan == nil {
			continue
		}
		planned++
		for k, v := range x.Match.Count {
			count[k] += v
		}
	}
	can, why := s.exitAccess(wl)
	ok(w, map[string]any{"tokens": toks, "planned": planned, "count": count, "example": wl.Demo, "can_edit": can, "edit_words": why,
		"max_steps": exits.MaxSteps,
		"note":      "Prices are the wallet's own: each trade's SOL over its tokens. A step's price is at_multiple times the average buy price since the token was last bought with none held. Each sell is matched to the lowest step not yet matched at or below its multiple. late_min counts from the first of the wallet's own trades at or above the step's price. cost_bps is the sell's trading cost, left empty when its price could not be checked."})
}

// exitsOne is GET /api/wallets/{id}/exits/{mint}: one token's plan, how it
// went, and every earlier version of the plan.
func (s *Server) exitsOne(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	s.sendExit(w, r, wl, r.PathValue("mint"))
}

func (s *Server) sendExit(w http.ResponseWriter, r *http.Request, wl Wallet, mint string) {
	toks, err := s.exitTokens(r.Context(), wl, mint)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	if len(toks) == 0 {
		fail(w, http.StatusNotFound, "no_token", "This wallet has no buy of that token, so there is nothing to plan against.")
		return
	}
	history := []exits.Plan{}
	if !wl.Demo {
		if history, err = exits.History(r.Context(), s.DB, wl.ID, mint); err != nil {
			s.dbFail(w, err)
			return
		}
		if history == nil {
			history = []exits.Plan{}
		}
	}
	can, why := s.exitAccess(wl)
	ok(w, map[string]any{"token": toks[0], "history": history, "example": wl.Demo, "can_edit": can, "edit_words": why, "max_steps": exits.MaxSteps})
}

// exitsPut is PUT /api/wallets/{id}/exits/{mint}: put a new plan in force
// for the token (no steps takes it off). The plan in force is kept as an
// earlier version. Only someone who added the wallet may; the sample wallet
// is read only.
func (s *Server) exitsPut(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	if can, why := s.exitAccess(wl); !can {
		code := "not_yours"
		if wl.Demo {
			code = "sample"
		}
		fail(w, http.StatusForbidden, code, why)
		return
	}
	var body struct {
		Steps []exits.Step `json:"steps"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "bad_plan", "Tare could not read this plan. Send its steps again.")
		return
	}
	if probs := exits.Problems(body.Steps); len(probs) > 0 {
		send(w, http.StatusUnprocessableEntity, map[string]any{"error": probs[0], "code": "plan_rules", "problems": probs,
			"sum_pct": exits.PlannedTotal(body.Steps)})
		return
	}
	mint := r.PathValue("mint")
	var n int
	if err := s.DB.QueryRow(r.Context(), `select count(*) from swaps where wallet_id = $1 and mint = $2 and side = 'buy'`, wl.ID, mint).Scan(&n); err != nil {
		s.dbFail(w, err)
		return
	}
	if n == 0 {
		fail(w, http.StatusNotFound, "no_token", "This wallet has no buy of that token, so there is nothing to plan against.")
		return
	}
	if _, err := exits.Save(r.Context(), s.DB, wl.ID, mint, body.Steps); err != nil {
		if errors.Is(err, exits.ErrSteps) {
			fail(w, http.StatusUnprocessableEntity, "plan_rules", "These steps break the plan rules.")
			return
		}
		s.dbFail(w, err)
		return
	}
	s.sendExit(w, r, wl, mint)
}
