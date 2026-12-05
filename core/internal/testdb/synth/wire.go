package synth

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"

	"github.com/mide-clp/tare/internal/solana/decode"
)

// Key is a deterministic made-up account key: the SHA-256 of a label. It is
// a valid Solana public key and belongs to nobody.
func Key(label string) string {
	s := sha256.Sum256([]byte("tare-synthetic-key:" + label))
	return decode.Base58(s[:])
}

// SigOf is a deterministic made-up 64-byte signature.
func SigOf(label string) []byte {
	a := sha256.Sum256([]byte("tare-synthetic-sig-a:" + label))
	b := sha256.Sum256([]byte("tare-synthetic-sig-b:" + label))
	return append(a[:], b[:]...)
}

// Ix is one instruction for the builder: a program key and the keys it reads.
type Ix struct {
	Program  string
	Accounts []string
	Data     []byte
}

// Balance is one token balance entry.
type Balance struct {
	Account  string
	Mint     string
	Owner    string
	Amount   uint64
	Decimals int
}

// TxSpec describes a transaction to build, as getTransaction returns it.
type TxSpec struct {
	SigLabel  string
	Slot      int64
	BlockTime int64
	Signers   []string // first is the fee payer
	Outer     []Ix
	Inner     map[int][]Ix // by outer index
	Fee       uint64
	Failed    bool
	// Lamports before and after, by account; accounts not listed keep 0 -> 0
	// unless they appear in PreLamports only.
	PreLamports  map[string]uint64
	PostLamports map[string]uint64
	PreTok       []Balance
	PostTok      []Balance
}

func compact(n int) []byte {
	var out []byte
	for {
		b := byte(n & 0x7f)
		n >>= 7
		if n == 0 {
			return append(out, b)
		}
		out = append(out, b|0x80)
	}
}

// Build returns the signature and the getTransaction result JSON.
func Build(t TxSpec) (string, json.RawMessage) {
	// account order: signers, then every other key in first-seen order.
	idx := map[string]int{}
	var keys []string
	add := func(k string) {
		if _, ok := idx[k]; !ok {
			idx[k] = len(keys)
			keys = append(keys, k)
		}
	}
	for _, s := range t.Signers {
		add(s)
	}
	for i, ix := range t.Outer {
		for _, a := range ix.Accounts {
			add(a)
		}
		add(ix.Program)
		for _, in := range t.Inner[i] {
			for _, a := range in.Accounts {
				add(a)
			}
			add(in.Program)
		}
	}
	for k := range t.PreLamports {
		_ = k
	}
	for _, b := range append(append([]Balance{}, t.PreTok...), t.PostTok...) {
		add(b.Account)
	}
	// lamport maps may name accounts not in an instruction
	for _, m := range []map[string]uint64{t.PreLamports, t.PostLamports} {
		for _, k := range sortedKeys(m) {
			add(k)
		}
	}

	sig := SigOf(t.SigLabel)
	var w bytes.Buffer
	w.Write(compact(len(t.Signers)))
	w.Write(sig)
	for i := 1; i < len(t.Signers); i++ {
		w.Write(SigOf(t.SigLabel + "/" + t.Signers[i]))
	}
	w.Write([]byte{byte(len(t.Signers)), 0, 0})
	w.Write(compact(len(keys)))
	for _, k := range keys {
		b, _ := decode.FromBase58(k)
		w.Write(b)
	}
	bh := sha256.Sum256([]byte("blockhash:" + t.SigLabel))
	w.Write(bh[:])
	w.Write(compact(len(t.Outer)))
	for _, ix := range t.Outer {
		w.WriteByte(byte(idx[ix.Program]))
		w.Write(compact(len(ix.Accounts)))
		for _, a := range ix.Accounts {
			w.WriteByte(byte(idx[a]))
		}
		w.Write(compact(len(ix.Data)))
		w.Write(ix.Data)
	}

	pre := make([]uint64, len(keys))
	post := make([]uint64, len(keys))
	for k, v := range t.PreLamports {
		pre[idx[k]] = v
	}
	for i := range keys {
		post[i] = pre[i]
	}
	for k, v := range t.PostLamports {
		post[idx[k]] = v
	}
	tb := func(bs []Balance) []map[string]any {
		out := []map[string]any{}
		for _, b := range bs {
			out = append(out, map[string]any{"accountIndex": idx[b.Account], "mint": b.Mint, "owner": b.Owner,
				"programId":     "TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA",
				"uiTokenAmount": map[string]any{"amount": u64s(b.Amount), "decimals": b.Decimals}})
		}
		return out
	}
	inner := []map[string]any{}
	for i := range t.Outer {
		ins := t.Inner[i]
		if len(ins) == 0 {
			continue
		}
		var list []map[string]any
		for _, in := range ins {
			acc := []int{}
			for _, a := range in.Accounts {
				acc = append(acc, idx[a])
			}
			list = append(list, map[string]any{"programIdIndex": idx[in.Program], "accounts": acc,
				"data": decode.Base58(in.Data), "stackHeight": 2})
		}
		inner = append(inner, map[string]any{"index": i, "instructions": list})
	}
	var errv any
	if t.Failed {
		errv = map[string]any{"InstructionError": []any{0, map[string]any{"Custom": 6001}}}
	}
	res := map[string]any{
		"slot":        t.Slot,
		"blockTime":   t.BlockTime,
		"version":     "legacy",
		"transaction": []string{base64.StdEncoding.EncodeToString(w.Bytes()), "base64"},
		"meta": map[string]any{
			"err": errv, "fee": t.Fee, "preBalances": pre, "postBalances": post,
			"preTokenBalances": tb(t.PreTok), "postTokenBalances": tb(t.PostTok),
			"innerInstructions": inner, "loadedAddresses": map[string]any{"writable": []string{}, "readonly": []string{}},
			"logMessages": []string{}, "computeUnitsConsumed": 120000,
		},
	}
	b, _ := json.Marshal(res)
	return decode.Base58(sig), b
}

func u64s(v uint64) string {
	var b [20]byte
	i := len(b)
	if v == 0 {
		return "0"
	}
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}

// U64 little-endian bytes.
func U64(v uint64) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint64(b, v)
	return b
}
