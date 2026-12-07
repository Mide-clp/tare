package cg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
)

// Endpoint templates, as Sources lists them.
const (
	EpTradesRange = "/onchain/networks/solana/pools/{pool_address}/trades/range"
	EpOHLCV       = "/onchain/networks/solana/pools/{pool_address}/ohlcv/{timeframe}"
	EpTokenPools  = "/onchain/networks/solana/tokens/{token_address}/pools"
	EpPoolsMulti  = "/onchain/networks/solana/pools/multi/{addresses}"
	EpTokenPrice  = "/onchain/simple/networks/solana/token_price/{addresses}"
	EpKey         = "/key"
	EpWalletTrade = "/onchain/networks/solana/wallets/{address}/trades"
	EpWalletPnL   = "/onchain/wallets/{address}/pnl"
	EpTokensMulti = "/onchain/networks/solana/tokens/multi/{addresses}"
	EpCoinChart   = "/coins/{id}/market_chart/range"
)

// Query parameter names of the trades/range call, as the platform's
// OnchainPoolTradesRange (v0.2) sends them: from and to (UNIX seconds are
// accepted, both inclusive), cursor, and per_page up to 300. Confirmed by
// a live call on 3 Dec 2026: the reply is data + meta.next_cursor, newest
// trade first.
const (
	qFrom    = "from"
	qTo      = "to"
	qCursor  = "cursor"
	qPerPage = "per_page"
	perPage  = 300
)

// MaxRange is the longest range one trades/range call may ask for.
const MaxRange = 30 * 24 * time.Hour

// Trade is one CoinGecko trade as returned (pick 1.3 field names), plus the
// trade's own id.
type Trade struct {
	ID            string
	PoolAddress   string
	BlockNumber   int64
	BlockTime     time.Time
	TxHash        string
	TxFromAddress string // a third party's address: hashed before it is stored
	Kind          string // buy or sell, of the pool's base token
	FromToken     string
	ToToken       string
	FromAmount    float64
	ToAmount      float64
	PriceFromUSD  float64
	PriceToUSD    float64
	VolumeUSD     float64
	Anomalous     bool
	SnapshotHash  string
	FetchedAt     time.Time
}

type num float64

func (n *num) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*n = 0
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	*n = num(f)
	return nil
}

type tradeAttrs struct {
	BlockNumber    int64  `json:"block_number"`
	BlockTimestamp string `json:"block_timestamp"`
	TxHash         string `json:"tx_hash"`
	TxFromAddress  string `json:"tx_from_address"`
	Kind           string `json:"kind"`
	FromToken      string `json:"from_token_address"`
	ToToken        string `json:"to_token_address"`
	FromAmount     num    `json:"from_token_amount"`
	ToAmount       num    `json:"to_token_amount"`
	PriceFromUSD   num    `json:"price_from_in_usd"`
	PriceToUSD     num    `json:"price_to_in_usd"`
	VolumeUSD      num    `json:"volume_in_usd"`
	Anomalous      bool   `json:"is_anomalous"`
}

type tradesReply struct {
	Data []struct {
		ID         string     `json:"id"`
		Attributes tradeAttrs `json:"attributes"`
	} `json:"data"`
	Meta struct {
		NextCursor string `json:"next_cursor"`
	} `json:"meta"`
	Links struct {
		Next string `json:"next"`
	} `json:"links"`
}

// TradesPage is one page of a trades/range call.
type TradesPage struct {
	Trades []Trade
	Next   string
	Hash   string
}

