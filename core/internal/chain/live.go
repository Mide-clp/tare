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

// pacer spaces calls at least gap apart. The gap grows by half on each 429
// (up to MaxGap) and comes back to the base after successes, so a node plan
// that answers 429 is slowed down to what it accepts, and no further.
type pacer struct {
	mu        sync.Mutex
	base, gap time.Duration
	next      time.Time
}

// MaxGap is the slowest pace the reader backs off to.
const MaxGap = 5 * time.Second

func (p *pacer) slower() {
	p.mu.Lock()
	p.gap = p.gap * 3 / 2
	if p.gap < 100*time.Millisecond {
		p.gap = 100 * time.Millisecond
	}
	if p.gap > MaxGap {
		p.gap = MaxGap
	}
	p.mu.Unlock()
}

// faster takes back a quarter of the gap over the base after each call the
// node took, so a few refusals slow the reader for seconds, not minutes.
func (p *pacer) faster() {
	p.mu.Lock()
	p.gap -= (p.gap - p.base) / 4
	if p.gap < p.base {
		p.gap = p.base
	}
	p.mu.Unlock()
}

// waitN reserves n calls' worth of the pace (a batch of n counts n).
func (p *pacer) waitN(ctx context.Context, n int) error {
	p.mu.Lock()
	now := time.Now()
	at := p.next
	if at.Before(now) {
		at = now
	}
	p.next = at.Add(time.Duration(n) * p.gap)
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

// errBusy is a node's "too many requests", tried again more slowly.
var errBusy = errors.New("too many requests")

// live is the node client: single calls and batches, paced, with retries.
type live struct {
	url  func() string
	hc   *http.Client
	pace *pacer

	mu       sync.Mutex
	id       int64
	size     int // the batch size the node takes now
	maxBatch int
	refused  int // the last size the node refused (0: none lately)
	good     int // batches taken since
}

// NewLiveURL reads from the node whose URL url returns, asked before every
// call so a changed URL file is picked up. The URL can carry a key: it is
// never put in an error or a log, only its host is named. Calls start at
// least every apart, slower while the node answers 429; a batch of n counts
// as n calls. Transactions are fetched up to batch a request (1: one by
// one); the batch shrinks while the node refuses it and grows back after.
func NewLiveURL(url func() string, every time.Duration, batch int) *Reader {
	l := &live{url: url, hc: &http.Client{Timeout: 60 * time.Second}, pace: &pacer{base: every, gap: every}, size: batch, maxBatch: batch}
	r := &Reader{rpc: wallet.NewCallerClient(l.call)}
	if batch > 1 {
		r.batch = l
	}
	return r
}

func (l *live) ids(n int) int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	first := l.id + 1
	l.id += int64(n)
	return first
}

