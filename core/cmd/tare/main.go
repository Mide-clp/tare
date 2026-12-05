// Command tare serves the app and records replay sets.
//
//	tare                    serve (replay when there is no CoinGecko key)
//	tare serve
//	tare record-synthetic   make fixtures/synthetic from the synthetic world
//	tare record             record a dated set from CoinGecko and the node
//	tare record-token-checks add Check a token's replies to a recorded set
//
// Configuration comes from the environment; see .env.example.
package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/controls"
	"github.com/mide-clp/longtail-platform/go/loops"
	"github.com/mide-clp/longtail-platform/go/sharecard"
	"github.com/mide-clp/longtail-platform/go/sharecard/themes/tare"

	"github.com/mide-clp/tare/internal/accounts"
	"github.com/mide-clp/tare/internal/api"
	"github.com/mide-clp/tare/internal/app"
	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/fixture"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/secret"
	"github.com/mide-clp/tare/internal/sources"
	"github.com/mide-clp/tare/internal/store"
)

// DefaultRPC is the public mainnet node, used for reads only.
const DefaultRPC = "https://api.mainnet-beta.solana.com"

// DefaultSOLUSDPool is the SOL/USDC pool whose candles give SOL's dollar
// price in live mode. [VERIFY: a deep Raydium or Orca SOL/USDC pool]
const DefaultSOLUSDPool = "58oQChx4yWmvKdwLLZzBi4ChoCc2fqCUWBkwMihLYQo2"

// The service's own keys, re-read before each use (an empty file is absent).
var (
	cgKey      = secret.Source{Env: "COINGECKO_API_KEY"}
	rpcURL     = secret.Source{Env: "SOLANA_RPC_URL"}
	adminToken = secret.Source{Env: "TARE_ADMIN_TOKEN"}
)

// Retention is how long a report nobody signed-in follows is kept unopened.
const Retention = 30 * 24 * time.Hour

// rpcNow is the node to read from now: the configured URL, else the public node.
func rpcNow() string {
	if u := rpcURL.Get(); u != "" {
		return u
	}
	return DefaultRPC
}

type config struct {
	DatabaseURL string
	Addr        string
	Fixtures    string
	Mode        string // auto | replay | live
	Public      bool
	WebDir      string
	Data        string // where the app writes (recordings); bind-mounted from DATA_DIR
	Auto        bool   // the mode follows whether the CoinGecko key is present
	SOLUSDPool  string
	MaxTxs      int
	// SecureCookies marks cookies Secure (set on the HTTPS hosted copy).
	SecureCookies bool
	// TrustProxy reads the client address from X-Forwarded-For (behind a proxy).
	TrustProxy bool
	// PublicURL is the app's own address for share links and their
	// previews ("https://tare.example"); "": each request's host.
	PublicURL string
}

func env(name, def string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return def
}

