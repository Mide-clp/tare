// Package tokencheck is Check a token (H5): it reads what Tare can read
// about one token today and says, in plain words, what each check found.
//
// Every check here answers from data Tare really reads, with few calls:
//
//	Solana     getMultipleAccounts on the mint (its authorities, supply,
//	           decimals and Token-2022 extensions), getTokenLargestAccounts
//	           (the 20 largest token accounts) and getMultipleAccounts on
//	           the 10 largest (who owns each: a wallet or a program): 3 calls.
//	CoinGecko  the token's pools (onchain token pools, page 1): 1 call.
//
// A check that could not run is never counted as passed: it reads "Not
// known" with the reason. Nothing about the person asking is read or kept.
package tokencheck

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
)

// Results a check can have.
const (
	Passed   = "passed"
	Warning  = "warning"
	Failed   = "failed"
	NotKnown = "not_known"
)

// Words are the result words as the screens show them.
var Words = map[string]string{Passed: "Passed", Warning: "Warning", Failed: "Failed", NotKnown: "Not known"}

// Group is the question a person asks that a check answers.
type Group struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// Groups in the order the screen lists them.
var Groups = []Group{
	{Key: "sell", Name: "Can you sell it?"},
	{Key: "holders", Name: "Who holds it?"},
	{Key: "market", Name: "How does it trade?"},
}

// Where a check reads from, in a person's words.
const (
	fromMint    = "The token's record on Solana"
	fromHolders = "Its largest accounts on Solana"
	fromPools   = "CoinGecko's pool data"
)

// Check is one check's answer.
type Check struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Group    string `json:"group"`
	Source   string `json:"source"` // solana or coingecko
	ReadFrom string `json:"read_from"`
	Result   string `json:"result"`
	Word     string `json:"word"`
	// Says is what the result means for someone holding or buying it, one
	// sentence; for Not known, why it could not be checked.
	Says string `json:"says"`
	// Found is what was read, with its figures.
	Found string `json:"found"`
}

// Pool is one of the token's pools as the screen lists it.
type Pool struct {
	Name         string    `json:"name"`
	Exchange     string    `json:"exchange"`
	LiquidityUSD float64   `json:"liquidity_usd"`
	Volume24USD  float64   `json:"volume_24h_usd"`
	CreatedAt    time.Time `json:"created_at"`
}

// Report is the whole answer for one token.
type Report struct {
	Mint      string    `json:"mint"`
	Symbol    string    `json:"symbol"`
	Name      string    `json:"name,omitempty"`
	Kind      string    `json:"kind"` // "Standard Solana token" or "Token-2022 token"
	Decimals  int       `json:"decimals"`
	Supply    float64   `json:"supply"`
	CheckedAt time.Time `json:"checked_at"`

	Verdict     string `json:"verdict"` // avoid, careful, clear, unknown
	VerdictWord string `json:"verdict_word"`
	Sentence    string `json:"sentence"`
	// Tally is the verdict card's line: the counts, from the checks Tare
	// can run today.
	Tally    string `json:"tally"`
	Ran      int    `json:"ran"`
	Total    int    `json:"total"`
	RanWords string `json:"ran_words"`

	Counts map[string]int `json:"counts"`
	Checks []Check        `json:"checks"`
	Groups []Group        `json:"groups"`
	Pools  []Pool         `json:"pools"`

	NotYet      int      `json:"not_yet"`
	NotYetWords string   `json:"not_yet_words"`
	NotYetList  []string `json:"not_yet_list"`
}

// NotYet are checks a full safety screen runs that need data Tare does not
// read today (mostly the token's launch). They are said once as a count.
var NotYet = []string{
	"Can the pool's money be pulled out?",
	"How much does its maker still hold?",
	"Has its maker sold?",
	"Did its maker's other tokens collapse?",
	"Is it on a list of known scams?",
	"Did a few wallets buy most of it at launch?",
	"Do the wallets that bought together at launch still hold much?",
	"Do the wallets that bought in its first seconds still hold much?",
	"Were its first buyers paid for by one wallet?",
	"How much SOL went in at its very first moment?",
	"Did its launch wallets' earlier tokens collapse?",
	"Is the number of holders growing?",
	"How fast did holders arrive after launch?",
	"Is it spread over many small holders?",
	"Can its name and picture still be changed?",
	"Is its description kept somewhere that cannot change?",
	"Is it copying another token's name?",
	"How fast was its launch curve bought up?",
}

