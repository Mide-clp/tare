// Package moves finds a wallet's unexpected moves (H10): things in its
// stored transactions that were not trades and may need a look. Four kinds:
// an approval (another address may now spend one of its tokens), SOL or
// tokens sent to an address the wallet never used before, a call to a
// program not on the known list, and tokens it did not ask for.
//
// Ported from the harness's meme/core/internal/acctwatch (classify.go: the
// instruction walk, the approval and authority tags, the "signed by the
// wallet" split and the alert kinds). The harness compared the wallet with
// the desk's own orders and a pinned sweep address; Tare has neither, so
// "sent to an address the wallet never used" replaces "not the sweep
// address", and "no order behind it" is dropped (docs/FEATURES.md, H10).
//
// It reads stored transactions only (txs.raw): no node and no market data.
package moves

import (
	"encoding/binary"
	"math/big"
	"sort"
	"strconv"
	"time"

	"github.com/mide-clp/tare/internal/ledger"
	"github.com/mide-clp/tare/internal/solana/decode"
	"github.com/mide-clp/tare/internal/swaps"
	"github.com/mide-clp/tare/internal/venues"
)

// Kind is why a transaction is listed.
type Kind string

// The four kinds.
const (
	// Approval: a token approval, or an authority change, on an account the
	// wallet owns, still open after the transaction.
	Approval Kind = "approval"
	// NewAddress: SOL or tokens left the wallet to an address it had not
	// sent to, or had SOL from, in any earlier transaction Tare read.
	NewAddress Kind = "new_address"
	// UnknownProgram: the wallet signed a transaction (not a trade) that
	// called a program outside the known list.
	UnknownProgram Kind = "unknown_program"
	// UnaskedTokens: someone else sent the wallet tokens in a transaction it
	// did not sign. Nothing left the wallet, so it never needs action.
	UnaskedTokens Kind = "unasked_tokens"
)

// Tx is one stored transaction.
type Tx struct {
	Signature string
	At        time.Time
	Raw       []byte
}

// Move is one flagged transaction.
type Move struct {
	Signature string
	At        time.Time
	Kind      Kind
	// Action: may cost the wallet (an open approval, value sent to a new
	// address, value moved by an unknown program). Unasked-for tokens never.
	Action bool

	Mint     string // the token, "" for SOL or none
	Raw      string // the amount in raw units (unsigned); "" when not known
	Decimals int
	All      bool // an approval for every token the account will ever hold
	Tokens   int  // unasked: how many different tokens arrived

	Lamports int64  // SOL sent (new address)
	Other    string // the delegate, the receiver, the sender or the program
	// Authority: the approval handed over control of the account itself
	// (SetAuthority), not an allowance to spend.
	Authority bool
	// Closed: a later transaction Tare read took the approval back (revoke,
	// a new approval in its place, or the account closed).
	Closed   bool
	ClosedAt *time.Time
	Moved    bool  // unknown program: value left the wallet in one of its calls
	Fee      int64 // lamports the wallet paid for it
	// An unknown program is listed once, at its first call: Calls is every
	// signed call to it Tare read, MovedIn those that moved value out, LastAt
	// the latest.
	Calls   int
	MovedIn int
	LastAt  time.Time
}

// Result is the classification of a wallet's stored transactions.
type Result struct {
	Moves []Move
	// Plain is the count of transactions that were not trades, by UTC day
	// (YYYY-MM-DD), failed ones included.
	Plain map[string]int
	// From and To are the first and last transaction read.
	From, To time.Time
	Read     int // transactions read
	Skipped  int // transactions the decoder refused
}

// Known reports whether a program is on Tare's known list: the exchanges and
// routers it names, and Solana's own programs.
func Known(program string) bool {
	if _, ok := venues.Programs[program]; ok {
		return true
	}
	return extraKnown[program]
}

// extraKnown are Solana programs besides venues.Programs that move nothing
// of their own.
var extraKnown = map[string]bool{
	"Memo1UhkJRfHyvLMcVucJwxXeuD728EqVDDwQDxFMNo": true, // memo, version 1
	"AddressLookupTab1e1111111111111111111111111": true, // lookup tables
}

// SPL Token (and Token-2022) instruction tags.
const (
	tokApprove         = 4
	tokRevoke          = 5
	tokSetAuthority    = 6
	tokCloseAccount    = 9
	tokApproveChecked  = 13
	authAccountOwner   = 2
	authCloseAccount   = 3
	newAddressMinSOLIn = 1_000_000 // SOL in under 0.001 SOL does not make an address "used" (dust sent to bait a copy)
)

func isToken(p string) bool { return p == ledger.TokenProgram || p == ledger.Token2022Program }

