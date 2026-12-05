package moves_test

import (
	"time"

	"testing"

	"github.com/mide-clp/tare/internal/moves"
	"github.com/mide-clp/tare/internal/testdb/synth"
)

// Transactions built by hand with the synthetic wire builder (as the swaps
// golden tests do). All keys are made-up test keys.

var (
	wallet   = synth.Key("moves:wallet")
	mint     = synth.Key("moves:mint")
	ata      = synth.Key("moves:ata")
	delegate = synth.Key("moves:delegate")
	friend   = synth.Key("moves:friend")
	stranger = synth.Key("moves:stranger")
	spammer  = synth.Key("moves:spammer")
	spamMint = synth.Key("moves:spam-mint")
	spamAcct = synth.Key("moves:spam-acct")
	odd      = synth.Key("moves:odd-program")
	t0       = time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
)

const allTokens = ^uint64(0)

func tx(label string, at time.Time, s synth.TxSpec) moves.Tx {
	s.SigLabel, s.BlockTime, s.Slot = label, at.Unix(), synth.SlotAt(at)
	sig, raw := synth.Build(s)
	return moves.Tx{Signature: sig, At: at, Raw: raw}
}

func held(amount uint64) []synth.Balance {
	return []synth.Balance{{Account: ata, Mint: mint, Owner: wallet, Amount: amount, Decimals: 6}}
}

// approve: the wallet lets delegate spend all of its tokens in ata.
func approve(label string, at time.Time) moves.Tx {
	return tx(label, at, synth.TxSpec{Signers: []string{wallet}, Fee: 5000,
		Outer:       []synth.Ix{{Program: synth.TokenProgram, Accounts: []string{ata, delegate, wallet}, Data: append([]byte{4}, synth.U64(allTokens)...)}},
		PreLamports: map[string]uint64{wallet: 1_000_000_000}, PostLamports: map[string]uint64{wallet: 1_000_000_000 - 5000},
		PreTok: held(5_000_000), PostTok: held(5_000_000)})
}

func revoke(label string, at time.Time) moves.Tx {
	return tx(label, at, synth.TxSpec{Signers: []string{wallet}, Fee: 5000,
		Outer:       []synth.Ix{{Program: synth.TokenProgram, Accounts: []string{ata, wallet}, Data: []byte{5}}},
		PreLamports: map[string]uint64{wallet: 1_000_000_000}, PostLamports: map[string]uint64{wallet: 1_000_000_000 - 5000},
		PreTok: held(5_000_000), PostTok: held(5_000_000)})
}

// send: the wallet sends lamports to someone.
func send(label string, at time.Time, to string, lamports uint64) moves.Tx {
	pre := uint64(10_000_000_000)
	return tx(label, at, synth.TxSpec{Signers: []string{wallet}, Fee: 5000,
		Outer:       []synth.Ix{{Program: synth.SystemProgram, Accounts: []string{wallet, to}, Data: append([]byte{2, 0, 0, 0}, synth.U64(lamports)...)}},
		PreLamports: map[string]uint64{wallet: pre, to: 1_000_000}, PostLamports: map[string]uint64{wallet: pre - lamports - 5000, to: 1_000_000 + lamports}})
}

// fund: someone sends the wallet SOL (the wallet does not sign).
func fund(label string, at time.Time, from string, lamports uint64) moves.Tx {
	return tx(label, at, synth.TxSpec{Signers: []string{from}, Fee: 5000,
		Outer:       []synth.Ix{{Program: synth.SystemProgram, Accounts: []string{from, wallet}, Data: append([]byte{2, 0, 0, 0}, synth.U64(lamports)...)}},
		PreLamports: map[string]uint64{from: 50_000_000_000, wallet: 1_000_000}, PostLamports: map[string]uint64{from: 50_000_000_000 - lamports - 5000, wallet: 1_000_000 + lamports}})
}

// spam: a stranger sends the wallet a token it never asked for.
func spam(label string, at time.Time) moves.Tx {
	walletSpam := synth.Key("moves:wallet-spam-ata")
	return tx(label, at, synth.TxSpec{Signers: []string{spammer}, Fee: 5000,
		Outer:       []synth.Ix{{Program: synth.TokenProgram, Accounts: []string{spamAcct, walletSpam, spammer}, Data: append([]byte{3}, synth.U64(1_000_000)...)}},
		PreLamports: map[string]uint64{spammer: 1_000_000_000}, PostLamports: map[string]uint64{spammer: 1_000_000_000 - 5000},
		PreTok: []synth.Balance{{Account: spamAcct, Mint: spamMint, Owner: spammer, Amount: 9_000_000, Decimals: 6}},
		PostTok: []synth.Balance{{Account: spamAcct, Mint: spamMint, Owner: spammer, Amount: 8_000_000, Decimals: 6},
			{Account: walletSpam, Mint: spamMint, Owner: wallet, Amount: 1_000_000, Decimals: 6}}})
}

