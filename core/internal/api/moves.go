package api

import (
	"context"
	"encoding/json"
	"math"
	"math/big"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/tare/internal/moves"
	"github.com/mide-clp/tare/internal/pipeline"
)

// Unexpected moves (H10): GET /api/wallets/{id}/moves lists the things in a
// wallet's stored transactions that were not trades and may need a look;
// POST /api/wallets/{id}/moves/{sig}/known marks one as known (or, with
// {"known": false}, moves it back). Shown on the page only: Tare sends no
// alert anywhere. Worked out from txs.raw alone, with no node or market call.
// Other addresses leave the server only in their short form.

// moveRow is one move as the page shows it.
type moveRow struct {
	Signature string    `json:"signature"`
	At        time.Time `json:"at"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`  // "Approval", "Sent to a new address", "Unknown program", "Tokens you did not ask for"
	Words     string    `json:"words"`  // what happened, one sentence
	Short     string    `json:"short"`  // the same in a few words, for the page's sentence
	Detail    string    `json:"detail"` // the details, in sentences
	Symbol    *string   `json:"symbol"` // the token, when there is one
	Mint      *string   `json:"mint"`
	Other     *string   `json:"other"` // the other address or program, short form
	Action    bool      `json:"action"`
	Known     bool      `json:"known"`
	Open      bool      `json:"open"` // an approval still open
}

type movesResp struct {
	Range Range `json:"range"`
	// Read is what Tare read of the wallet: its first and last transaction
	// and how many, so the page can say which dates it looked at.
	Read struct {
		From *time.Time `json:"from"`
		To   *time.Time `json:"to"`
		Txs  int        `json:"txs"`
	} `json:"read"`
	Moves  []moveRow      `json:"moves"`
	// Earlier: moves not marked known before the range, back to the first
	// transaction read (none when the range already reaches it).
	Earlier int `json:"earlier"`
	Days   []dayCount     `json:"days"` // transactions that were not trades, by UTC day, over the range
	Counts map[string]int `json:"counts"`
	// NeedYou: moves that may cost the wallet and are not marked known.
	NeedYou int `json:"need_you"`
	ToLook  int `json:"to_look"` // every move not marked known
	Known   int `json:"known"`
	// CanMark: the caller may mark moves as known; ReadOnly says why not.
	CanMark  bool    `json:"can_mark"`
	ReadOnly *string `json:"read_only"`
}

type dayCount struct {
	Day string `json:"day"`
	N   int    `json:"n"`
}

// The kinds' names on the page (PRODUCT-VOICE: Unexpected moves, never alerts).
var moveTitles = map[moves.Kind]string{
	moves.Approval:       "Approval",
	moves.NewAddress:     "Sent to a new address",
	moves.UnknownProgram: "Unknown program",
	moves.UnaskedTokens:  "Tokens you did not ask for",
}

// Read-only words: the sample wallet, and a report the caller does not follow.
const (
	sampleReadOnly = "The sample wallet is read only, so its moves cannot be marked as known. Check your own wallet to mark its moves."
	notYoursMoves  = "Only someone who added this wallet’s report can mark its moves as known."
)

// movesCache keeps each wallet's classification until its stored
// transactions change (their count and the newest fetch time).
var movesCache = struct {
	sync.Mutex
	m map[int64]movesCached
}{m: map[int64]movesCached{}}

type movesCached struct {
	key string
	res moves.Result
}

