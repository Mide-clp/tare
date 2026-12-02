package decode

import (
	"crypto/sha256"
	"encoding/hex"
)

// Program names the two pump.fun programs the desk decodes (M2 brief 3.2:
// the curve and PumpSwap only).
type Program string

const (
	Curve    Program = "curve"
	PumpSwap Program = "pumpswap"
)

// Program ids (M2 brief, conventions).
const (
	CurveProgramID    = "6EF8rrecthR5Dkzon8Nwu78hRvfCKubJ14M5uBEwF6P"
	PumpSwapProgramID = "pAMMBay6oceH9fJKBRHGP5D4bD4sWpmSwMn52FMfXEA"
)

// SOL as a quote mint: the default pubkey (an older event or curve with no
// quote mint) or wrapped SOL (M2 brief 7.5 rule 4).
const (
	DefaultPubkey = "11111111111111111111111111111111"
	WSOLMint      = "So11111111111111111111111111111111111111112"
)

// IsSOLQuote reports whether a quote mint read from an event or an
// instruction means SOL. The empty string is a field the layout did not have.
func IsSOLQuote(mint string) bool {
	return mint == "" || mint == DefaultPubkey || mint == WSOLMint
}

// anchorEventTag is the first 8 bytes of every Anchor self CPI event
// instruction: Anchor's EVENT_IX_TAG, the u64 0x1d9acb512ea545e4 (the first
// 8 bytes of sha256("anchor:event")), written little endian as the bytes
// e4 45 a5 2e 51 cb 9a 1d (M2 brief 7.2).
var anchorEventTag = mustHex("e445a52e51cb9a1d")

// Instruction is one IDL instruction: its name, discriminator, the account
// count the IDL lists, and the positions of the accounts the decoder reads.
type Instruction struct {
	Name     string
	Disc     string
	Accounts int
	Roles    map[string]int
}

func programOf(id string) (Program, bool) {
	switch id {
	case CurveProgramID:
		return Curve, true
	case PumpSwapProgramID:
		return PumpSwap, true
	}
	return "", false
}

type discKey [8]byte

var (
	instructionsByDisc = map[Program]map[discKey]*Instruction{}
	eventNamesByDisc   = map[Program]map[discKey]string{}
)

func init() {
	for p, list := range map[Program][]Instruction{Curve: curveInstructions, PumpSwap: ammInstructions} {
		m := map[discKey]*Instruction{}
		for i := range list {
			var k discKey
			copy(k[:], mustHex(list[i].Disc))
			m[k] = &list[i]
		}
		instructionsByDisc[p] = m
	}
	for p, names := range map[Program][]string{Curve: curveEventNames, PumpSwap: ammEventNames} {
		m := map[discKey]string{}
		for _, n := range names {
			m[EventDiscriminator(n)] = n
		}
		eventNamesByDisc[p] = m
	}
}

// InstructionDiscriminator is Anchor's sha256("global:<name>")[0:8].
func InstructionDiscriminator(name string) discKey {
	return firstEight("global:" + name)
}

// EventDiscriminator is Anchor's sha256("event:<Name>")[0:8].
func EventDiscriminator(name string) discKey {
	return firstEight("event:" + name)
}

func firstEight(s string) discKey {
	h := sha256.Sum256([]byte(s))
	var k discKey
	copy(k[:], h[:8])
	return k
}

func mustHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}