func loadConfig() (config, error) {
	c := config{
		DatabaseURL: env("DATABASE_URL", ""),
		Addr:        env(app.EnvPrefix+"ADDR", ":8801"),
		Fixtures:    env(app.EnvPrefix+"FIXTURES", "fixtures"),
		Mode:        env(app.EnvPrefix+"MODE", "auto"),
		WebDir:      env(app.EnvPrefix+"WEB_DIR", "web/build"),
		Data:        env(app.EnvPrefix+"DATA", "data/app"),
		SOLUSDPool:  env(app.EnvPrefix+"SOLUSD_POOL", DefaultSOLUSDPool),
	}
	c.Public, _ = strconv.ParseBool(env(app.EnvPrefix+"PUBLIC_MODE", "false"))
	c.MaxTxs, _ = strconv.Atoi(env(app.EnvPrefix+"MAX_TXS", "3000"))
	c.SecureCookies, _ = strconv.ParseBool(env(app.EnvPrefix+"SECURE_COOKIES", "false"))
	c.TrustProxy, _ = strconv.ParseBool(env(app.EnvPrefix+"TRUST_PROXY", "false"))
	c.PublicURL = strings.TrimRight(env(app.EnvPrefix+"PUBLIC_URL", ""), "/")
	if c.PublicURL != "" && !strings.HasPrefix(c.PublicURL, "https://") && !strings.HasPrefix(c.PublicURL, "http://") {
		return c, errors.New(app.EnvPrefix + "PUBLIC_URL must start with https:// or http://")
	}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is not set")
	}
	switch c.Mode {
	case "auto":
		c.Auto = true
		c.Mode = "replay"
		if cgKey.Present() {
			c.Mode = "live"
		}
	case "replay", "live":
	default:
		return c, fmt.Errorf("%sMODE must be auto, replay or live", app.EnvPrefix)
	}
	if c.Mode == "live" && !cgKey.Present() {
		return c, errors.New("live mode needs COINGECKO_API_KEY")
	}
	return c, nil
}

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	clients.UserAgent = app.UserAgent
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch cmd {
	case "serve":
		err = serve(ctx)
	case "record-synthetic":
		err = recordSynthetic(ctx, os.Args[2:])
	case "record":
		err = recordLive(ctx, os.Args[2:])
	case "record-token-checks":
		err = recordTokenChecks(ctx, os.Args[2:])
	case "version":
		fmt.Println(app.DisplayName, app.Version)
	default:
		err = fmt.Errorf("unknown command %q (serve, record-synthetic, record, version)", cmd)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func serve(ctx context.Context) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := waitDB(ctx, db.Ping); err != nil {
		return err
	}
	if _, err := store.Migrate(ctx, db, log.Printf); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	salt, err := store.Salt(ctx, db)
	if err != nil {
		return err
	}

	info := api.Info{Mode: cfg.Mode, PublicMode: cfg.Public}
	recordings := filepath.Join(cfg.Data, "recordings")
	counter := sources.Counter{DB: db}

	// The demo report is always served from the newest replay set, in its
	// own engine, whatever the mode.
	var demo *pipeline.Engine
	var sampleDB *pgxpool.Pool
	if dir, err := fixture.Pick(cfg.Fixtures, recordings); err != nil {
		log.Printf("no replay set: %v", err)
	} else if m, err := fixture.Load(dir); err != nil {
		log.Printf("replay set %s: %v", dir, err)
	} else {
		rc, rr := cg.NewReplay(dir), chain.NewReplay(dir)
		// the sample is priced from its recording alone, in its own copies
		// of the market data (one source: the same on every copy of Tare)
		sdb, err := store.OpenSample(ctx, cfg.DatabaseURL)
		if err != nil {
			return err
		}
		defer sdb.Close()
		sampleDB = sdb
		counter.Hook(rc, rr)
		now := m.Now
		demo = pipeline.New(sdb, rc, rr, store.Hasher{Salt: salt}, pipeline.Config{SOLUSDPool: m.SOLUSDPool,
			Now: func() time.Time { return now }, Source: "replay", ReviewWindow: m.ReviewWindow(), EarlyBuys: m.EarlyBuys})
		if _, err := fixture.Prepare(ctx, db, demo, m); err != nil {
			log.Printf("demo: %v", err)
		} else {
			// Work the sample to its end before the server answers, so no
			// one sees it half loaded (clean-clone-2, 5 Dec: a first screen
			// taken 5 seconds after start showed 42 trades and fees only).
			// About 15 seconds on a first start; nothing after.
			t0 := time.Now()
			if err := demo.RunUntilIdle(ctx); err != nil {
				log.Printf("demo: %v", err)
			} else if d := time.Since(t0); d > time.Second {
				log.Printf("demo: loaded the sample in %.0f seconds", d.Seconds())
			}
		}
		info.DemoLabel, info.RecordedOn, info.Synthetic = m.Label, m.RecordedOn, m.Synthetic
		if cfg.Mode == "replay" {
			info.DataLabel, info.RPCHost = m.Label, "replay"
			if u, err := rc.KeyUsage(ctx); err == nil {
				_ = sources.SaveUsage(ctx, db, &u, m.Now)
			}
		}
		log.Printf("demo: %s (%d files)", m.Label, m.Files)
	}

	e := demo
	if cfg.Mode == "live" {
		c := cg.NewLive(clients.New(""), cgKey.Get)
		every := 120 * time.Millisecond
		if !rpcURL.Present() {
			every = rpcPace() // the public node, or a free plan
		}
		r := chain.NewLiveURL(rpcNow, every)
		counter.Hook(c, r)
		info.RPCHost = clients.HostOnly(rpcNow())
		e = pipeline.New(db, c, r, store.Hasher{Salt: salt}, pipeline.Config{SOLUSDPool: cfg.SOLUSDPool, MaxTxs: cfg.MaxTxs})
		log.Printf("live: CoinGecko and the node at %s", info.RPCHost)
		loops.Go(ctx, "cg-usage", func(ctx context.Context) {
			for {
				if u, err := c.KeyUsage(ctx); err == nil {
					_ = sources.SaveUsage(ctx, db, &u, time.Now())
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(10 * time.Minute):
				}
			}
		})
		if demoWallet.Present() {
			loops.Go(ctx, "demo-recording", func(ctx context.Context) { recordLoop(ctx, cfg, recordings) })
		}
	}
	if e == nil {
		return errors.New("no CoinGecko key and no replay set: nothing to show")
	}
	// T3: name the trading app on payments stored before its account was listed
	if err := e.LabelApps(ctx); err != nil {
		log.Printf("trading apps: %v", err)
	}
	if cfg.Mode == "live" {
		if err := e.Rederive(ctx); err != nil {
			log.Printf("derive stored trades again: %v", err)
		}
	}

	wake := make(chan struct{}, 1)
	poke := func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
	runLoop := func(name string, eng *pipeline.Engine, wake chan struct{}) {
		loops.Go(ctx, name, func(ctx context.Context) {
			t := time.NewTicker(30 * time.Second)
			defer t.Stop()
			for {
				if !controls.Killed(ctx, db) {
					if err := eng.RunUntilIdle(ctx); err != nil {
						log.Printf("%s: %v", name, err)
					}
				}
				select {
				case <-ctx.Done():
					return
				case <-wake:
				case <-t.C:
				}
			}
		})
	}
	if demo != nil {
		runLoop("demo", demo, make(chan struct{}))
	}
	if cfg.Mode == "live" {
		runLoop("pipeline", e, wake)
		if demoWallet.Present() {
			loops.Go(ctx, "demo-wallet-read", func(ctx context.Context) { watchLoop(ctx, e, poke) })
		}
	}
	if cfg.Auto {
		loops.Go(ctx, "key-watch", func(ctx context.Context) { keyWatch(ctx, cfg.Mode == "live") })
	}

	acc := &accounts.Service{DB: db, Salt: salt, Secure: cfg.SecureCookies, TrustProxy: cfg.TrustProxy}
	loops.Go(ctx, "retention", func(ctx context.Context) {
		for {
			if n, err := acc.Cleanup(ctx, Retention); err != nil {
				log.Printf("retention: %v", err)
			} else if n > 0 {
				log.Printf("retention: removed %d reports nobody opened in %d days", n, int(Retention.Hours()/24))
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Hour):
			}
		}
	})
	cards, err := sharecard.New(tare.Theme(), sharecard.Options{Dir: filepath.Join(cfg.Data, "cards")})
	if err != nil {
		return fmt.Errorf("share cards: %w", err)
	}
	s := &api.Server{DB: db, Engine: e, Info: info, Wake: poke, Static: static(cfg.WebDir), Accounts: acc, AdminToken: adminToken.Get,
		Cards: cards, PublicURL: cfg.PublicURL, SampleDB: sampleDB}
	srv := &http.Server{Addr: cfg.Addr, Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sh)
	}()
	log.Printf("%s %s on %s", app.DisplayName, app.Version, cfg.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// waitDB retries until the database answers (compose starts both at once).
func waitDB(ctx context.Context, ping func(context.Context) error) error {
	var err error
	for i := 0; i < 30; i++ {
		if err = ping(ctx); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return fmt.Errorf("database: %w", err)
}

// static serves the web build with index.html for unknown paths, or nil
// when there is no build.
func static(dir string) http.Handler {
	index := filepath.Join(dir, "index.html")
	if _, err := os.Stat(index); err != nil {
		return nil
	}
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := filepath.Join(dir, filepath.Clean("/"+r.URL.Path))
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			http.ServeFile(w, r, index)
			return
		}
		fs.ServeHTTP(w, r)
	})
}