// Sources are what the checks read.
type Sources struct {
	CG    *cg.Client
	Chain *chain.Reader
	Now   func() time.Time
	// DexName names a CoinGecko exchange id ("pumpswap" is "PumpSwap").
	DexName func(string) string
}

// Errors that end a check before any result.
var (
	// ErrSampleOnly: sample data, and the token is not one the sample
	// wallet traded.
	ErrSampleOnly = errors.New("tokencheck: not in the sample data")
	// ErrNoToken: Solana has no account at the address.
	ErrNoToken = errors.New("tokencheck: no account at this address")
	// ErrNotToken: the account is not a token mint.
	ErrNotToken = errors.New("tokencheck: the address is not a token")
	// ErrNoAnswer: neither Solana nor CoinGecko answered.
	ErrNoAnswer = errors.New("tokencheck: no source answered")
)

func noFixture(err error) bool {
	return errors.Is(err, chain.ErrNoFixture) || errors.Is(err, clients.ErrNoFixture)
}

// Run checks one token.
func Run(ctx context.Context, src Sources, mint string) (Report, error) {
	now := time.Now().UTC()
	if src.Now != nil {
		now = src.Now().UTC()
	}
	dex := src.DexName
	if dex == nil {
		dex = func(s string) string { return s }
	}

	// CoinGecko's pools, while Solana is read
	var (
		pools []cg.Pool
		pErr  error
		wg    sync.WaitGroup
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		pools, pErr = src.CG.TokenPools(ctx, mint)
		if errors.Is(pErr, cg.ErrNotFound) {
			pools, pErr = nil, nil
		}
	}()

	var (
		m       *Mint
		sErr    error
		holders []chain.Holder
		hErr    error
		owners  []*chain.Account
		oErr    error
	)
	accs, err := src.Chain.Accounts(ctx, []string{mint})
	switch {
	case err != nil:
		sErr = err
	case len(accs) == 0 || accs[0] == nil:
		wg.Wait()
		return Report{}, ErrNoToken
	case accs[0].Owner != wallet.TokenProgram.String() && accs[0].Owner != wallet.Token2022Program.String():
		wg.Wait()
		return Report{}, ErrNotToken
	default:
		if m, err = parseMint(accs[0].Data, accs[0].Owner); err != nil {
			wg.Wait()
			return Report{}, ErrNotToken
		}
	}
	if src.Chain.Replaying() && noFixture(sErr) {
		wg.Wait()
		return Report{}, ErrSampleOnly
	}
	if m != nil {
		holders, hErr = src.Chain.LargestHolders(ctx, mint)
		if hErr == nil && len(holders) > 0 {
			keys := []string{}
			for i, h := range holders {
				if i == 10 {
					break
				}
				keys = append(keys, h.Address)
			}
			owners, oErr = src.Chain.Accounts(ctx, keys)
		}
	}
	wg.Wait()
	if sErr != nil && pErr != nil {
		return Report{}, ErrNoAnswer
	}

	r := Report{Mint: mint, CheckedAt: now, Groups: Groups, Pools: []Pool{}, NotYet: len(NotYet), NotYetList: NotYet,
		Counts: map[string]int{Passed: 0, Warning: 0, Failed: 0, NotKnown: 0}}
	r.Symbol = symbolOf(mint, m, pools)
	if m != nil {
		r.Name = m.Name
		r.Decimals = m.Decimals
		r.Supply = float64(m.Supply) / math.Pow10(m.Decimals)
		r.Kind = "Standard Solana token"
		if m.Token2022 {
			r.Kind = "Token-2022 (a newer kind of Solana token)"
		}
	}
	sym := r.Symbol

	solanaWhy := "Solana did not answer just now, so Tare could not read this."
	if sErr == nil && m == nil {
		solanaWhy = "Tare could not read the token's record on Solana."
	}
	cgWhy := "CoinGecko did not answer just now, so Tare could not read this."
	if noFixture(pErr) {
		cgWhy = "CoinGecko's pool data for it is not in the sample data."
	}

	add := func(c Check) {
		c.Word = Words[c.Result]
		r.Checks = append(r.Checks, c)
	}
	unknown := func(id, name, group, source, from, why string) Check {
		return Check{ID: id, Name: name, Group: group, Source: source, ReadFrom: from, Result: NotKnown, Says: why, Found: why}
	}

	// ---- Can you sell it? (the token's record on Solana)
	if m == nil {
		for _, c := range [][3]string{
			{"freeze", "Can your tokens be frozen?", "sell"},
			{"take", "Can someone take it out of your wallet?", "sell"},
			{"transfer_fee", "Is part of it taken each time it moves?", "sell"},
			{"transfer_rules", "Can it be sent and sold freely?", "sell"},
		} {
			add(unknown(c[0], c[1], c[2], "solana", fromMint, solanaWhy))
		}
	} else {
		add(freezeCheck(m))
		add(takeCheck(m))
		add(feeCheck(m))
		add(rulesCheck(m))
	}

	// ---- Who holds it?
	if m == nil {
		add(unknown("more", "Can more of it be made?", "holders", "solana", fromMint, solanaWhy))
		add(unknown("top10", "How much do the 10 largest accounts hold?", "holders", "solana", fromHolders, solanaWhy))
	} else {
		add(moreCheck(m, sym, r.Supply))
		add(top10Check(m, sym, r.Supply, holders, hErr, owners, oErr))
	}

	// ---- How does it trade? (CoinGecko's pools)
	if pErr != nil {
		for _, c := range [][2]string{
			{"liquidity", "Is there enough money in its pools?"},
			{"volume", "Is it being traded?"},
			{"age", "How long has it traded?"},
			{"price_fall", "Has its price fallen sharply?"},
			{"burst", "Did its trading come in one burst?"},
			{"traders", "Do many people trade it?"},
		} {
			add(unknown(c[0], c[1], "market", "coingecko", fromPools, cgWhy))
		}
	} else {
		for _, c := range marketChecks(mint, pools, now, dex) {
			add(c)
		}
		byDepth := append([]cg.Pool{}, pools...)
		sort.SliceStable(byDepth, func(i, j int) bool { return byDepth[i].ReserveUSD > byDepth[j].ReserveUSD })
		for i, p := range byDepth {
			if i == 5 {
				break
			}
			r.Pools = append(r.Pools, Pool{Name: poolName(p, mint), Exchange: dex(p.Dex), LiquidityUSD: p.ReserveUSD, Volume24USD: p.Volume24USD, CreatedAt: p.CreatedAt})
		}
	}

	r.verdict()
	return r, nil
}

