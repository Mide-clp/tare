package decode

import (
	"errors"
	"fmt"
	"math/big"
)

// Field types as the IDL spells them. "vec<Shareholder>" is the one compound
// type the decoded events carry.
const (
	tPubkey      = "pubkey"
	tU64         = "u64"
	tI64         = "i64"
	tBool        = "bool"
	tU8          = "u8"
	tU16         = "u16"
	tString      = "string"
	tI128        = "i128"
	tShareholder = "vec<Shareholder>"
)

type field struct{ Name, Type string }

// eventSpec is the layout of one event the decoder reads. Required is the
// count of leading fields that must be present (strict on the head); the rest
// are read while bytes remain and default to zero when absent (tolerant on the
// tail; M2 brief 7.5 rule 2). TestTablesMatchIDL walks every field of every
// spec against the pinned IDL.
type eventSpec struct {
	Program  Program
	Name     string
	Required int
	Fields   []field
}

var tradeEventSpec = eventSpec{Curve, "TradeEvent", 22, []field{
	{"mint", tPubkey}, {"sol_amount", tU64}, {"token_amount", tU64}, {"is_buy", tBool},
	{"user", tPubkey}, {"timestamp", tI64},
	{"virtual_sol_reserves", tU64}, {"virtual_token_reserves", tU64},
	{"real_sol_reserves", tU64}, {"real_token_reserves", tU64},
	{"fee_recipient", tPubkey}, {"fee_basis_points", tU64}, {"fee", tU64},
	{"creator", tPubkey}, {"creator_fee_basis_points", tU64}, {"creator_fee", tU64},
	{"track_volume", tBool}, {"total_unclaimed_tokens", tU64}, {"total_claimed_tokens", tU64},
	{"current_sol_volume", tU64}, {"last_update_timestamp", tI64}, {"ix_name", tString},
	// variable from here (M2 brief 7.4)
	{"mayhem_mode", tBool}, {"cashback_fee_basis_points", tU64}, {"cashback", tU64},
	{"buyback_fee_basis_points", tU64}, {"buyback_fee", tU64}, {"shareholders", tShareholder},
	{"quote_mint", tPubkey}, {"quote_amount", tU64}, {"virtual_quote_reserves", tU64},
	{"real_quote_reserves", tU64}, {"holder_rewards_bps", tU64}, {"holder_rewards", tU64},
	{"creator_fee_unclaimed", tU64},
}}

var createEventSpec = eventSpec{Curve, "CreateEvent", 12, []field{
	{"name", tString}, {"symbol", tString}, {"uri", tString}, {"mint", tPubkey},
	{"bonding_curve", tPubkey}, {"user", tPubkey}, {"creator", tPubkey}, {"timestamp", tI64},
	{"virtual_token_reserves", tU64}, {"virtual_sol_reserves", tU64},
	{"real_token_reserves", tU64}, {"token_total_supply", tU64},
	{"token_program", tPubkey}, {"is_mayhem_mode", tBool}, {"is_cashback_enabled", tBool},
	{"quote_mint", tPubkey}, {"virtual_quote_reserves", tU64}, {"creator_fee_bps", tU64},
	{"is_holder_reward", tBool}, {"depth", tU8},
}}

var completeEventSpec = eventSpec{Curve, "CompleteEvent", 4, []field{
	{"user", tPubkey}, {"mint", tPubkey}, {"bonding_curve", tPubkey}, {"timestamp", tI64},
	{"quote_mint", tPubkey},
}}

var migrationEventSpec = eventSpec{Curve, "CompletePumpAmmMigrationEvent", 8, []field{
	{"user", tPubkey}, {"mint", tPubkey}, {"mint_amount", tU64}, {"sol_amount", tU64},
	{"pool_migration_fee", tU64}, {"bonding_curve", tPubkey}, {"timestamp", tI64}, {"pool", tPubkey},
	{"quote_mint", tPubkey},
}}

var postCompleteBuyEventSpec = eventSpec{Curve, "PostCompleteBuyEvent", 16, []field{
	{"user", tPubkey}, {"mint", tPubkey}, {"bonding_curve", tPubkey}, {"quote_mint", tPubkey},
	{"timestamp", tI64}, {"base_out", tU64}, {"quote_in", tU64},
	{"fee_basis_points", tU64}, {"fee", tU64}, {"creator_fee_basis_points", tU64}, {"creator_fee", tU64},
	{"buyback_fee", tU64},
	{"pool_base_reserves_before", tU64}, {"pool_quote_reserves_before", tU64},
	{"pool_base_reserves_after", tU64}, {"pool_quote_reserves_after", tU64},
}}

