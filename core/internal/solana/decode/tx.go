package decode

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
)

// Tx is one transaction as the decoder needs it: the resolved account list,
// the top level instructions and the inner instruction sets.
type Tx struct {
	Signature string
	Slot      uint64
	BlockTime int64 // 0 when the message did not carry one (stream notifications)
	Version   int   // -1 legacy, 0 for v0
	Failed    bool
	Signers   int      // the message's required signatures: Accounts[:Signers] signed it
	Accounts  []string // static keys, then loaded writable, then loaded readonly
	Outer     []Ix
	Inner     map[int][]Ix // by outer instruction index
	// Meta keeps the balance fields for cross checks; the decoder itself does
	// not infer anything from balances (M2 brief 7.5 rule 3).
	Meta TxMeta
}

// Ix is one compiled instruction with its program resolved.
type Ix struct {
	ProgramIndex int
	Program      string
	Accounts     []int
	Data         []byte
	StackHeight  int // 1 for top level; 0 when the message did not say
}

// TxMeta is the part of the transaction status meta the decoder reads.
type TxMeta struct {
	Err               json.RawMessage  `json:"err"`
	InnerInstructions []innerSet       `json:"innerInstructions"`
	LoadedAddresses   *loadedAddresses `json:"loadedAddresses"`
	PreBalances       []uint64         `json:"preBalances"`
	PostBalances      []uint64         `json:"postBalances"`
	PreTokenBalances  []TokenBalance   `json:"preTokenBalances"`
	PostTokenBalances []TokenBalance   `json:"postTokenBalances"`
}

// TokenBalance is one entry of pre or post token balances.
type TokenBalance struct {
	AccountIndex  int    `json:"accountIndex"`
	Mint          string `json:"mint"`
	Owner         string `json:"owner"`
	UITokenAmount struct {
		Amount   string `json:"amount"`
		Decimals int    `json:"decimals"`
	} `json:"uiTokenAmount"`
}

type innerSet struct {
	Index        int        `json:"index"`
	Instructions []innerRaw `json:"instructions"`
}

type innerRaw struct {
	ProgramIDIndex int    `json:"programIdIndex"`
	Accounts       []int  `json:"accounts"`
	Data           string `json:"data"`
	StackHeight    *int   `json:"stackHeight"`
}

type loadedAddresses struct {
	Writable []string `json:"writable"`
	Readonly []string `json:"readonly"`
}

// Errors a parse returns. ErrUnsupportedVersion is a refusal, not a bug: the
// decoder reads legacy, v0 and v1 messages and refuses anything newer
// rather than guess its layout.
var (
	ErrNotTransaction     = errors.New("not a transaction notification")
	ErrUnsupportedVersion = errors.New("transaction version not supported")
	ErrEncoding           = errors.New("transaction encoding not base64")
)