// keyWatch restarts the app when the CoinGecko key appears or goes, so it
// switches between live and replay without a rebuild (compose restarts the
// container).
func keyWatch(ctx context.Context, live bool) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(20 * time.Second):
		}
		if cgKey.Present() != live {
			if live {
				log.Printf("the CoinGecko key is gone: restarting on recorded data")
			} else {
				log.Printf("a CoinGecko key is present: restarting in live mode")
			}
			os.Exit(0)
		}
	}
}

// RecordEvery is how often the app records its demo set again.
const RecordEvery = 7 * 24 * time.Hour

// recordLoop records the configured demo wallet into the data folder when
// there is no recording or the newest is older than RecordEvery, then
// restarts the app so the demo moves to it.
func recordLoop(ctx context.Context, cfg config, dir string) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(time.Minute):
	}
	for {
		newest := ""
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			if _, err := os.Stat(filepath.Join(dir, e.Name(), fixture.ManifestName)); err == nil && e.Name() > newest {
				newest = e.Name()
			}
		}
		due := newest == ""
		if t, err := time.Parse("2006-01-02", newest); err == nil && time.Since(t) > RecordEvery {
			due = true
		}
		if due {
			day := time.Now().UTC().Format("2006-01-02")
			out := filepath.Join(dir, day)
			tmp := out + ".partial"
			_ = os.RemoveAll(tmp)
			log.Printf("demo recording: started")
			if _, err := recordDemo(ctx, cfg.DatabaseURL, tmp, 30, true); err != nil {
				log.Printf("demo recording: %v", err)
				_ = os.RemoveAll(tmp)
			} else if err := os.Rename(tmp, out); err != nil {
				log.Printf("demo recording: %v", err)
			} else {
				log.Printf("demo recording: done; restarting to serve it")
				os.Exit(0)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(6 * time.Hour):
		}
	}
}
