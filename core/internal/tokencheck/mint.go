package tokencheck

import (
	"encoding/binary"
	"errors"
	"strings"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// Token-2022 extension types (spl-token-2022 ExtensionType) the checks read.
const (
	extTransferFeeConfig   = 1
	extDefaultAccountState = 6
	extNonTransferable     = 9
	extPermanentDelegate   = 12
	extTransferHook        = 14
	extTokenMetadata       = 19
	extPausable            = 26
)

// Mint is what the token's own account on Solana says.
type Mint struct {
	Token2022       bool
	MintAuthority   bool // someone can still create more
	FreezeAuthority bool // someone can freeze holders' tokens
	Supply          uint64
	Decimals        int
	Ext             map[uint16][]byte // Token-2022 extensions by type
	Symbol, Name    string            // from the token metadata extension, when it has one
}

var errNotMint = errors.New("not a mint account")

func coptionSet(b []byte) bool {
	return binary.LittleEndian.Uint32(b[:4]) == 1 && !isZero(b[4:36])
}

func isZero(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}

// parseMint reads a mint account's data. SPL Token mints are 82 bytes;
// Token-2022 pads the base to 165, writes the account type (1, a mint) at
// 165 and the extensions as type, length, value from 166.
func parseMint(data []byte, owner string) (*Mint, error) {
	if len(data) < 82 {
		return nil, errNotMint
	}
	m := &Mint{Token2022: owner == wallet.Token2022Program.String(), Ext: map[uint16][]byte{}}
	m.MintAuthority = coptionSet(data[0:36])
	m.Supply = binary.LittleEndian.Uint64(data[36:44])
	m.Decimals = int(data[44])
	m.FreezeAuthority = coptionSet(data[46:82])
	if len(data) == 82 {
		return m, nil
	}
	if !m.Token2022 || len(data) <= 165 || data[165] != 1 {
		return nil, errNotMint
	}
	for at := 166; at+4 <= len(data); {
		typ := binary.LittleEndian.Uint16(data[at:])
		n := int(binary.LittleEndian.Uint16(data[at+2:]))
		if typ == 0 {
			break
		}
		at += 4
		if at+n > len(data) {
			return nil, errNotMint
		}
		m.Ext[typ] = data[at : at+n]
		at += n
	}
	if md, ok := m.Ext[extTokenMetadata]; ok {
		m.Name, m.Symbol = metadataNames(md)
	}
	return m, nil
}

// metadataNames reads the name and symbol of the token metadata extension:
// update authority (32), mint (32), then name, symbol and uri as u32
// length and bytes.
func metadataNames(b []byte) (name, symbol string) {
	at := 64
	str := func() string {
		if at+4 > len(b) {
			return ""
		}
		n := int(binary.LittleEndian.Uint32(b[at:]))
		at += 4
		if n < 0 || at+n > len(b) || n > 200 {
			at = len(b)
			return ""
		}
		s := string(b[at : at+n])
		at += n
		return strings.TrimSpace(strings.ToValidUTF8(s, ""))
	}
	name = str()
	symbol = str()
	return name, symbol
}

// transferFeeBps is the larger of the two fees a transfer fee config
// holds (the one in force and the one scheduled next): authority (32),
// withdraw authority (32), withheld (8), then two of epoch (8), maximum
// fee (8), basis points (2).
func transferFeeBps(b []byte) int {
	if len(b) < 108 {
		return 0
	}
	older := int(binary.LittleEndian.Uint16(b[88:90]))
	newer := int(binary.LittleEndian.Uint16(b[106:108]))
	return max(older, newer)
}
