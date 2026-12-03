package pipeline

import (
	"html"
	"strings"
	"unicode"
)

// CleanSymbol makes a token symbol or name from CoinGecko plain text: HTML
// entities ("Donbei&amp;Otsuyu") are unescaped, control characters dropped
// and spaces trimmed. A symbol made only of blank-looking characters (spaces,
// the Hangul filler U+3164, zero-width marks) comes back empty, so the
// screens fall back to the short mint.
func CleanSymbol(s string) string {
	s = html.UnescapeString(s)
	var b strings.Builder
	visible := false
	for _, r := range s {
		if unicode.IsControl(r) {
			continue
		}
		if !blankRune(r) {
			visible = true
		}
		b.WriteRune(r)
	}
	if !visible {
		return ""
	}
	return strings.TrimFunc(b.String(), blankRune)
}

// CleanSymbolPtr is CleanSymbol for a nullable column: blank becomes nil.
func CleanSymbolPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := CleanSymbol(*p)
	if v == "" {
		return nil
	}
	return &v
}

// blankRune is a character that prints as nothing.
func blankRune(r rune) bool {
	switch r {
	case 0x115F, 0x1160, 0x3164, 0xFFA0, // Hangul fillers
		0x2800, // Braille blank
		0x180E, 0x200B, 0x200C, 0x200D, 0x2060, 0xFEFF, 0x034F, 0x061C, 0x200E, 0x200F:
		return true
	}
	return unicode.IsSpace(r) || unicode.Is(unicode.Cf, r)
}
