package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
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
func checkRetryWords(time.Duration) string { return LimitWords }

// tokenCheck is Check a token: GET /api/token-check/{mint}. It runs the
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
	key := fmt.Sprintf("%p:%s", s.Engine, mint)
	out := func(rep tokencheck.Report, cached bool) {
		ok(w, map[string]any{"report": rep, "cached": cached, "data_source": "Data by CoinGecko API"})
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

	src := tokencheck.Sources{CG: s.Engine.CG, Chain: s.Engine.Chain, Now: s.Engine.Cfg.Now, DexName: dexName,
		Symbol: func(mint string) string {
			var sym string
			_ = s.DB.QueryRow(ctx, `select coalesce((select symbol from tokens where mint = $1), '')`, mint).Scan(&sym)
			return sym
		}}
	rep, err := tokencheck.Run(ctx, src, mint)
	switch {
	case errors.Is(err, tokencheck.ErrNoToken):
		fail(w, http.StatusNotFound, "no_token", "Solana has no token at this address. Check it was copied whole.")
		return
	case errors.Is(err, tokencheck.ErrNotToken):
		fail(w, http.StatusNotFound, "not_token", "This address is not a token. It may be a wallet or a pool: paste the token's own address.")
		return
	case s.ceilingWait(w, err):
		return
	case errors.Is(err, tokencheck.ErrNoAnswer):
		fail(w, http.StatusBadGateway, "source", "Tare could not check this token just now. Try again later.")
		return
	case err != nil:
		if s.Engine.Logf != nil {
			s.Engine.Logf("token check: %v", err)
		}
		fail(w, http.StatusBadGateway, "source", "Tare could not check this token just now. Try again in a minute.")
		return
	}
	// an incomplete result is not kept, so the next ask runs the missing checks
	if !rep.Incomplete {
		tokenChecks.Put(key, s.Engine, rep)
		// keep the name, so the token still has it when a source does not answer
		if rep.Symbol != "" && !strings.Contains(rep.Symbol, "…") {
			_, _ = s.DB.Exec(ctx, `insert into tokens (mint, symbol, name, fetched_at) values ($1, $2, nullif($3, ''), now()) on conflict (mint) do update set symbol = coalesce(tokens.symbol, excluded.symbol)`,
				mint, rep.Symbol, rep.Name)
		}
	}
	out(rep, false)
}
