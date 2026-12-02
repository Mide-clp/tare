package ledger

// Extracted from the harness's meme/core/internal/model/wallet_ms.go
// (AddressLabel, LedgerKind, LedgerSource, LedgerRow, Fees) at commit
// 6053522e. Changes: QuoteRaw added; LedgerColumns dropped (it named the
// desk's table). See docs/COPIED.md.

import "time"

// AddressLabel labels a known account.
type AddressLabel string

const (
	LabelProgram     AddressLabel = "program"
	LabelPool        AddressLabel = "pool"
	LabelCurve       AddressLabel = "curve"
	LabelRouter      AddressLabel = "router"
	LabelTipAccount  AddressLabel = "tip_account"
	LabelFeeAccount  AddressLabel = "fee_account"
	LabelFrontEndFee AddressLabel = "front_end_fee"
)

// Labels answers which known account an address is. Declared here in place
// of the harness's wallets.Labels interface.
type Labels interface {
	Label(address string) (AddressLabel, bool)
}

// LedgerKind is the kind of one balance change row.
type LedgerKind string

const (
	LedgerBuy         LedgerKind = "buy"
	LedgerSell        LedgerKind = "sell"
	LedgerTransferIn  LedgerKind = "transfer_in"
	LedgerTransferOut LedgerKind = "transfer_out"
	LedgerComplex     LedgerKind = "complex"
)

// LedgerSource says where the transaction was read.
type LedgerSource string

const (
	LedgerFromHistory LedgerSource = "history"
)

// LedgerRow is the owner's balance change in one transaction for one non
// quote mint. Lamports throughout; QuoteDeltaLamports is signed from the
// wallet's side (negative on a buy), before fees. QuoteRaw is the quote
// mint's own raw amount, signed the same way (lamports for SOL, base units
// for USDC and USDT), so a stable-quoted swap is priced in its own units.
type LedgerRow struct {
	Wallet             string       `json:"wallet"`
	Signature          string       `json:"signature"`
	Mint               string       `json:"mint"`
	Slot               int64        `json:"slot"`
	BlockTime          time.Time    `json:"block_time"`
	Kind               LedgerKind   `json:"kind"`
	TokenDelta         string       `json:"token_delta"`
	TokenDecimals      *int         `json:"token_decimals"`
	QuoteMint          *string      `json:"quote_mint"`
	QuoteDeltaLamports *int64       `json:"quote_delta_lamports"`
	QuoteRaw           string       `json:"quote_raw"`
	QuoteDecimals      int          `json:"quote_decimals"`
	FeeBase            int64        `json:"fee_base"`
	FeePriority        int64        `json:"fee_priority"`
	Tip                int64        `json:"tip"`
	FrontEndFee        int64        `json:"front_end_fee"`
	RentDelta          int64        `json:"rent_delta"`
	FeePayerSelf       *bool        `json:"fee_payer_self"`
	VenueProgram       *string      `json:"venue_program"`
	Source             LedgerSource `json:"source"`
	ReadAt             time.Time    `json:"read_at"`
}

// Fees is every cost of the row in lamports (rent excluded: a deposit).
func (r LedgerRow) Fees() int64 { return r.FeeBase + r.FeePriority + r.Tip + r.FrontEndFee }