type envelope struct {
	ID     int64           `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (e *envelope) err() error {
	if e.Error == nil {
		return nil
	}
	if e.Error.Code == 429 || e.Error.Code == -32429 {
		return errBusy
	}
	return fmt.Errorf("solana node: %s (%d)", e.Error.Message, e.Error.Code)
}

// post sends one request body and returns the reply, retrying (more slowly)
// while the node is busy or does not answer.
func (l *live) post(ctx context.Context, body []byte, n int) ([]byte, error) {
	u := l.url()
	if u == "" {
		return nil, errors.New("no Solana node is configured")
	}
	host := clients.HostOnly(u)
	var lastErr error
	for attempt := 0; attempt < 8; attempt++ {
		if err := l.pace.waitN(ctx, n); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("solana node %s: bad request", host)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", clients.UserAgent)
		res, err := l.hc.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = fmt.Errorf("solana node %s did not answer", host)
			l.pace.slower()
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(res.Body, 256<<20))
		res.Body.Close()
		if res.StatusCode == 429 || res.StatusCode >= 500 {
			lastErr = fmt.Errorf("solana node %s: status %d", host, res.StatusCode)
			if res.StatusCode == 429 && n > 1 {
				return nil, errBusy // a batch the node will not take: the caller splits it, at the same pace
			}
			l.pace.slower()
			if ra, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && ra > 0 && ra <= 30 {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(time.Duration(ra) * time.Second):
				}
			}
			continue
		}
		if res.StatusCode != 200 {
			return nil, fmt.Errorf("solana node %s: status %d", host, res.StatusCode)
		}
		l.pace.faster()
		return b, nil
	}
	return nil, lastErr
}

func (l *live) call(ctx context.Context, method string, params any, out any) error {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": l.ids(1), "method": method, "params": params})
	if err != nil {
		return err
	}
	var lastErr error
	for attempt := 0; attempt < 8; attempt++ {
		b, err := l.post(ctx, body, 1)
		if err != nil {
			return err
		}
		var env envelope
		if err := json.Unmarshal(b, &env); err != nil {
			return fmt.Errorf("solana node %s: unreadable reply", clients.HostOnly(l.url()))
		}
		if err := env.err(); err != nil {
			if errors.Is(err, errBusy) {
				lastErr = fmt.Errorf("solana node %s: too many requests", clients.HostOnly(l.url()))
				l.pace.slower()
				continue
			}
			return err
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(env.Result, out)
	}
	return lastErr
}

// CallBatch asks for params in batches of the size the node takes now.
func (l *live) CallBatch(ctx context.Context, method string, params []any) ([]json.RawMessage, []error, error) {
	res, errs := make([]json.RawMessage, len(params)), make([]error, len(params))
	todo := make([]int, len(params))
	for i := range todo {
		todo[i] = i
	}
	for round := 0; len(todo) > 0; round++ {
		if round >= 12 {
			for _, i := range todo {
				errs[i] = fmt.Errorf("solana node %s: too many requests", clients.HostOnly(l.url()))
			}
			break
		}
		var again []int
		for len(todo) > 0 {
			l.mu.Lock()
			size := l.size
			l.mu.Unlock()
			n := min(size, len(todo))
			part := todo[:n]
			todo = todo[n:]
			first := l.ids(n)
			reqs := make([]map[string]any, n)
			for k, i := range part {
				reqs[k] = map[string]any{"jsonrpc": "2.0", "id": first + int64(k), "method": method, "params": params[i]}
			}
			body, err := json.Marshal(reqs)
			if err != nil {
				return nil, nil, err
			}
			b, err := l.post(ctx, body, n)
			if errors.Is(err, errBusy) {
				l.shrink()
				again = append(again, part...)
				continue
			}
			if err != nil {
				return nil, nil, err
			}
			var envs []envelope
			if err := json.Unmarshal(b, &envs); err != nil {
				return nil, nil, fmt.Errorf("solana node %s: unreadable reply", clients.HostOnly(l.url()))
			}
			got := make(map[int64]*envelope, len(envs))
			for k := range envs {
				got[envs[k].ID] = &envs[k]
			}
			busy := false
			for k, i := range part {
				env := got[first+int64(k)]
				switch {
				case env == nil:
					again = append(again, i)
				case errors.Is(env.err(), errBusy):
					busy = true
					again = append(again, i)
				default:
					res[i], errs[i] = env.Result, env.err()
				}
			}
			if busy {
				l.shrink()
				l.pace.slower()
			} else {
				l.grow()
			}
		}
		todo = again
	}
	return res, errs, nil
}

func (l *live) shrink() {
	l.mu.Lock()
	l.refused, l.good = l.size, 0
	l.size = max(1, l.size/2)
	l.mu.Unlock()
}

// grow tries one more a batch after every ten taken, below the size last
// refused; after a long run of batches taken it tries above it again.
func (l *live) grow() {
	l.mu.Lock()
	l.good++
	if l.good >= 50 {
		l.refused = 0
	}
	if l.good%10 == 0 && (l.refused == 0 || l.size+1 < l.refused) {
		l.size = min(l.maxBatch, l.size+1)
	}
	l.mu.Unlock()
}
