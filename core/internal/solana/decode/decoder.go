// Package decode turns a pump.fun curve or PumpSwap transaction into trades
// and lifecycle events (M2 brief 7). Amounts and reserves come from the
// programs' Anchor events, which are authoritative and cover every
// instruction version; instructions are only classified. Anything the pinned
// IDL does not describe is refused, never guessed at, and failed transactions
// yield nothing.
package decode

import (
	"bytes"
	"encoding/hex"
	"errors"
	"math/big"
)

// Side of a trade.
type Side string

const (
	Buy  Side = "buy"
	Sell Side = "sell"
)

// Trade is one decoded swap. Its key is (Signature, Outer, Inner): a bundle of
// five buys is five trades with one signature (M2 brief 7.5 rule 7).
type Trade struct {
	Signature string `json:"signature"`
	Slot      uint64 `json:"slot"`
	Outer     int    `json:"outer"` // top level instruction index
	Inner     int    `json:"inner"` // index of the event in that instruction's inner set
	// EventIndex is the event's position among the transaction's decoded
	// events (trades and lifecycle), the key meme_trades uses with Signature.
	EventIndex int     `json:"event_index"`
	Program    Program `json:"program"`
	Event      string  `json:"event"`   // TradeEvent, PostCompleteBuyEvent, BuyEvent or SellEvent
	IxName     string  `json:"ix_name"` // the event's ix_name, else the invoking instruction
	Side       Side    `json:"side"`

	Mint         string `json:"mint"` // empty when a PumpSwap event's instruction did not name it
	BondingCurve string `json:"bonding_curve,omitempty"`
	Pool         string `json:"pool,omitempty"`
	User         string `json:"user"`
	Creator      string `json:"creator,omitempty"`

	// QuoteMint is WSOLMint for SOL. QuoteKnown is false for a PumpSwap trade
	// whose instruction did not name its quote mint (a multi hop swap); the
	// pipeline fills it from the watch set.
	QuoteMint  string `json:"quote_mint"`
	QuoteKnown bool   `json:"quote_known"`

	BaseAmount  uint64 `json:"base_amount"`  // token units
	QuoteAmount uint64 `json:"quote_amount"` // quote units: lamports when the quote is SOL
	Fee         uint64 `json:"fee"`
	CreatorFee  uint64 `json:"creator_fee"`
	Timestamp   int64  `json:"timestamp"`

	// Curve reserves after the trade (TradeEvent), or the pool reserves after
	// a synthetic migration buy (PostCompleteBuyEvent).
	VirtualBaseReserves  uint64 `json:"virtual_base_reserves,omitempty"`
	VirtualQuoteReserves uint64 `json:"virtual_quote_reserves,omitempty"`
	RealBaseReserves     uint64 `json:"real_base_reserves,omitempty"`
	RealQuoteReserves    uint64 `json:"real_quote_reserves,omitempty"`

	// PumpSwap pool reserves as the event reports them, and the pool's signed
	// virtual quote reserves (i128, negative allowed since 30 Sep 2026).
	PoolBaseReserves  uint64   `json:"pool_base_reserves,omitempty"`
	PoolQuoteReserves uint64   `json:"pool_quote_reserves,omitempty"`
	AMMVirtualQuote   *big.Int `json:"amm_virtual_quote,omitempty"`

	TrailingBytes int `json:"trailing_bytes,omitempty"`
}

// SOLQuote reports whether the trade's quote is known to be SOL.
func (t *Trade) SOLQuote() bool { return t.QuoteKnown && t.QuoteMint == WSOLMint }

// EffectiveQuoteReserve is the SOL side of the market the event reports: the
// curve's real quote reserves, or the PumpSwap pool quote reserves plus its
// signed virtual quote reserves (M2 brief 7.5 rule 6). It may be negative.
func (t *Trade) EffectiveQuoteReserve() *big.Int {
	if t.Program == PumpSwap {
		v := new(big.Int).SetUint64(t.PoolQuoteReserves)
		if t.AMMVirtualQuote != nil {
			v.Add(v, t.AMMVirtualQuote)
		}
		return v
	}
	if t.Event == postCompleteBuyEventSpec.Name {
		return new(big.Int).SetUint64(t.PoolQuoteReserves)
	}
	return new(big.Int).SetUint64(t.RealQuoteReserves)
}

