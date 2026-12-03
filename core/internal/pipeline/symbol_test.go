package pipeline

import "testing"

func TestCleanSymbol(t *testing.T) {
	for in, want := range map[string]string{
		"Donbei&amp;Otsuyu":  "Donbei&Otsuyu",
		"&lt;3 &#39;gm&#39;": "<3 'gm'",
		"  MOSS ":            "MOSS",
		"\u3164":             "",
		"\u3164 \u3164":      "",
		" \t ":               "",
		"\u200b":             "",
		"\u3164WIF":          "WIF",
		"":                   "",
	} {
		if got := CleanSymbol(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	blank := "\u3164"
	if CleanSymbolPtr(&blank) != nil || CleanSymbolPtr(nil) != nil {
		t.Error("a blank symbol is not nil")
	}
}