// symbolOf is the token's symbol: its own metadata, else the pool names,
// else its short address.
func symbolOf(mint string, m *Mint, pools []cg.Pool) string {
	clean := func(s string) string {
		// invisible fillers some symbols are made of read as nothing
		s = strings.Map(func(r rune) rune {
			switch {
			case r == '\u3164' || r == '\u115F' || r == '\u1160' || r == '\uFEFF' || (r >= '\u200B' && r <= '\u200D'):
				return -1
			}
			return r
		}, s)
		s = strings.TrimSpace(s)
		if len([]rune(s)) > 12 || s == "" {
			return ""
		}
		return s
	}
	if m != nil {
		if s := clean(m.Symbol); s != "" {
			return s
		}
	}
	for _, p := range pools {
		parts := strings.Split(p.Name, " / ")
		if len(parts) != 2 {
			continue
		}
		if p.BaseMint == mint {
			if s := clean(parts[0]); s != "" {
				return s
			}
		}
		if p.QuoteMint == mint {
			if s := clean(strings.Fields(parts[1] + " ")[0]); s != "" {
				return s
			}
		}
	}
	return short(mint)
}

func freezeCheck(m *Mint) Check {
	c := Check{ID: "freeze", Name: "Can your tokens be frozen?", Group: "sell", Source: "solana", ReadFrom: fromMint}
	if p, ok := m.Ext[extPausable]; ok && len(p) >= 33 {
		if p[32] == 1 {
			c.Result, c.Says, c.Found = Failed, "Its maker has paused it: no one can send or sell it now.",
				"Its record on Solana says every transfer is paused."
			return c
		}
		if !isZero(p[:32]) {
			c.Result, c.Says, c.Found = Warning, "Its maker can pause every transfer at any time, and then you could not sell.",
				"Its record on Solana names an account that can pause every transfer."
			if m.FreezeAuthority {
				c.Result = Failed
				c.Says = "Someone can freeze your tokens or pause every transfer, and then you could not sell."
				c.Found = "Its record on Solana names an account that can freeze any holder's tokens and pause every transfer."
			}
			return c
		}
	}
	if s, ok := m.Ext[extDefaultAccountState]; ok && len(s) >= 1 && s[0] == 2 {
		c.Result, c.Says, c.Found = Failed, "New holders' tokens start frozen, so you may not be able to sell what you buy.",
			"Its record on Solana says every new holder's tokens start frozen."
		return c
	}
	if m.FreezeAuthority {
		c.Result, c.Says, c.Found = Failed, "Someone can freeze your tokens so you cannot sell them.",
			"Its record on Solana names an account that can freeze any holder's tokens."
		return c
	}
	c.Result, c.Says, c.Found = Passed, "No one can freeze your tokens.",
		"Its record on Solana names no account that can freeze tokens."
	return c
}

