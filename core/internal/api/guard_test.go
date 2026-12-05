package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The hosted read-only copy refuses every change but keeps Plan a trade's
// estimate, a POST that only reads.
func TestPublicModeKeepsTheEstimate(t *testing.T) {
	s := &Server{Info: Info{PublicMode: true}}
	h := s.guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, c := range []struct {
		path string
		want int
	}{
		{"/api/plan/estimate", http.StatusOK},
		{"/api/wallets", http.StatusForbidden},
		{"/api/auth/nonce", http.StatusForbidden},
		{"/api/wallets/1/share", http.StatusForbidden},
	} {
		r := httptest.NewRequest(http.MethodPost, c.path, strings.NewReader(`{}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("POST %s: %d, want %d", c.path, w.Code, c.want)
		}
	}
	// still from this app's own page only
	r := httptest.NewRequest(http.MethodPost, "/api/plan/estimate", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://elsewhere.example")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("estimate from another site: %d, want 403", w.Code)
	}
}