// ParseNotification reads one message as received: a Helius
// transactionNotification, a getTransaction JSON-RPC reply, or a bare
// getTransaction result. All three carry the transaction as base64 and the
// inner instruction data as base58 (M2 brief 7.2).
func ParseNotification(raw []byte) (*Tx, error) {
	var top struct {
		Method string `json:"method"`
		Params *struct {
			Result json.RawMessage `json:"result"`
		} `json:"params"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotTransaction, err)
	}
	body := json.RawMessage(raw)
	switch {
	case top.Params != nil && len(top.Params.Result) > 0:
		body = top.Params.Result
	case len(top.Result) > 0 && string(top.Result) != "null":
		body = top.Result
	}
	var res struct {
		Transaction json.RawMessage `json:"transaction"`
		Meta        *TxMeta         `json:"meta"`
		Signature   string          `json:"signature"`
		Slot        uint64          `json:"slot"`
		BlockTime   *int64          `json:"blockTime"`
	}
	if err := json.Unmarshal(body, &res); err != nil || len(res.Transaction) == 0 {
		return nil, ErrNotTransaction
	}
	enc := res.Transaction
	meta := res.Meta
	// Helius wraps {transaction: [data, enc], meta, version}.
	if len(enc) > 0 && enc[0] == '{' {
		var inner struct {
			Transaction json.RawMessage `json:"transaction"`
			Meta        *TxMeta         `json:"meta"`
		}
		if err := json.Unmarshal(enc, &inner); err != nil {
			return nil, ErrNotTransaction
		}
		enc = inner.Transaction
		if inner.Meta != nil {
			meta = inner.Meta
		}
	}
	var pair []string
	if err := json.Unmarshal(enc, &pair); err != nil || len(pair) != 2 {
		return nil, ErrEncoding
	}
	if pair[1] != "base64" {
		return nil, ErrEncoding
	}
	wire, err := base64.StdEncoding.DecodeString(pair[0])
	if err != nil {
		return nil, ErrEncoding
	}
	if meta == nil {
		return nil, fmt.Errorf("%w: no meta", ErrNotTransaction)
	}
	tx, err := parseWire(wire, meta)
	if err != nil {
		return nil, err
	}
	tx.Slot = res.Slot
	if res.BlockTime != nil {
		tx.BlockTime = *res.BlockTime
	}
	if res.Signature != "" {
		tx.Signature = res.Signature
	}
	return tx, nil
}

// v1Prefix is the first byte of a version 1 transaction (SIMD-0385). Legacy
// and v0 transactions start with their signature count, which is at most 12,
// so the byte cannot be confused with one.
const v1Prefix = 0x81

// parseWire reads a serialized legacy, v0 or v1 transaction and attaches meta.
func parseWire(wire []byte, meta *TxMeta) (*Tx, error) {
	if len(wire) > 0 && wire[0] == v1Prefix {
		return parseV1(wire, meta)
	}
	rd := &reader{b: wire}
	nsig, err := rd.compactU16()
	if err != nil {
		return nil, err
	}
	tx := &Tx{Version: -1, Inner: map[int][]Ix{}, Meta: *meta}
	for i := 0; i < nsig; i++ {
		s, err := rd.take(64)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			tx.Signature = Base58(s)
		}
	}
	if rd.remaining() == 0 {
		return nil, errShort
	}
	if p := rd.b[rd.off]; p&0x80 != 0 {
		v := int(p & 0x7f)
		if v != 0 { // v1 is read above; anything newer is refused
			return nil, fmt.Errorf("%w: v%d", ErrUnsupportedVersion, v)
		}
		tx.Version = 0
		rd.off++
	}
	hdr, err := rd.take(3) // message header
	if err != nil {
		return nil, err
	}
	tx.Signers = int(hdr[0])
	nkeys, err := rd.compactU16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < nkeys; i++ {
		k, err := rd.pubkey()
		if err != nil {
			return nil, err
		}
		tx.Accounts = append(tx.Accounts, k)
	}
	if _, err := rd.take(32); err != nil { // recent blockhash
		return nil, err
	}
	nix, err := rd.compactU16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < nix; i++ {
		pi, err := rd.u8()
		if err != nil {
			return nil, err
		}
		na, err := rd.compactU16()
		if err != nil {
			return nil, err
		}
		acc := make([]int, na)
		for j := range acc {
			a, err := rd.u8()
			if err != nil {
				return nil, err
			}
			acc[j] = int(a)
		}
		nd, err := rd.compactU16()
		if err != nil {
			return nil, err
		}
		data, err := rd.take(nd)
		if err != nil {
			return nil, err
		}
		tx.Outer = append(tx.Outer, Ix{ProgramIndex: int(pi), Accounts: acc, Data: data, StackHeight: 1})
	}
	// v0 lookup tables follow; their resolved keys come from meta.loadedAddresses.
	return finish(tx, meta)
}

// parseV1 reads a version 1 transaction (SIMD-0385, active on mainnet since
// September 2026): version byte, legacy header, a u32 config mask, the
// lifetime (blockhash), u8 instruction and address counts, the addresses, 4
// bytes per set mask bit of config values, a (u8 program index, u8 account
// count, u16 data length) header per instruction, then each instruction's
// account indexes and data, and the signatures last. There are no lookup
// tables.
func parseV1(wire []byte, meta *TxMeta) (*Tx, error) {
	rd := &reader{b: wire, off: 1}
	tx := &Tx{Version: 1, Inner: map[int][]Ix{}, Meta: *meta}
	hdr, err := rd.take(3)
	if err != nil {
		return nil, err
	}
	nsig := int(hdr[0])
	tx.Signers = nsig
	mask, err := rd.u32()
	if err != nil {
		return nil, err
	}
	if _, err := rd.take(32); err != nil { // lifetime specifier
		return nil, err
	}
	nix, err := rd.u8()
	if err != nil {
		return nil, err
	}
	naddr, err := rd.u8()
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(naddr); i++ {
		k, err := rd.pubkey()
		if err != nil {
			return nil, err
		}
		tx.Accounts = append(tx.Accounts, k)
	}
	bits := 0
	for m := mask; m != 0; m &= m - 1 {
		bits++
	}
	if _, err := rd.take(4 * bits); err != nil { // config values
		return nil, err
	}
	type ixHdr struct {
		prog, nacc int
		ndata      uint16
	}
	hdrs := make([]ixHdr, nix)
	for i := range hdrs {
		p, err := rd.u8()
		if err != nil {
			return nil, err
		}
		na, err := rd.u8()
		if err != nil {
			return nil, err
		}
		nd, err := rd.u16()
		if err != nil {
			return nil, err
		}
		hdrs[i] = ixHdr{int(p), int(na), nd}
	}
	for _, h := range hdrs {
		accRaw, err := rd.take(h.nacc)
		if err != nil {
			return nil, err
		}
		acc := make([]int, len(accRaw))
		for j, a := range accRaw {
			acc[j] = int(a)
		}
		data, err := rd.take(int(h.ndata))
		if err != nil {
			return nil, err
		}
		tx.Outer = append(tx.Outer, Ix{ProgramIndex: h.prog, Accounts: acc, Data: data, StackHeight: 1})
	}
	if rd.remaining() != 64*nsig || nsig == 0 {
		return nil, fmt.Errorf("v1: %d bytes left for %d signatures", rd.remaining(), nsig)
	}
	tx.Signature = Base58(rd.b[rd.off : rd.off+64])
	return finish(tx, meta)
}

// finish resolves the loaded addresses, the failure flag and every
// instruction's program.
func finish(tx *Tx, meta *TxMeta) (*Tx, error) {
	if meta.LoadedAddresses != nil {
		tx.Accounts = append(tx.Accounts, meta.LoadedAddresses.Writable...)
		tx.Accounts = append(tx.Accounts, meta.LoadedAddresses.Readonly...)
	}
	if len(meta.Err) > 0 && string(meta.Err) != "null" {
		tx.Failed = true
	}
	for i := range tx.Outer {
		if err := tx.resolve(&tx.Outer[i]); err != nil {
			return nil, err
		}
	}
	for _, set := range meta.InnerInstructions {
		for _, r := range set.Instructions {
			data, err := FromBase58(r.Data)
			if err != nil {
				return nil, fmt.Errorf("inner instruction data: %w", err)
			}
			ix := Ix{ProgramIndex: r.ProgramIDIndex, Accounts: r.Accounts, Data: data}
			if r.StackHeight != nil {
				ix.StackHeight = *r.StackHeight
			}
			if err := tx.resolve(&ix); err != nil {
				return nil, err
			}
			tx.Inner[set.Index] = append(tx.Inner[set.Index], ix)
		}
	}
	return tx, nil
}

var errAccountIndex = errors.New("account index outside the resolved account list")

func (tx *Tx) resolve(ix *Ix) error {
	if ix.ProgramIndex < 0 || ix.ProgramIndex >= len(tx.Accounts) {
		return errAccountIndex
	}
	ix.Program = tx.Accounts[ix.ProgramIndex]
	return nil
}

// Account returns the key at an instruction's account position, or "".
func (tx *Tx) Account(ix *Ix, pos int) string {
	if pos < 0 || pos >= len(ix.Accounts) {
		return ""
	}
	i := ix.Accounts[pos]
	if i < 0 || i >= len(tx.Accounts) {
		return ""
	}
	return tx.Accounts[i]
}