// Create is a curve CreateEvent.
type Create struct {
	Signature    string `json:"signature"`
	IxName       string `json:"ix_name"` // create (SPL Token) or create_v2 (Token-2022)
	Mint         string `json:"mint"`
	BondingCurve string `json:"bonding_curve"`
	User         string `json:"user"`
	Creator      string `json:"creator"`
	Name         string `json:"name"`
	Symbol       string `json:"symbol"`
	URI          string `json:"uri"`
	TokenProgram string `json:"token_program,omitempty"`
	MayhemMode   bool   `json:"mayhem_mode"`
	QuoteMint    string `json:"quote_mint"`
	Timestamp    int64  `json:"timestamp"`
}

// Complete is a curve CompleteEvent: the curve filled.
type Complete struct {
	Signature    string `json:"signature"`
	Mint         string `json:"mint"`
	BondingCurve string `json:"bonding_curve"`
	User         string `json:"user"`
	QuoteMint    string `json:"quote_mint"`
	Timestamp    int64  `json:"timestamp"`
}

// Migration is a CompletePumpAmmMigrationEvent: the curve moved to a pool.
type Migration struct {
	Signature    string `json:"signature"`
	IxName       string `json:"ix_name"`
	Mint         string `json:"mint"`
	BondingCurve string `json:"bonding_curve"`
	Pool         string `json:"pool"`
	QuoteMint    string `json:"quote_mint"`
	MintAmount   uint64 `json:"mint_amount"`
	SolAmount    uint64 `json:"sol_amount"`
	Timestamp    int64  `json:"timestamp"`
}

// PoolCreate is a PumpSwap CreatePoolEvent.
type PoolCreate struct {
	Signature   string `json:"signature"`
	Pool        string `json:"pool"`
	BaseMint    string `json:"base_mint"`
	QuoteMint   string `json:"quote_mint"`
	LPMint      string `json:"lp_mint"`
	Creator     string `json:"creator"`
	CoinCreator string `json:"coin_creator"`
	Timestamp   int64  `json:"timestamp"`
}

// Seen is one pump instruction the transaction invoked, classified by name.
type Seen struct {
	Program Program `json:"program"`
	Name    string  `json:"name"`
	Outer   int     `json:"outer"`
	Inner   int     `json:"inner"` // -1 for a top level instruction
}

// Reject is a refusal, for meme_decode_rejects (M2 brief 7.5 rule 3).
type Reject struct {
	Signature     string  `json:"signature"`
	Slot          uint64  `json:"slot"`
	Program       Program `json:"program,omitempty"`
	Discriminator string  `json:"discriminator,omitempty"` // hex, 8 bytes
	Reason        string  `json:"reason"`
	Detail        string  `json:"detail,omitempty"`
}

// Reject reasons.
const (
	ReasonParse            = "parse"
	ReasonVersion          = "unsupported_version"
	ReasonUnknownIx        = "unknown_instruction"
	ReasonUnknownEvent     = "unknown_event"
	ReasonShortIx          = "short_instruction"
	ReasonEventDecode      = "event_decode"
	ReasonEventParent      = "event_without_parent"
	ReasonQuoteMismatch    = "quote_amount_mismatch"
	ReasonSideInconsistent = "side_inconsistent"
)

