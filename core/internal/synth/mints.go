package synth

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strconv"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/tare/internal/solana/decode"
)

// MintSpec is how a synthetic token's own account on Solana looks, for
// Check a token: its authorities, its Token-2022 extensions and who holds
// its 20 largest accounts.
type MintSpec struct {
	Symbol          string
	Decimals        int
	Supply          float64 // whole tokens
	Token2022       bool
	MintAuthority   bool
	FreezeAuthority bool
	FeeBps          int  // transfer fee
	Hook            bool // a transfer hook program
	Delegate        bool // a permanent delegate
	Pausable        bool
	Paused          bool
	NonTransferable bool
	DefaultFrozen   bool
	Metadata        bool // the token metadata extension, with Symbol
	// Holders are the largest accounts' shares of the supply, largest
	// first; Program marks one owned by a program (a pool's vault).
	Holders []Holding
	// HoldersFail makes getTokenLargestAccounts answer an error.
	HoldersFail bool
}

// Holding is one large token account.
type Holding struct {
	Share   float64
	Program bool
}

// GripMint is a Token-2022 token no pool trades: a 12% transfer fee, a
// permanent delegate, a pause switch, and a node that will not list its
// holders.
var GripMint = Key("mint:GRIP")

// spread is a pool vault, then wallets holding the given total in falling
// shares, 20 accounts in all.
func spread(pool, wallets float64) []Holding {
	hs := []Holding{{Share: pool, Program: true}}
	w := 0.0
	for i := 0; i < 19; i++ {
		w += math.Pow(0.8, float64(i))
	}
	for i := 0; i < 19; i++ {
		hs = append(hs, Holding{Share: wallets * math.Pow(0.8, float64(i)) / w})
	}
	return hs
}

func (w *World) addMints() {
	w.Mints = map[string]*MintSpec{}
	for _, t := range w.Tokens {
		s := &MintSpec{Symbol: t.Symbol, Decimals: t.Decimals, Supply: t.Supply, Holders: spread(0.4, 0.15)}
		switch t.Symbol {
		case "KELP":
			s.MintAuthority = true
		case "TARN":
			s.FreezeAuthority = true
			s.Holders = spread(0.2, 0.42)
		case "WREN":
			s.Holders = spread(0.1, 0.75)
		case "DUNE":
			s.Token2022, s.FeeBps, s.Metadata = true, 300, true
		case "FERN":
			s.Token2022, s.Hook = true, true
		}
		w.Mints[t.Mint] = s
	}
	w.Mints[GripMint] = &MintSpec{Symbol: "GRIP", Decimals: 9, Supply: 5e8, Token2022: true, FeeBps: 1200, Delegate: true,
		Pausable: true, Metadata: true, HoldersFail: true}
	w.extraRPC["getMultipleAccounts"] = w.multipleAccounts
	w.extraRPC["getTokenLargestAccounts"] = w.largestAccounts
}

// keyOn is a made-up address that is (a wallet) or is not (a program
// address) on the Ed25519 curve.
func keyOn(label string, onCurve bool) string {
	for i := 0; ; i++ {
		s := sha256.Sum256([]byte("tare-synthetic-key:" + label + ":" + strconv.Itoa(i)))
		if wallet.OnCurve(s) == onCurve {
			return decode.Base58(s[:])
		}
	}
}

func keyBytes(s string) []byte {
	b, _ := decode.FromBase58(s)
	return b
}

func coption(b []byte, set bool, label string) []byte {
	if !set {
		return append(b, make([]byte, 36)...)
	}
	b = binary.LittleEndian.AppendUint32(b, 1)
	return append(b, keyBytes(Key(label))...)
}

func tlv(b []byte, typ uint16, v []byte) []byte {
	b = binary.LittleEndian.AppendUint16(b, typ)
	b = binary.LittleEndian.AppendUint16(b, uint16(len(v)))
	return append(b, v...)
}

func lenStr(b []byte, s string) []byte {
	b = binary.LittleEndian.AppendUint32(b, uint32(len(s)))
	return append(b, s...)
}

func (s *MintSpec) raw() uint64 { return uint64(s.Supply * math.Pow10(s.Decimals)) }