var ammBuyEventSpec = eventSpec{PumpSwap, "BuyEvent", 30, []field{
	{"timestamp", tI64}, {"base_amount_out", tU64}, {"max_quote_amount_in", tU64},
	{"user_base_token_reserves", tU64}, {"user_quote_token_reserves", tU64},
	{"pool_base_token_reserves", tU64}, {"pool_quote_token_reserves", tU64},
	{"quote_amount_in", tU64}, {"lp_fee_basis_points", tU64}, {"lp_fee", tU64},
	{"protocol_fee_basis_points", tU64}, {"protocol_fee", tU64},
	{"quote_amount_in_with_lp_fee", tU64}, {"user_quote_amount_in", tU64},
	{"pool", tPubkey}, {"user", tPubkey}, {"user_base_token_account", tPubkey},
	{"user_quote_token_account", tPubkey}, {"protocol_fee_recipient", tPubkey},
	{"protocol_fee_recipient_token_account", tPubkey}, {"coin_creator", tPubkey},
	{"coin_creator_fee_basis_points", tU64}, {"coin_creator_fee", tU64},
	{"track_volume", tBool}, {"total_unclaimed_tokens", tU64}, {"total_claimed_tokens", tU64},
	{"current_sol_volume", tU64}, {"last_update_timestamp", tI64}, {"min_base_amount_out", tU64},
	{"ix_name", tString},
	// variable from here
	{"cashback_fee_basis_points", tU64}, {"cashback", tU64},
	{"buyback_fee_basis_points", tU64}, {"buyback_fee", tU64},
	{"virtual_quote_reserves", tI128}, {"can_boost", tBool}, {"base_supply", tU64},
	{"holder_rewards_bps", tU64}, {"holder_rewards", tU64}, {"creator_fee_unclaimed", tU64},
}}

var ammSellEventSpec = eventSpec{PumpSwap, "SellEvent", 23, []field{
	{"timestamp", tI64}, {"base_amount_in", tU64}, {"min_quote_amount_out", tU64},
	{"user_base_token_reserves", tU64}, {"user_quote_token_reserves", tU64},
	{"pool_base_token_reserves", tU64}, {"pool_quote_token_reserves", tU64},
	{"quote_amount_out", tU64}, {"lp_fee_basis_points", tU64}, {"lp_fee", tU64},
	{"protocol_fee_basis_points", tU64}, {"protocol_fee", tU64},
	{"quote_amount_out_without_lp_fee", tU64}, {"user_quote_amount_out", tU64},
	{"pool", tPubkey}, {"user", tPubkey}, {"user_base_token_account", tPubkey},
	{"user_quote_token_account", tPubkey}, {"protocol_fee_recipient", tPubkey},
	{"protocol_fee_recipient_token_account", tPubkey}, {"coin_creator", tPubkey},
	{"coin_creator_fee_basis_points", tU64}, {"coin_creator_fee", tU64},
	// variable from here (no volume accumulator fields and no ix_name)
	{"cashback_fee_basis_points", tU64}, {"cashback", tU64},
	{"buyback_fee_basis_points", tU64}, {"buyback_fee", tU64},
	{"virtual_quote_reserves", tI128}, {"can_boost", tBool}, {"base_supply", tU64},
	{"holder_rewards_bps", tU64}, {"holder_rewards", tU64}, {"creator_fee_unclaimed", tU64},
}}

var createPoolEventSpec = eventSpec{PumpSwap, "CreatePoolEvent", 20, []field{
	{"timestamp", tI64}, {"index", tU16}, {"creator", tPubkey}, {"base_mint", tPubkey},
	{"quote_mint", tPubkey}, {"base_mint_decimals", tU8}, {"quote_mint_decimals", tU8},
	{"base_amount_in", tU64}, {"quote_amount_in", tU64}, {"pool_base_amount", tU64},
	{"pool_quote_amount", tU64}, {"minimum_liquidity", tU64}, {"initial_liquidity", tU64},
	{"lp_token_amount_out", tU64}, {"pool_bump", tU8}, {"pool", tPubkey}, {"lp_mint", tPubkey},
	{"user_base_token_account", tPubkey}, {"user_quote_token_account", tPubkey},
	{"coin_creator", tPubkey},
	{"is_mayhem_mode", tBool}, {"creator_fee_bps", tU64}, {"can_edit_creator_fee", tBool},
	{"is_holder_reward", tBool},
}}

