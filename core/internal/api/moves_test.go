package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/synth"
)

// H10 checks (docs/FEATURES.md): an approval in the range is listed as
// "Open permission" with its token; unasked-for tokens never need action; marking a
// move as known takes it out of the open count. Made-up test keys only.

type movesBody struct {
	Moves   []moveRow      `json:"moves"`
	Counts  map[string]int `json:"counts"`
	NeedYou int            `json:"need_you"`
	ToLook  int            `json:"to_look"`
	Known   int            `json:"known"`
	CanMark bool           `json:"can_mark"`
	Days    []dayCount     `json:"days"`
}

func storeRaw(t *testing.T, e env, walletID int64, s synth.TxSpec) string {
	t.Helper()
	sig, raw := synth.Build(s)
	sum := sha256.Sum256(raw)
	if _, err := e.api.DB.Exec(context.Background(), `insert into txs (wallet_id, signature, slot, block_time, raw, raw_hash)
		values ($1, $2, $3, $4, $5, $6)`, walletID, sig, s.Slot, time.Unix(s.BlockTime, 0).UTC(), raw, hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	return sig
}

func TestUnexpectedMoves(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	path := "/api/wallets/" + wl.Token + "/moves"
	ctx := context.Background()
	var id int64
	if err := e.api.DB.QueryRow(ctx, `select id from wallets where token = $1`, wl.Token).Scan(&id); err != nil {
		t.Fatal(err)
	}
	var before movesBody
	a.get(path, &before)

	me := e.world.Wallet
	mint, ata, spender := synth.Key("moves-api:mint"), synth.Key("moves-api:ata"), synth.Key("moves-api:spender")
	spammer, spamMint, spamAcct, myBait := synth.Key("moves-api:spammer"), synth.Key("moves-api:bait"), synth.Key("moves-api:bait-src"), synth.Key("moves-api:bait-dst")
	at := synth.Start.Add(10 * 24 * time.Hour)
	if _, err := e.api.DB.Exec(ctx, `insert into tokens (mint, symbol, decimals) values ($1, 'MOSS', 6) on conflict (mint) do update set symbol = 'MOSS'`, mint); err != nil {
		t.Fatal(err)
	}
	held := []synth.Balance{{Account: ata, Mint: mint, Owner: me, Amount: 7_000_000, Decimals: 6}}
	approve := storeRaw(t, e, id, synth.TxSpec{SigLabel: "moves-api-approve", Slot: synth.SlotAt(at), BlockTime: at.Unix(), Signers: []string{me}, Fee: 5000,
		Outer:       []synth.Ix{{Program: synth.TokenProgram, Accounts: []string{ata, spender, me}, Data: append([]byte{4}, synth.U64(^uint64(0))...)}},
		PreLamports: map[string]uint64{me: 2_000_000_000}, PostLamports: map[string]uint64{me: 2_000_000_000 - 5000}, PreTok: held, PostTok: held})
	at2 := at.Add(time.Hour)
	bait := storeRaw(t, e, id, synth.TxSpec{SigLabel: "moves-api-bait", Slot: synth.SlotAt(at2), BlockTime: at2.Unix(), Signers: []string{spammer}, Fee: 5000,
		Outer:       []synth.Ix{{Program: synth.TokenProgram, Accounts: []string{spamAcct, myBait, spammer}, Data: append([]byte{3}, synth.U64(120_000_000_000)...)}},
		PreLamports: map[string]uint64{spammer: 1_000_000_000}, PostLamports: map[string]uint64{spammer: 1_000_000_000 - 5000},
		PreTok: []synth.Balance{{Account: spamAcct, Mint: spamMint, Owner: spammer, Amount: 500_000_000_000, Decimals: 6}},
		PostTok: []synth.Balance{{Account: spamAcct, Mint: spamMint, Owner: spammer, Amount: 380_000_000_000, Decimals: 6},
			{Account: myBait, Mint: spamMint, Owner: me, Amount: 120_000_000_000, Decimals: 6}}})

	var got movesBody
	a.get(path, &got)
	find := func(b movesBody, sig string) *moveRow {
		for i := range b.Moves {
			if b.Moves[i].Signature == sig {
				return &b.Moves[i]
			}
		}
		return nil
	}
	// 1. the approval is listed as Open permission, with its token
	ap := find(got, approve)
	if ap == nil || ap.Title != "Open permission" || ap.Symbol == nil || *ap.Symbol != "MOSS" || !strings.Contains(ap.Words, "MOSS") || !ap.Action || !ap.Open {
		t.Fatalf("approval %+v", ap)
	}
	if ap.Other == nil || strings.Contains(ap.Detail, spender) || *ap.Other != spender[:4]+"…"+spender[len(spender)-4:] {
		t.Fatalf("the spender must show in short form only: %+v", ap)
	}
	// 2. unasked-for tokens never need action
	bt := find(got, bait)
	if bt == nil || bt.Kind != "unasked_tokens" || bt.Action || bt.Title != "Tokens sent without asking" || !strings.HasPrefix(bt.Words, "120,000 of an unknown token") {
		t.Fatalf("unasked %+v", bt)
	}
	for _, m := range got.Moves {
		if m.Kind == "unasked_tokens" && m.Action {
			t.Fatalf("unasked tokens need action: %+v", m)
		}
	}
	if got.NeedYou != before.NeedYou+1 || got.ToLook != before.ToLook+2 || got.Counts["approval"] != before.Counts["approval"]+1 || !got.CanMark {
		t.Fatalf("before %+v after %+v", before, got)
	}

	// 3. marking the approval known takes it out of the open count; moving it back returns it
	var marked movesBody
	if c := a.do("POST", path+"/"+approve+"/known", map[string]bool{"known": true}, &marked); c != 200 {
		t.Fatalf("mark: %d", c)
	}
	if marked.NeedYou != got.NeedYou-1 || marked.ToLook != got.ToLook-1 || marked.Known != got.Known+1 || !find(marked, approve).Known {
		t.Fatalf("marked %+v", marked)
	}
	var again movesBody
	a.get(path, &again)
	if again.NeedYou != marked.NeedYou {
		t.Fatalf("the mark did not stay: %+v", again)
	}
	var back movesBody
	if c := a.do("POST", path+"/"+approve+"/known", map[string]bool{"known": false}, &back); c != 200 || back.NeedYou != got.NeedYou {
		t.Fatalf("move back: %d %+v", c, back)
	}
	if c := a.do("POST", path+"/not-a-move/known", nil, nil); c != 404 {
		t.Fatalf("unknown move: %d", c)
	}

	// someone who does not follow the report cannot mark; the sample wallet is read only
	b := e.person(t)
	if c := b.do("POST", path+"/"+approve+"/known", nil, nil); c != 403 {
		t.Fatalf("stranger marked: %d", c)
	}
	var theirs movesBody
	b.get(path, &theirs)
	if theirs.CanMark {
		t.Fatal("a stranger is offered the mark")
	}
	if _, err := e.api.DB.Exec(ctx, `update wallets set demo = true where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if c := a.do("POST", path+"/"+approve+"/known", nil, nil); c != 403 {
		t.Fatalf("sample marked: %d", c)
	}
}
