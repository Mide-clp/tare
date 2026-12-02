package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/swaps"
)

// Read reads a wallet's transactions it does not have yet: on the first
// read, back to the start of its window; after that, everything newer than
// the newest signature read.
func (e *Engine) Read(ctx context.Context, id int64) error {
	var addr string
	var cursor *string
	var from *time.Time
	if err := e.DB.QueryRow(ctx, `select address, cursor_sig, window_from from wallets where id = $1`, id).Scan(&addr, &cursor, &from); err != nil {
		return err
	}
	now := e.Cfg.Now()
	if from == nil {
		f := now.Add(-e.Cfg.Window)
		from = &f
		if _, err := e.DB.Exec(ctx, `update wallets set window_from = $2, window_to = $3 where id = $1`, id, f, now); err != nil {
			return err
		}
	}
	var runID int64
	kind := "backfill"
	if cursor != nil {
		kind = "follow"
	}
	if err := e.DB.QueryRow(ctx, `insert into reader_runs (wallet_id, kind) values ($1, $2) returning id`, id, kind).Scan(&runID); err != nil {
		return err
	}
	if _, err := e.DB.Exec(ctx, `update wallets set status = 'reading', status_note = null, updated_at = now() where id = $1`, id); err != nil {
		return err
	}

	// Page the signatures.
	var sigs []chain.Sig
	before := ""
	until := ""
	if cursor != nil {
		until = *cursor
	}
	for page := 0; page < 50; page++ {
		ps, err := e.Chain.Signatures(ctx, addr, before, until, chain.PageSize)
		if err != nil {
			e.endRun(ctx, runID, 0, err)
			return err
		}
		stop := len(ps) < chain.PageSize
		for _, s := range ps {
			if at := s.At(); !at.IsZero() && at.Before(*from) {
				stop = true
				break
			}
			sigs = append(sigs, s)
		}
		if stop || len(ps) == 0 {
			break
		}
		before = ps[len(ps)-1].Signature
		if e.Cfg.MaxTxs > 0 && len(sigs) >= e.Cfg.MaxTxs {
			break
		}
	}
	if e.Cfg.MaxTxs > 0 && len(sigs) > e.Cfg.MaxTxs {
		sigs = sigs[:e.Cfg.MaxTxs]
	}
	// Which are new.
	have := map[string]bool{}
	rows, err := e.DB.Query(ctx, `select signature from txs where wallet_id = $1`, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		have[s] = true
	}
	rows.Close()
	var todo []chain.Sig
	for _, s := range sigs {
		if !have[s.Signature] {
			todo = append(todo, s)
		}
	}
	if _, err := e.DB.Exec(ctx, `update wallets set txs_total = txs_read + $2, updated_at = now() where id = $1`, id, len(todo)); err != nil {
		return err
	}

	// Fetch and store, at most InFlight at once.
	sem := make(chan struct{}, e.Cfg.InFlight)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	read := 0
	for _, s := range todo {
		s := s
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			raw, err := e.Chain.Transaction(ctx, s.Signature)
			if err == nil && raw == nil {
				err = fmt.Errorf("transaction not found")
			}
			if err == nil {
				err = e.storeTx(ctx, id, addr, s, raw)
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				return
			}
			read++
			if read%10 == 0 {
				_, _ = e.DB.Exec(ctx, `update wallets set txs_read = (select count(*) from txs where wallet_id = $1), updated_at = now() where id = $1`, id)
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		e.endRun(ctx, runID, read, firstErr)
		return firstErr
	}
	newest, oldest := "", ""
	if len(sigs) > 0 {
		newest, oldest = sigs[0].Signature, sigs[len(sigs)-1].Signature
	}
	_, err = e.DB.Exec(ctx, `update wallets set status = 'pricing',
		txs_read = (select count(*) from txs where wallet_id = $1),
		txs_total = (select count(*) from txs where wallet_id = $1),
		swaps_found = (select count(*) from swaps where wallet_id = $1),
		cursor_sig = coalesce(nullif($2, ''), cursor_sig), oldest_sig = coalesce(oldest_sig, nullif($3, '')),
		window_to = greatest(window_to, $4), updated_at = now() where id = $1`, id, newest, oldest, now)
	e.endRun(ctx, runID, read, nil)
	return err
}

func (e *Engine) endRun(ctx context.Context, runID int64, n int, err error) {
	var msg *string
	if err != nil {
		m := "The Solana node did not answer."
		msg = &m
	}
	_, _ = e.DB.Exec(ctx, `update reader_runs set finished_at = now(), txs_read = $2, error = $3 where id = $1`, runID, n, msg)
}

// storeTx derives one transaction and stores it with its ledger rows and
// swaps, in one database transaction.
func (e *Engine) storeTx(ctx context.Context, id int64, addr string, s chain.Sig, raw json.RawMessage) error {
	f, err := swaps.Derive(raw, addr, e.Labels)
	if err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	if f.BlockTime.IsZero() {
		f.BlockTime = s.At()
	}
	sum := sha256.Sum256(raw)
	tx, err := e.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var after *int64
	if f.SOLAfter >= 0 {
		after = &f.SOLAfter
	}
	ct, err := tx.Exec(ctx, `insert into txs (wallet_id, signature, slot, block_time, failed, fee_lamports, fee_payer, route, sol_delta, sol_after, raw, raw_hash)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) on conflict do nothing`,
		id, f.Signature, f.Slot, f.BlockTime, f.Failed, f.FeeLamports, f.FeePayer, nullStr(f.Route.Label()), f.SOLDelta, after, raw, hex.EncodeToString(sum[:]))
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return nil // already stored by another read
	}
	for _, en := range f.Entries {
		if _, err := tx.Exec(ctx, `insert into ledger (wallet_id, signature, at, kind, mint, amount_raw, decimals, counterparty_hash, venue)
			values ($1, $2, $3, $4, $5, $6::numeric, $7, $8, $9)`,
			id, f.Signature, f.BlockTime, string(en.Kind), en.Mint, en.AmountRaw, en.Decimals, nullStr(e.Hash.Hash(en.Counterparty)), nullStr(en.Venue)); err != nil {
			return err
		}
		if (en.Kind == swaps.KindTransferIn || en.Kind == swaps.KindTransferOut) && en.Mint != "" {
			side := "in"
			q := en.AmountRaw
			if en.Kind == swaps.KindTransferOut {
				side = "out"
				q = q[1:]
			}
			if _, err := tx.Exec(ctx, `insert into position_log (wallet_id, mint, signature, side, qty_raw, decimals, usd, at)
				values ($1, $2, $3, $4, $5::numeric, $6, null, $7) on conflict do nothing`, id, en.Mint, f.Signature, side, q, en.Decimals, f.BlockTime); err != nil {
				return err
			}
		}
	}
	router := ""
	if f.Route.Router != "" {
		router = f.Route.Router
	}
	for _, l := range f.Legs {
		status := "pending"
		var reason *string
		if l.LeftOut != "" {
			status = "left_out"
			r := l.LeftOut
			reason = &r
		}
		multi := f.Route.Hops > 1
		if _, err := tx.Exec(ctx, `insert into swaps (wallet_id, signature, mint, side, token_raw, token_decimals, quote_mint, quote_raw,
			quote_decimals, swap_price, slot, block_time, router, venue, venue_program, route_label, multi_pool,
			fee_base, fee_priority, tip, front_end_fee, rent_delta, status, left_out_reason)
			values ($1,$2,$3,$4,$5::numeric,$6,$7,$8::numeric,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24)
			on conflict do nothing`,
			id, f.Signature, l.Mint, l.Side, l.TokenRaw, l.TokenDecimals, l.QuoteMint, l.QuoteRaw, l.QuoteDecimals, nullF(l.Price()),
			f.Slot, f.BlockTime, nullStr(router), nullStr(f.Route.Venue), nullStr(f.Route.VenueProgram), nullStr(f.Route.Label()), multi,
			l.FeeBase, l.FeePriority, l.Tip, l.FrontEndFee, l.RentDelta, status, reason); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func nullStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nullF(f float64) *float64 {
	if f == 0 {
		return nil
	}
	return &f
}
