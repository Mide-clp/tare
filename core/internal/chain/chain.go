// Package chain reads a wallet from a Solana node: its
// signatures, newest first, 1,000 a page, and each transaction as the node
// returned it. Reads only; it never holds or asks for a key.
//
// Calls go through the platform's wallet.Client.
package chain

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/tare/internal/callctx"
)

// Caller makes one JSON-RPC call.
type Caller interface {
	Call(ctx context.Context, method string, params any, out any) error
}

// Call is one finished call, reported to the usage hook.
type Call struct {
	Method string
	At     time.Time
	Err    error
	Wallet int64 // the report the call was made for (callctx), 0 when none
	Items  int   // transactions asked for in one batch call (0: a single call)
}

// BatchCaller makes many calls of one method in one request (a JSON-RPC
// batch): one result or error per params, in order. err is for the request
// as a whole (the node refused it or did not answer).
type BatchCaller interface {
	CallBatch(ctx context.Context, method string, params []any) (results []json.RawMessage, errs []error, err error)
}

// Reader reads a wallet's history.
type Reader struct {
	rpc    Caller
	batch  BatchCaller
	OnCall func(Call)
	// Allow, when set, is asked before every call; its error is returned without calling (a daily ceiling).
	Allow func(ctx context.Context) error
}

// NewLive reads from the node at rpcURL. The URL may carry a key; it is
// never logged and errors carry the host only.
func NewLive(rpcURL string) *Reader {
	return &Reader{rpc: wallet.NewClient(rpcURL, nil)}
}

// NewWith wraps any caller (tests).
func NewWith(c Caller) *Reader { return &Reader{rpc: c} }