// Result is everything decoded from one transaction. When Rejects is not
// empty, nothing else is filled: the whole transaction is refused.
type Result struct {
	Signature    string       `json:"signature"`
	Slot         uint64       `json:"slot"`
	BlockTime    int64        `json:"block_time,omitempty"`
	Version      int          `json:"version"`
	Failed       bool         `json:"failed"`
	Accounts     []string     `json:"-"`
	Instructions []Seen       `json:"instructions,omitempty"`
	Trades       []Trade      `json:"trades,omitempty"`
	Creates      []Create     `json:"creates,omitempty"`
	Completes    []Complete   `json:"completes,omitempty"`
	Migrations   []Migration  `json:"migrations,omitempty"`
	PoolCreates  []PoolCreate `json:"pool_creates,omitempty"`
	Rejects      []Reject     `json:"rejects,omitempty"`

	IgnoredEvents    int `json:"ignored_events,omitempty"`     // known IDL events that are not trades or lifecycle
	TrailingBytes    int `json:"trailing_bytes,omitempty"`     // decode_trailing_bytes: flags an IDL change
	NonSOLQuote      int `json:"non_sol_quote,omitempty"`      // trades whose quote is known and not SOL
	QuoteAmountUnset int `json:"quote_amount_unset,omitempty"` // curve trades with quote_amount present but zero
}

// Touches reports whether the transaction loaded the key.
func (r *Result) Touches(key string) bool {
	for _, a := range r.Accounts {
		if a == key {
			return true
		}
	}
	return false
}

// Decode reads one message as received. It returns ErrNotTransaction for a
// message that is not a transaction (a subscription reply, a pong); every
// transaction it cannot read comes back as a Result with a Reject.
func Decode(raw []byte) (*Result, error) {
	tx, err := ParseNotification(raw)
	if err != nil {
		if errors.Is(err, ErrNotTransaction) {
			return nil, err
		}
		reason := ReasonParse
		if errors.Is(err, ErrUnsupportedVersion) {
			reason = ReasonVersion
		}
		return &Result{Rejects: []Reject{{Reason: reason, Detail: err.Error()}}}, nil
	}
	return DecodeTx(tx), nil
}

// DecodeTx decodes a parsed transaction.
func DecodeTx(tx *Tx) *Result {
	res := &Result{Signature: tx.Signature, Slot: tx.Slot, BlockTime: tx.BlockTime,
		Version: tx.Version, Failed: tx.Failed, Accounts: tx.Accounts}
	if tx.Failed {
		// A failed transaction changed nothing; whatever inner instructions it
		// recorded before failing are not trades.
		return res
	}
	d := &txDecoder{tx: tx, res: res}
	for i := range tx.Outer {
		seq := make([]*Ix, 0, 1+len(tx.Inner[i]))
		seq = append(seq, &tx.Outer[i])
		for j := range tx.Inner[i] {
			seq = append(seq, &tx.Inner[i][j])
		}
		d.walk(i, seq)
	}
	if len(res.Rejects) > 0 {
		for k := range res.Rejects {
			res.Rejects[k].Signature, res.Rejects[k].Slot = tx.Signature, tx.Slot
		}
		*res = Result{Signature: res.Signature, Slot: res.Slot, BlockTime: res.BlockTime,
			Version: res.Version, Accounts: res.Accounts, Rejects: res.Rejects}
	}
	return res
}

type txDecoder struct {
	tx     *Tx
	res    *Result
	events int // decoded events so far
}

func (d *txDecoder) reject(p Program, disc []byte, reason, detail string) {
	r := Reject{Program: p, Reason: reason, Detail: detail}
	if len(disc) > 0 {
		r.Discriminator = hex.EncodeToString(disc)
	}
	d.res.Rejects = append(d.res.Rejects, r)
}

func isEvent(data []byte) bool {
	return len(data) >= 8 && bytes.Equal(data[:8], anchorEventTag)
}

