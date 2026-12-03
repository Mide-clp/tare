package chain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/wallet"
)

// pacer spaces calls at least gap apart. The gap doubles on each 429 (up
// to MaxGap) and drifts back to the base after successes, so a free node
// plan that answers 429 quickly is slowed down to what it accepts.
type pacer struct {
	mu        sync.Mutex
	base, gap time.Duration
	next      time.Time
}

// MaxGap is the slowest pace the reader backs off to.
const MaxGap = 5 * time.Second

func (p *pacer) wait(ctx context.Context) error {
	p.mu.Lock()
	now := time.Now()
	at := p.next
	if at.Before(now) {
		at = now
	}
	p.next = at.Add(p.gap)
	p.mu.Unlock()
	if d := time.Until(at); d > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
		}
	}
	return nil
}

func (p *pacer) slower() {
	p.mu.Lock()
	p.gap *= 2
	if p.gap < 100*time.Millisecond {
		p.gap = 100 * time.Millisecond
	}
	if p.gap > MaxGap {
		p.gap = MaxGap
	}
	p.mu.Unlock()
}

func (p *pacer) faster() {
	p.mu.Lock()
	p.gap = p.gap * 19 / 20
	if p.gap < p.base {
		p.gap = p.base
	}
	p.mu.Unlock()
}

// NewLiveURL reads from the node whose URL url returns, asked before every
// call so a changed URL file is picked up. The URL can carry a key: it is
// never put in an error or a log, only its host is named. Calls start at
// least every apart, slower while the node answers 429.
func NewLiveURL(url func() string, every time.Duration) *Reader {
	hc := &http.Client{Timeout: 30 * time.Second}
	pace := &pacer{base: every, gap: every}
	var mu sync.Mutex
	var id int64
	return &Reader{rpc: wallet.NewCallerClient(func(ctx context.Context, method string, params any, out any) error {
		u := url()
		if u == "" {
			return errors.New("no Solana node is configured")
		}
		mu.Lock()
		id++
		myID := id
		mu.Unlock()
		body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": myID, "method": method, "params": params})
		if err != nil {
			return err
		}
		host := clients.HostOnly(u)
		var lastErr error
		for attempt := 0; attempt < 8; attempt++ {
			if err := pace.wait(ctx); err != nil {
				return err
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
				pace.slower()
				continue
			}
			b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<20))
			res.Body.Close()
			if res.StatusCode == 429 || res.StatusCode >= 500 {
				lastErr = fmt.Errorf("solana node %s: status %d", host, res.StatusCode)
				pace.slower()
				if ra, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && ra > 0 && ra <= 30 {
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(time.Duration(ra) * time.Second):
					}
				}
				continue
			}
			if res.StatusCode != 200 {
				return fmt.Errorf("solana node %s: status %d", host, res.StatusCode)
			}
			pace.faster()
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
				if env.Error.Code == 429 || env.Error.Code == -32429 {
					lastErr = fmt.Errorf("solana node %s: too many requests", host)
					pace.slower()
					continue
				}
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