// Classify reads a wallet's stored transactions, oldest first, and lists
// the moves. The order matters: an address is "new" only against what came
// before it, and a later revoke closes an earlier approval.
func Classify(txs []Tx, wallet string) Result {
	sort.SliceStable(txs, func(i, j int) bool { return txs[i].At.Before(txs[j].At) })
	res := Result{Plain: map[string]int{}}
	used := map[string]bool{}
	open := map[string]int{}   // token account -> index in res.Moves of its open approval
	had := map[string]bool{}   // mints the wallet held, traded or was sent before
	called := map[string]int{} // unknown program -> index in res.Moves of its first call
	labels := swaps.DefaultLabels()
	for _, st := range txs {
		tx, err := decode.ParseNotification(st.Raw)
		if err != nil {
			res.Skipped++
			continue
		}
		f, err := swaps.Derive(st.Raw, wallet, labels)
		if err != nil {
			res.Skipped++
			continue
		}
		at := f.BlockTime
		if at.IsZero() {
			at = st.At
		}
		res.Read++
		if res.From.IsZero() || at.Before(res.From) {
			res.From = at
		}
		if at.After(res.To) {
			res.To = at
		}
		trade := len(f.Legs) > 0
		if !trade {
			res.Plain[at.UTC().Format("2006-01-02")]++
		}
		if tx.Failed {
			continue // nothing happened but the fee
		}
		wi := -1
		for i, a := range tx.Accounts {
			if a == wallet {
				wi = i
				break
			}
		}
		// a token sent to the wallet's own token account need not name the wallet
		signed := wi >= 0 && wi < tx.Signers
		base := Move{Signature: f.Signature, At: at, Fee: f.FeeLamports}

		// approvals, revokes and closes, in instruction order
		acct := ownedAccounts(tx, wallet)
		approved := approvals(tx, wallet, acct, func(account string) {
			if i, ok := open[account]; ok {
				t := at
				res.Moves[i].Closed, res.Moves[i].ClosedAt, res.Moves[i].Action = true, &t, false
				delete(open, account)
			}
		})
		flagged := false
		for _, a := range approved {
			if a.closedHere {
				continue // given and taken back inside one transaction: nothing stays open
			}
			m := base
			m.Kind, m.Action, m.Mint, m.Raw, m.Decimals, m.All, m.Other, m.Authority = Approval, true, a.mint, a.raw, a.decimals, a.all, a.delegate, a.authority
			res.Moves = append(res.Moves, m)
			open[a.account] = len(res.Moves) - 1
			flagged = true
		}
		if trade {
			markHad(had, tx, wallet)
			continue
		}

		// what left the wallet, and to whom
		var outs []swaps.Entry
		for _, e := range f.Entries {
			switch e.Kind {
			case swaps.KindTransferOut:
				outs = append(outs, e)
			}
		}
		var fresh *swaps.Entry
		for i, e := range outs {
			if e.Counterparty == "" || e.Counterparty == wallet {
				continue
			}
			if !used[e.Counterparty] && fresh == nil {
				fresh = &outs[i]
			}
		}
		if fresh != nil && !flagged {
			m := base
			m.Kind, m.Action, m.Other = NewAddress, true, fresh.Counterparty
			if fresh.Mint == "" {
				m.Lamports = abs(fresh.AmountRaw)
			} else {
				m.Mint, m.Raw, m.Decimals = fresh.Mint, unsigned(fresh.AmountRaw), fresh.Decimals
			}
			res.Moves = append(res.Moves, m)
			flagged = true
		}
		for _, e := range outs {
			if e.Counterparty != "" {
				used[e.Counterparty] = true
			}
		}

		if signed && !flagged {
			for _, ix := range tx.Outer {
				if Known(ix.Program) {
					continue
				}
				moved := len(outs) > 0
				if i, ok := called[ix.Program]; ok {
					p := &res.Moves[i]
					p.Calls++
					p.LastAt = at
					if moved {
						p.MovedIn++
						p.Moved, p.Action = true, true
					}
					break
				}
				m := base
				m.Kind, m.Other, m.Moved, m.Calls, m.LastAt = UnknownProgram, ix.Program, moved, 1, at
				if moved {
					m.MovedIn = 1
				}
				m.Action = m.Moved
				res.Moves = append(res.Moves, m)
				called[ix.Program] = len(res.Moves) - 1
				flagged = true
				break
			}
		}

		// what came in
		var tokIn []swaps.Entry
		for _, e := range f.Entries {
			if e.Kind != swaps.KindTransferIn {
				continue
			}
			if e.Mint != "" {
				tokIn = append(tokIn, e)
				continue
			}
			if e.Counterparty != "" && abs(e.AmountRaw) >= newAddressMinSOLIn {
				used[e.Counterparty] = true
			}
		}
		// only a token the wallet never had counts: more of one it holds
		// (a reward, a refund) is not bait, and each bait token is listed once
		var newTok []swaps.Entry
		for _, e := range tokIn {
			if !had[e.Mint] {
				newTok = append(newTok, e)
			}
		}
		if !signed && len(newTok) > 0 && len(outs) == 0 && !flagged {
			m := base
			m.Kind, m.Mint, m.Raw, m.Decimals, m.Other, m.Fee = UnaskedTokens, newTok[0].Mint, unsigned(newTok[0].AmountRaw), newTok[0].Decimals, newTok[0].Counterparty, 0
			seen := map[string]bool{}
			for _, e := range newTok {
				seen[e.Mint] = true
			}
			m.Tokens = len(seen)
			res.Moves = append(res.Moves, m)
		} else if signed {
			// tokens the wallet signed for come from an address it chose
			for _, e := range tokIn {
				if e.Counterparty != "" {
					used[e.Counterparty] = true
				}
			}
		}
		markHad(had, tx, wallet)
	}
	return res
}

