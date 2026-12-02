package decode

import (
	"errors"
	"fmt"
	"math/big"
)

// The fee side of the pump programs (M4 brief 4.2; M4 W1). This file adds,
// beside the M2 account readers in accounts.go:
//
//   - FeeConfig, the fee program's config account: the market cap tiers the
//     curve and PumpSwap charge by (pump_fees.json at the pinned commit);
//   - CurveAccount and PoolAccount, every field of the curve and pool accounts
//     (the M2 views keep only what the series needs; the fill engine needs the
//     creator fee, cashback, fee bucket and post completion fields too);
//   - GlobalAccount, every field of the curve's Global (the fee fallback,
//     creator_fee_configurable, the migration fee);
//   - AMMGlobalConfig, PumpSwap's GlobalConfig (its fee fallback).
//
// Fields are read in the IDL's order; a shorter, older account reads its
// missing trailing fields as zero, as accounts.go does. TestFeeLayoutsMatchIDL
// walks every field against the pinned IDLs.

// FeeProgramID is the pump fee program (pump_fees.json's address).
const FeeProgramID = "pfeeUxB6jkeY1Hxd7CsFCAjcbHA9rWtchMGdZ6VojVZ"

// USDCMint is the one stable quote the fee program charges stable tiers for
// (pump_fees STABLE_QUOTE_MINTS, read in pump-sdk 4.1.0 fees.ts).
const USDCMint = "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"

// Token2022NativeMint is the Token-2022 native mint, SOL-like to the fee
// program (pump_fees is_sol_like_quote_mint).
const Token2022NativeMint = "9pan9bMn5HatX4EJdBwg9VgCa7Uz5HL8N1m5D3NdXejP"

// Fees are one fee schedule, in basis points.
type Fees struct {
	LPFeeBps       uint64 `json:"lp_fee_bps"`
	ProtocolFeeBps uint64 `json:"protocol_fee_bps"`
	CreatorFeeBps  uint64 `json:"creator_fee_bps"`
}

// IsZero reports an all zero schedule (how the fee program marks
// exotic_flat_fees unset).
func (f Fees) IsZero() bool { return f.LPFeeBps == 0 && f.ProtocolFeeBps == 0 && f.CreatorFeeBps == 0 }

// FeeTier is one market cap tier: the schedule from a threshold in the
// quote's base units (lamports for SOL).
type FeeTier struct {
	MarketCapThreshold *big.Int `json:"market_cap_lamports_threshold"` // u128
	Fees               Fees     `json:"fees"`
}

// FeeConfig is the fee program's config account for one trading program
// (the curve's or PumpSwap's; the PDA is seeded with that program's id).
type FeeConfig struct {
	Admin          string    `json:"admin"`
	FlatFees       Fees      `json:"flat_fees"` // non canonical pools
	FeeTiers       []FeeTier `json:"fee_tiers"` // SOL-like quotes
	StableFeeTiers []FeeTier `json:"stable_fee_tiers"`
	ExoticFlatFees Fees      `json:"exotic_flat_fees"` // other quotes; unset when all zero
	Length         int       `json:"length"`
}

// CurveAccount is every field of the curve's BondingCurve account.
type CurveAccount struct {
	VirtualTokenReserves        uint64 `json:"virtual_token_reserves"`
	VirtualQuoteReserves        uint64 `json:"virtual_quote_reserves"`
	RealTokenReserves           uint64 `json:"real_token_reserves"`
	RealQuoteReserves           uint64 `json:"real_quote_reserves"`
	TokenTotalSupply            uint64 `json:"token_total_supply"`
	Complete                    bool   `json:"complete"`
	Creator                     string `json:"creator"`
	MayhemMode                  bool   `json:"is_mayhem_mode"`
	CashbackCoin                bool   `json:"is_cashback_coin"`
	QuoteMint                   string `json:"quote_mint"` // as stored: the default key for older SOL curves
	CreatorFeeBps               uint64 `json:"creator_fee_bps"`
	CanEditCreatorFee           bool   `json:"can_edit_creator_fee"`
	HolderReward                bool   `json:"is_holder_reward"`
	CreatorFee                  uint64 `json:"creator_fee"`
	ProtocolFees                uint64 `json:"protocol_fees"`
	Depth                       uint8  `json:"depth"`
	InitialVirtualQuoteReserves uint64 `json:"initial_virtual_quote_reserves"`
	PostCompleteBaseOut         uint64 `json:"post_complete_base_out"`
	PostCompleteQuoteIn         uint64 `json:"post_complete_quote_in"`
	// Length is the account's byte length; Fields is how many IDL fields the
	// bytes held (19 for the current 166 byte layout).
	Length int `json:"length"`
	Fields int `json:"fields"`
}

