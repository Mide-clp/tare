package chain

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"strconv"
	"sync"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/tare/internal/solana/decode"
)

// A recording is published, so the replies Check a token reads are saved
// with every third-party address replaced by a made-up one: the largest
// token accounts of a mint, the wallets that own them, and any authority a
// mint names. A made-up owner keeps whether the real one was a wallet or a
// program (on or off the Ed25519 curve), so the replay classifies holders
// as the live read did. The replay then asks for the made-up token accounts
// by name, so the reply to that read is saved under the made-up keys.

// recordScrub keeps the real to made-up mapping of one recording.
type recordScrub struct {
	mu   sync.Mutex
	fake map[string]string // real token account to made-up, base58
}

func fakeBytes(real []byte, keepCurve bool) []byte {
	var want bool
	if keepCurve && len(real) == 32 {
		want = wallet.OnCurve([32]byte(real))
	}
	for i := 0; ; i++ {
		sum := sha256.Sum256(append([]byte("tare-record:"+strconv.Itoa(i)+":"), real...))
		if !keepCurve || wallet.OnCurve(sum) == want {
			return sum[:]
		}
	}
}

func isZero(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}

// scrubKey replaces 32 bytes at b[at:] in place, unless they are zero (no
// authority) or equal to keep.
func scrubKey(b []byte, at int, keepCurve bool, keep []byte) {
	if at < 0 || at+32 > len(b) {
		return
	}
	k := b[at : at+32]
	if isZero(k) || (keep != nil && string(k) == string(keep)) {
		return
	}
	copy(k, fakeBytes(append([]byte{}, k...), keepCurve))
}

// coption replaces a COption<Pubkey> (4 byte tag then the key) at b[at:].
func coption(b []byte, at int, keepCurve bool) {
	if at+36 <= len(b) && binary.LittleEndian.Uint32(b[at:]) == 1 {
		scrubKey(b, at+4, keepCurve, nil)
	}
}

// extensionAuthorities are the offsets of the addresses each Token-2022
// mint extension names (programs and the mint itself are kept).
var extensionAuthorities = map[uint16][]int{
	1: {0, 32}, 3: {0}, 4: {0}, 10: {0}, 12: {0}, 14: {0}, 16: {0}, 18: {0}, 19: {0}, 20: {0}, 21: {0}, 22: {0}, 25: {0}, 26: {0},
}

// scrubAccountData scrubs one token-program account in place: a mint (its
// authorities) or a token account (its owner, delegate, close authority).
func scrubAccountData(b []byte, mint []byte) {
	switch {
	case len(b) == 82 || (len(b) > 165 && b[165] == 1): // a mint
		coption(b, 0, false)
		coption(b, 46, false)
		for at := 166; at+4 <= len(b); {
			typ := binary.LittleEndian.Uint16(b[at:])
			n := int(binary.LittleEndian.Uint16(b[at+2:]))
			if typ == 0 {
				break
			}
			at += 4
			if at+n > len(b) {
				break
			}
			for _, off := range extensionAuthorities[typ] {
				if off+32 <= n {
					scrubKey(b, at+off, false, mint)
				}
			}
			at += n
		}
	case len(b) == 165 || (len(b) > 165 && b[165] == 2): // a token account
		scrubKey(b, 32, true, nil)
		coption(b, 72, false)
		coption(b, 129, false)
	}
}

// recordForm is the name and body a live reply is saved under.
func (s *recordScrub) recordForm(method string, params any, raw json.RawMessage) (any, json.RawMessage) {
	switch method {
	case "getTokenLargestAccounts":
		var v map[string]any
		if json.Unmarshal(raw, &v) != nil {
			return params, raw
		}
		list, _ := v["value"].([]any)
		s.mu.Lock()
		if s.fake == nil {
			s.fake = map[string]string{}
		}
		for _, x := range list {
			m, _ := x.(map[string]any)
			if a, ok := m["address"].(string); ok {
				if _, seen := s.fake[a]; !seen {
					s.fake[a] = decode.Base58(fakeBytes([]byte(a), false))
				}
				m["address"] = s.fake[a]
			}
		}
		s.mu.Unlock()
		b, err := json.Marshal(v)
		if err != nil {
			return params, raw
		}
		return params, b
	case "getMultipleAccounts":
		ps, ok := params.([]any)
		if !ok || len(ps) == 0 {
			return params, raw
		}
		keys, _ := ps[0].([]string)
		named := make([]string, len(keys))
		s.mu.Lock()
		for i, k := range keys {
			named[i] = k
			if f, ok := s.fake[k]; ok {
				named[i] = f
			}
		}
		s.mu.Unlock()
		out := append([]any{named}, ps[1:]...)
		var v struct {
			Context json.RawMessage   `json:"context"`
			Value   []json.RawMessage `json:"value"`
		}
		if json.Unmarshal(raw, &v) != nil {
			return out, raw
		}
		for i, one := range v.Value {
			var acc map[string]any
			if json.Unmarshal(one, &acc) != nil || acc == nil {
				continue
			}
			owner, _ := acc["owner"].(string)
			if owner != wallet.TokenProgram.String() && owner != wallet.Token2022Program.String() {
				continue
			}
			data, _ := acc["data"].([]any)
			if len(data) == 0 {
				continue
			}
			enc, _ := data[0].(string)
			b, err := base64.StdEncoding.DecodeString(enc)
			if err != nil {
				continue
			}
			var mint []byte
			if i < len(keys) {
				mint, _ = decode.FromBase58(keys[i])
			}
			scrubAccountData(b, mint)
			data[0] = base64.StdEncoding.EncodeToString(b)
			if nb, err := json.Marshal(acc); err == nil {
				v.Value[i] = nb
			}
		}
		b, err := json.Marshal(v)
		if err != nil {
			return out, raw
		}
		return out, b
	}
	return params, raw
}