// data is the mint account's bytes, laid out as the token programs do.
func (s *MintSpec) data(mint string) []byte {
	b := coption(nil, s.MintAuthority, "mint-authority:"+s.Symbol)
	b = binary.LittleEndian.AppendUint64(b, s.raw())
	b = append(b, byte(s.Decimals), 1)
	b = coption(b, s.FreezeAuthority, "freeze-authority:"+s.Symbol)
	if !s.Token2022 {
		return b
	}
	b = append(b, make([]byte, 165-len(b))...)
	b = append(b, 1) // a mint
	if s.FeeBps > 0 {
		v := append(keyBytes(Key("fee-authority:"+s.Symbol)), keyBytes(Key("withdraw-authority:"+s.Symbol))...)
		v = binary.LittleEndian.AppendUint64(v, 0)
		for i := 0; i < 2; i++ {
			v = binary.LittleEndian.AppendUint64(v, 0)
			v = binary.LittleEndian.AppendUint64(v, math.MaxUint64)
			v = binary.LittleEndian.AppendUint16(v, uint16(s.FeeBps))
		}
		b = tlv(b, 1, v)
	}
	if s.DefaultFrozen {
		b = tlv(b, 6, []byte{2})
	}
	if s.NonTransferable {
		b = tlv(b, 9, nil)
	}
	if s.Delegate {
		b = tlv(b, 12, keyBytes(Key("delegate:"+s.Symbol)))
	}
	if s.Hook {
		b = tlv(b, 14, append(keyBytes(Key("hook-authority:"+s.Symbol)), keyBytes(Key("hook-program"))...))
	}
	if s.Metadata {
		v := append(keyBytes(Key("update-authority:"+s.Symbol)), keyBytes(mint)...)
		v = lenStr(v, s.Symbol+" token")
		v = lenStr(v, s.Symbol)
		v = lenStr(v, "https://example.invalid/"+s.Symbol)
		v = binary.LittleEndian.AppendUint32(v, 0)
		b = tlv(b, 19, v)
	}
	if s.Pausable {
		v := keyBytes(Key("pause-authority:" + s.Symbol))
		p := byte(0)
		if s.Paused {
			p = 1
		}
		b = tlv(b, 26, append(v, p))
	}
	return b
}

// holderKey is the i-th largest token account of a mint, and its owner.
func holderKey(sym string, i int) string { return Key("holder:" + sym + ":" + strconv.Itoa(i)) }
func ownerKey(sym string, i int, program bool) string {
	return keyOn("owner:"+sym+":"+strconv.Itoa(i), !program)
}

func account(owner string, data []byte) map[string]any {
	return map[string]any{"data": []string{base64.StdEncoding.EncodeToString(data), "base64"}, "executable": false,
		"lamports": 2039280, "owner": owner, "rentEpoch": 0, "space": len(data)}
}

func (w *World) multipleAccounts(params []json.RawMessage) (any, error) {
	var keys []string
	if len(params) > 0 {
		_ = json.Unmarshal(params[0], &keys)
	}
	out := []any{}
	for _, k := range keys {
		out = append(out, w.accountOf(k))
	}
	return map[string]any{"context": map[string]any{"slot": SlotAt(Now)}, "value": out}, nil
}

func (w *World) accountOf(k string) any {
	if s, ok := w.Mints[k]; ok {
		prog := wallet.TokenProgram.String()
		if s.Token2022 {
			prog = wallet.Token2022Program.String()
		}
		return account(prog, s.data(k))
	}
	for mint, s := range w.Mints {
		for i, h := range s.Holders {
			if holderKey(s.Symbol, i) != k {
				continue
			}
			b := append(keyBytes(mint), keyBytes(ownerKey(s.Symbol, i, h.Program))...)
			b = binary.LittleEndian.AppendUint64(b, uint64(h.Share*float64(s.raw())))
			b = append(b, make([]byte, 36)...) // no delegate
			b = append(b, 1)                   // initialized
			b = append(b, make([]byte, 12+8+36)...)
			prog := wallet.TokenProgram.String()
			if s.Token2022 {
				prog = wallet.Token2022Program.String()
			}
			return account(prog, b)
		}
	}
	if k == WSOL || w.PoolByAddress(k) != nil {
		return account("11111111111111111111111111111111", nil)
	}
	return nil
}

func (w *World) largestAccounts(params []json.RawMessage) (any, error) {
	var mint string
	if len(params) > 0 {
		_ = json.Unmarshal(params[0], &mint)
	}
	s, ok := w.Mints[mint]
	if !ok {
		return nil, errors.New("Invalid param: not a Token mint")
	}
	if s.HoldersFail {
		return nil, errors.New("Too many accounts requested")
	}
	order := make([]int, len(s.Holders))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return s.Holders[order[a]].Share > s.Holders[order[b]].Share })
	list := []any{}
	for _, i := range order {
		h := s.Holders[i]
		raw := uint64(h.Share * float64(s.raw()))
		ui := float64(raw) / math.Pow10(s.Decimals)
		list = append(list, map[string]any{"address": holderKey(s.Symbol, i), "amount": strconv.FormatUint(raw, 10),
			"decimals": s.Decimals, "uiAmount": ui, "uiAmountString": strconv.FormatFloat(ui, 'f', -1, 64)})
	}
	return map[string]any{"context": map[string]any{"slot": SlotAt(Now)}, "value": list}, nil
}
