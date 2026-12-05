package main

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/mide-clp/longtail-platform/go/loops"
)

// missingKeys names the keys Tare needs and does not have yet: a CoinGecko
// API key for prices. A Solana RPC URL is recommended, not needed: without
// one Tare reads from the public node, slowly.
func missingKeys() []string {
	var need []string
	if !cgKey.Present() {
		need = append(need, "COINGECKO_API_KEY")
	}
	return need
}

// keysPresent says which keys are set, yes or no.
func keysPresent() map[string]bool {
	return map[string]bool{"coingecko": cgKey.Present(), "solana_rpc": rpcURL.Present()}
}

// serveSetup serves the web with one answer from the API: the keys still
// needed. The app restarts on its own when they arrive.
func serveSetup(ctx context.Context, cfg config, need []string) error {
	loops.Go(ctx, "key-watch", func(ctx context.Context) { keyWatch(ctx, false) })
	js := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok\n")) })
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		js(w, http.StatusOK, map[string]any{"setup": true, "needs": missingKeys(),
			"keys": keysPresent()})
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		js(w, http.StatusServiceUnavailable, map[string]any{"error": "Tare is not set up yet."})
	})
	if st := static(cfg.WebDir); st != nil {
		mux.Handle("/", st)
	}
	return listen(ctx, cfg.Addr, mux)
}
