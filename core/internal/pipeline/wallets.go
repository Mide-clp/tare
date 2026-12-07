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

// Reach asks for a longer period, back to want. The report's dates move
// back at once and the trades already stored there are shown and priced; only
// a period older than the stored history reads, and then only the missing
// older part (from the oldest transaction back, within maxTxs). It reports
// whether anything changed.
func (e *Engine) Reach(ctx context.Context, id int64, want time.Time, maxTxs int) (bool, error) {
	var from, reviewFrom *time.Time
	var status string
	var stored, cap int
	var listing bool
	if err := e.DB.QueryRow(ctx, `select window_from, review_from, status, txs_read, greatest(max_txs, $2), list_before is not null from wallets where id = $1`, id, maxTxs).
		Scan(&from, &reviewFrom, &status, &stored, &cap, &listing); err != nil {
		return false, err
	}
	if from != nil && !want.Before(from.Add(-24*time.Hour)) {
		return false, nil // the report covers it already
	}
	// the stored history reaches the period, or nothing more may be read:
	// a filter on what is stored
	covered := reviewFrom != nil && !reviewFrom.After(want.Add(24*time.Hour))
	spent := cap > 0 && stored >= cap
	read := !covered && !spent && status != "queued" && !listing
	if listing {
		// the read under way lists back to the new start
		if _, err := e.DB.Exec(ctx, `update wallets set list_stop = least(list_stop, $2) where id = $1`, id, want); err != nil {
			return false, err
		}
	}
	tag, err := e.DB.Exec(ctx, `update wallets set want_from = least(coalesce(want_from, $2::timestamptz), $2::timestamptz),
		max_txs = greatest(max_txs, $3), extending = true, status_note = null, updated_at = now(),
		status = case when $4 then 'queued' else status end, resume_at = case when $4 then null else resume_at end
		where id = $1`, id, want, maxTxs, read)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	if err := e.widen(ctx, id, want); err != nil {
		return true, err
	}
	if read {
		// the longer read starts with a fresh count of price calls, and
		// trades an earlier read left unchecked at its cap wait again
		if err := e.retryCapped(ctx, id); err != nil {
			return true, err
		}
	} else if status != "queued" && status != "reading" {
		// what the stored part adds is priced in the background; the report
		// shows it at once
		if _, err := e.DB.Exec(ctx, `update wallets set status = 'pricing', resume_at = null, cg_calls_this_read = 0
			where id = $1 and resume_at is null and exists (select 1 from swaps where wallet_id = $1 and status = 'pending')`, id); err != nil {
			return true, err
		}
		// nothing to price: it is done as it is asked
		if _, err := e.DB.Exec(ctx, `update wallets set extending = false where id = $1 and status = 'ready'
			and not exists (select 1 from swaps where wallet_id = $1 and status = 'pending')`, id); err != nil {
			return true, err
		}
	}
	return true, nil
}

// retryCapped clears a wallet's count of price calls and queues again the
// trades an earlier read's cap left unchecked.
func (e *Engine) retryCapped(ctx context.Context, id int64) error {
	if _, err := e.DB.Exec(ctx, `update wallets set cg_calls_this_read = 0 where id = $1`, id); err != nil {
		return err
	}
	if _, err := e.DB.Exec(ctx, `delete from position_log p using swaps s where s.wallet_id = $1 and s.left_out_reason = 'call_budget'
		and p.wallet_id = $1 and p.signature = s.signature and p.mint = s.mint`, id); err != nil {
		return err
	}
	if _, err := e.DB.Exec(ctx, `delete from benchmarks b using swaps s where s.wallet_id = $1 and s.left_out_reason = 'call_budget' and b.swap_id = s.id`, id); err != nil {
		return err
	}
	_, err := e.DB.Exec(ctx, `update swaps set status = 'pending', left_out_reason = null where wallet_id = $1 and left_out_reason = 'call_budget'`, id)
	return err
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