// walk handles one top level instruction and its inner set. seq[0] is the top
// level instruction; seq[k] is inner instruction k-1.
func (d *txDecoder) walk(outer int, seq []*Ix) {
	for p, ix := range seq {
		prog, ok := programOf(ix.Program)
		if !ok {
			continue
		}
		inner := p - 1
		if isEvent(ix.Data) {
			d.event(prog, outer, inner, seq, p)
			continue
		}
		if len(ix.Data) < 8 {
			d.reject(prog, nil, ReasonShortIx, "")
			continue
		}
		var k discKey
		copy(k[:], ix.Data[:8])
		in, known := instructionsByDisc[prog][k]
		if !known {
			d.reject(prog, ix.Data[:8], ReasonUnknownIx, "")
			continue
		}
		d.res.Instructions = append(d.res.Instructions, Seen{prog, in.Name, outer, inner})
	}
}

// parent finds the instruction that emitted the event at position p: by stack
// height when the message carries it, else the nearest earlier instruction of
// the same program that is not an event.
func parent(seq []*Ix, p int, prog Program) *Ix {
	h := seq[p].StackHeight
	for q := p - 1; q >= 0; q-- {
		c := seq[q]
		if h > 0 && c.StackHeight > 0 {
			if c.StackHeight == h-1 {
				if pp, _ := programOf(c.Program); pp == prog && !isEvent(c.Data) {
					return c
				}
				return nil
			}
			continue
		}
		if pp, _ := programOf(c.Program); pp == prog && !isEvent(c.Data) {
			return c
		}
	}
	return nil
}

func (d *txDecoder) role(ix *Ix, prog Program, name string) string {
	if ix == nil || len(ix.Data) < 8 {
		return ""
	}
	var k discKey
	copy(k[:], ix.Data[:8])
	in := instructionsByDisc[prog][k]
	if in == nil {
		return ""
	}
	pos, ok := in.Roles[name]
	if !ok {
		return ""
	}
	return d.tx.Account(ix, pos)
}

func (d *txDecoder) ixName(ix *Ix, prog Program) string {
	if ix == nil || len(ix.Data) < 8 {
		return ""
	}
	var k discKey
	copy(k[:], ix.Data[:8])
	if in := instructionsByDisc[prog][k]; in != nil {
		return in.Name
	}
	return ""
}

