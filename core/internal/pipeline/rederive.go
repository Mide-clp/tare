package pipeline

import (
	"context"

	"github.com/mide-clp/tare/internal/store"
	"github.com/mide-clp/tare/internal/swaps"
)

// DeriveVersion changes when swaps.Derive reads a stored transaction
// differently. On the first start after a change, Rederive reads the stored
// trades of users' reports again.
const DeriveVersion = "2: outside payments (F18)"

// Rederive applies today's Derive to the trades already stored: a trade
// that paid an outside account gets its payments, its price without them,
// and is priced again.
func (e *Engine) Rederive(ctx context.Context) error {
	// one amount shared by several tokens, stored whole on each: split it (at every start, so rows stored before splitting are split)
	if err := e.SplitAll(ctx); err != nil {
		return err
	}
	var last string
	if _, err := store.GetState(ctx, e.DB, "derive_version", &last); err != nil {
		return err
	}
	if last == DeriveVersion {
		return nil
	}
	type one struct {
		id   int64
		addr string
		sig  string
		raw  []byte
	}
	rows, err := e.DB.Query(ctx, `select t.wallet_id, w.address, t.signature, t.raw from txs t join wallets w on w.id = t.wallet_id
		where not t.failed and t.fee_payer
		and exists (select 1 from swaps s where s.wallet_id = t.wallet_id and s.signature = t.signature)`)
	if err != nil {
		return err
	}
	var all []one
	for rows.Next() {
		var x one
		if err := rows.Scan(&x.id, &x.addr, &x.sig, &x.raw); err != nil {
			rows.Close()
			return err
		}
		all = append(all, x)
	}
	rows.Close()
	touched := map[int64]bool{}
	n := 0
	for _, x := range all {
		f, err := swaps.Derive(x.raw, x.addr, e.Labels)
		if err != nil || len(f.Payments) == 0 {
			continue
		}
		tx, err := e.DB.Begin(ctx)
		if err != nil {
			return err
		}
		if err := insertPayments(ctx, tx, e.Hash, x.id, f); err != nil {
			tx.Rollback(ctx)
			return err
		}
		for _, l := range f.Legs {
			if _, err := tx.Exec(ctx, `update swaps set quote_raw = $4::numeric, swap_price = $5, front_end_fee = $6, tx_quote_raw = null
				where wallet_id = $1 and signature = $2 and mint = $3`,
				x.id, x.sig, l.Mint, l.QuoteRaw, nullF(l.Price()), l.FrontEndFee); err != nil {
				tx.Rollback(ctx)
				return err
			}
		}
		if _, err := tx.Exec(ctx, `delete from benchmarks b using swaps s where b.swap_id = s.id and s.wallet_id = $1 and s.signature = $2 and s.status = 'priced'`, x.id, x.sig); err != nil {
			tx.Rollback(ctx)
			return err
		}
		if _, err := tx.Exec(ctx, `update swaps set status = 'pending' where wallet_id = $1 and signature = $2 and status = 'priced'`, x.id, x.sig); err != nil {
			tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		touched[x.id] = true
		n++
	}
	for id := range touched {
		if _, err := e.DB.Exec(ctx, `update wallets set status = 'pricing', updated_at = now() where id = $1 and status = 'ready'`, id); err != nil {
			return err
		}
	}
	e.Logf("derived again: %d stored trades paid an outside account, in %d reports", n, len(touched))
	// a shared transaction derived again holds its whole amount on each token: split it again
	if err := e.SplitAll(ctx); err != nil {
		return err
	}
	return store.SetState(ctx, e.DB, "derive_version", DeriveVersion)
}