// oddCall: the wallet signs a call to a program Tare does not know; nothing moves but the fee.
func oddCall(label string, at time.Time) moves.Tx {
	return tx(label, at, synth.TxSpec{Signers: []string{wallet}, Fee: 5000,
		Outer:       []synth.Ix{{Program: synth.ComputeBudget, Data: []byte{3, 1, 0, 0, 0, 0, 0, 0, 0}}, {Program: odd, Accounts: []string{wallet}, Data: []byte{1, 2, 3}}},
		PreLamports: map[string]uint64{wallet: 1_000_000_000}, PostLamports: map[string]uint64{wallet: 1_000_000_000 - 5000}})
}

func byKind(r moves.Result) map[moves.Kind][]moves.Move {
	out := map[moves.Kind][]moves.Move{}
	for _, m := range r.Moves {
		out[m.Kind] = append(out[m.Kind], m)
	}
	return out
}

func TestApprovalIsListedWithItsTokenAndNeedsAction(t *testing.T) {
	r := moves.Classify([]moves.Tx{approve("approve", t0)}, wallet)
	k := byKind(r)
	if len(r.Moves) != 1 || len(k[moves.Approval]) != 1 {
		t.Fatalf("moves %+v", r.Moves)
	}
	m := k[moves.Approval][0]
	if m.Mint != mint || !m.All || m.Other != delegate || !m.Action || m.Closed {
		t.Fatalf("approval %+v", m)
	}
}

func TestARevokeLaterClosesTheApproval(t *testing.T) {
	r := moves.Classify([]moves.Tx{revoke("revoke", t0.Add(time.Hour)), approve("approve", t0)}, wallet)
	k := byKind(r)
	if len(k[moves.Approval]) != 1 {
		t.Fatalf("moves %+v", r.Moves)
	}
	if m := k[moves.Approval][0]; !m.Closed || m.Action || m.ClosedAt == nil {
		t.Fatalf("approval not closed: %+v", m)
	}
}

func TestUnaskedTokensNeverNeedAction(t *testing.T) {
	r := moves.Classify([]moves.Tx{spam("spam", t0)}, wallet)
	k := byKind(r)
	if len(r.Moves) != 1 || len(k[moves.UnaskedTokens]) != 1 {
		t.Fatalf("moves %+v", r.Moves)
	}
	if m := k[moves.UnaskedTokens][0]; m.Action || m.Mint != spamMint || m.Raw != "1000000" {
		t.Fatalf("unasked %+v", m)
	}
}

func TestSendToANewAddressOnlyTheFirstTime(t *testing.T) {
	r := moves.Classify([]moves.Tx{
		fund("fund", t0, friend, 5_000_000_000),                     // the friend sent SOL first: a used address
		send("to-friend", t0.Add(time.Hour), friend, 1_000_000_000), // not new
		send("to-stranger", t0.Add(2*time.Hour), stranger, 2_000_000_000),
		send("to-stranger-again", t0.Add(3*time.Hour), stranger, 2_000_000_000), // used by now
	}, wallet)
	k := byKind(r)
	if len(k[moves.NewAddress]) != 1 || len(r.Moves) != 1 {
		t.Fatalf("moves %+v", r.Moves)
	}
	if m := k[moves.NewAddress][0]; m.Other != stranger || m.Lamports != 2_000_000_000 || !m.Action {
		t.Fatalf("new address %+v", m)
	}
	if r.Read != 4 || r.Plain[t0.Format("2006-01-02")] != 4 {
		t.Fatalf("read %d plain %v", r.Read, r.Plain)
	}
}

func TestDustFromAnAddressDoesNotMakeItUsed(t *testing.T) {
	r := moves.Classify([]moves.Tx{fund("dust", t0, stranger, 10_000), send("to-stranger", t0.Add(time.Hour), stranger, 1_000_000_000)}, wallet)
	if k := byKind(r); len(k[moves.NewAddress]) != 1 {
		t.Fatalf("moves %+v", r.Moves)
	}
}

func TestUnknownProgramThatMovedNothingIsProbablyHarmless(t *testing.T) {
	r := moves.Classify([]moves.Tx{oddCall("odd", t0)}, wallet)
	k := byKind(r)
	if len(k[moves.UnknownProgram]) != 1 {
		t.Fatalf("moves %+v", r.Moves)
	}
	if m := k[moves.UnknownProgram][0]; m.Other != odd || m.Action || m.Moved {
		t.Fatalf("unknown %+v", m)
	}
	if !moves.Known(synth.Jupiter) || moves.Known(odd) {
		t.Fatal("known list")
	}
}
