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
func (e *Engine) AddWallet(ctx context.Context, address, label string, demo bool, from, to *time.Time) (int64, error) {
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
	err = e.DB.QueryRow(ctx, `insert into wallets (address, label, demo, window_from, window_to) values ($1, $2, $3, $4, $5)
		on conflict (address) do update set label = coalesce(wallets.label, excluded.label) returning id`,
		a, nullStr(CleanLabel(label)), demo, from, to).Scan(&id)
	return id, err
}

// Refresh queues a read of what is new.
func (e *Engine) Refresh(ctx context.Context, id int64) error {
	_, err := e.DB.Exec(ctx, `update wallets set status = 'queued', status_note = null, cg_calls_this_read = 0, cross_check = null, pnl_check = null, updated_at = now() where id = $1 and status in ('ready','error')`, id)
	return err
}