// classified is the wallet's moves over every transaction Tare stored for it.
func (s *Server) classified(ctx context.Context, wl Wallet) (moves.Result, error) {
	var n int
	var last *time.Time
	if err := s.DB.QueryRow(ctx, `select count(*), max(fetched_at) from txs where wallet_id = $1`, wl.ID).Scan(&n, &last); err != nil {
		return moves.Result{}, err
	}
	key := wl.Address + "|" + itoa(int64(n))
	if last != nil {
		key += "|" + last.UTC().Format(time.RFC3339Nano)
	}
	movesCache.Lock()
	c, hit := movesCache.m[wl.ID]
	movesCache.Unlock()
	if hit && c.key == key {
		return c.res, nil
	}
	rows, err := s.DB.Query(ctx, `select signature, coalesce(block_time, fetched_at), raw from txs where wallet_id = $1 order by block_time, slot, signature`, wl.ID)
	if err != nil {
		return moves.Result{}, err
	}
	var txs []moves.Tx
	for rows.Next() {
		var t moves.Tx
		var raw json.RawMessage
		if err := rows.Scan(&t.Signature, &t.At, &raw); err != nil {
			rows.Close()
			return moves.Result{}, err
		}
		t.Raw = raw
		txs = append(txs, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return moves.Result{}, err
	}
	res := moves.Classify(txs, wl.Address)
	movesCache.Lock()
	movesCache.m[wl.ID] = movesCached{key: key, res: res}
	movesCache.Unlock()
	return res, nil
}

func (s *Server) moves(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	out, err := s.movesOf(r.Context(), wl, rangeOf(r, wl), r.URL.Query().Get("reach") == "review")
	if err != nil {
		s.dbFail(w, err)
		return
	}
	ok(w, out)
}

// movesOf lists the moves over rg, the report's dates by default. With
// reach (?reach=review) it starts at the first transaction Tare read: the
// review reads up to 180 days back. Every move is worked out against all
// of them either way, so an address is "new" only if no earlier
// transaction used it.
func (s *Server) movesOf(ctx context.Context, wl Wallet, rg Range, reach bool) (movesResp, error) {
	res, err := s.classified(ctx, wl)
	if err != nil {
		return movesResp{}, err
	}
	if reach && !res.From.IsZero() && res.From.Before(rg.From) {
		rg.From = res.From
	}
	known := map[string]bool{}
	kr, err := s.DB.Query(ctx, `select signature from known_moves where wallet_id = $1`, wl.ID)
	if err != nil {
		return movesResp{}, err
	}
	for kr.Next() {
		var sig string
		if kr.Scan(&sig) == nil {
			known[sig] = true
		}
	}
	kr.Close()

	var mints []string
	for _, m := range res.Moves {
		if m.Mint != "" {
			mints = append(mints, m.Mint)
		}
	}
	syms := map[string]string{}
	if len(mints) > 0 {
		if sr, err := s.DB.Query(ctx, `select mint, symbol from tokens where mint = any($1) and coalesce(symbol, '') <> ''`, mints); err == nil {
			for sr.Next() {
				var m, sym string
				if sr.Scan(&m, &sym) == nil {
					syms[m] = strings.TrimSpace(sym)
				}
			}
			sr.Close()
		}
	}

	you := wl.Yours && !wl.Demo
	out := movesResp{Range: rg, Moves: []moveRow{}, Days: []dayCount{}, Counts: map[string]int{}}
	if !res.From.IsZero() {
		f, t := res.From, res.To
		out.Read.From, out.Read.To = &f, &t
	}
	out.Read.Txs = res.Read
	for _, k := range []moves.Kind{moves.Approval, moves.NewAddress, moves.UnknownProgram, moves.UnaskedTokens} {
		out.Counts[string(k)] = 0
	}
	for _, m := range res.Moves {
		if m.At.Before(rg.From) && !known[m.Signature] {
			out.Earlier++
		}
		if m.At.Before(rg.From) || m.At.After(rg.To) {
			continue
		}
		row := moveWords(m, syms, you, res.From)
		row.Known = known[m.Signature]
		out.Moves = append(out.Moves, row)
		out.Counts[string(m.Kind)]++
		switch {
		case row.Known:
			out.Known++
		default:
			out.ToLook++
			if row.Action {
				out.NeedYou++
			}
		}
	}
	// newest first, as the table lists them
	sort.SliceStable(out.Moves, func(i, j int) bool { return out.Moves[i].At.After(out.Moves[j].At) })
	for d, n := range res.Plain {
		day, err := time.Parse("2006-01-02", d)
		if err != nil || day.Add(24*time.Hour).Before(rg.From) || day.After(rg.To) {
			continue
		}
		out.Days = append(out.Days, dayCount{Day: d, N: n})
	}
	sort.Slice(out.Days, func(i, j int) bool { return out.Days[i].Day < out.Days[j].Day })

	switch {
	case wl.Demo:
		w := sampleReadOnly
		out.ReadOnly = &w
	case !wl.Yours:
		w := notYoursMoves
		out.ReadOnly = &w
	case s.Info.PublicMode:
		w := "This copy is read only."
		out.ReadOnly = &w
	default:
		out.CanMark = true
	}
	return out, nil
}

// markMove marks one move as known, or with {"known": false} moves it back.
func (s *Server) markMove(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	if wl.Demo {
		fail(w, http.StatusForbidden, "read_only", sampleReadOnly)
		return
	}
	if !wl.Yours {
		fail(w, http.StatusForbidden, "not_yours", notYoursMoves)
		return
	}
	body := struct {
		Known *bool `json:"known"`
	}{}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body)
	mark := body.Known == nil || *body.Known
	sig := r.PathValue("sig")
	ctx := r.Context()
	res, err := s.classified(ctx, wl)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	found := false
	for _, m := range res.Moves {
		if m.Signature == sig {
			found = true
			break
		}
	}
	if !found {
		fail(w, http.StatusNotFound, "not_found", "Tare found no unexpected move in that transaction.")
		return
	}
	if mark {
		_, err = s.DB.Exec(ctx, `insert into known_moves (wallet_id, signature) values ($1, $2) on conflict do nothing`, wl.ID, sig)
	} else {
		_, err = s.DB.Exec(ctx, `delete from known_moves where wallet_id = $1 and signature = $2`, wl.ID, sig)
	}
	if err != nil {
		s.dbFail(w, err)
		return
	}
	out, err := s.movesOf(ctx, wl, rangeOf(r, wl), r.URL.Query().Get("reach") == "review")
	if err != nil {
		s.dbFail(w, err)
		return
	}
	ok(w, out)
}

