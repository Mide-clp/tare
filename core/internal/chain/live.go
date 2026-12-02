package chain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/wallet"
)

// NewLiveURL reads from the node whose URL url returns, asked before every
// call so a changed URL file is picked up. The URL can carry a key: it is
// never put in an error or a log, only its host is named. Calls are spaced
// at least every apart (the public node allows few a second).
func NewLiveURL(url func() string, every time.Duration) *Reader {
	hc := &http.Client{Timeout: 30 * time.Second}
	var mu sync.Mutex
	var last time.Time
	var id int64
	return &Reader{rpc: wallet.NewCallerClient(func(ctx context.Context, method string, params any, out any) error {
		u := url()
		if u == "" {
			return errors.New("no Solana node is configured")
		}
		mu.Lock()
		if wait := every - time.Since(last); wait > 0 {
			mu.Unlock()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
			}
			mu.Lock()
		}
		last = time.Now()
		id++
		myID := id
		mu.Unlock()
		body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": myID, "method": method, "params": params})
		if err != nil {
			return err
		}
		host := clients.HostOnly(u)
		var lastErr error
		for attempt := 0; attempt < 3; attempt++ {
			if attempt > 0 {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(time.Duration(attempt) * 2 * time.Second):
				}
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
			if err != nil {
				return fmt.Errorf("solana node %s: bad request", host)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("User-Agent", clients.UserAgent)
			res, err := hc.Do(req)
			if err != nil {
				lastErr = fmt.Errorf("solana node %s did not answer", host)
				continue
			}
			b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<20))
			res.Body.Close()
			if res.StatusCode == 429 || res.StatusCode >= 500 {
				lastErr = fmt.Errorf("solana node %s: status %d", host, res.StatusCode)
				continue
			}
			if res.StatusCode != 200 {
				return fmt.Errorf("solana node %s: status %d", host, res.StatusCode)
			}
			var env struct {
				Result json.RawMessage `json:"result"`
				Error  *struct {
					Code    int    `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}
			if err := json.Unmarshal(b, &env); err != nil {
				return fmt.Errorf("solana node %s: unreadable reply", host)
			}
			if env.Error != nil {
				return fmt.Errorf("solana node: %s (%d)", env.Error.Message, env.Error.Code)
			}
			if out == nil {
				return nil
			}
			return json.Unmarshal(env.Result, out)
		}
		return lastErr
	})}
}
