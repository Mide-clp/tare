// Package chain reads a wallet from a Solana node (F2 Swap reader): its
// signatures, newest first, 1,000 a page, and each transaction as the node
// returned it. Reads only; it never holds or asks for a key.
//
// Live calls go through the platform's wallet.Client. In replay mode the
// same calls are answered from fixture files named by FixtureName (the
// method and a hash of its parameters), because the platform's replay names
// ignore request bodies (platform request R3).
package chain

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mide-clp/tare/internal/callctx"
	"os"
	"path/filepath"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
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
}

// Reader reads a wallet's history.
type Reader struct {
	rpc    Caller
	replay bool
	OnCall func(Call)
	// Recorder, when set, is given every live reply to save.
	Recorder func(name string, body []byte)
	scrub    recordScrub
}

// ErrNoFixture is returned in replay mode for a call with no fixture.
var ErrNoFixture = errors.New("replay: no fixture for this Solana call")

// NewLive reads from the node at rpcURL. The URL may carry a key; it is
// never logged and errors carry the host only.
func NewLive(rpcURL string) *Reader {
	return &Reader{rpc: wallet.NewClient(rpcURL, nil)}
}

// NewReplay answers from dir.
func NewReplay(dir string) *Reader {
	r := &Reader{replay: true}
	r.rpc = wallet.NewCallerClient(func(ctx context.Context, method string, params any, out any) error {
		name, err := FixtureName(method, params)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return fmt.Errorf("%w (%s)", ErrNoFixture, method)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(b, out)
	})
	return r
}

// NewWith wraps any caller (tests).
func NewWith(c Caller, replay bool) *Reader { return &Reader{rpc: c, replay: replay} }

// Replaying reports whether calls are answered from fixtures.
func (r *Reader) Replaying() bool { return r.replay }

// FixtureName is the replay file of one call: rpc_<method>_<16 hex of the
// SHA-256 of the parameters' JSON>.json.
func FixtureName(method string, params any) (string, error) {
	b, err := json.Marshal(params)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return "rpc_" + method + "_" + hex.EncodeToString(sum[:])[:16] + ".json", nil
}

func (r *Reader) call(ctx context.Context, method string, params any, out any) error {
	var raw json.RawMessage
	err := r.rpc.Call(ctx, method, params, &raw)
	if r.OnCall != nil {
		r.OnCall(Call{Method: method, At: time.Now().UTC(), Err: err, Wallet: callctx.Wallet(ctx)})
	}
	if err != nil {
		return err
	}
	if r.Recorder != nil && !r.replay {
		named, body := r.scrub.recordForm(method, params, raw)
		if name, nerr := FixtureName(method, named); nerr == nil {
			r.Recorder(name, body)
		}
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