func (d *txDecoder) event(prog Program, outer, inner int, seq []*Ix, p int) {
	data := seq[p].Data
	if len(data) < 16 {
		d.reject(prog, nil, ReasonEventDecode, "event shorter than its discriminator")
		return
	}
	var k discKey
	copy(k[:], data[8:16])
	if _, known := eventNamesByDisc[prog][k]; !known {
		d.reject(prog, data[8:16], ReasonUnknownEvent, "")
		return
	}
	spec := specsByDisc[prog][k]
	if spec == nil {
		d.res.IgnoredEvents++
		return
	}
	par := parent(seq, p, prog)
	if par == nil {
		d.reject(prog, data[8:16], ReasonEventParent, spec.Name)
		return
	}
	rec, err := decodeRecord(spec, data[16:])
	if err != nil {
		d.reject(prog, data[8:16], ReasonEventDecode, err.Error())
		return
	}
	d.res.TrailingBytes += rec.trailing
	d.events++
	sig := d.tx.Signature
	parName := d.ixName(par, prog)
	switch spec {
	case &tradeEventSpec:
		d.curveTrade(rec, par, parName, outer, inner)
	case &postCompleteBuyEventSpec:
		q := normQuote(rec.pk("quote_mint"))
		t := Trade{Signature: sig, Slot: d.tx.Slot, Outer: outer, Inner: inner, Program: Curve,
			Event: spec.Name, IxName: parName, Side: Buy, Mint: rec.pk("mint"),
			BondingCurve: rec.pk("bonding_curve"), User: rec.pk("user"),
			QuoteMint: q, QuoteKnown: true,
			BaseAmount: rec.u64("base_out"), QuoteAmount: rec.u64("quote_in"),
			Fee: rec.u64("fee"), CreatorFee: rec.u64("creator_fee"), Timestamp: rec.i64("timestamp"),
			PoolBaseReserves: rec.u64("pool_base_reserves_after"), PoolQuoteReserves: rec.u64("pool_quote_reserves_after"),
			TrailingBytes: rec.trailing}
		d.addTrade(t)
	case &ammBuyEventSpec, &ammSellEventSpec:
		d.ammTrade(rec, par, parName, outer, inner)
	case &createEventSpec:
		d.res.Creates = append(d.res.Creates, Create{Signature: sig, IxName: parName,
			Mint: rec.pk("mint"), BondingCurve: rec.pk("bonding_curve"), User: rec.pk("user"),
			Creator: rec.pk("creator"), Name: rec.vals["name"].(string), Symbol: rec.vals["symbol"].(string),
			URI: rec.vals["uri"].(string), TokenProgram: rec.pk("token_program"),
			MayhemMode: rec.boolean("is_mayhem_mode"), QuoteMint: normQuote(rec.pk("quote_mint")),
			Timestamp: rec.i64("timestamp")})
	case &completeEventSpec:
		d.res.Completes = append(d.res.Completes, Complete{Signature: sig, Mint: rec.pk("mint"),
			BondingCurve: rec.pk("bonding_curve"), User: rec.pk("user"),
			QuoteMint: normQuote(rec.pk("quote_mint")), Timestamp: rec.i64("timestamp")})
	case &migrationEventSpec:
		d.res.Migrations = append(d.res.Migrations, Migration{Signature: sig, IxName: parName,
			Mint: rec.pk("mint"), BondingCurve: rec.pk("bonding_curve"), Pool: rec.pk("pool"),
			QuoteMint: normQuote(rec.pk("quote_mint")), MintAmount: rec.u64("mint_amount"),
			SolAmount: rec.u64("sol_amount"), Timestamp: rec.i64("timestamp")})
	case &createPoolEventSpec:
		d.res.PoolCreates = append(d.res.PoolCreates, PoolCreate{Signature: sig, Pool: rec.pk("pool"),
			BaseMint: rec.pk("base_mint"), QuoteMint: normQuote(rec.pk("quote_mint")),
			LPMint: rec.pk("lp_mint"), Creator: rec.pk("creator"), CoinCreator: rec.pk("coin_creator"),
			Timestamp: rec.i64("timestamp")})
	}
}

// normQuote writes SOL as WSOLMint, whichever way the layout spelled it.
func normQuote(m string) string {
	if IsSOLQuote(m) {
		return WSOLMint
	}
	return m
}

func (d *txDecoder) addTrade(t Trade) {
	t.EventIndex = d.events - 1
	if t.QuoteKnown && t.QuoteMint != WSOLMint {
		d.res.NonSOLQuote++
	}
	d.res.Trades = append(d.res.Trades, t)
}

