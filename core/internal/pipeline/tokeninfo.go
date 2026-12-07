package pipeline

import (
	"context"

	"github.com/mide-clp/tare/internal/callctx"
)

// TokenInfo reads, 30 a call, the logo and CoinGecko listing of the wallet's
// traded tokens that have none read in the last 7 days. It is background
// work: it stops first at a ceiling, and a page shows a token's first letter
// until its logo is in.
func (e *Engine) TokenInfo(ctx context.Context, id int64) error {
	ctx = callctx.WithBackground(callctx.WithWallet(ctx, id))
	rows, err := e.DB.Query(ctx, `select distinct s.mint from swaps s left join tokens t on t.mint = s.mint
		where s.wallet_id = $1 and (t.info_at is null or t.info_at < now() - interval '7 days') limit 300`, id)
	if err != nil {
		return err
	}
	var ms []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			rows.Close()
			return err
		}
		ms = append(ms, m)
	}
	rows.Close()
	for i := 0; i < len(ms); i += 30 {
		part := ms[i:min(i+30, len(ms))]
		got, err := e.CG.TokensInfo(ctx, part)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, t := range got {
			seen[t.Mint] = true
			if _, err := e.DB.Exec(ctx, `insert into tokens (mint, symbol, name, image_url, coin_id, info_at, fetched_at)
				values ($1, nullif($2, ''), nullif($3, ''), $4, $5, now(), now())
				on conflict (mint) do update set image_url = excluded.image_url, coin_id = excluded.coin_id, info_at = now(),
				symbol = coalesce(tokens.symbol, excluded.symbol), name = coalesce(tokens.name, excluded.name)`,
				t.Mint, t.Symbol, t.Name, t.ImageURL, t.CoinID); err != nil {
				return err
			}
		}
		// a token CoinGecko does not know is not asked about again for 7 days
		for _, m := range part {
			if !seen[m] {
				if _, err := e.DB.Exec(ctx, `insert into tokens (mint, image_url, coin_id, info_at) values ($1, '', '', now())
					on conflict (mint) do update set info_at = now()`, m); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