// TradesRange reads one page of a pool's trades between from and to.
func (c *Client) TradesRange(ctx context.Context, pool string, from, to time.Time, cursor string) (TradesPage, error) {
	if c.NoAnalyst() {
		return TradesPage{}, ErrNoAnalyst
	}
	if to.Sub(from) > MaxRange {
		return TradesPage{}, fmt.Errorf("range longer than 30 days")
	}
	q := url.Values{}
	q.Set(qFrom, strconv.FormatInt(from.Unix(), 10))
	q.Set(qTo, strconv.FormatInt(to.Unix(), 10))
	q.Set(qPerPage, strconv.Itoa(perPage))
	if cursor != "" {
		q.Set(qCursor, cursor)
	}
	var out tradesReply
	r, err := c.do(ctx, EpTradesRange, "/onchain/networks/"+Network+"/pools/"+url.PathEscape(pool)+"/trades/range", q, &out)
	if err != nil {
		if errors.Is(err, ErrNoAnalyst) {
			c.mu.Lock()
			c.noAnalyst = true
			c.mu.Unlock()
		}
		return TradesPage{}, err
	}
	pg := TradesPage{Next: out.Meta.NextCursor, Hash: r.Hash}
	for _, d := range out.Data {
		a := d.Attributes
		at, _ := time.Parse(time.RFC3339, a.BlockTimestamp)
		pg.Trades = append(pg.Trades, Trade{ID: d.ID, PoolAddress: pool, BlockNumber: a.BlockNumber, BlockTime: at.UTC(),
			TxHash: a.TxHash, TxFromAddress: a.TxFromAddress, Kind: a.Kind, FromToken: a.FromToken, ToToken: a.ToToken,
			FromAmount: float64(a.FromAmount), ToAmount: float64(a.ToAmount), PriceFromUSD: float64(a.PriceFromUSD),
			PriceToUSD: float64(a.PriceToUSD), VolumeUSD: float64(a.VolumeUSD), Anomalous: a.Anomalous,
			SnapshotHash: r.Hash, FetchedAt: r.FetchedAt})
	}
	return pg, nil
}

// MaxPages bounds the paging of one range.
const MaxPages = 200

// TradesWindow reads every trade of a pool between from and to, split into
// calls of at most 30 days and paged with the cursor.
func (c *Client) TradesWindow(ctx context.Context, pool string, from, to time.Time) ([]Trade, int, error) {
	var all []Trade
	pages := 0
	for start := from; start.Before(to); start = start.Add(MaxRange) {
		end := start.Add(MaxRange)
		if end.After(to) {
			end = to
		}
		cursor := ""
		for {
			pg, err := c.TradesRange(ctx, pool, start, end, cursor)
			if err != nil {
				return all, pages, err
			}
			pages++
			all = append(all, pg.Trades...)
			if pg.Next == "" || pages >= MaxPages {
				break
			}
			cursor = pg.Next
		}
	}
	return all, pages, nil
}

// Candle is one OHLCV bar.
type Candle struct {
	At                     time.Time
	Open, High, Low, Close float64
	Volume                 float64
}

// OHLCV is one candles reply.
type OHLCV struct {
	Candles   []Candle
	BaseMint  string
	QuoteMint string
	Hash      string
}

// Candles reads a pool's candles: timeframe "minute" or "second" (aggregate
// 1), up to limit bars ending before before, priced in currency "token" (the
// other side of the pool) or "usd", for the pool's base or quote token.
func (c *Client) Candles(ctx context.Context, pool, timeframe string, before time.Time, limit int, currency, token string) (OHLCV, error) {
	q := url.Values{}
	q.Set("aggregate", "1")
	q.Set("before_timestamp", strconv.FormatInt(before.Unix(), 10))
	q.Set("limit", strconv.Itoa(limit))
	q.Set("currency", currency)
	if token != "" {
		q.Set("token", token)
	}
	var out struct {
		Data struct {
			Attributes struct {
				List [][]json.Number `json:"ohlcv_list"`
			} `json:"attributes"`
		} `json:"data"`
		Meta struct {
			Base struct {
				Address string `json:"address"`
			} `json:"base"`
			Quote struct {
				Address string `json:"address"`
			} `json:"quote"`
		} `json:"meta"`
	}
	r, err := c.do(ctx, EpOHLCV, "/onchain/networks/"+Network+"/pools/"+url.PathEscape(pool)+"/ohlcv/"+timeframe, q, &out)
	if err != nil {
		return OHLCV{}, err
	}
	o := OHLCV{BaseMint: out.Meta.Base.Address, QuoteMint: out.Meta.Quote.Address, Hash: r.Hash}
	for _, row := range out.Data.Attributes.List {
		if len(row) < 6 {
			continue
		}
		f := func(i int) float64 { v, _ := row[i].Float64(); return v }
		ts, _ := row[0].Int64()
		o.Candles = append(o.Candles, Candle{At: time.Unix(ts, 0).UTC(), Open: f(1), High: f(2), Low: f(3), Close: f(4), Volume: f(5)})
	}
	return o, nil
}

