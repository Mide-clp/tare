package api

import (
	"fmt"
	"net/http"
	"time"
)

// crossRow is one transaction found by only one side.
type crossRow struct {
	Signature string    `json:"signature"`
	At        time.Time `json:"at"`
	Token     string    `json:"token"`
	Detail    string    `json:"detail"` // Tare: venue and status; CoinGecko: pool
}

// crossWords are the plain words for a cross-check that did not run.
var crossWords = map[string]string{
	"not_in_recording": "This recording does not hold CoinGecko's own list of the wallet's trades.",
	"unavailable":      "CoinGecko's list of the wallet's trades could not be read for this report.",
	"":                 "Compared once the report is finished.",
}

// crossCheck is F13: GET /api/wallets/{id}/cross-check compares Tare's
// swaps with CoinGecko's own list of the wallet's trades, by transaction.
func (s *Server) crossCheck(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	var status *string
	var at *time.Time
	if err := s.DB.QueryRow(ctx, `select cross_check, cross_check_at from wallets where id = $1`, wl.ID).Scan(&status, &at); err != nil {
		s.dbFail(w, err)
		return
	}
	st := ""
	if status != nil {
		st = *status
	}
	out := map[string]any{"status": st, "checked_at": at, "data_source": "Data by CoinGecko API",
		"note": "Compared by transaction: CoinGecko lists a routed swap once per pool it crossed, Tare once per token bought or sold."}
	if st != "done" {
		if st == "" {
			out["status"] = "pending"
		}
		out["words"] = crossWords[st]
		ok(w, out)
		return
	}
	var tare, cg, both int
	err := s.DB.QueryRow(ctx, `with t as (select distinct signature from swaps where wallet_id = $1 and coalesce(left_out_reason, '') <> 'failed_tx'),
		c as (select distinct tx_hash as signature from cg_wallet_trades where wallet_id = $1)
		select (select count(*) from t), (select count(*) from c), (select count(*) from t join c using (signature))`, wl.ID).Scan(&tare, &cg, &both)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	union := tare + cg - both
	agree := 100.0
	if union > 0 {
		agree = 100 * float64(both) / float64(union)
	}
	onlyTare, onlyCG := []crossRow{}, []crossRow{}
	rows, err := s.DB.Query(ctx, `select distinct on (s.signature) s.signature, s.block_time, s.mint,
		coalesce(s.venue, 'unknown venue') || ', ' || replace(s.status, '_', ' ')
		from swaps s where s.wallet_id = $1 and coalesce(s.left_out_reason, '') <> 'failed_tx'
		and not exists (select 1 from cg_wallet_trades c where c.wallet_id = $1 and c.tx_hash = s.signature)
		order by s.signature, s.block_time limit 500`, wl.ID)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	for rows.Next() {
		var x crossRow
		if rows.Scan(&x.Signature, &x.At, &x.Token, &x.Detail) == nil {
			onlyTare = append(onlyTare, x)
		}
	}
	rows.Close()
	rows, err = s.DB.Query(ctx, `select distinct on (c.tx_hash) c.tx_hash, c.block_time, c.token, 'pool ' || c.pool
		from cg_wallet_trades c where c.wallet_id = $1
		and not exists (select 1 from swaps s where s.wallet_id = $1 and s.signature = c.tx_hash)
		order by c.tx_hash, c.block_time limit 500`, wl.ID)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	for rows.Next() {
		var x crossRow
		var at *time.Time
		if rows.Scan(&x.Signature, &at, &x.Token, &x.Detail) == nil {
			if at != nil {
				x.At = *at
			}
			onlyCG = append(onlyCG, x)
		}
	}
	rows.Close()
	out["found_by_tare"], out["found_by_coingecko"], out["both"], out["agree_pct"] = tare, cg, both, agree
	out["words"] = fmt.Sprintf("%d found by Tare, %d by CoinGecko, %.1f%% agree.", tare, cg, agree)
	out["only_tare"], out["only_coingecko"] = onlyTare, onlyCG
	ok(w, out)
}