// markHad notes every mint the wallet held a balance of in tx.
func markHad(had map[string]bool, tx *decode.Tx, wallet string) {
	for _, list := range [][]decode.TokenBalance{tx.Meta.PreTokenBalances, tx.Meta.PostTokenBalances} {
		for _, b := range list {
			if b.Owner == wallet {
				had[b.Mint] = true
			}
		}
	}
}

// ownedAccounts maps the wallet's token accounts (by the pre and post token
// balances, and the associated accounts it creates) to their mint and
// decimals.
func ownedAccounts(tx *decode.Tx, wallet string) map[string]tokAcct {
	own := map[string]tokAcct{}
	for _, list := range [][]decode.TokenBalance{tx.Meta.PreTokenBalances, tx.Meta.PostTokenBalances} {
		for _, b := range list {
			if b.AccountIndex < 0 || b.AccountIndex >= len(tx.Accounts) {
				continue
			}
			k := tx.Accounts[b.AccountIndex]
			if b.Owner == wallet {
				own[k] = tokAcct{mint: b.Mint, decimals: b.UITokenAmount.Decimals, own: true}
			} else if _, ok := own[k]; !ok {
				own[k] = tokAcct{mint: b.Mint, decimals: b.UITokenAmount.Decimals}
			}
		}
	}
	return own
}

type tokAcct struct {
	mint     string
	decimals int
	own      bool
}

type approval struct {
	account    string // the token account (or mint) it is on
	mint       string
	raw        string
	decimals   int
	all        bool
	delegate   string
	authority  bool
	closedHere bool
}

// approvals walks every instruction (top level and inner, in order) for
// approvals and authority changes on the wallet's accounts. A revoke, a new
// approval on the same account, or the account closed calls closed (for an
// approval from an earlier transaction) or marks one from this transaction.
func approvals(tx *decode.Tx, wallet string, acct map[string]tokAcct, closed func(account string)) []approval {
	var out []approval
	here := map[string]int{}
	shut := func(account string) {
		if i, ok := here[account]; ok {
			out[i].closedHere = true
			delete(here, account)
			return
		}
		closed(account)
	}
	walk := func(ix decode.Ix) {
		if !isToken(ix.Program) || len(ix.Data) == 0 {
			return
		}
		a := func(i int) string { return tx.Account(&ix, i) }
		mine := func(account, owner string) bool { return owner == wallet || acct[account].own }
		switch ix.Data[0] {
		case tokApprove, tokApproveChecked:
			src, del, owner, mint := a(0), a(1), a(2), ""
			if ix.Data[0] == tokApproveChecked {
				mint, del, owner = a(1), a(2), a(3)
			}
			if src == "" || !mine(src, owner) {
				return
			}
			ta := acct[src]
			if mint == "" {
				mint = ta.mint
			}
			dec := ta.decimals
			if ix.Data[0] == tokApproveChecked && len(ix.Data) >= 10 {
				dec = int(ix.Data[9])
			}
			var amt uint64
			if len(ix.Data) >= 9 {
				amt = binary.LittleEndian.Uint64(ix.Data[1:9])
			}
			shut(src) // a new approval replaces the old one
			out = append(out, approval{account: src, mint: mint, raw: strconv.FormatUint(amt, 10), decimals: dec, all: amt == ^uint64(0), delegate: del})
			here[src] = len(out) - 1
		case tokRevoke:
			if src := a(0); src != "" {
				shut(src)
			}
		case tokCloseAccount:
			if src := a(0); src != "" {
				shut(src)
			}
		case tokSetAuthority:
			// accounts: the account or mint, its current authority; data: tag,
			// the authority type, an option flag and the new authority
			target, cur := a(0), a(1)
			if target == "" || !mine(target, cur) || len(ix.Data) < 3 {
				return
			}
			kind := ix.Data[1]
			if kind != authAccountOwner && kind != authCloseAccount {
				return
			}
			if ix.Data[2] == 0 || len(ix.Data) < 35 {
				return // authority removed: nobody gains control
			}
			to := decode.Base58(ix.Data[3:35])
			if to == wallet {
				return
			}
			ta := acct[target]
			out = append(out, approval{account: target, mint: ta.mint, decimals: ta.decimals, all: true, delegate: to, authority: true})
			here[target] = len(out) - 1
		}
	}
	for i, ix := range tx.Outer {
		walk(ix)
		for _, in := range tx.Inner[i] {
			walk(in)
		}
	}
	return out
}

func unsigned(s string) string {
	if len(s) > 0 && s[0] == '-' {
		return s[1:]
	}
	return s
}

func abs(s string) int64 {
	n, ok := new(big.Int).SetString(unsigned(s), 10)
	if !ok || !n.IsInt64() {
		return 0
	}
	return n.Int64()
}
