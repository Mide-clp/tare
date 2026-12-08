package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/mide-clp/tare/internal/apps"
	"github.com/mide-clp/tare/internal/callctx"
	"sync"
	"time"

	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/store"
	"github.com/mide-clp/tare/internal/swaps"
)

// Read does one bounded step of a wallet's read. A queued wallet first
// lists its signatures it does not have yet (on the first read, back to the
// start of its window, at most the wallet's max_txs; after that, everything
// newer than the newest read) into sig_queue. Each step then fetches at
// most ReadBatch transactions from the queue, so one long wallet never
// holds up the others. When the queue is empty the wallet moves to pricing.
// NoTradesAfter is how many transactions without a trade end a read early.
const NoTradesAfter = 300

// FirstBatch is the size of a wallet's first read step.
const FirstBatch = 40

func (e *Engine) Read(ctx context.Context, id int64) error {
	ctx = callctx.WithWallet(ctx, id)
	var addr, status string
	var cursor *string
	var from *time.Time
	var maxTxs, stored int
	if err := e.DB.QueryRow(ctx, `select address, status, cursor_sig, window_from, max_txs, txs_read from wallets where id = $1`, id).
		Scan(&addr, &status, &cursor, &from, &maxTxs, &stored); err != nil {
		return err
	}
	if e.Cfg.MaxTxs > 0 && (maxTxs <= 0 || maxTxs > e.Cfg.MaxTxs) {
		maxTxs = e.Cfg.MaxTxs
	}
	now := e.Cfg.Now()
	if status == "queued" {
		if err := e.listSignatures(ctx, id, addr, cursor, from, maxTxs, now); err != nil {
			return err
		}
	}

	type queued struct {
		sig  string
		slot int64
		at   *time.Time
	}
	// the older history is listed a page at a time, ahead of the fetching
	var inQueue, listing int
	if err := e.DB.QueryRow(ctx, `select (select count(*) from sig_queue where wallet_id = $1), (select count(*) from wallets where id = $1 and list_before is not null)`, id).
		Scan(&inQueue, &listing); err != nil {
		return err
	}
	if listing > 0 && inQueue < 2*e.Cfg.ReadBatch {
		if _, err := e.listOlder(ctx, id, addr, maxTxs); err != nil {
			return err
		}
	}
	// a wallet's first step is short, so its first trades show in seconds
	batch := e.Cfg.ReadBatch
	if stored == 0 {
		batch = min(batch, FirstBatch)
	}
	rows, err := e.DB.Query(ctx, `select signature, slot, block_time from sig_queue where wallet_id = $1 order by slot desc, signature limit $2`, id, batch)
	if err != nil {
		return err
	}
	var todo []queued
	for rows.Next() {
		var q queued
		if err := rows.Scan(&q.sig, &q.slot, &q.at); err != nil {
			rows.Close()
			return err
		}
		todo = append(todo, q)
	}
	rows.Close()

	// fetch the batch, then parse and write it, each step timed
	raws := make([]json.RawMessage, len(todo))
	errs := make([]error, len(todo))
	start := time.Now()
	// in parts fetched side by side, each a batch request where the node takes them
	part := max(1, (len(todo)+e.Cfg.InFlight-1)/e.Cfg.InFlight)
	sem := make(chan struct{}, e.Cfg.InFlight)
	var wg sync.WaitGroup
	for lo := 0; lo < len(todo); lo += part {
		hi := min(lo+part, len(todo))
		sigs := make([]string, 0, hi-lo)
		for _, q := range todo[lo:hi] {
			sigs = append(sigs, q.sig)
		}
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			r, es := e.Chain.Transactions(ctx, sigs)
			copy(raws[lo:hi], r)
			copy(errs[lo:hi], es)
		}()
	}
	wg.Wait()
	if len(todo) > 0 {
		e.timeStep(ctx, id, StepFetch, len(todo), len(todo), time.Since(start))
	}

	var mu sync.Mutex
	var firstErr error
	var parseT, writeT time.Duration
	sem = make(chan struct{}, e.Cfg.InFlight)
	for i, q := range todo {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			raw, err := raws[i], errs[i]
			if err == nil && raw == nil {
				err = fmt.Errorf("transaction not found")
			}
			var pt, wt time.Duration
			if err == nil {
				s := chain.Sig{Signature: q.sig, Slot: q.slot}
				if q.at != nil {
					bt := q.at.Unix()
					s.BlockTime = &bt
				}
				pt, wt, err = e.storeTx(ctx, id, addr, s, raw)
			}
			if errors.Is(err, errUndecodable) {
				// one transaction Tare cannot read is left out and counted,
				// not a reason to stop the wallet
				e.Logf("wallet %d: left out one transaction: %v", id, err)
				_, err = e.DB.Exec(ctx, `update wallets set txs_skipped = txs_skipped + 1 where id = $1`, id)
			}
			if err == nil {
				_, err = e.DB.Exec(ctx, `delete from sig_queue where wallet_id = $1 and signature = $2`, id, q.sig)
			}
			mu.Lock()
			parseT += pt
			writeT += wt
			if err != nil && firstErr == nil {
				firstErr = err
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	if len(todo) > 0 {
		e.timeStep(ctx, id, StepParse, 0, len(todo), parseT)
		e.timeStep(ctx, id, StepWrite, 0, len(todo), writeT)
	}
	if firstErr != nil {
		return firstErr
	}
	var left, read, found int
	if err := e.DB.QueryRow(ctx, `select (select count(*) from sig_queue where wallet_id = $1), (select count(*) from txs where wallet_id = $1),
		(select count(*) from swaps where wallet_id = $1)`, id).Scan(&left, &read, &found); err != nil {
		return err
	}
	// A wallet with no trade in its latest NoTradesAfter transactions (one
	// that pays fees for others, say) stops there rather than reading on for
	// minutes to say nothing.
	if found == 0 && read >= NoTradesAfter {
		if _, err := e.DB.Exec(ctx, `delete from sig_queue where wallet_id = $1`, id); err != nil {
			return err
		}
		if _, err := e.DB.Exec(ctx, `update wallets set list_before = null where id = $1`, id); err != nil {
			return err
		}
		left = 0
	}
	var more bool
	if err := e.DB.QueryRow(ctx, `select list_before is not null from wallets where id = $1`, id).Scan(&more); err != nil {
		return err
	}
	next := "reading"
	if left == 0 && !more {
		next = "pricing"
	}
	_, err = e.DB.Exec(ctx, `update wallets set status = $2,
		txs_read = (select count(*) from txs where wallet_id = $1),
		txs_total = (select count(*) from txs where wallet_id = $1) + $3,
		swaps_found = (select count(*) from swaps where wallet_id = $1 and `+NotEarly+`), updated_at = now() where id = $1`, id, next, left)
	return err
}

// Early is the left-out reason of a trade read for the review only, before
// the report's window; NotEarly is the SQL condition that leaves those out
// of every count of the report.
const Early = "early"

// NotEarly leaves the review-only trades out of a count of swaps.
const NotEarly = `coalesce(left_out_reason, '') <> 'early'`

// listSignatures starts a read.
// It puts the signatures since the last read into sig_queue immediately.
// listOlder lists the older history, one page in each read step, newest first.
// The older history goes back to the start of the period, within the wallet's cap.
// Thus fetching starts after the first page, and the newest trades show first.
func (e *Engine) listSignatures(ctx context.Context, id int64, addr string, cursor *string, from *time.Time, maxTxs int, now time.Time) error {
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
	var oldestSig *string
	var reviewFrom, want *time.Time
	if err := e.DB.QueryRow(ctx, `select oldest_sig, review_from, want_from from wallets where id = $1`, id).Scan(&oldestSig, &reviewFrom, &want); err != nil {
		e.endRun(ctx, runID, 0, err)
		return err
	}
	// The review reads back further than the report (ReviewWindow), within
	// the same cap; a longer period chosen reads back to its start.
	target := now.Add(-e.Cfg.ReviewWindow)
	if target.After(*from) {
		target = *from
	}
	if want != nil && want.Before(target) {
		target = *want
	}
	// The report's own dates move back to the period chosen at once: the
	// trades already stored there are priced like the rest, the older ones as
	// they are read.
	if want != nil && want.Before(*from) {
		if err := e.widen(ctx, id, *want); err != nil {
			e.endRun(ctx, runID, 0, err)
			return err
		}
	}
	var sigs []chain.Sig
	var before *string // where the older listing goes on from; nil: nothing older to list
	if cursor != nil {
		// new since the last read, back to it
		var err error
		if sigs, _, err = e.listPages(ctx, id, addr, "", *cursor, *from, maxTxs); err != nil {
			e.endRun(ctx, runID, 0, err)
			return err
		}
		// the stored history stops short of the target: the missing older
		// part is listed from its oldest transaction back
		if oldestSig != nil && (reviewFrom == nil || target.Before(reviewFrom.Add(-time.Hour))) {
			before = oldestSig
		}
	} else {
		// a first read: the newest page now, the older ones a step at a time
		ps, done, err := e.listPage(ctx, id, addr, "", target, maxTxs)
		if err != nil {
			e.endRun(ctx, runID, 0, err)
			return err
		}
		sigs = ps
		if !done && len(ps) > 0 {
			before = &ps[len(ps)-1].Signature
		}
		reached := target
		if before != nil {
			reached = ps[len(ps)-1].At()
		} else if len(ps) > 0 && len(ps) >= maxTxs && maxTxs > 0 {
			reached = e.capped(ctx, id, *from, ps[len(ps)-1].At())
		}
		if _, err := e.DB.Exec(ctx, `update wallets set review_from = least($2::timestamptz, window_from) where id = $1`, id, reached); err != nil {
			e.endRun(ctx, runID, 0, err)
			return err
		}
	}
	if err := e.queue(ctx, id, sigs); err != nil {
		e.endRun(ctx, runID, 0, err)
		return err
	}
	newest, oldest := "", ""
	if len(sigs) > 0 {
		newest = sigs[0].Signature
		if cursor == nil {
			oldest = sigs[len(sigs)-1].Signature
		}
	}
	_, err := e.DB.Exec(ctx, `update wallets set status = 'reading', status_note = null,
		cursor_sig = coalesce(nullif($2, ''), cursor_sig), oldest_sig = coalesce(oldest_sig, nullif($3, '')),
		window_to = greatest(window_to, $4), list_before = $5, list_stop = $6, updated_at = now(),
		txs_total = (select count(*) from txs where wallet_id = $1) + (select count(*) from sig_queue where wallet_id = $1)
		where id = $1`, id, newest, oldest, now, before, target)
	e.endRun(ctx, runID, len(sigs), err)
	return err
}

// listOlder lists one more page of a wallet's older signatures into
// sig_queue, back to list_stop and within the cap. It reports how many.
func (e *Engine) listOlder(ctx context.Context, id int64, addr string, maxTxs int) (int, error) {
	var before *string
	var stop, from, reviewFrom *time.Time
	var have int
	if err := e.DB.QueryRow(ctx, `select list_before, list_stop, window_from, review_from,
		(select count(*) from txs where wallet_id = $1) + (select count(*) from sig_queue where wallet_id = $1) from wallets where id = $1`, id).
		Scan(&before, &stop, &from, &reviewFrom, &have); err != nil || before == nil || stop == nil || from == nil {
		return 0, err
	}
	limit := 0
	if maxTxs > 0 {
		limit = maxTxs - have
		if limit <= 0 {
			// the cap is spent: the history stays where it stops
			var oldest *time.Time
			_ = e.DB.QueryRow(ctx, `select min(block_time) from txs t where wallet_id = $1
				and not exists (select 1 from token_sigs k where k.wallet_id = t.wallet_id and k.signature = t.signature)`, id).Scan(&oldest)
			if oldest != nil {
				e.capped(ctx, id, *from, *oldest)
			}
			_, err := e.DB.Exec(ctx, `update wallets set list_before = null where id = $1`, id)
			return 0, err
		}
	}
	ps, done, err := e.listPage(ctx, id, addr, *before, *stop, limit)
	if err != nil {
		return 0, err
	}
	if err := e.queue(ctx, id, ps); err != nil {
		return 0, err
	}
	var next *string
	reached := *stop
	switch {
	case !done && len(ps) > 0:
		next = &ps[len(ps)-1].Signature
		reached = ps[len(ps)-1].At()
	case len(ps) > 0 && limit > 0 && len(ps) >= limit:
		reached = e.capped(ctx, id, *from, ps[len(ps)-1].At())
	}
	oldest := ""
	if len(ps) > 0 {
		oldest = ps[len(ps)-1].Signature
	}
	_, err = e.DB.Exec(ctx, `update wallets set list_before = $2, oldest_sig = coalesce(nullif($3, ''), oldest_sig),
		review_from = least(coalesce(review_from, $4::timestamptz), $4::timestamptz),
		txs_total = (select count(*) from txs where wallet_id = $1) + (select count(*) from sig_queue where wallet_id = $1),
		updated_at = now() where id = $1`, id, next, oldest, reached)
	return len(ps), err
}

// capped gives the start of a history that the cap cuts.
// When the cap falls inside the report's dates, the report's start moves to it.
// For a busy wallet, 20,000 transactions can be a few weeks.
// Thus the report's dates show what it covers.
func (e *Engine) capped(ctx context.Context, id int64, from, at time.Time) time.Time {
	if !at.IsZero() && at.After(from) {
		_, _ = e.DB.Exec(ctx, `update wallets set window_from = $2 where id = $1 and window_from < $2`, id, at)
	}
	return at
}

// listPage lists one page of the wallet's signatures before before (the
// newest when empty), stopping at stopAt and at limit (0: none). done is
// whether nothing older is left to list.
func (e *Engine) listPage(ctx context.Context, id int64, addr, before string, stopAt time.Time, limit int) (out []chain.Sig, done bool, err error) {
	start := time.Now()
	ps, err := e.Chain.Signatures(ctx, addr, before, "", chain.PageSize)
	e.timeStep(ctx, id, StepSignatures, 1, len(ps), time.Since(start))
	if err != nil {
		return nil, false, err
	}
	done = len(ps) < chain.PageSize
	for _, s := range ps {
		if at := s.At(); !at.IsZero() && at.Before(stopAt) {
			done = true
			break
		}
		out = append(out, s)
	}
	if limit > 0 && len(out) >= limit {
		out, done = out[:limit], true
	}
	return out, done, nil
}

// listPages lists the signatures between before and until (both exclusive,
// either empty), newest first, stopping at stopAt and limit.
func (e *Engine) listPages(ctx context.Context, id int64, addr, before, until string, stopAt time.Time, limit int) ([]chain.Sig, bool, error) {
	var out []chain.Sig
	for page := 0; page < 50; page++ {
		start := time.Now()
		ps, err := e.Chain.Signatures(ctx, addr, before, until, chain.PageSize)
		e.timeStep(ctx, id, StepSignatures, 1, len(ps), time.Since(start))
		if err != nil {
			return nil, false, err
		}
		stop := len(ps) < chain.PageSize
		for _, s := range ps {
			if at := s.At(); !at.IsZero() && at.Before(stopAt) {
				stop = true
				break
			}
			out = append(out, s)
		}
		if stop || len(ps) == 0 || (limit > 0 && len(out) >= limit) {
			break
		}
		before = ps[len(ps)-1].Signature
	}
	cut := limit > 0 && len(out) >= limit
	if cut {
		out = out[:limit]
	}
	return out, cut, nil
}

// queue puts signatures not stored yet into the wallet's sig_queue.
func (e *Engine) queue(ctx context.Context, id int64, sigs []chain.Sig) error {
	if len(sigs) == 0 {
		return nil
	}
	b := &pgx.Batch{}
	for _, s := range sigs {
		var at *time.Time
		if t := s.At(); !t.IsZero() {
			at = &t
		}
		b.Queue(`insert into sig_queue (wallet_id, signature, slot, block_time, err)
			select $1, $2, $3, $4, $5 where not exists (select 1 from txs where wallet_id = $1 and signature = $2)
			on conflict do nothing`, id, s.Signature, s.Slot, at, s.Failed())
	}
	return e.DB.SendBatch(ctx, b).Close()
}

// widen moves a report's start back to want and queues the stored trades
// gained for pricing; older ones are priced as they are read.
func (e *Engine) widen(ctx context.Context, id int64, want time.Time) error {
	tx, err := e.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var from time.Time
	if err := tx.QueryRow(ctx, `update wallets set window_from = least(window_from, $2::timestamptz)
		where id = $1 returning window_from`, id, want).Scan(&from); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `delete from position_log p using swaps s where s.wallet_id = $1 and s.left_out_reason = $2 and s.block_time >= $3
		and p.wallet_id = $1 and p.signature = s.signature and p.mint = s.mint`, id, Early, from); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `delete from benchmarks b using swaps s where s.wallet_id = $1 and s.left_out_reason = $2 and s.block_time >= $3
		and b.swap_id = s.id`, id, Early, from); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update swaps set status = 'pending', left_out_reason = null where wallet_id = $1 and left_out_reason = $2 and block_time >= $3`,
		id, Early, from); err != nil {
		return err
	}
	return tx.Commit(ctx)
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
func (e *Engine) storeTx(ctx context.Context, id int64, addr string, s chain.Sig, raw json.RawMessage) (parse, write time.Duration, err error) {
	start := time.Now()
	f, err := swaps.Derive(raw, addr, e.Labels)
	parse = time.Since(start)
	if err != nil {
		return parse, 0, fmt.Errorf("%w: %v", errUndecodable, err)
	}
	start = time.Now()
	err = e.writeTx(ctx, id, s, raw, f)
	return parse, time.Since(start), err
}

// writeTx stores one derived transaction with its ledger rows and swaps, in
// one database transaction.
func (e *Engine) writeTx(ctx context.Context, id int64, s chain.Sig, raw json.RawMessage, f *swaps.Facts) error {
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
	if err := insertPayments(ctx, tx, e.Hash, id, f); err != nil {
		return err
	}
	router := ""
	if f.Route.Router != "" {
		router = f.Route.Router
	}
	var windowFrom *time.Time
	_ = tx.QueryRow(ctx, `select window_from from wallets where id = $1`, id).Scan(&windowFrom)
	early := windowFrom != nil && f.BlockTime.Before(*windowFrom)
	for _, l := range f.Legs {
		status := "pending"
		var reason *string
		// a trade read for one token's own history (token_history) counts for
		// that token, though it is older than the report's window
		ownHistory := false
		if early {
			_ = tx.QueryRow(ctx, `select exists (select 1 from token_sigs where wallet_id = $1 and signature = $2 and mint = $3)`,
				id, f.Signature, l.Mint).Scan(&ownHistory)
		}
		if early && !ownHistory {
			// before the report's window: paired in the review, never priced
			status = "left_out"
			r := Early
			reason = &r
		} else if l.LeftOut != "" {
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

// insertPayments stores the transaction's outside payments.
func insertPayments(ctx context.Context, tx pgx.Tx, h store.Hasher, id int64, f *swaps.Facts) error {
	for _, p := range f.Payments {
		var app *string
		if n := apps.Name(p.Account); n != "" {
			app = &n
		}
		if _, err := tx.Exec(ctx, `insert into payments (wallet_id, signature, account_hash, account_short, lamports, block_time, app)
			values ($1, $2, $3, $4, $5, $6, $7) on conflict do nothing`,
			id, f.Signature, h.Hash(p.Account), Short(p.Account), p.Lamports, f.BlockTime, app); err != nil {
			return err
		}
	}
	return nil
}

// Short is an address's first and last four characters.
func Short(a string) string {
	if len(a) <= 10 {
		return a
	}
	return a[:4] + "…" + a[len(a)-4:]
}

// errUndecodable marks a transaction the decoder refused.
var errUndecodable = errors.New("transaction could not be decoded")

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