func takeCheck(m *Mint) Check {
	c := Check{ID: "take", Name: "Can someone take it out of your wallet?", Group: "sell", Source: "solana", ReadFrom: fromMint}
	if d, ok := m.Ext[extPermanentDelegate]; ok && len(d) >= 32 && !isZero(d[:32]) {
		c.Result, c.Says, c.Found = Failed, "Someone can move or burn your tokens without asking you.",
			"Its record on Solana names an account that can move or burn any holder's tokens."
		return c
	}
	c.Result, c.Says = Passed, "No one but you can move your tokens."
	if m.Token2022 {
		c.Found = "Its record on Solana names no account that can move holders' tokens."
	} else {
		c.Found = "It is a standard Solana token, which cannot give anyone that power."
	}
	return c
}

func feeCheck(m *Mint) Check {
	c := Check{ID: "transfer_fee", Name: "Is part of it taken each time it moves?", Group: "sell", Source: "solana", ReadFrom: fromMint}
	bps := 0
	if f, ok := m.Ext[extTransferFeeConfig]; ok {
		bps = transferFeeBps(f)
	}
	if bps == 0 {
		c.Result, c.Says = Passed, "Nothing is taken when it moves."
		c.Found = "Its record on Solana sets no transfer fee."
		if !m.Token2022 {
			c.Found = "It is a standard Solana token, which cannot charge a fee when it moves."
		}
		return c
	}
	p := pct(float64(bps) / 100)
	c.Result = Warning
	if bps >= 1000 {
		c.Result = Failed
	}
	c.Says = p + " of it is taken each time it moves, so every buy and sell gives you less."
	c.Found = "Its record on Solana sets a fee of " + p + " of each transfer."
	return c
}

