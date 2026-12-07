package cg

import (
	"context"
	"net/url"
	"strings"
)

// Mark is a token's price now and the money in its pools behind that price.
type Mark struct {
	USD        float64
	ReserveUSD float64
}

// TokenMarks reads up to 30 tokens' prices now with the total money held in
// their pools (CoinGecko's on-chain price, with include_total_reserve_in_usd).
// A token CoinGecko has no price for is missing from the map.
func (c *Client) TokenMarks(ctx context.Context, mints []string) (map[string]Mark, error) {
	if len(mints) == 0 {
		return map[string]Mark{}, nil
	}
	if len(mints) > 30 {
		mints = mints[:30]
	}
	var out struct {
		Data struct {
			Attributes struct {
				TokenPrices map[string]num `json:"token_prices"`
				Reserves    map[string]num `json:"total_reserve_in_usd"`
			} `json:"attributes"`
		} `json:"data"`
	}
	q := url.Values{"include_total_reserve_in_usd": {"true"}}
	if _, err := c.do(ctx, EpTokenPrice, "/onchain/simple/networks/"+Network+"/token_price/"+strings.Join(mints, ","), q, &out); err != nil {
		return nil, err
	}
	m := map[string]Mark{}
	for k, v := range out.Data.Attributes.TokenPrices {
		if v > 0 {
			m[k] = Mark{USD: float64(v), ReserveUSD: float64(out.Data.Attributes.Reserves[k])}
		}
	}
	return m, nil
}