// SOLQuote reports whether the curve is quoted in SOL.
func (c *CurveAccount) SOLQuote() bool { return IsSOLQuote(c.QuoteMint) }

// PoolAccount is every field of PumpSwap's Pool account.
type PoolAccount struct {
	PoolBump             uint8    `json:"pool_bump"`
	Index                uint16   `json:"index"`
	Creator              string   `json:"creator"`
	BaseMint             string   `json:"base_mint"`
	QuoteMint            string   `json:"quote_mint"`
	LPMint               string   `json:"lp_mint"`
	BaseVault            string   `json:"pool_base_token_account"`
	QuoteVault           string   `json:"pool_quote_token_account"`
	LPSupply             uint64   `json:"lp_supply"`
	CoinCreator          string   `json:"coin_creator"`
	MayhemMode           bool     `json:"is_mayhem_mode"`
	CashbackCoin         bool     `json:"is_cashback_coin"`
	VirtualQuoteReserves *big.Int `json:"virtual_quote_reserves"` // i128, negative allowed since 30 Sep 2026
	CreatorFeeBps        uint64   `json:"creator_fee_bps"`
	CanEditCreatorFee    bool     `json:"can_edit_creator_fee"`
	HolderReward         bool     `json:"is_holder_reward"`
	ProtocolFees         uint64   `json:"protocol_fees"`
	CreatorFees          uint64   `json:"creator_fees"`
	Length               int      `json:"length"`
	Fields               int      `json:"fields"`
}

// GlobalAccount is every field of the curve's Global account the fill
// engine reads (all of them, in order; the arrays are kept whole).
type GlobalAccount struct {
	Initialized                  bool   `json:"initialized"`
	Authority                    string `json:"authority"`
	FeeRecipient                 string `json:"fee_recipient"`
	InitialVirtualTokenReserves  uint64 `json:"initial_virtual_token_reserves"`
	InitialVirtualSolReserves    uint64 `json:"initial_virtual_sol_reserves"`
	InitialRealTokenReserves     uint64 `json:"initial_real_token_reserves"`
	TokenTotalSupply             uint64 `json:"token_total_supply"`
	FeeBasisPoints               uint64 `json:"fee_basis_points"`
	EnableMigrate                bool   `json:"enable_migrate"`
	PoolMigrationFee             uint64 `json:"pool_migration_fee"`
	CreatorFeeBasisPoints        uint64 `json:"creator_fee_basis_points"`
	CreateV2Enabled              bool   `json:"create_v2_enabled"`
	MayhemModeEnabled            bool   `json:"mayhem_mode_enabled"`
	CashbackEnabled              bool   `json:"is_cashback_enabled"`
	BuybackBasisPoints           uint64 `json:"buyback_basis_points"`
	InitialVirtualQuoteReserves  uint64 `json:"initial_virtual_quote_reserves"`
	CreatorFeeConfigurable       bool   `json:"creator_fee_configurable"`
	MaxConfigurableCreatorFeeBps uint64 `json:"max_configurable_creator_fee_bps"`
	HolderRewardEnabled          bool   `json:"is_holder_reward_enabled"`
	MaxCurveDepth                uint8  `json:"max_curve_depth"`
	Length                       int    `json:"length"`
	Fields                       int    `json:"fields"`
}

// AMMGlobalConfig is PumpSwap's GlobalConfig account.
type AMMGlobalConfig struct {
	Admin                        string `json:"admin"`
	LPFeeBasisPoints             uint64 `json:"lp_fee_basis_points"`
	ProtocolFeeBasisPoints       uint64 `json:"protocol_fee_basis_points"`
	DisableFlags                 uint8  `json:"disable_flags"`
	CoinCreatorFeeBasisPoints    uint64 `json:"coin_creator_fee_basis_points"`
	MayhemModeEnabled            bool   `json:"mayhem_mode_enabled"`
	CashbackEnabled              bool   `json:"is_cashback_enabled"`
	BuybackBasisPoints           uint64 `json:"buyback_basis_points"`
	BoostEnabled                 bool   `json:"boost_enabled"`
	CreatorFeeConfigurable       bool   `json:"creator_fee_configurable"`
	MaxConfigurableCreatorFeeBps uint64 `json:"max_configurable_creator_fee_bps"`
	Length                       int    `json:"length"`
	Fields                       int    `json:"fields"`
}

