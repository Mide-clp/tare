// Package secret reads a key from the environment or from a one-value file
// named by NAME_FILE. The file is read again before each use (a key pasted
// in later is picked up), surrounding whitespace is trimmed, and an empty
// file counts as absent. A value is never logged.
package secret

import (
	"os"
	"strings"
)

// Source is one key: the plain variable, then the file variable.
type Source struct {
	Env string // e.g. COINGECKO_API_KEY; NAME_FILE is the file form
}

// Get returns the key now, or "" when there is none.
func (s Source) Get() string {
	if v := strings.TrimSpace(os.Getenv(s.Env)); v != "" {
		return v
	}
	if f := strings.TrimSpace(os.Getenv(s.Env + "_FILE")); f != "" {
		b, err := os.ReadFile(f)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	return ""
}

// Present is true when Get would return a key.
func (s Source) Present() bool { return s.Get() != "" }

// Static is a fixed key (tests).
func Static(v string) func() string { return func() string { return v } }