func rulesCheck(m *Mint) Check {
	c := Check{ID: "transfer_rules", Name: "Can it be sent and sold freely?", Group: "sell", Source: "solana", ReadFrom: fromMint}
	if _, ok := m.Ext[extNonTransferable]; ok {
		c.Result, c.Says, c.Found = Failed, "It cannot be sent or sold at all.",
			"Its record on Solana marks it as a token that can never move."
		return c
	}
	if h, ok := m.Ext[extTransferHook]; ok && len(h) >= 64 && !isZero(h[32:64]) {
		c.Result, c.Says, c.Found = Warning, "A program its maker chose runs on every transfer and could block a sale.",
			"Its record on Solana names a program that runs each time it moves."
		return c
	}
	c.Result, c.Says = Passed, "Nothing extra runs when it moves."
	c.Found = "Its record on Solana names no program that runs when it moves."
	if !m.Token2022 {
		c.Found = "It is a standard Solana token, which cannot run extra code when it moves."
	}
	return c
}

func moreCheck(m *Mint, sym string, supply float64) Check {
	c := Check{ID: "more", Name: "Can more of it be made?", Group: "holders", Source: "solana", ReadFrom: fromMint}
	all := "There are " + amount(supply) + " " + sym + " in all."
	if m.MintAuthority {
		c.Result, c.Says = Failed, "Its maker can still create more of it, which would make yours worth less."
		c.Found = "Its record on Solana names an account that can create more. " + all
		return c
	}
	c.Result, c.Says = Passed, "No one can create more of it."
	c.Found = "Its record on Solana names no account that can create more. " + all
	return c
}

func top10Check(m *Mint, sym string, supply float64, hs []chain.Holder, hErr error, owners []*chain.Account, oErr error) Check {
	c := Check{ID: "top10", Name: "How much do the 10 largest accounts hold?", Group: "holders", Source: "solana", ReadFrom: fromHolders}
	switch {
	case hErr != nil:
		c.Result = NotKnown
		c.Says = "Solana did not list its largest accounts just now, so Tare could not read this."
		if noFixture(hErr) {
			c.Says = "Its largest accounts are not in the sample data."
		}
		c.Found = c.Says
		return c
	case supply <= 0 || len(hs) == 0:
		c.Result, c.Says = NotKnown, "None of it exists yet, so there are no holders to read."
		c.Found = c.Says
		return c
	}
	var all, wallets, programs float64
	nWallets, nPrograms := 0, 0
	for i, h := range hs {
		if i == 10 {
			break
		}
		all += h.UI
		isProgram := false
		if oErr == nil && i < len(owners) && owners[i] != nil && len(owners[i].Data) >= 64 {
			isProgram = !wallet.OnCurve([32]byte(owners[i].Data[32:64]))
		}
		if isProgram {
			programs += h.UI
			nPrograms++
		} else {
			wallets += h.UI
			nWallets++
		}
	}
	allP, walP, progP := 100*all/supply, 100*wallets/supply, 100*programs/supply
	of := " of all " + sym
	if oErr != nil {
		// who owns them is not known: the pools are among them
		c.Found = "The 10 largest accounts hold " + pct(allP) + of + ". Pools and exchanges' accounts are among them, so this overstates what single people hold."
		c.Result, c.Says = Passed, "No small group of accounts holds most of it."
		if allP > 50 {
			c.Result, c.Says = Warning, "Its 10 largest accounts hold "+pct(allP)+of+", so a few sellers could sink the price."
		}
		return c
	}
	found := "The " + count(nWallets+nPrograms) + " largest accounts hold " + pct(allP) + of + "."
	switch {
	case nPrograms == 1:
		found += " 1 of them belongs to a program such as a pool and holds " + pct(progP) + "."
	case nPrograms > 1:
		found += " " + count(nPrograms) + " of them belong to programs such as pools and hold " + pct(progP) + "."
	}
	switch {
	case nPrograms == 0:
		found += " All " + count(nWallets) + " are wallets; an exchange's wallet counts as one."
	case nWallets == 1:
		found += " The other one is a wallet and holds " + pct(walP) + "; an exchange's wallet counts as one."
	case nWallets > 1:
		found += " The other " + count(nWallets) + " are wallets and hold " + pct(walP) + "; an exchange's wallet counts as one."
	}
	c.Found = found
	switch {
	case walP > 50:
		c.Result, c.Says = Failed, "A few wallets hold "+pct(walP)+of+" and could sink the price by selling."
	case walP > 30:
		c.Result, c.Says = Warning, "A few wallets hold "+pct(walP)+of+", so a few sellers could sink the price."
	default:
		c.Result, c.Says = Passed, "No small group of wallets holds most of it: the largest hold "+pct(walP)+of+"."
	}
	return c
}