// Field types beyond layout.go's, spelled the way feeIDLType renders the IDL.
const (
	tU128       = "u128"
	tFees       = "Fees"
	tFeeTierVec = "vec<FeeTier>"
	tPubkeyArr7 = "[pubkey;7]"
	tPubkeyArr8 = "[pubkey;8]"
	tPubkeyArr1 = "[pubkey;1]"
	maxFeeTiers = 256 // bounds a corrupt vector length
)

// feeLayout is one account layout read by readFeeLayout. Required is the
// count of leading fields that must be present.
type feeLayout struct {
	Program  string // the IDL file: pump.json, pump_amm.json or pump_fees.json
	Name     string
	Required int
	Fields   []field
}

var feeConfigLayout = feeLayout{"pump_fees.json", "FeeConfig", 4, []field{
	{"bump", tU8}, {"admin", tPubkey}, {"flat_fees", tFees}, {"fee_tiers", tFeeTierVec},
	{"stable_fee_tiers", tFeeTierVec}, {"exotic_flat_fees", tFees},
}}

var feesStruct = []field{{"lp_fee_bps", tU64}, {"protocol_fee_bps", tU64}, {"creator_fee_bps", tU64}}
var feeTierStruct = []field{{"market_cap_lamports_threshold", tU128}, {"fees", tFees}}

var globalLayout = feeLayout{"pump.json", "Global", 8, []field{
	{"initialized", tBool}, {"authority", tPubkey}, {"fee_recipient", tPubkey},
	{"initial_virtual_token_reserves", tU64}, {"initial_virtual_sol_reserves", tU64},
	{"initial_real_token_reserves", tU64}, {"token_total_supply", tU64}, {"fee_basis_points", tU64},
	{"withdraw_authority", tPubkey}, {"enable_migrate", tBool}, {"pool_migration_fee", tU64},
	{"creator_fee_basis_points", tU64}, {"fee_recipients", tPubkeyArr7},
	{"set_creator_authority", tPubkey}, {"admin_set_creator_authority", tPubkey},
	{"create_v2_enabled", tBool}, {"whitelist_pda", tPubkey}, {"reserved_fee_recipient", tPubkey},
	{"mayhem_mode_enabled", tBool}, {"reserved_fee_recipients", tPubkeyArr7},
	{"is_cashback_enabled", tBool}, {"buyback_fee_recipients", tPubkeyArr8},
	{"buyback_basis_points", tU64}, {"initial_virtual_quote_reserves", tU64},
	{"whitelisted_quote_mints", tPubkeyArr1}, {"creator_fee_configurable", tBool},
	{"max_configurable_creator_fee_bps", tU64}, {"holder_reward_claim_authority", tPubkey},
	{"is_holder_reward_enabled", tBool}, {"max_curve_depth", tU8},
}}

var ammGlobalConfigLayout = feeLayout{"pump_amm.json", "GlobalConfig", 4, []field{
	{"admin", tPubkey}, {"lp_fee_basis_points", tU64}, {"protocol_fee_basis_points", tU64},
	{"disable_flags", tU8}, {"protocol_fee_recipients", tPubkeyArr8},
	{"coin_creator_fee_basis_points", tU64}, {"admin_set_coin_creator_authority", tPubkey},
	{"whitelist_pda", tPubkey}, {"reserved_fee_recipient", tPubkey}, {"mayhem_mode_enabled", tBool},
	{"reserved_fee_recipients", tPubkeyArr7}, {"is_cashback_enabled", tBool},
	{"buyback_fee_recipients", tPubkeyArr8}, {"buyback_basis_points", tU64},
	{"boost_authority", tPubkey}, {"boost_enabled", tBool}, {"creator_fee_configurable", tBool},
	{"max_configurable_creator_fee_bps", tU64},
}}

func readFees(rd *reader) (Fees, error) {
	var f Fees
	var err error
	if f.LPFeeBps, err = rd.u64(); err != nil {
		return f, err
	}
	if f.ProtocolFeeBps, err = rd.u64(); err != nil {
		return f, err
	}
	f.CreatorFeeBps, err = rd.u64()
	return f, err
}

func readU128(rd *reader) (*big.Int, error) {
	v, err := rd.take(16)
	if err != nil {
		return nil, err
	}
	be := make([]byte, 16)
	for i := range be {
		be[i] = v[15-i]
	}
	return new(big.Int).SetBytes(be), nil
}