// moveWords says one move in plain words. you: the caller's own wallet
// ("you", "your"); otherwise "this wallet" (PRODUCT-VOICE, You or this
// wallet).
func moveWords(m moves.Move, syms map[string]string, you bool, readFrom time.Time) moveRow {
	row := moveRow{Signature: m.Signature, At: m.At, Kind: string(m.Kind), Title: moveTitles[m.Kind], Action: m.Action}
	subj, poss := "This wallet", "its"
	if you {
		subj, poss = "You", "your"
	}
	sym := ""
	if m.Mint != "" {
		mint := m.Mint
		row.Mint = &mint
		sym = syms[m.Mint]
		if sym != "" {
			row.Symbol = &sym
		}
	}
	token := sym
	if token == "" {
		token = "token " + pipeline.Short(m.Mint)
	}
	other := pipeline.Short(m.Other)
	if other != "" {
		row.Other = &other
	}
	switch m.Kind {
	case moves.Approval:
		row.Open = !m.Closed
		if m.Authority {
			row.Words = subj + " handed control of " + poss + " " + token + " account to another address."
		} else {
			row.Words = subj + " gave another address permission to spend " + poss + " " + token + "."
		}
		amount := "all of it"
		if !m.All {
			amount = tokenWords(m.Raw, m.Decimals) + " " + token
		}
		row.Detail = "The address that can spend it: " + other + ". Amount: " + amount + "."
		if m.Closed && m.ClosedAt != nil {
			row.Detail += " It was taken back on " + dayMon(*m.ClosedAt) + ", so nothing is open now."
			row.Short = "a permission on " + poss + " " + token + " was given and later taken back"
		} else {
			row.Detail += " The permission is still open. Take it back in " + poss + " wallet app."
			row.Short = "someone can still spend " + poss + " " + token
		}
	case moves.NewAddress:
		what := ""
		if m.Mint != "" {
			what = tokenWords(m.Raw, m.Decimals) + " " + token
		} else {
			what = lamportWords(m.Lamports)
		}
		row.Words = what + " went to an address this wallet never used before."
		row.Short = what + " went to a new address"
		row.Detail = "To " + other + "."
		if !readFrom.IsZero() {
			row.Detail += " Tare looked at this wallet’s transactions from " + dayMon(readFrom) + " " + itoa(int64(readFrom.Year())) + ", and none before this one used it."
		}
	case moves.UnknownProgram:
		row.Words = "A program that is not on Tare’s known list was called."
		row.Detail = "Program " + other + "."
		if m.Calls > 1 {
			row.Words = "A program that is not on Tare’s known list was called " + plural(m.Calls, "time") + "."
			row.Detail += " First called on " + dayMon(m.At) + ", last on " + dayMon(m.LastAt) + "."
		}
		switch {
		case m.MovedIn == 0:
			row.Detail += " It moved no tokens."
			row.Short = "an unknown program was called"
		case m.Calls == 1:
			row.Detail += " SOL or tokens left the wallet in that call."
			row.Short = "an unknown program moved SOL or tokens"
		default:
			row.Detail += " SOL or tokens left the wallet in " + commas(m.MovedIn) + " of those calls."
			row.Short = "an unknown program moved SOL or tokens"
		}
	case moves.UnaskedTokens:
		name := sym
		if name == "" {
			name = "an unknown token"
		} else {
			name = tokenWords(m.Raw, m.Decimals) + " " + sym
		}
		if sym == "" {
			row.Words = tokenWords(m.Raw, m.Decimals) + " of an unknown token arrived."
		} else {
			row.Words = name + " arrived."
		}
		if m.Tokens > 1 {
			row.Words = strings.TrimSuffix(row.Words, ".") + ", with " + plural(m.Tokens-1, "other token") + "."
		}
		from := ""
		if other != "" {
			from = "From " + other + ". "
		}
		row.Detail = from + "Tokens nobody asked for are often bait. Nothing needs doing."
		row.Short = "tokens arrived that " + strings.ToLower(subj) + " did not ask for"
	}
	return row
}

// lamportWords is SOL by the voice's precision rule: 2 decimals from 1, 3
// below, "under 0.001 SOL" for less.
func lamportWords(l int64) string {
	x := float64(l) / 1e9
	if x < 0.001 {
		return "under 0.001 SOL"
	}
	return numAt(x, solDecimals(x)) + " SOL"
}

// tokenWords is a token amount: whole numbers from 1,000, up to 4
// significant figures below.
func tokenWords(raw string, decimals int) string {
	n, ok := new(big.Float).SetString(raw)
	if !ok {
		return "some"
	}
	x, _ := new(big.Float).Quo(n, big.NewFloat(math.Pow10(decimals))).Float64()
	switch {
	case x >= 1000:
		return numAt(math.Round(x), 0)
	case x == 0:
		return "0"
	}
	d := 3 - int(math.Floor(math.Log10(x)))
	if d < 0 {
		d = 0
	}
	s := numAt(x, d)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}
