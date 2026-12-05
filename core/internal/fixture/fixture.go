// Package fixture records a replay set and starts the app on one (F7 Replay
// mode). A set is a folder of CoinGecko replies (named as the platform's
// replay transport names them), Solana node replies (named by chain's
// FixtureName) and manifest.json, which says what the set is and when it was
// made. The app shows "Synthetic data" or "Recorded on <date>" from it.
package fixture

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/tare/internal/app"
	"github.com/mide-clp/tare/internal/benchmark"
	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/store"
)

// ManifestName is the set's description file.
const ManifestName = "manifest.json"

// Manifest says what a replay set holds.
type Manifest struct {
	App         string    `json:"app"`
	Label       string    `json:"label"`       // "Synthetic data" or "Recorded on 9 December 2026"
	Synthetic   bool      `json:"synthetic"`   // made up by the synthetic world, never a real wallet
	RecordedOn  string    `json:"recorded_on"` // YYYY-MM-DD, "" for synthetic
	Now         time.Time `json:"now"`         // the clock the recording ran at
	Wallet      string    `json:"wallet"`
	WalletLabel string    `json:"wallet_label"`
	WindowFrom  time.Time `json:"window_from"`
	WindowTo    time.Time `json:"window_to"`
	// ReviewFrom is how far back the recording read the wallet's own
	// transactions for the review (buys paired with their sales, never
	// priced); nil in sets made before the review reached past the window.
	ReviewFrom *time.Time `json:"review_from,omitempty"`
	// EarlyBuys is set when the recording matched the review-only buys to
	// their pools and read their 2-hour candles (the simple rule and token
	// age for buys before the window); replay asks for them only then.
	EarlyBuys bool `json:"early_buys,omitempty"`
	SOLUSDPool  string    `json:"sol_usd_pool"`
	Files       int       `json:"files"`
	Engine      string    `json:"engine"`
}

// Load reads a set's manifest.
func Load(dir string) (Manifest, error) {
	var m Manifest
	b, err := os.ReadFile(filepath.Join(dir, ManifestName))
	if err != nil {
		return m, err
	}
	err = json.Unmarshal(b, &m)
	return m, err
}

// Pick chooses the set to replay: the newest dated recording under any of
// the recorded folders (the app's own recordings, then the ones shipped in
// the repo), else the synthetic set under root.
func Pick(root string, recorded ...string) (string, error) {
	recorded = append(recorded, filepath.Join(root, "recorded"))
	best, bestName := "", ""
	for _, dir := range recorded {
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			if !e.IsDir() || strings.HasSuffix(e.Name(), ".partial") {
				continue
			}
			if _, err := os.Stat(filepath.Join(dir, e.Name(), ManifestName)); err != nil {
				continue
			}
			// on the same date the committed recording (listed last) wins
			// over a local one, so the preview shows what a clean clone shows
			if e.Name() >= bestName {
				best, bestName = filepath.Join(dir, e.Name()), e.Name()
			}
		}
	}
	if best != "" {
		return best, nil
	}
	syn := filepath.Join(root, "synthetic")
	if _, err := os.Stat(filepath.Join(syn, ManifestName)); err == nil {
		return syn, nil
	}
	return "", fmt.Errorf("no replay set under %s", root)
}

// Writer saves replies into a set folder, once per name.
type Writer struct {
	Dir string
	mu  sync.Mutex
	n   int
	err error
}