func marketChecks(mint string, pools []cg.Pool, now time.Time, dex func(string) string) []Check {
	mk := func(id, name string) Check {
		return Check{ID: id, Name: name, Group: "market", Source: "coingecko", ReadFrom: fromPools}
	}
	liq, vol, ag, fall, burst, trd := mk("liquidity", "Is there enough money in its pools?"), mk("volume", "Is it being traded?"),
		mk("age", "How long has it traded?"), mk("price_fall", "Has its price fallen sharply?"),
		mk("burst", "Did its trading come in one burst?"), mk("traders", "Do many people trade it?")
	if len(pools) == 0 {
		liq.Result, liq.Says = Failed, "There is no pool listed for it on CoinGecko, so you may have nowhere to sell it."
		liq.Found = "CoinGecko lists no pool that trades it."
		why := "CoinGecko lists no pool that trades it, so there is no trading to read."
		out := []Check{liq}
		for _, c := range []Check{vol, ag, fall, burst, trd} {
			c.Result, c.Says, c.Found = NotKnown, why, why
			out = append(out, c)
		}
		return out
	}
	var deepest, busiest *cg.Pool
	var total24, total1 float64
	var oldest time.Time
	for i := range pools {
		p := &pools[i]
		total24 += p.Volume24USD
		total1 += p.VolumeH1USD
		if deepest == nil || p.ReserveUSD > deepest.ReserveUSD {
			deepest = p
		}
		if p.BaseMint == mint && (busiest == nil || p.Volume24USD > busiest.Volume24USD) {
			busiest = p
		}
		if !p.CreatedAt.IsZero() && (oldest.IsZero() || p.CreatedAt.Before(oldest)) {
			oldest = p.CreatedAt
		}
	}
	on := ""
	if n := dex(deepest.Dex); n != "" {
		on = ", on " + n + ","
	}
	pl := plural(len(pools), "pool", "pools")

	// liquidity: the money in its deepest pool
	d := deepest.ReserveUSD
	liq.Found = "Its largest pool" + on + " holds " + usd(d) + ". CoinGecko lists " + pl + " for it."
	switch {
	case d < 5000:
		liq.Result, liq.Says = Failed, "Its largest pool holds only "+usd(d)+", so even a small sale would move the price a lot."
	case d < 50000:
		liq.Result, liq.Says = Warning, "Its largest pool holds only "+usd(d)+", so a larger sale would move the price."
	default:
		liq.Result, liq.Says = Passed, "Its largest pool holds "+usd(d)+", enough for an everyday trade."
	}

	// volume: what traded in the last day, every pool together
	vol.Found = usd(total24) + " of it traded in the last day, across its " + pl + "."
	switch {
	case total24 == 0:
		vol.Result, vol.Says = Warning, "No one traded it in the last day, so selling may be slow."
	case total24 < 1000:
		vol.Result, vol.Says = Warning, "Only "+usd(total24)+" of it traded in the last day, so selling may be slow."
	default:
		vol.Result, vol.Says = Passed, usd(total24)+" of it traded in the last day."
	}

	// age: its oldest pool
	if oldest.IsZero() {
		ag.Result, ag.Says = NotKnown, "CoinGecko does not say when its pools opened."
		ag.Found = ag.Says
	} else {
		a := now.Sub(oldest)
		ag.Found = "Its first pool opened on " + oldest.Format("2 January 2006") + ", " + age(a) + " ago."
		if a < 7*24*time.Hour {
			ag.Result, ag.Says = Warning, "It has traded for only "+age(a)+", so there is little history to go on."
		} else {
			ag.Result, ag.Says = Passed, "It has traded for "+age(a)+"."
		}
	}

	// the price and the trading of its busiest pool
	if busiest == nil {
		why := "None of its pools prices it against another token, so Tare cannot read how its price changed."
		fall.Result, fall.Says, fall.Found = NotKnown, why, why
		burst.Result, burst.Says, burst.Found = NotKnown, why, why
		trd.Result, trd.Says, trd.Found = NotKnown, why, why
		return []Check{liq, vol, ag, fall, burst, trd}
	}
	b := busiest
	in := "In its busiest pool, " + poolName(*b, mint) + ", "
	h24, h1 := b.PriceChange["h24"], b.PriceChange["h1"]
	switch {
	case b.PriceChange == nil:
		fall.Result, fall.Says = NotKnown, "CoinGecko does not give its recent price change."
		fall.Found = fall.Says
	case b.Volume24USD == 0:
		fall.Result, fall.Says = NotKnown, "It did not trade in the last day, so there is no recent price to compare."
		fall.Found = fall.Says
	default:
		move := func(x float64, when string) string {
			if math.Abs(x) < 0.5 {
				return "its price hardly moved " + when
			}
			if x < 0 {
				return "its price fell " + pct(x) + " " + when
			}
			return "its price rose " + pct(x) + " " + when
		}
		fall.Found = in + move(h24, "in the last day") + " and " + strings.TrimPrefix(move(h1, "in the last hour"), "its price ") + "."
		switch {
		case h24 <= -50 || h1 <= -30:
			fall.Result, fall.Says = Failed, "Its price fell "+pct(math.Min(h24, h1))+" "+map[bool]string{true: "in the last day", false: "in the last hour"}[h24 <= h1]+", the way a token falls when holders rush to sell."
		case h24 <= -20 || h1 <= -10:
			fall.Result, fall.Says = Warning, "Its price fell "+pct(math.Min(h24, h1))+" "+map[bool]string{true: "in the last day", false: "in the last hour"}[h24 <= h1]+"."
		default:
			fall.Result, fall.Says = Passed, "Its price has not fallen sharply in the last day."
		}
	}

	// one burst: most of the day's volume in its last hour
	if total24 < 1000 {
		burst.Result, burst.Says = NotKnown, "Too little traded in the last day to tell."
		burst.Found = usd(total24) + " of it traded in the last day."
	} else {
		share := 100 * total1 / total24
		burst.Found = usd(total1) + " of the last day's " + usd(total24) + " traded in the last hour, " + pct(share) + " of it."
		if share >= 60 {
			burst.Result, burst.Says = Warning, "Most of the last day's trading, "+pct(share)+" of it, came in the last hour: a sudden burst can end as fast as it began."
		} else {
			burst.Result, burst.Says = Passed, "Its trading was spread over the day, not one sudden burst."
		}
	}

	// many people, or a few trading back and forth
	n, who := b.Trades24, b.Traders24
	switch {
	case n < 20:
		trd.Result, trd.Says = NotKnown, "Too few trades in the last day to tell: "+plural(n, "trade", "trades")+"."
		trd.Found = in + plural(n, "trade", "trades") + " in the last day."
	case who > 0 && (who < 10 || float64(n)/float64(who) >= 10):
		trd.Result, trd.Says = Warning, "A few traders make most of its trades: "+count(n)+" trades from "+plural(who, "trader", "traders")+" in the last day."
		trd.Found = in + count(n) + " trades came from " + plural(who, "trader", "traders") + " in the last day."
	case who == 0:
		trd.Result, trd.Says = NotKnown, "CoinGecko does not say how many people traded it."
		trd.Found = trd.Says
	default:
		trd.Result, trd.Says = Passed, count(who)+" different traders made its "+count(n)+" trades in the last day."
		trd.Found = in + count(n) + " trades came from " + plural(who, "trader", "traders") + " in the last day."
	}
	return []Check{liq, vol, ag, fall, burst, trd}
}

