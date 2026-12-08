package jupiter

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Price calls go one a second, and a refusal for asking too often is
// asked again after a short wait instead of failing the holding.
func TestPriceIsPacedAndRetriedAfterARefusal(t *testing.T) {
	PriceGap, PriceBackoff = 50*time.Millisecond, 20*time.Millisecond
	defer func() { PriceGap, PriceBackoff = time.Second, 2*time.Second }()
	var calls []time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, time.Now())
		if len(calls) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"M1":{"usdPrice":0.002}}`))
	}))
	defer srv.Close()
	c := New()
	c.PriceBase = srv.URL
	p, err := c.Price(context.Background(), "M1")
	if err != nil || p != 0.002 {
		t.Fatalf("got %v, %v after a refusal", p, err)
	}
	if _, err := c.Price(context.Background(), "M1"); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 3 {
		t.Fatalf("%d calls, want 3", len(calls))
	}
	for i := 1; i < len(calls); i++ {
		if gap := calls[i].Sub(calls[i-1]); gap < 45*time.Millisecond {
			t.Fatalf("calls %d and %d only %v apart", i-1, i, gap)
		}
	}
}
