package accounts

import (
	"testing"
	"time"
)

func TestSignInMessageNamesItsSite(t *testing.T) {
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	m := Message("https://tare.example", "Addr111", "n1", now, now.Add(5*time.Minute))
	if !ForOrigin(m, "https://tare.example") {
		t.Fatalf("own site refused:\n%s", m)
	}
	for _, o := range []string{"https://evil.example", "http://tare.example", "https://tare.example.evil", ""} {
		if ForOrigin(m, o) {
			t.Fatalf("accepted for %q", o)
		}
	}
	// a message naming the site only on its URI line is refused too
	if ForOrigin("Tare sign-in\nURI: https://tare.example", "https://tare.example") {
		t.Fatal("old message accepted")
	}
}
