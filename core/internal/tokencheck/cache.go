package tokencheck

import (
	"sync"
	"time"
)

// CacheFor is how long a token's answer is reused.
const CacheFor = 10 * time.Minute

// Cache keeps recent reports by key (the mint, with whatever else tells two
// sources apart). It holds only public facts about tokens.
type Cache struct {
	mu sync.Mutex
	m  map[string]cached
}

type cached struct {
	r    Report
	at   time.Time
	keep any // what the key names by address, held so the address is not reused
}

// maxCached bounds the cache; the oldest answers go first.
const maxCached = 2000

// Get returns a report made less than CacheFor ago.
func (c *Cache) Get(key string) (Report, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[key]
	if !ok || time.Since(e.at) >= CacheFor {
		return Report{}, false
	}
	return e.r, true
}

// Put keeps a report; keep is held with it (the source its key names).
func (c *Cache) Put(key string, keep any, r Report) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]cached{}
	}
	now := time.Now()
	if len(c.m) >= maxCached {
		for k, e := range c.m {
			if now.Sub(e.at) >= CacheFor {
				delete(c.m, k)
			}
		}
		for k := range c.m {
			if len(c.m) < maxCached {
				break
			}
			delete(c.m, k)
		}
	}
	c.m[key] = cached{r: r, at: now, keep: keep}
}