// Save writes one reply; a name already written is kept as it was.
func (w *Writer) Save(name string, body []byte) {
	if NeverRecorded(name) {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	p := filepath.Join(w.Dir, name)
	if _, err := os.Stat(p); err == nil {
		return
	}
	var v any
	if json.Unmarshal(body, &v) == nil {
		if b, err := json.Marshal(v); err == nil {
			body = b // compact, stable
		}
	}
	if err := os.WriteFile(p, body, 0o644); err != nil && w.err == nil {
		w.err = err
		return
	}
	w.n++
}

// NeverRecorded is true for replies a replay set must not hold: a wallet's
// lifetime P&L (F17) is far more than a 30-day report shows.
func NeverRecorded(name string) bool {
	return strings.Contains(name, "_onchain_wallets_") && strings.Contains(name, "_pnl")
}

// Err is the first write error.
func (w *Writer) Err() error { w.mu.Lock(); defer w.mu.Unlock(); return w.err }

// Hook makes both clients save their replies into the set.
func (w *Writer) Hook(c *cg.Client, r *chain.Reader) {
	c.Record = w.Save
	r.Recorder = w.Save
}

// Finish writes the manifest with the number of files in the folder.
func Finish(dir string, m Manifest) error {
	n := 0
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() != ManifestName {
			n++
		}
		return nil
	})
	m.Files = n
	m.App = app.Slug
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, ManifestName), append(b, '\n'), 0o644)
}

// ReviewWindow is how far back replay reads the wallet's transactions: to
// ReviewFrom when the set has it, else the report's own window.
func (m Manifest) ReviewWindow() time.Duration {
	if m.ReviewFrom != nil && m.ReviewFrom.Before(m.WindowFrom) {
		return m.Now.Sub(*m.ReviewFrom)
	}
	return m.Now.Sub(m.WindowFrom)
}

// Hash is a short fingerprint of a manifest, kept in app_state so a changed
// set clears the old replay's rows.
func (m Manifest) Hash() string {
	b, _ := json.Marshal(m)
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])[:16]
}

// dataTables are cleared when the replay set changes. Order follows the
// foreign keys; truncate cascades anyway.
var dataTables = []string{"wallets", "cg_trades", "cg_windows", "cg_candles", "candle_windows", "tokens", "pools",
	"token_pools", "token_pools_read", "snapshots", "source_calls", "cg_usage", "sol_usd", "reader_runs"}

// Clear empties the app's data tables (not app_state).
func Clear(ctx context.Context, db *pgxpool.Pool) error {
	for _, t := range dataTables {
		if _, err := db.Exec(ctx, `truncate table `+t+` restart identity cascade`); err != nil {
			return fmt.Errorf("clear %s: %w", t, err)
		}
	}
	return nil
}

// Prepare makes the database ready for the set: when the set differs from
// the one last loaded, the old demo report goes (users' reports stay); then
// the set's wallet is added as the public demo, worked from the replay set.
// It returns the wallet's id.
func Prepare(ctx context.Context, db *pgxpool.Pool, e *pipeline.Engine, m Manifest) (int64, error) {
	var last string
	if _, err := store.GetState(ctx, db, "replay_set", &last); err != nil {
		return 0, err
	}
	// the engine's version is part of the key: a new pricing rule re-prices
	// the sample wallet on the next start
	// "/own-market-data": the sample moved to its own market data (migration
	// 0017), so a sample priced before that is priced again once
	key := m.Hash() + "/" + benchmark.EngineVersion + "/own-market-data"
	if last != key {
		if _, err := db.Exec(ctx, `delete from wallets where source = 'replay'`); err != nil {
			return 0, err
		}
		if err := store.SetState(ctx, db, "replay_set", key); err != nil {
			return 0, err
		}
	}
	if m.Wallet == "" {
		return 0, errors.New("the replay set names no wallet")
	}
	var id int64
	// a user's live report of the same address is its own row (unique per source)
	err := db.QueryRow(ctx, `select id from wallets where address = $1 and source = 'replay'`, m.Wallet).Scan(&id)
	if err == nil {
		return id, nil
	}
	from, to := m.WindowFrom, m.WindowTo
	id, err = e.AddWallet(ctx, m.Wallet, m.WalletLabel, true, &from, &to)
	if err != nil {
		return 0, err
	}
	// The demo report is public on purpose, at a fixed address.
	_, err = db.Exec(ctx, `update wallets set token = $2, public = true, source = 'replay', max_txs = 100000 where id = $1`, id, DemoToken)
	return id, err
}

// DemoToken is the demo report's address: /api/wallets/demo.
const DemoToken = "demo"