func readFeeField(rd *reader, t string) (any, error) {
	switch t {
	case tU128:
		return readU128(rd)
	case tFees:
		return readFees(rd)
	case tFeeTierVec:
		n, err := rd.u32()
		if err != nil {
			return nil, err
		}
		if n > maxFeeTiers {
			return nil, errors.New("fee tier vector length over bound")
		}
		out := make([]FeeTier, 0, n)
		for i := uint32(0); i < n; i++ {
			th, err := readU128(rd)
			if err != nil {
				return nil, err
			}
			f, err := readFees(rd)
			if err != nil {
				return nil, err
			}
			out = append(out, FeeTier{th, f})
		}
		return out, nil
	case tPubkeyArr1, tPubkeyArr7, tPubkeyArr8:
		n := map[string]int{tPubkeyArr1: 1, tPubkeyArr7: 7, tPubkeyArr8: 8}[t]
		out := make([]string, n)
		for i := range out {
			k, err := rd.pubkey()
			if err != nil {
				return nil, err
			}
			out[i] = k
		}
		return out, nil
	}
	return readField(rd, t)
}

// readFeeLayout reads an account by its layout: strict on the first Required
// fields, tolerant on the tail (a field cut part way ends the read).
func readFeeLayout(l *feeLayout, data []byte) (map[string]any, int, error) {
	if len(data) < 8 || string(data[:8]) != string(accountDisc(l.Name)) {
		return nil, 0, ErrAccountDiscriminator
	}
	rd := &reader{b: data[8:]}
	vals := make(map[string]any, len(l.Fields))
	n := 0
	for i, f := range l.Fields {
		if i >= l.Required && rd.remaining() == 0 {
			break
		}
		save := rd.off
		v, err := readFeeField(rd, f.Type)
		if err != nil {
			if i < l.Required {
				return nil, n, fmt.Errorf("%s.%s: %w", l.Name, f.Name, err)
			}
			rd.off = save
			break
		}
		vals[f.Name] = v
		n++
	}
	return vals, n, nil
}

