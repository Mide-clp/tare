package accounts

import (
	"net/http/httptest"
	"testing"
)

func TestClientIPTakesTheEntryTheProxyAdded(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "172.18.0.5:41000"
	r.Header.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.9")
	if got := (&Service{TrustProxy: true}).clientIP(r); got != "203.0.113.9" {
		t.Fatalf("behind the proxy: got %q, want the last entry", got)
	}
	if got := (&Service{}).clientIP(r); got != "172.18.0.5" {
		t.Fatalf("no proxy trusted: got %q, want the socket address", got)
	}
}