func (r *Reader) call(ctx context.Context, method string, params any, out any) error {
	if r.Allow != nil {
		if err := r.Allow(ctx); err != nil {
			return err
		}
	}
	var raw json.RawMessage
	err := r.rpc.Call(ctx, method, params, &raw)
	if r.OnCall != nil {
		r.OnCall(Call{Method: method, At: time.Now().UTC(), Err: err, Wallet: callctx.Wallet(ctx)})
	}
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// Sig is one signature of the address.
type Sig struct {
	Signature string          `json:"signature"`
	Slot      int64           `json:"slot"`
	Err       json.RawMessage `json:"err"`
	BlockTime *int64          `json:"blockTime"`
}

// Failed reports whether the transaction failed.
func (s Sig) Failed() bool { return len(s.Err) > 0 && string(s.Err) != "null" }

// At is the block time, zero when unknown.
func (s Sig) At() time.Time {
	if s.BlockTime == nil {
		return time.Time{}
	}
	return time.Unix(*s.BlockTime, 0).UTC()
}

// PageSize is the largest page the node serves.
const PageSize = 1000

// Signatures is one page of the address's signatures, newest first: those
// before before (exclusive) and after until (exclusive) when set.
func (r *Reader) Signatures(ctx context.Context, addr, before, until string, limit int) ([]Sig, error) {
	if limit <= 0 || limit > PageSize {
		limit = PageSize
	}
	opts := map[string]any{"commitment": "confirmed", "limit": limit}
	if before != "" {
		opts["before"] = before
	}
	if until != "" {
		opts["until"] = until
	}
	var out []Sig
	err := r.call(ctx, "getSignaturesForAddress", []any{addr, opts}, &out)
	return out, err
}

// Transaction is the raw getTransaction result, kept whole so swaps can be
// derived again; nil when the node does not have it.
func (r *Reader) Transaction(ctx context.Context, sig string) (json.RawMessage, error) {
	var raw json.RawMessage
	err := r.call(ctx, "getTransaction", []any{sig, map[string]any{"encoding": "base64",
		"maxSupportedTransactionVersion": 1, "commitment": "confirmed"}}, &raw)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	return raw, nil
}

// Transactions fetches many transactions, a batch of them a request when
// the node takes batches, else one by one. Each gets its raw result (nil when
// the node does not have it) or its own error.
func (r *Reader) Transactions(ctx context.Context, sigs []string) ([]json.RawMessage, []error) {
	raws, errs := make([]json.RawMessage, len(sigs)), make([]error, len(sigs))
	if r.batch == nil {
		for i, s := range sigs {
			raws[i], errs[i] = r.Transaction(ctx, s)
		}
		return raws, errs
	}
	if r.Allow != nil {
		if err := r.Allow(ctx); err != nil {
			for i := range errs {
				errs[i] = err
			}
			return raws, errs
		}
	}
	params := make([]any, len(sigs))
	for i, s := range sigs {
		params[i] = []any{s, map[string]any{"encoding": "base64", "maxSupportedTransactionVersion": 1, "commitment": "confirmed"}}
	}
	res, perr, err := r.batch.CallBatch(ctx, "getTransaction", params)
	if r.OnCall != nil {
		r.OnCall(Call{Method: "getTransaction", At: time.Now().UTC(), Err: err, Wallet: callctx.Wallet(ctx), Items: len(sigs)})
	}
	for i := range sigs {
		switch {
		case err != nil:
			errs[i] = err
		case perr[i] != nil:
			errs[i] = perr[i]
		case len(res[i]) > 0 && string(res[i]) != "null":
			raws[i] = res[i]
		}
	}
	return raws, errs
}

// Account is one account as getMultipleAccounts returns it.
type Account struct {
	Owner    string
	Lamports uint64
	Data     []byte
}

// Accounts reads up to 100 accounts at once (base64 data); a missing
// account is nil.
func (r *Reader) Accounts(ctx context.Context, keys []string) ([]*Account, error) {
	var out struct {
		Value []*struct {
			Owner    string   `json:"owner"`
			Lamports uint64   `json:"lamports"`
			Data     []string `json:"data"`
		} `json:"value"`
	}
	if err := r.call(ctx, "getMultipleAccounts", []any{keys, map[string]any{"encoding": "base64", "commitment": "confirmed"}}, &out); err != nil {
		return nil, err
	}
	res := make([]*Account, len(out.Value))
	for i, v := range out.Value {
		if v == nil {
			continue
		}
		a := &Account{Owner: v.Owner, Lamports: v.Lamports}
		if len(v.Data) > 0 {
			a.Data, _ = decodeB64(v.Data[0])
		}
		res[i] = a
	}
	return res, nil
}

// Holder is one of a token's largest accounts.
type Holder struct {
	Address string `json:"address"`
	Amount  string `json:"amount"`
	UI      float64
}

// LargestHolders reads a token's 20 largest token accounts.
func (r *Reader) LargestHolders(ctx context.Context, mint string) ([]Holder, error) {
	var out struct {
		Value []struct {
			Address  string  `json:"address"`
			Amount   string  `json:"amount"`
			UIAmount float64 `json:"uiAmount"`
		} `json:"value"`
	}
	if err := r.call(ctx, "getTokenLargestAccounts", []any{mint, map[string]any{"commitment": "confirmed"}}, &out); err != nil {
		return nil, err
	}
	var hs []Holder
	for _, v := range out.Value {
		hs = append(hs, Holder{Address: v.Address, Amount: v.Amount, UI: v.UIAmount})
	}
	return hs, nil
}

// Supply reads a token's total supply in whole units.
func (r *Reader) Supply(ctx context.Context, mint string) (float64, error) {
	var out struct {
		Value struct {
			UIAmount float64 `json:"uiAmount"`
		} `json:"value"`
	}
	err := r.call(ctx, "getTokenSupply", []any{mint, map[string]any{"commitment": "confirmed"}}, &out)
	return out.Value.UIAmount, err
}

// Health is true when the node answers getSlot.
func (r *Reader) Health(ctx context.Context) error {
	var slot uint64
	return r.call(ctx, "getSlot", []any{map[string]any{"commitment": "confirmed"}}, &slot)
}

func decodeB64(s string) ([]byte, error) { return base64.StdEncoding.DecodeString(s) }
