package chain

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// A node that takes batches of at most 4, and answers one item in a batch
// "too many requests" once: every transaction comes back, in order, and the
// batch shrinks to what the node takes.
func TestTransactionsInBatches(t *testing.T) {
	var refused, busyOnce, calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		b, _ := io.ReadAll(r.Body)
		var reqs []struct {
			ID     int64 `json:"id"`
			Params []any `json:"params"`
		}
		if err := json.Unmarshal(b, &reqs); err != nil {
			t.Errorf("not a batch: %s", b)
			return
		}
		if len(reqs) > 4 {
			refused.Add(1)
			w.WriteHeader(429)
			return
		}
		out := make([]map[string]any, len(reqs))
		for i, q := range reqs {
			sig := q.Params[0].(string)
			if sig == "s5" && busyOnce.CompareAndSwap(0, 1) {
				out[i] = map[string]any{"jsonrpc": "2.0", "id": q.ID, "error": map[string]any{"code": -32429, "message": "slow down"}}
				continue
			}
			if sig == "gone" {
				out[i] = map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": nil}
				continue
			}
			out[i] = map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": map[string]string{"sig": sig}}
		}
		// answered out of order, as a node may
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()

	r := NewLiveURL(func() string { return srv.URL }, 0, 16)
	sigs := []string{"s0", "s1", "s2", "s3", "s4", "s5", "s6", "gone", "s8", "s9"}
	raws, errs := r.Transactions(context.Background(), sigs)
	for i, s := range sigs {
		if errs[i] != nil {
			t.Fatalf("%s: %v", s, errs[i])
		}
		if s == "gone" {
			if raws[i] != nil {
				t.Fatalf("a missing transaction came back as %s", raws[i])
			}
			continue
		}
		var got struct{ Sig string }
		if err := json.Unmarshal(raws[i], &got); err != nil || got.Sig != s {
			t.Fatalf("%d: %s for %s", i, raws[i], s)
		}
	}
	if refused.Load() == 0 || busyOnce.Load() != 1 {
		t.Fatalf("refused %d, busy %d", refused.Load(), busyOnce.Load())
	}
	// 16, 8 refused; then batches of 4 or fewer
	if n := calls.Load(); n > 8 {
		t.Fatalf("%d requests for 10 transactions", n)
	}
}

// With a batch of 1 each transaction is its own call.
func TestTransactionsOneByOne(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var q struct {
			ID int64 `json:"id"`
		}
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &q); err != nil {
			t.Errorf("a batch with a batch of 1: %s", b)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": map[string]string{"ok": "1"}})
	}))
	defer srv.Close()
	r := NewLiveURL(func() string { return srv.URL }, 0, 1)
	_, errs := r.Transactions(context.Background(), []string{"a", "b", "c"})
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 3 {
		t.Fatalf("%d calls", calls.Load())
	}
}
