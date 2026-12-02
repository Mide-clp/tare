package decode

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"math/big"
)

// Account layouts the desk reads by RPC (M2 brief 6.6): the curve account, the
// PumpSwap pool and the curve's Global account. Fields are read in the IDL's
// order; an older, shorter account reads its missing trailing fields as zero.

var bondingCurveSpec = eventSpec{Curve, "BondingCurve", 6, []field{
	{"virtual_token_reserves", tU64}, {"virtual_quote_reserves", tU64},
	{"real_token_reserves", tU64}, {"real_quote_reserves", tU64},
	{"token_total_supply", tU64}, {"complete", tBool}, {"creator", tPubkey},
	{"is_mayhem_mode", tBool}, {"is_cashback_coin", tBool}, {"quote_mint", tPubkey},
	{"creator_fee_bps", tU64}, {"can_edit_creator_fee", tBool}, {"is_holder_reward", tBool},
	{"creator_fee", tU64}, {"protocol_fees", tU64}, {"depth", tU8},
	{"initial_virtual_quote_reserves", tU64}, {"post_complete_base_out", tU64},
	{"post_complete_quote_in", tU64},
}}

var poolSpec = eventSpec{PumpSwap, "Pool", 9, []field{
	{"pool_bump", tU8}, {"index", tU16}, {"creator", tPubkey}, {"base_mint", tPubkey},
	{"quote_mint", tPubkey}, {"lp_mint", tPubkey}, {"pool_base_token_account", tPubkey},
	{"pool_quote_token_account", tPubkey}, {"lp_supply", tU64}, {"coin_creator", tPubkey},
	{"is_mayhem_mode", tBool}, {"is_cashback_coin", tBool}, {"virtual_quote_reserves", tI128},
	{"creator_fee_bps", tU64}, {"can_edit_creator_fee", tBool}, {"is_holder_reward", tBool},
	{"protocol_fees", tU64}, {"creator_fees", tU64},
}}

// globalPrefixSpec is the head of the Global account: the fields the desk
// needs for curve progress. The rest of the account is not read.
var globalPrefixSpec = eventSpec{Curve, "Global", 8, []field{
	{"initialized", tBool}, {"authority", tPubkey}, {"fee_recipient", tPubkey},
	{"initial_virtual_token_reserves", tU64}, {"initial_virtual_sol_reserves", tU64},
	{"initial_real_token_reserves", tU64}, {"token_total_supply", tU64}, {"fee_basis_points", tU64},
}}

// BondingCurveLen is the current curve account length, discriminator included.
const BondingCurveLen = 166

// BondingCurve is a decoded curve account.
type BondingCurve struct {
	VirtualTokenReserves uint64
	VirtualQuoteReserves uint64
	RealTokenReserves    uint64
	RealQuoteReserves    uint64
	TokenTotalSupply     uint64
	Complete             bool
	Creator              string
	MayhemMode           bool
	QuoteMint            string // WSOLMint for SOL
	Depth                uint8
	Length               int
}

// Pool is a decoded PumpSwap pool account. The SOL side is the quote vault's
// amount plus VirtualQuoteReserves (signed).
type Pool struct {
	BaseMint             string
	QuoteMint            string
	LPMint               string
	BaseVault            string
	QuoteVault           string
	Creator              string
	CoinCreator          string
	LPSupply             uint64
	VirtualQuoteReserves *big.Int
}

// Global is the head of the curve's Global account.
type Global struct {
	InitialVirtualTokenReserves uint64
	InitialVirtualSolReserves   uint64
	InitialRealTokenReserves    uint64
	TokenTotalSupply            uint64
	FeeBasisPoints              uint64
}

// ErrAccountDiscriminator says the bytes are not the expected account type.
var ErrAccountDiscriminator = errors.New("account discriminator does not match")

func accountDisc(name string) []byte {
	h := sha256.Sum256([]byte("account:" + name))
	return h[:8]
}

func decodeAccount(spec *eventSpec, data []byte) (record, error) {
	if len(data) < 8 || !bytes.Equal(data[:8], accountDisc(spec.Name)) {
		return record{}, ErrAccountDiscriminator
	}
	rec, err := decodeRecord(spec, data[8:])
	if errors.Is(err, errTailTruncated) {
		// An account may end inside a field when an older layout was shorter
		// by less than one field; read what is whole.
		err = nil
	}
	return rec, err
}

// DecodeBondingCurve reads a curve account (base64 decoded data).
func DecodeBondingCurve(data []byte) (*BondingCurve, error) {
	rec, err := decodeAccount(&bondingCurveSpec, data)
	if err != nil {
		return nil, err
	}
	return &BondingCurve{
		VirtualTokenReserves: rec.u64("virtual_token_reserves"),
		VirtualQuoteReserves: rec.u64("virtual_quote_reserves"),
		RealTokenReserves:    rec.u64("real_token_reserves"),
		RealQuoteReserves:    rec.u64("real_quote_reserves"),
		TokenTotalSupply:     rec.u64("token_total_supply"),
		Complete:             rec.boolean("complete"),
		Creator:              rec.pk("creator"),
		MayhemMode:           rec.boolean("is_mayhem_mode"),
		QuoteMint:            normQuote(rec.pk("quote_mint")),
		Depth:                uint8(rec.u64("depth")),
		Length:               len(data),
	}, nil
}

// DecodePool reads a PumpSwap pool account.
func DecodePool(data []byte) (*Pool, error) {
	rec, err := decodeAccount(&poolSpec, data)
	if err != nil {
		return nil, err
	}
	v := rec.i128("virtual_quote_reserves")
	if v == nil {
		v = new(big.Int)
	}
	return &Pool{
		BaseMint: rec.pk("base_mint"), QuoteMint: normQuote(rec.pk("quote_mint")),
		LPMint: rec.pk("lp_mint"), BaseVault: rec.pk("pool_base_token_account"),
		QuoteVault: rec.pk("pool_quote_token_account"), Creator: rec.pk("creator"),
		CoinCreator: rec.pk("coin_creator"), LPSupply: rec.u64("lp_supply"),
		VirtualQuoteReserves: v,
	}, nil
}

// DecodeGlobal reads the head of the curve's Global account.
func DecodeGlobal(data []byte) (*Global, error) {
	rec, err := decodeAccount(&globalPrefixSpec, data)
	if err != nil {
		return nil, err
	}
	return &Global{
		InitialVirtualTokenReserves: rec.u64("initial_virtual_token_reserves"),
		InitialVirtualSolReserves:   rec.u64("initial_virtual_sol_reserves"),
		InitialRealTokenReserves:    rec.u64("initial_real_token_reserves"),
		TokenTotalSupply:            rec.u64("token_total_supply"),
		FeeBasisPoints:              rec.u64("fee_basis_points"),
	}, nil
}