// CoinPoint is one coin's dollar price at a moment.
type CoinPoint struct {
	At    time.Time
	Price float64
}

// CoinChart reads a coin's dollar prices from from to to: every hour when the
// range is 2 to 90 days, every day when it is longer. It reaches back years,
// where a pool's candles reach back about 180 days.
func (c *Client) CoinChart(ctx context.Context, id string, from, to time.Time) ([]CoinPoint, string, error) {
	q := url.Values{}
	q.Set("vs_currency", "usd")
	q.Set("from", strconv.FormatInt(from.Unix(), 10))
	q.Set("to", strconv.FormatInt(to.Unix(), 10))
	var out struct {
		Prices [][]json.Number `json:"prices"`
	}
	r, err := c.do(ctx, EpCoinChart, "/coins/"+url.PathEscape(id)+"/market_chart/range", q, &out)
	if err != nil {
		return nil, "", err
	}
	var ps []CoinPoint
	for _, row := range out.Prices {
		if len(row) < 2 {
			continue
		}
		ms, _ := row[0].Int64()
		v, _ := row[1].Float64()
		if v > 0 {
			ps = append(ps, CoinPoint{At: time.UnixMilli(ms).UTC(), Price: v})
		}
	}
	hash := ""
	if r != nil {
		hash = r.Hash
	}
	return ps, hash, nil
}

// Pool is one pool's facts.
type Pool struct {
	Address       string
	Name          string
	Dex           string
	BaseMint      string
	QuoteMint     string
	ReserveUSD    float64
	Volume24USD   float64
	CreatedAt     time.Time
	BasePriceUSD  float64
	QuotePriceUSD float64
	Hash          string
	FetchedAt     time.Time

	// The pool's last day, as CoinGecko sums it (Check a token reads these).
	VolumeH1USD float64
	// PriceChange is the base token's price change in percent over m5, h1,
	// h6 and h24.
	PriceChange map[string]float64
	Trades24    int // buys and sells in the last 24 hours
	Traders24   int // distinct traders in the last 24 hours
}

type poolData struct {
	ID         string `json:"id"`
	Attributes struct {
		Address       string `json:"address"`
		Name          string `json:"name"`
		ReserveUSD    num    `json:"reserve_in_usd"`
		CreatedAt     string `json:"pool_created_at"`
		BasePriceUSD  num    `json:"base_token_price_usd"`
		QuotePriceUSD num    `json:"quote_token_price_usd"`
		VolumeUSD     struct {
			H1  num `json:"h1"`
			H24 num `json:"h24"`
		} `json:"volume_usd"`
		PriceChange  map[string]num `json:"price_change_percentage"`
		Transactions struct {
			H24 struct {
				Buys          int `json:"buys"`
				Sells         int `json:"sells"`
				Buyers        int `json:"buyers"`
				Sellers       int `json:"sellers"`
				UniqueTraders int `json:"unique_traders"`
			} `json:"h24"`
		} `json:"transactions"`
	} `json:"attributes"`
	Relationships struct {
		BaseToken struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		} `json:"base_token"`
		QuoteToken struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		} `json:"quote_token"`
		Dex struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		} `json:"dex"`
	} `json:"relationships"`
}

func (p poolData) pool(hash string, at time.Time) Pool {
	a := p.Attributes
	created, _ := time.Parse(time.RFC3339, a.CreatedAt)
	var pc map[string]float64
	if len(a.PriceChange) > 0 {
		pc = map[string]float64{}
		for k, v := range a.PriceChange {
			pc[k] = float64(v)
		}
	}
	tx := a.Transactions.H24
	traders := tx.UniqueTraders
	if traders == 0 {
		traders = tx.Buyers + tx.Sellers // an upper bound when the reply has no distinct count
	}
	addr := a.Address
	if addr == "" {
		addr = stripPrefix(p.ID)
	}
	return Pool{Address: addr, Name: a.Name, Dex: p.Relationships.Dex.Data.ID,
		BaseMint: stripPrefix(p.Relationships.BaseToken.Data.ID), QuoteMint: stripPrefix(p.Relationships.QuoteToken.Data.ID),
		ReserveUSD: float64(a.ReserveUSD), Volume24USD: float64(a.VolumeUSD.H24), CreatedAt: created.UTC(),
		BasePriceUSD: float64(a.BasePriceUSD), QuotePriceUSD: float64(a.QuotePriceUSD), Hash: hash, FetchedAt: at,
		VolumeH1USD: float64(a.VolumeUSD.H1), PriceChange: pc, Trades24: tx.Buys + tx.Sells, Traders24: traders}
}

