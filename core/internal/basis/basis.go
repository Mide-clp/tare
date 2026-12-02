// Package basis is the cost basis behind every profit figure (H14 Cost
// basis): an append-only log of buys and sells, replayed at average cost.
//
// LogRow, Account and ReplayCosts are carried from the harness's
// core/internal/portfolio/ledger.go (:30, :45, :57) at commit 6053522e,
// without its events write path. The position states (open, closed,
// inherited, free, complex) are those of meme/core/internal/mywallets
// (book.go, Rebuild :72). See docs/COPIED.md.
package basis

import (
	"math"
	"sort"
	"time"
)

// Epsilon is the quantity below which a position counts as closed.
const Epsilon = 1e-12

// LogRow is one position_log row, in whole token units.
type LogRow struct {
	ID         int64
	QtyTotal   float64
	QtyDelta   float64
	PriceUsed  *float64
	ValueDelta *float64
	TS         time.Time
}

// Account is the replay result for one position.
type Account struct {
	Qty      float64 `json:"qty"`
	Invested float64 `json:"invested"`
	Realized float64 `json:"realized"`
}

// ReplayCosts is the average cost replay over one position's ordered log
// rows: an add books its value into invested; a trim releases the average
// cost of the units sold and books the difference against the trim price as
// realized. Invested never goes negative.
func ReplayCosts(rows []LogRow) Account {
	var qty, invested, realized float64
	for _, r := range rows {
		d := r.QtyDelta
		px := 0.0
		if r.PriceUsed != nil {
			px = *r.PriceUsed
		}
		if d >= 0 {
			if r.ValueDelta != nil {
				invested += *r.ValueDelta
			} else {
				invested += d * px
			}
		} else {
			avg := 0.0
			if qty > Epsilon {
				avg = invested / qty
			}
			invested += d * avg
			realized += (-d) * (px - avg)
		}
		qty = r.QtyTotal
	}
	return Account{Qty: qty, Invested: math.Max(invested, 0), Realized: realized}
}

// State of a position.
type State string

const (
	Open      State = "open"
	Closed    State = "closed"
	Inherited State = "inherited" // arrived by transfer: no cost, no profit claim
	Free      State = "free"      // some of it arrived free beside bought tokens
	Complex   State = "complex"   // a token-to-token swap touched it: not audited
)

// Entry is one cost-basis event as the store keeps it.
type Entry struct {
	ID   int64
	Side string // buy, sell, in, out
	Qty  float64
	USD  *float64 // the swap's dollar size; nil for transfers and unpriced swaps
	At   time.Time
}

// Position is a replayed position.
type Position struct {
	State       State
	Qty         float64
	CostUSD     float64 // invested in what is still held
	RealisedUSD float64
	BoughtUSD   float64
	SoldUSD     float64
	Buys, Sells int
}

// Replay builds one position from its entries. Transfers in add free
// units (no cost); transfers out remove units at average cost with no
// realised figure; a sell of units never bought makes no profit claim.
func Replay(es []Entry) Position {
	sort.SliceStable(es, func(i, j int) bool {
		if !es[i].At.Equal(es[j].At) {
			return es[i].At.Before(es[j].At)
		}
		return es[i].ID < es[j].ID
	})
	var rows []LogRow
	var p Position
	qty := 0.0
	freeIn, complex := false, false
	for _, e := range es {
		r := LogRow{ID: e.ID, TS: e.At}
		switch e.Side {
		case "buy":
			if e.USD == nil {
				complex = true
				zero := 0.0
				r.ValueDelta = &zero
			} else {
				v := *e.USD
				r.ValueDelta = &v
				p.BoughtUSD += v
			}
			r.QtyDelta = e.Qty
			p.Buys++
		case "in":
			zero := 0.0
			r.ValueDelta = &zero
			r.QtyDelta = e.Qty
			freeIn = true
		case "sell":
			r.QtyDelta = -math.Min(e.Qty, qty)
			if e.USD == nil {
				complex = true
			} else if e.Qty > 0 {
				px := *e.USD / e.Qty
				r.PriceUsed = &px
				p.SoldUSD += *e.USD
			}
			p.Sells++
		case "out":
			r.QtyDelta = -math.Min(e.Qty, qty)
			// leaves at average cost: price = average, so realised is 0
			if qty > Epsilon {
				acct := ReplayCosts(rows)
				avg := acct.Invested / qty
				r.PriceUsed = &avg
			}
		}
		qty += r.QtyDelta
		if qty < Epsilon {
			qty = 0
		}
		r.QtyTotal = qty
		rows = append(rows, r)
	}
	a := ReplayCosts(rows)
	p.Qty, p.CostUSD, p.RealisedUSD = a.Qty, a.Invested, a.Realized
	switch {
	case complex:
		p.State = Complex
	case p.Buys == 0:
		p.State = Inherited
		p.RealisedUSD = 0
	case freeIn:
		p.State = Free
	case a.Qty <= Epsilon:
		p.State = Closed
	default:
		p.State = Open
	}
	return p
}
