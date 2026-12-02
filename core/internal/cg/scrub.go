package cg

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// Scrub replaces every third-party wallet address in a CoinGecko body
// (the tx_from_address of a trade) with a hash, so a recording can be
// published. Bodies that are not JSON are returned as they are.
func Scrub(body []byte) []byte {
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return body
	}
	v = scrub(v)
	b, err := json.Marshal(v)
	if err != nil {
		return body
	}
	return b
}

func scrub(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if k == "tx_from_address" {
				if s, ok := val.(string); ok && s != "" {
					sum := sha256.Sum256([]byte("tare-record:" + s))
					x[k] = "hashed-" + hex.EncodeToString(sum[:])[:16]
					continue
				}
			}
			x[k] = scrub(val)
		}
		return x
	case []any:
		for i := range x {
			x[i] = scrub(x[i])
		}
		return x
	}
	return v
}
