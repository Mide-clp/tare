package pipeline

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/tare/internal/solana/decode"
)

// ErrBadAddress is the plain-words refusal of a string that is not a Solana address.
var ErrBadAddress = errors.New("That is not a Solana address.")

// CleanAddress trims a pasted address and checks it is 32 bytes of base58.
func CleanAddress(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len(s) < 32 || len(s) > 44 {
		return "", ErrBadAddress
	}
	b, err := decode.FromBase58(s)
	if err != nil || len(b) != 32 {
		return "", ErrBadAddress
	}
	return s, nil
}

// CleanLabel keeps a label short and printable.
func CleanLabel(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r != 127 {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if len([]rune(out)) > 40 {
		out = string([]rune(out)[:40])
	}
	return out
}

// AddWallet stores an address and queues its read. Adding one already
// there returns it.
func (e *Engine) AddWallet(ctx context.Context, address, label string, from, to *time.Time) (int64, error) {
	a, err := CleanAddress(address)
	if err != nil {
		return 0, err
	}
	var id int64
	err = e.DB.QueryRow(ctx, `select id from wallets where address = $1`, a).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != pgx.ErrNoRows {
		return 0, err
	}
	err = e.DB.QueryRow(ctx, `insert into wallets (address, label, window_from, window_to) values ($1, $2, $3, $4)
		on conflict (address) do update set label = coalesce(wallets.label, excluded.label) returning id`,
		a, nullStr(CleanLabel(label)), from, to).Scan(&id)
	return id, err
}

// Reach asks for a report that starts at want (a longer period was chosen):
// the reader pages the wallet's history back from where it stops, within
// maxTxs, and the trades gained are priced. It reports whether anything was
// asked: a start the report already covers, or one already asked for, is not
// (unless that read stopped short at a cap that has since been raised).
func (e *Engine) Reach(ctx context.Context, id int64, want time.Time, maxTxs int) (bool, error) {
	tag, err := e.DB.Exec(ctx, `update wallets set want_from = $2, max_txs = greatest(max_txs, $3), extending = true,
		status = case when status in ('ready', 'error', 'reading', 'pricing') then 'queued' else status end,
		status_note = null, resume_at = null, updated_at = now()
		where id = $1 and (window_from is null or $2 < window_from - interval '1 day')
		and (want_from is null or $2 < want_from - interval '1 day'
			or (status = 'ready' and window_from > want_from + interval '1 day' and txs_read < greatest(max_txs, $3)))`, id, want, maxTxs)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	// The longer read starts with a fresh count of price calls, and trades an
	// earlier read left unchecked at its cap wait again with the older ones.
	if _, err := e.DB.Exec(ctx, `update wallets set cg_calls_this_read = 0 where id = $1`, id); err != nil {
		return true, err
	}
	if _, err := e.DB.Exec(ctx, `delete from position_log p using swaps s where s.wallet_id = $1 and s.left_out_reason = 'call_budget'
		and p.wallet_id = $1 and p.signature = s.signature and p.mint = s.mint`, id); err != nil {
		return true, err
	}
	if _, err := e.DB.Exec(ctx, `delete from benchmarks b using swaps s where s.wallet_id = $1 and s.left_out_reason = 'call_budget' and b.swap_id = s.id`, id); err != nil {
		return true, err
	}
	if _, err := e.DB.Exec(ctx, `update swaps set status = 'pending', left_out_reason = null where wallet_id = $1 and left_out_reason = 'call_budget'`, id); err != nil {
		return true, err
	}
	return true, nil
}

// Refresh queues a read of what is new.
func (e *Engine) Refresh(ctx context.Context, id int64) error {
	tx, err := e.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `update wallets set status = 'queued', status_note = null, resume_at = null, cg_calls_this_read = 0, cross_check = null, pnl_check = null, updated_at = now() where id = $1 and status in ('ready','error')`, id)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	// A fresh allowance retries the swaps the last read's cap left out: their
	// placeholder cost-basis rows (no dollar value) and empty benchmarks go,
	// and pricing writes them again.
	if _, err := tx.Exec(ctx, `delete from position_log p using swaps s where s.wallet_id = $1 and s.left_out_reason = 'call_budget'
		and p.wallet_id = $1 and p.signature = s.signature and p.mint = s.mint`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `delete from benchmarks b using swaps s where s.wallet_id = $1 and s.left_out_reason = 'call_budget' and b.swap_id = s.id`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update swaps set status = 'pending', left_out_reason = null where wallet_id = $1 and left_out_reason = 'call_budget'`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