// TokenPools lists the pools that trade a token, in CoinGecko's order.
func (c *Client) TokenPools(ctx context.Context, mint string) ([]Pool, error) {
	q := url.Values{}
	q.Set("page", "1")
	var out struct {
		Data []poolData `json:"data"`
	}
	r, err := c.do(ctx, EpTokenPools, "/onchain/networks/"+Network+"/tokens/"+url.PathEscape(mint)+"/pools", q, &out)
	if err != nil {
		return nil, err
	}
	var ps []Pool
	for _, d := range out.Data {
		ps = append(ps, d.pool(r.Hash, r.FetchedAt))
	}
	return ps, nil
}

// PoolsMulti reads up to 30 pools at once.
func (c *Client) PoolsMulti(ctx context.Context, addrs []string) ([]Pool, error) {
	if len(addrs) == 0 {
		return nil, nil
	}
	if len(addrs) > 30 {
		addrs = addrs[:30]
	}
	var out struct {
		Data []poolData `json:"data"`
	}
	r, err := c.do(ctx, EpPoolsMulti, "/onchain/networks/"+Network+"/pools/multi/"+strings.Join(addrs, ","), nil, &out)
	if err != nil {
		return nil, err
	}
	var ps []Pool
	for _, d := range out.Data {
		ps = append(ps, d.pool(r.Hash, r.FetchedAt))
	}
	return ps, nil
}

// TokenPrices reads the USD price now of up to 30 tokens. A token with no
// price is absent from the map.
func (c *Client) TokenPrices(ctx context.Context, mints []string) (map[string]float64, error) {
	if len(mints) == 0 {
		return map[string]float64{}, nil
	}
	if len(mints) > 30 {
		mints = mints[:30]
	}
	var out struct {
		Data struct {
			Attributes struct {
				TokenPrices map[string]num `json:"token_prices"`
			} `json:"attributes"`
		} `json:"data"`
	}
	_, err := c.do(ctx, EpTokenPrice, "/onchain/simple/networks/"+Network+"/token_price/"+strings.Join(mints, ","), nil, &out)
	if err != nil {
		return nil, err
	}
	m := map[string]float64{}
	for k, v := range out.Data.Attributes.TokenPrices {
		if v > 0 {
			m[k] = float64(v)
		}
	}
	return m, nil
}

// TokenInfo is a token's name, symbol, logo and whether CoinGecko lists it
// as a coin (CoinID, "" when not).
type TokenInfo struct {
	Mint, Symbol, Name, ImageURL, CoinID string
}

