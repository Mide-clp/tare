package pipeline

import (
	"context"
	"time"

	"github.com/mide-clp/tare/internal/callctx"
	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/solana/decode"
)

// TokenHistoryMax is the most older transactions one token's history adds.
const TokenHistoryMax = 2000

// TokenHistorySince is when a token's history began to take in every transaction of the wallet's accounts for it.
// A history listed before then kept only the transactions older than the wallet's own, so it is listed once more.
var TokenHistorySince = time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)

// ReadTokenHistory reads the wallet's history with one token back to its first trade.
// It applies when that trade is older than the wallet's stored history.
// It finds the wallet's accounts for the token in the stored transactions.
// It lists their older signatures and queues them for the wallet's read.
// It runs once for each token (token_history), and once more for one listed before TokenHistorySince.
// The wallet's normal read and pricing do the rest.
// It returns how many transactions it queued.
func (e *Engine) ReadTokenHistory(ctx context.Context, id int64, mint string) (int, error) {
	tag, err := e.DB.Exec(ctx, `insert into token_history (wallet_id, mint) values ($1, $2) on conflict (wallet_id, mint) do update
		set listed_at = null where token_history.listed_at < $3`, id, mint, TokenHistorySince)
	if err != nil || tag.RowsAffected() == 0 {
		return 0, err // asked before
	}
	ctx = callctx.WithWallet(ctx, id)
	n, from, err := e.listTokenHistory(ctx, id, mint)
	if _, uerr := e.DB.Exec(ctx, `update token_history set listed_at = now(), from_ts = $3, queued = $4 where wallet_id = $1 and mint = $2`,
		id, mint, from, n); uerr != nil && err == nil {
		err = uerr
	}
	if err != nil {
		// asked again on a later visit
		_, _ = e.DB.Exec(ctx, `delete from token_history where wallet_id = $1 and mint = $2`, id, mint)
		return 0, err
	}
	if n > 0 {
		// the wallet reads them next, then prices what they add
		if _, err := e.DB.Exec(ctx, `update wallets set status = 'reading', extending = true, updated_at = now()
			where id = $1 and status in ('ready', 'pricing')`, id); err != nil {
			return n, err
		}
	}
	return n, nil
}

func (e *Engine) listTokenHistory(ctx context.Context, id int64, mint string) (int, *time.Time, error) {
	var addr string
	var oldest *time.Time
	if err := e.DB.QueryRow(ctx, `select w.address, (select min(t.block_time) from txs t where t.wallet_id = w.id
			and not exists (select 1 from token_sigs k where k.wallet_id = t.wallet_id and k.signature = t.signature))
		from wallets w where w.id = $1`, id).Scan(&addr, &oldest); err != nil || oldest == nil {
		return 0, nil, err
	}
	accts, err := e.tokenAccounts(ctx, id, addr, mint)
	if err != nil || len(accts) == 0 {
		return 0, nil, err
	}
	// every transaction of those accounts the wallet does not have and will not read anyway:
	// the older ones, and any a sender made that the wallet's own list leaves out
	var fresh []chain.Sig
	var from *time.Time
	for _, a := range accts {
		before := ""
		for len(fresh) < TokenHistoryMax {
			page, err := e.Chain.Signatures(ctx, a, before, "", chain.PageSize)
			if err != nil {
				return 0, nil, err
			}
			sigs := make([]string, len(page))
			for i, s := range page {
				sigs[i] = s.Signature
			}
			have := map[string]bool{}
			rows, err := e.DB.Query(ctx, `select signature from txs where wallet_id = $1 and signature = any($2)
				union select signature from sig_queue where wallet_id = $1 and signature = any($2)`, id, sigs)
			if err != nil {
				return 0, nil, err
			}
			for rows.Next() {
				var g string
				if err := rows.Scan(&g); err != nil {
					rows.Close()
					return 0, nil, err
				}
				have[g] = true
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return 0, nil, err
			}
			for _, s := range page {
				at := s.At()
				if at.IsZero() || have[s.Signature] || len(fresh) >= TokenHistoryMax {
					continue
				}
				have[s.Signature] = true
				fresh = append(fresh, s)
				if from == nil || at.Before(*from) {
					from = &at
				}
			}
			if len(page) < chain.PageSize {
				break
			}
			before = page[len(page)-1].Signature
		}
	}
	for _, s := range fresh {
		if _, err := e.DB.Exec(ctx, `insert into token_sigs (wallet_id, signature, mint) values ($1, $2, $3) on conflict do nothing`, id, s.Signature, mint); err != nil {
			return 0, nil, err
		}
	}
	if err := e.queue(ctx, id, fresh); err != nil {
		return 0, nil, err
	}
	return len(fresh), from, nil
}

// tokenAccounts is the wallet's accounts for the token, from the token
// balances of the transactions Tare has of its trades.
func (e *Engine) tokenAccounts(ctx context.Context, id int64, addr, mint string) ([]string, error) {
	rows, err := e.DB.Query(ctx, `select t.raw from txs t where t.wallet_id = $1 and t.raw is not null and t.signature in
		(select signature from swaps where wallet_id = $1 and mint = $2) order by t.block_time limit 10`, id, mint)
	if err != nil {
		return nil, err
	}
	var raws [][]byte
	for rows.Next() {
		var r []byte
		if err := rows.Scan(&r); err != nil {
			rows.Close()
			return nil, err
		}
		raws = append(raws, r)
	}
	rows.Close()
	seen := map[string]bool{}
	var out []string
	for _, r := range raws {
		tx, err := decode.ParseNotification(r)
		if err != nil {
			continue
		}
		for _, b := range append(append([]decode.TokenBalance{}, tx.Meta.PreTokenBalances...), tx.Meta.PostTokenBalances...) {
			if b.Mint != mint || b.Owner != addr || b.AccountIndex < 0 || b.AccountIndex >= len(tx.Accounts) {
				continue
			}
			if a := tx.Accounts[b.AccountIndex]; !seen[a] {
				seen[a] = true
				out = append(out, a)
			}
		}
	}
	return out, nil
}
