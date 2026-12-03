package api

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/mide-clp/tare/internal/accounts"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/tokencheck"
)

// Token checks one owner may run (each can cost 3 Solana calls and a
// CoinGecko call). An answer from the last 10 minutes is served again
// without counting.
var (
	VisitorCheckLimits = []accounts.Limit{{Kind: "check_hour", N: 20, Window: time.Hour}}
	UserCheckLimits    = []accounts.Limit{{Kind: "check_hour", N: 60, Window: time.Hour}}
	IPCheckLimits      = []accounts.Limit{{Kind: "check_day", N: 200, Window: 24 * time.Hour}}
)

// tokenChecks keeps recent answers, by engine and mint.
var tokenChecks tokencheck.Cache

// checkRetryWords says when a token can be checked again, and what still
// works meanwhile.
func checkRetryWords(d time.Duration) string {
	m := int(math.Ceil(d.Minutes()))
	if m < 1 {
		m = 1
	}
	unit := func(n int, one string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %ss", n, one)
	}
	still := " Tokens checked in the last 10 minutes still open."
	if m <= 60 {
		return "You have checked as many tokens as this hour allows. Try again in " + unit(m, "minute") + "." + still
	}
	return "You have checked as many tokens as today allows. Try again in " + unit(int(math.Ceil(float64(m)/60)), "hour") + "." + still
}

// tokenCheck is H5 Check a token: GET /api/token-check/{mint}. It runs the
// checks Tare can answer today from Solana and CoinGecko and says what
// each found. Nothing about the person asking is kept.
func (s *Server) tokenCheck(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	mint, err := pipeline.CleanAddress(r.PathValue("mint"))
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_mint", "A token address is 32 to 44 letters and numbers. Check it was copied whole.")
		return
	}
	if s.Engine == nil || s.Engine.CG == nil || s.Engine.Chain == nil {
		fail(w, http.StatusServiceUnavailable, "no_source", "Tare cannot check tokens just now. Try again later.")
		return
	}
	sample := s.Engine.Chain.Replaying()
	key := fmt.Sprintf("%p:%s", s.Engine, mint)
	out := func(rep tokencheck.Report, cached bool) {
		res := map[string]any{"report": rep, "cached": cached, "sample": sample, "data_source": "Data by CoinGecko API"}
		if sample {
			res["data_label"] = nilIfEmpty(s.Info.DemoLabel)
		}
		ok(w, res)
	}
	if rep, found := tokenChecks.Get(key); found {
		out(rep, true)
		return
	}

	who := whoOf(r)
	limits := VisitorCheckLimits
	if who.SignedIn() {
		limits = UserCheckLimits
	}
	if s.Accounts != nil {
		good, after, err := s.Accounts.Take(ctx, who.Owner(), limits...)
		if err == nil && good {
			good, after, err = s.Accounts.Take(ctx, "ip:"+who.IPHash, IPCheckLimits...)
		}
		if err != nil {
			s.dbFail(w, err)
			return
		}
		if !good {
			send(w, http.StatusTooManyRequests, map[string]any{"error": checkRetryWords(after), "code": "rate_limited",
				"retry_after_s": int(after.Seconds()) + 1, "signed_in": who.SignedIn()})
			return
		}
	}

	src := tokencheck.Sources{CG: s.Engine.CG, Chain: s.Engine.Chain, Now: s.Engine.Cfg.Now, DexName: dexName}
	rep, err := tokencheck.Run(ctx, src, mint)
	switch {
	case errors.Is(err, tokencheck.ErrSampleOnly):
		fail(w, http.StatusNotFound, "sample_only", "Tare is showing sample data here, so it can check only the tokens the sample wallet traded.")
		return
	case errors.Is(err, tokencheck.ErrNoToken):
		fail(w, http.StatusNotFound, "no_token", "Solana has no token at this address. Check it was copied whole.")
		return
	case errors.Is(err, tokencheck.ErrNotToken):
		fail(w, http.StatusNotFound, "not_token", "This address is not a token. It may be a wallet or a pool: paste the token's own address.")
		return
	case errors.Is(err, tokencheck.ErrNoAnswer):
		fail(w, http.StatusBadGateway, "source", "Tare could not check this token just now: Solana and CoinGecko did not answer. Try again in a minute.")
		return
	case err != nil:
		if s.Engine.Logf != nil {
			s.Engine.Logf("token check: %v", err)
		}
		fail(w, http.StatusBadGateway, "source", "Tare could not check this token just now. Try again in a minute.")
		return
	}
	tokenChecks.Put(key, s.Engine, rep)
	out(rep, false)
}