func (d *txDecoder) curveTrade(rec record, par *Ix, parName string, outer, inner int) {
	mint := rec.pk("mint")
	t := Trade{Signature: d.tx.Signature, Slot: d.tx.Slot, Outer: outer, Inner: inner, Program: Curve,
		Event: tradeEventSpec.Name, IxName: rec.vals["ix_name"].(string), Side: Sell, Mint: mint,
		User: rec.pk("user"), Creator: rec.pk("creator"),
		BaseAmount: rec.u64("token_amount"), QuoteAmount: rec.u64("sol_amount"),
		Fee: rec.u64("fee"), CreatorFee: rec.u64("creator_fee"), Timestamp: rec.i64("timestamp"),
		VirtualBaseReserves: rec.u64("virtual_token_reserves"), VirtualQuoteReserves: rec.u64("virtual_sol_reserves"),
		RealBaseReserves: rec.u64("real_token_reserves"), RealQuoteReserves: rec.u64("real_sol_reserves"),
		TrailingBytes: rec.trailing}
	if rec.boolean("is_buy") {
		t.Side = Buy
	}
	if t.IxName == "" {
		t.IxName = parName
	}
	// The curve account, when the invoking instruction names it for this mint.
	pm := d.role(par, Curve, "mint")
	if pm == "" {
		pm = d.role(par, Curve, "base_mint")
	}
	if pm == mint {
		t.BondingCurve = d.role(par, Curve, "bonding_curve")
	}
	// Quote mint: the event's (v3 layouts), else the instruction's, else SOL
	// (an older layout with no quote mint is a SOL curve).
	q := rec.pk("quote_mint")
	if q == "" && pm == mint {
		q = d.role(par, Curve, "quote_mint")
	}
	t.QuoteMint, t.QuoteKnown = normQuote(q), true
	if rec.has("quote_amount") {
		qa := rec.u64("quote_amount")
		switch {
		case t.QuoteMint != WSOLMint:
			if qa != 0 {
				t.QuoteAmount = qa
			}
		case qa == 0 && t.QuoteAmount != 0:
			d.res.QuoteAmountUnset++
		case qa != t.QuoteAmount:
			d.reject(Curve, nil, ReasonQuoteMismatch, "sol_amount and quote_amount differ on a SOL curve")
			return
		}
	}
	if rec.has("virtual_quote_reserves") && rec.u64("virtual_quote_reserves") != 0 {
		t.VirtualQuoteReserves = rec.u64("virtual_quote_reserves")
	}
	if rec.has("real_quote_reserves") && rec.u64("real_quote_reserves") != 0 {
		t.RealQuoteReserves = rec.u64("real_quote_reserves")
	}
	// The side the event states must not contradict the instruction that
	// emitted it.
	if s := sideOfIx(parName); s != "" && s != t.Side {
		d.reject(Curve, nil, ReasonSideInconsistent, parName)
		return
	}
	d.addTrade(t)
}

func (d *txDecoder) ammTrade(rec record, par *Ix, parName string, outer, inner int) {
	t := Trade{Signature: d.tx.Signature, Slot: d.tx.Slot, Outer: outer, Inner: inner, Program: PumpSwap,
		Event: rec.spec.Name, IxName: parName, Pool: rec.pk("pool"), User: rec.pk("user"),
		Creator: rec.pk("coin_creator"), Timestamp: rec.i64("timestamp"),
		Fee: rec.u64("lp_fee") + rec.u64("protocol_fee"), CreatorFee: rec.u64("coin_creator_fee"),
		PoolBaseReserves: rec.u64("pool_base_token_reserves"), PoolQuoteReserves: rec.u64("pool_quote_token_reserves"),
		AMMVirtualQuote: rec.i128("virtual_quote_reserves"), TrailingBytes: rec.trailing}
	if rec.spec == &ammBuyEventSpec {
		t.Side, t.BaseAmount, t.QuoteAmount = Buy, rec.u64("base_amount_out"), rec.u64("quote_amount_in")
		if n, _ := rec.vals["ix_name"].(string); n != "" {
			t.IxName = n
		}
	} else {
		t.Side, t.BaseAmount, t.QuoteAmount = Sell, rec.u64("base_amount_in"), rec.u64("quote_amount_out")
	}
	if d.role(par, PumpSwap, "pool") == t.Pool {
		t.Mint = d.role(par, PumpSwap, "base_mint")
		if q := d.role(par, PumpSwap, "quote_mint"); q != "" {
			t.QuoteMint, t.QuoteKnown = normQuote(q), true
		}
	}
	if s := sideOfIx(parName); s != "" && s != t.Side {
		d.reject(PumpSwap, nil, ReasonSideInconsistent, parName)
		return
	}
	d.addTrade(t)
}

// sideOfIx is the side an instruction implies, or "" when it implies none
// (multi hop swaps, migrations).
func sideOfIx(name string) Side {
	switch name {
	case "buy", "buy_exact_sol_in", "buy_v2", "buy_v3", "buy_exact_quote_in",
		"buy_exact_quote_in_v2", "buy_exact_quote_in_v3":
		return Buy
	case "sell", "sell_v2", "sell_v3":
		return Sell
	}
	return ""
}