func vU64(m map[string]any, k string) uint64 {
	switch v := m[k].(type) {
	case uint64:
		return v
	case uint8:
		return uint64(v)
	case uint16:
		return uint64(v)
	}
	return 0
}
func vBool(m map[string]any, k string) bool { b, _ := m[k].(bool); return b }
func vKey(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

// DecodeFeeConfig reads the fee program's FeeConfig account.
func DecodeFeeConfig(data []byte) (*FeeConfig, error) {
	m, _, err := readFeeLayout(&feeConfigLayout, data)
	if err != nil {
		return nil, err
	}
	fc := &FeeConfig{Admin: vKey(m, "admin"), Length: len(data)}
	fc.FlatFees, _ = m["flat_fees"].(Fees)
	fc.FeeTiers, _ = m["fee_tiers"].([]FeeTier)
	fc.StableFeeTiers, _ = m["stable_fee_tiers"].([]FeeTier)
	fc.ExoticFlatFees, _ = m["exotic_flat_fees"].(Fees)
	return fc, nil
}

// DecodeCurveAccount reads every field of a curve account. An older, shorter
// account reads its missing trailing fields as zero; Fields says how many
// were present.
func DecodeCurveAccount(data []byte) (*CurveAccount, error) {
	rec, err := decodeAccount(&bondingCurveSpec, data)
	if err != nil {
		return nil, err
	}
	return &CurveAccount{
		VirtualTokenReserves:        rec.u64("virtual_token_reserves"),
		VirtualQuoteReserves:        rec.u64("virtual_quote_reserves"),
		RealTokenReserves:           rec.u64("real_token_reserves"),
		RealQuoteReserves:           rec.u64("real_quote_reserves"),
		TokenTotalSupply:            rec.u64("token_total_supply"),
		Complete:                    rec.boolean("complete"),
		Creator:                     rec.pk("creator"),
		MayhemMode:                  rec.boolean("is_mayhem_mode"),
		CashbackCoin:                rec.boolean("is_cashback_coin"),
		QuoteMint:                   rec.pk("quote_mint"),
		CreatorFeeBps:               rec.u64("creator_fee_bps"),
		CanEditCreatorFee:           rec.boolean("can_edit_creator_fee"),
		HolderReward:                rec.boolean("is_holder_reward"),
		CreatorFee:                  rec.u64("creator_fee"),
		ProtocolFees:                rec.u64("protocol_fees"),
		Depth:                       uint8(rec.u64("depth")),
		InitialVirtualQuoteReserves: rec.u64("initial_virtual_quote_reserves"),
		PostCompleteBaseOut:         rec.u64("post_complete_base_out"),
		PostCompleteQuoteIn:         rec.u64("post_complete_quote_in"),
		Length:                      len(data),
		Fields:                      len(rec.vals),
	}, nil
}

// DecodePoolAccount reads every field of a PumpSwap pool account.
func DecodePoolAccount(data []byte) (*PoolAccount, error) {
	rec, err := decodeAccount(&poolSpec, data)
	if err != nil {
		return nil, err
	}
	v := rec.i128("virtual_quote_reserves")
	if v == nil {
		v = new(big.Int)
	}
	return &PoolAccount{
		PoolBump: uint8(rec.u64("pool_bump")), Index: uint16(rec.u64("index")),
		Creator: rec.pk("creator"), BaseMint: rec.pk("base_mint"), QuoteMint: rec.pk("quote_mint"),
		LPMint: rec.pk("lp_mint"), BaseVault: rec.pk("pool_base_token_account"),
		QuoteVault: rec.pk("pool_quote_token_account"), LPSupply: rec.u64("lp_supply"),
		CoinCreator: rec.pk("coin_creator"), MayhemMode: rec.boolean("is_mayhem_mode"),
		CashbackCoin: rec.boolean("is_cashback_coin"), VirtualQuoteReserves: v,
		CreatorFeeBps: rec.u64("creator_fee_bps"), CanEditCreatorFee: rec.boolean("can_edit_creator_fee"),
		HolderReward: rec.boolean("is_holder_reward"), ProtocolFees: rec.u64("protocol_fees"),
		CreatorFees: rec.u64("creator_fees"), Length: len(data), Fields: len(rec.vals),
	}, nil
}

// DecodeGlobalAccount reads every field of the curve's Global account.
func DecodeGlobalAccount(data []byte) (*GlobalAccount, error) {
	m, n, err := readFeeLayout(&globalLayout, data)
	if err != nil {
		return nil, err
	}
	return &GlobalAccount{
		Initialized: vBool(m, "initialized"), Authority: vKey(m, "authority"), FeeRecipient: vKey(m, "fee_recipient"),
		InitialVirtualTokenReserves:  vU64(m, "initial_virtual_token_reserves"),
		InitialVirtualSolReserves:    vU64(m, "initial_virtual_sol_reserves"),
		InitialRealTokenReserves:     vU64(m, "initial_real_token_reserves"),
		TokenTotalSupply:             vU64(m, "token_total_supply"),
		FeeBasisPoints:               vU64(m, "fee_basis_points"),
		EnableMigrate:                vBool(m, "enable_migrate"),
		PoolMigrationFee:             vU64(m, "pool_migration_fee"),
		CreatorFeeBasisPoints:        vU64(m, "creator_fee_basis_points"),
		CreateV2Enabled:              vBool(m, "create_v2_enabled"),
		MayhemModeEnabled:            vBool(m, "mayhem_mode_enabled"),
		CashbackEnabled:              vBool(m, "is_cashback_enabled"),
		BuybackBasisPoints:           vU64(m, "buyback_basis_points"),
		InitialVirtualQuoteReserves:  vU64(m, "initial_virtual_quote_reserves"),
		CreatorFeeConfigurable:       vBool(m, "creator_fee_configurable"),
		MaxConfigurableCreatorFeeBps: vU64(m, "max_configurable_creator_fee_bps"),
		HolderRewardEnabled:          vBool(m, "is_holder_reward_enabled"),
		MaxCurveDepth:                uint8(vU64(m, "max_curve_depth")),
		Length:                       len(data), Fields: n,
	}, nil
}

// DecodeAMMGlobalConfig reads PumpSwap's GlobalConfig account.
func DecodeAMMGlobalConfig(data []byte) (*AMMGlobalConfig, error) {
	m, n, err := readFeeLayout(&ammGlobalConfigLayout, data)
	if err != nil {
		return nil, err
	}
	return &AMMGlobalConfig{
		Admin:                        vKey(m, "admin"),
		LPFeeBasisPoints:             vU64(m, "lp_fee_basis_points"),
		ProtocolFeeBasisPoints:       vU64(m, "protocol_fee_basis_points"),
		DisableFlags:                 uint8(vU64(m, "disable_flags")),
		CoinCreatorFeeBasisPoints:    vU64(m, "coin_creator_fee_basis_points"),
		MayhemModeEnabled:            vBool(m, "mayhem_mode_enabled"),
		CashbackEnabled:              vBool(m, "is_cashback_enabled"),
		BuybackBasisPoints:           vU64(m, "buyback_basis_points"),
		BoostEnabled:                 vBool(m, "boost_enabled"),
		CreatorFeeConfigurable:       vBool(m, "creator_fee_configurable"),
		MaxConfigurableCreatorFeeBps: vU64(m, "max_configurable_creator_fee_bps"),
		Length:                       len(data), Fields: n,
	}, nil
}