// TokensInfo reads up to 30 tokens' names and logos.
func (c *Client) TokensInfo(ctx context.Context, mints []string) ([]TokenInfo, error) {
	if len(mints) == 0 {
		return nil, nil
	}
	if len(mints) > 30 {
		mints = mints[:30]
	}
	var out struct {
		Data []struct {
			Attributes struct {
				Address  string `json:"address"`
				Symbol   string `json:"symbol"`
				Name     string `json:"name"`
				ImageURL string `json:"image_url"`
				CoinID   string `json:"coingecko_coin_id"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if _, err := c.do(ctx, EpTokensMulti, "/onchain/networks/"+Network+"/tokens/multi/"+strings.Join(mints, ","), nil, &out); err != nil {
		return nil, err
	}
	var ts []TokenInfo
	for _, d := range out.Data {
		a := d.Attributes
		img := a.ImageURL
		if img == "missing.png" || !strings.HasPrefix(img, "https://") {
			img = ""
		}
		ts = append(ts, TokenInfo{Mint: a.Address, Symbol: a.Symbol, Name: a.Name, ImageURL: img, CoinID: a.CoinID})
	}
	return ts, nil
}

// Usage is the key's plan and monthly credits.
type Usage struct {
	Plan         string
	MonthlyLimit int64
	Used         int64
	Remaining    int64
	RatePerMin   int64
}

// KeyUsage reads /key.
func (c *Client) KeyUsage(ctx context.Context) (Usage, error) {
	var k clients.KeyUsage
	_, err := c.do(ctx, EpKey, "/key", nil, &k)
	if err != nil {
		return Usage{}, err
	}
	return Usage{Plan: k.Plan, MonthlyLimit: k.MonthlyCallCredit, Used: k.CurrentTotalMonthlyCalls,
		Remaining: k.CurrentRemainingMonthlyCalls, RatePerMin: k.RateLimitRequestPerMinute}, nil
}

// WalletTrade is one row of CoinGecko's wallet trades. Confirmed on a
// Solana trader wallet on 3 Dec 2026: same attributes as pool trades plus
// pool_address; from/to bound the window; meta.next_cursor pages.
type WalletTrade struct {
	TxHash string
	Kind   string // buy or sell, of the pool's base token
	Token  string // the token bought or sold
	Pool   string
	At     time.Time
}

// WalletTrades reads CoinGecko's own list of a wallet's trades between from
// and to, following the cursor for at most MaxPages pages.
func (c *Client) WalletTrades(ctx context.Context, wallet string, from, to time.Time) ([]WalletTrade, error) {
	var ts []WalletTrade
	cursor := ""
	for page := 0; page < MaxPages; page++ {
		q := url.Values{}
		q.Set(qFrom, strconv.FormatInt(from.Unix(), 10))
		q.Set(qTo, strconv.FormatInt(to.Unix(), 10))
		if cursor != "" {
			q.Set(qCursor, cursor)
		}
		var out struct {
			Data []struct {
				Attributes struct {
					tradeAttrs
					Pool string `json:"pool_address"`
				} `json:"attributes"`
			} `json:"data"`
			Meta struct {
				NextCursor string `json:"next_cursor"`
			} `json:"meta"`
		}
		if _, err := c.do(ctx, EpWalletTrade, "/onchain/networks/"+Network+"/wallets/"+url.PathEscape(wallet)+"/trades", q, &out); err != nil {
			return nil, err
		}
		for _, d := range out.Data {
			a := d.Attributes
			at, _ := time.Parse(time.RFC3339, a.BlockTimestamp)
			tok := a.ToToken
			if a.Kind == "sell" {
				tok = a.FromToken
			}
			ts = append(ts, WalletTrade{TxHash: a.TxHash, Kind: a.Kind, Token: tok, Pool: a.Pool, At: at.UTC()})
		}
		if out.Meta.NextCursor == "" {
			break
		}
		cursor = out.Meta.NextCursor
	}
	return ts, nil
}

// PnLToken is one token of CoinGecko's wallet P&L. Confirmed on
// Solana on 3 Dec 2026: GET /onchain/wallets/{address}/pnl?networks=solana
// covers the wallet's whole history (no period), 100 tokens a page (page=N),
// largest realised P&L first.
type PnLToken struct {
	Mint        string
	Symbol      string
	RealisedUSD float64
	Buys, Sells int
}

// PnLPage is one page of a wallet's P&L by token.
type PnLPage struct {
	Tokens []PnLToken
	Total  int // tokens over every page
}

// WalletPnL reads one page (from 1) of a wallet's P&L by token on Solana.
func (c *Client) WalletPnL(ctx context.Context, wallet string, page int) (PnLPage, error) {
	q := url.Values{}
	q.Set("networks", Network)
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	var out struct {
		Data struct {
			Attributes struct {
				TotalTokens int `json:"total_tokens"`
				TokenStats  []struct {
					Network     string `json:"network"`
					Address     string `json:"address"`
					Symbol      string `json:"symbol"`
					RealisedUSD num    `json:"realized_pnl_usd"`
					Buys        int    `json:"total_buy_count"`
					Sells       int    `json:"total_sell_count"`
				} `json:"token_stats"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if _, err := c.do(ctx, EpWalletPnL, "/onchain/wallets/"+url.PathEscape(wallet)+"/pnl", q, &out); err != nil {
		return PnLPage{}, err
	}
	p := PnLPage{Total: out.Data.Attributes.TotalTokens}
	for _, t := range out.Data.Attributes.TokenStats {
		if t.Network != "" && t.Network != Network {
			continue
		}
		p.Tokens = append(p.Tokens, PnLToken{Mint: t.Address, Symbol: t.Symbol, RealisedUSD: float64(t.RealisedUSD), Buys: t.Buys, Sells: t.Sells})
	}
	return p, nil
}
