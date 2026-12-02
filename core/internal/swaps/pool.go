package swaps

// Pool match (F3 Pool match): the pool a swap traded in is the one of the
// token's CoinGecko pools whose address is among the accounts the
// transaction touched. [VERIFY: spike S4, that this holds on every venue]

// PoolRef is one of the token's pools as CoinGecko lists them.
type PoolRef struct {
	Address   string
	BaseMint  string
	QuoteMint string
	Rank      int
}

// Match is the result of a pool match.
type Match struct {
	Pool    *PoolRef
	Others  []PoolRef // other matched pools (a route through several)
	Multi   bool
	Source  string // tx_accounts
	LeftOut string // pool_not_found
}

// MatchPool picks the pool for one leg. When several of the token's pools
// are in the transaction, the one paired with the leg's quote wins, then
// CoinGecko's order.
func MatchPool(accounts []string, pools []PoolRef, quoteMint string) Match {
	in := map[string]bool{}
	for _, a := range accounts {
		in[a] = true
	}
	var hits []PoolRef
	for _, p := range pools {
		if in[p.Address] {
			hits = append(hits, p)
		}
	}
	if len(hits) == 0 {
		return Match{LeftOut: "pool_not_found"}
	}
	best := 0
	for i, p := range hits {
		paired := p.BaseMint == quoteMint || p.QuoteMint == quoteMint
		bp := hits[best].BaseMint == quoteMint || hits[best].QuoteMint == quoteMint
		if paired && !bp || (paired == bp && p.Rank < hits[best].Rank) {
			best = i
		}
	}
	m := Match{Pool: &hits[best], Source: "tx_accounts", Multi: len(hits) > 1}
	for i, p := range hits {
		if i != best {
			m.Others = append(m.Others, p)
		}
	}
	return m
}