// verdict sets the verdict, the sentences and the counts.
func (r *Report) verdict() {
	r.Total = len(r.Checks)
	var bad []Check
	for _, c := range r.Checks {
		r.Counts[c.Result]++
		if c.Result == Failed {
			bad = append(bad, c)
		}
	}
	for _, c := range r.Checks {
		if c.Result == Warning {
			bad = append(bad, c)
		}
	}
	r.Ran = r.Total - r.Counts[NotKnown]
	sym := r.Symbol
	tare := " Tare can run today"
	switch {
	case r.Counts[Failed] > 0:
		r.Verdict, r.VerdictWord = "avoid", "Avoid"
		r.Sentence = "Avoid " + sym + " for now: " + lowerFirst(bad[0].Says)
	case r.Counts[Warning] > 0:
		r.Verdict, r.VerdictWord = "careful", "Be careful"
		r.Sentence = "Be careful with " + sym + ": " + lowerFirst(bad[0].Says)
	case r.Ran == 0:
		r.Verdict, r.VerdictWord = "unknown", "Not known"
		r.Sentence = "Tare could not check " + sym + " just now. Nothing is shown as passed."
	case r.Counts[NotKnown] > 0:
		r.Verdict, r.VerdictWord = "clear", "No problems found"
		r.Sentence = "No problems found in the " + count(r.Ran) + " of " + count(r.Total) + " checks that could run today on " + sym + "."
	default:
		r.Verdict, r.VerdictWord = "clear", "No problems found"
		r.Sentence = "No problems found in the " + count(r.Total) + " checks" + tare + " on " + sym + "."
	}
	parts := []string{}
	if n := r.Counts[Failed]; n > 0 {
		parts = append(parts, count(n)+" failed")
	}
	if n := r.Counts[Warning]; n > 0 {
		parts = append(parts, plural(n, "warning", "warnings"))
	}
	if n := r.Counts[Passed]; n > 0 {
		parts = append(parts, count(n)+" passed")
	}
	if n := r.Counts[NotKnown]; n > 0 {
		parts = append(parts, count(n)+" not known")
	}
	r.Tally = joinAnd(parts) + ", from the " + count(r.Total) + " checks" + tare + "."
	if r.Ran == r.Total {
		r.RanWords = "Tare ran " + count(r.Total) + " checks."
	} else {
		r.RanWords = "Tare ran " + count(r.Ran) + " of the " + count(r.Total) + " checks. A check that could not run is never counted as passed."
	}
	r.NotYetWords = "It cannot run " + count(r.NotYet) + " others yet, and never counts those as passed."
}

