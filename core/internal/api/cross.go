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
	"not_in_recording": "Not available in sample data. Your own wallet's report shows it.",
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
		"note": "Matched by the Solana transaction each trade is in: CoinGecko lists a trade once per pool it crossed, Tare once per token bought or sold."}
	if st != "done" {
		if st == "" {
			out["status"] = "pending"
		}
		out["words"] = crossWords[st]
		ok(w, out)
		return
	}
	// Counted in trades, as every other page counts them (one per token bought
	// or sold), and matched by transaction: one transaction can hold two
	// trades, and CoinGecko lists a routed swap once per pool it crossed.
	var tare, cgTx, bothTx, trades, matched, cgOnly int
	err := s.DB.QueryRow(ctx, `with t as (select signature from swaps where wallet_id = $1 and coalesce(left_out_reason, '') not in ('failed_tx', 'early')),
		c as (select distinct tx_hash as signature from cg_wallet_trades where wallet_id = $1)
		select (select count(distinct signature) from t), (select count(*) from c),
			(select count(*) from (select distinct signature from t) d join c using (signature)),
			(select count(*) from t), (select count(*) from t join c using (signature)),
			(select count(*) from c where not exists (select 1 from t where t.signature = c.signature))`, wl.ID).
		Scan(&tare, &cgTx, &bothTx, &trades, &matched, &cgOnly)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	agree := 100.0
	if trades+cgOnly > 0 {
		agree = 100 * float64(matched) / float64(trades+cgOnly)
	}
	onlyTare, onlyCG := []crossRow{}, []crossRow{}
	rows, err := s.DB.Query(ctx, `select distinct on (s.signature) s.signature, s.block_time, s.mint,
		coalesce(s.venue, 'unknown venue') || ', ' || replace(s.status, '_', ' ')
		from swaps s where s.wallet_id = $1 and coalesce(s.left_out_reason, '') not in ('failed_tx', 'early')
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
	// trades: Tare's trades; both: those whose transaction CoinGecko lists;
	// only_coingecko_count: transactions only CoinGecko lists, each counted
	// as one trade; found_by_coingecko: CoinGecko's list in trades (both
	// plus those). The transaction counts stay for the record.
	out["trades"], out["both"], out["only_coingecko_count"] = trades, matched, cgOnly
	out["found_by_tare"], out["found_by_coingecko"], out["agree_pct"] = trades, matched+cgOnly, agree
	out["transactions"] = map[string]int{"tare": tare, "coingecko": cgTx, "both": bothTx}
	out["words"] = crossHeadline(trades, matched, cgOnly)
	out["only_tare"], out["only_coingecko"] = onlyTare, onlyCG
	ok(w, out)
}

// crossHeadline says both sides in one sentence, in trades: "All 56 trades
// Tare found are in CoinGecko's list for this wallet, and CoinGecko lists 1
// more."
func crossHeadline(trades, matched, cgOnly int) string {
	var b string
	switch {
	case trades == 0:
		b = "Tare found no trades in this wallet"
	case matched == trades && trades == 1:
		b = "The 1 trade Tare found is in CoinGecko's list for this wallet"
	case matched == trades:
		b = fmt.Sprintf("All %s trades Tare found are in CoinGecko's list for this wallet", thousands(trades))
	default:
		b = fmt.Sprintf("%s of the %s trades Tare found %s in CoinGecko's list for this wallet", thousands(matched), thousands(trades), isAre(matched))
	}
	if cgOnly > 0 {
		return b + fmt.Sprintf(", and CoinGecko lists %s more.", thousands(cgOnly))
	}
	return b + "."
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

// thousands writes a count with a thousands comma.
func thousands(n int) string {
	s := fmt.Sprintf("%d", n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