// decodedSpecs are the events the decoder turns into records. Every other
// event in the IDL is known (so not refused) and ignored.
var decodedSpecs = []*eventSpec{
	&tradeEventSpec, &createEventSpec, &completeEventSpec, &migrationEventSpec,
	&postCompleteBuyEventSpec, &ammBuyEventSpec, &ammSellEventSpec, &createPoolEventSpec,
}

var specsByDisc = func() map[Program]map[discKey]*eventSpec {
	m := map[Program]map[discKey]*eventSpec{Curve: {}, PumpSwap: {}}
	for _, s := range decodedSpecs {
		m[s.Program][EventDiscriminator(s.Name)] = s
	}
	return m
}()

// Shareholder is one entry of the curve TradeEvent's shareholders list.
type Shareholder struct {
	Address  string `json:"address"`
	ShareBps uint16 `json:"share_bps"`
}

// maxShareholders bounds the vector so a corrupt length cannot allocate.
const maxShareholders = 64

// record is one decoded event: values by field name, and which fields the
// payload carried.
type record struct {
	spec     *eventSpec
	vals     map[string]any
	trailing int
}

func (r record) has(name string) bool { _, ok := r.vals[name]; return ok }

func (r record) pk(name string) string {
	v, _ := r.vals[name].(string)
	return v
}

func (r record) u64(name string) uint64 {
	switch v := r.vals[name].(type) {
	case uint64:
		return v
	case uint8:
		return uint64(v)
	case uint16:
		return uint64(v)
	}
	return 0
}

func (r record) i64(name string) int64 { v, _ := r.vals[name].(int64); return v }

func (r record) boolean(name string) bool { v, _ := r.vals[name].(bool); return v }

func (r record) i128(name string) *big.Int {
	if v, ok := r.vals[name].(*big.Int); ok {
		return v
	}
	return nil
}

// errTailTruncated is a tail field cut part way through.
var errTailTruncated = errors.New("tail field cut part way")

// decodeRecord reads payload (the bytes after the event discriminator) by the
// spec.
func decodeRecord(spec *eventSpec, payload []byte) (record, error) {
	rd := &reader{b: payload}
	rec := record{spec: spec, vals: make(map[string]any, len(spec.Fields))}
	for i, f := range spec.Fields {
		if i >= spec.Required && rd.remaining() == 0 {
			break
		}
		v, err := readField(rd, f.Type)
		if err != nil {
			if i < spec.Required {
				return rec, fmt.Errorf("%s.%s: %w", spec.Name, f.Name, err)
			}
			return rec, fmt.Errorf("%s.%s: %w", spec.Name, f.Name, errTailTruncated)
		}
		rec.vals[f.Name] = v
	}
	rec.trailing = rd.remaining()
	return rec, nil
}

func readField(rd *reader, t string) (any, error) {
	switch t {
	case tPubkey:
		return rd.pubkey()
	case tU64:
		return rd.u64()
	case tI64:
		v, err := rd.u64()
		return int64(v), err
	case tBool:
		return rd.boolean()
	case tU8:
		return rd.u8()
	case tU16:
		return rd.u16()
	case tString:
		return rd.str()
	case tI128:
		return rd.i128()
	case tShareholder:
		n, err := rd.u32()
		if err != nil {
			return nil, err
		}
		if n > maxShareholders {
			return nil, errors.New("shareholders length over bound")
		}
		out := make([]Shareholder, 0, n)
		for i := uint32(0); i < n; i++ {
			a, err := rd.pubkey()
			if err != nil {
				return nil, err
			}
			s, err := rd.u16()
			if err != nil {
				return nil, err
			}
			out = append(out, Shareholder{a, s})
		}
		return out, nil
	}
	return nil, fmt.Errorf("unknown field type %q", t)
}