func joinAnd(p []string) string {
	switch len(p) {
	case 0:
		return ""
	case 1:
		return p[0]
	}
	return strings.Join(p[:len(p)-1], ", ") + " and " + p[len(p)-1]
}

// RecordAll runs the checks on each mint so a recording holds the replies
// Check a token reads; it returns how many tokens answered.
func RecordAll(ctx context.Context, src Sources, mints []string, logf func(string, ...any)) int {
	n := 0
	for _, m := range mints {
		if _, err := Run(ctx, src, m); err != nil {
			if logf != nil {
				logf("token check %s: %v", short(m), err)
			}
			continue
		}
		n++
	}
	return n
}

// poolName is the pool's name as CoinGecko gives it ("BONK / SOL"), unless
// both sides read the same (a tokenized stock's pool can say "AMD / AMD"):
// then the other side is named from its mint (copy deck bug 6).
func poolName(p cg.Pool, mint string) string {
	sides := strings.Split(p.Name, " / ")
	if len(sides) != 2 || strings.TrimSpace(sides[0]) != strings.TrimSpace(sides[1]) {
		return p.Name
	}
	other := p.QuoteMint
	if p.QuoteMint == mint {
		other = p.BaseMint
	}
	name := map[string]string{
		"So11111111111111111111111111111111111111112":  "SOL",
		"EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v": "USDC",
		"Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB": "USDT",
	}[other]
	if name == "" && len(other) > 8 {
		name = other[:4] + "…" + other[len(other)-4:]
	}
	if name == "" {
		return p.Name
	}
	return strings.TrimSpace(sides[0]) + " / " + name
}
