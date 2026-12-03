// Command tare serves the app and records replay sets.
//
//	tare                    serve (replay when there is no CoinGecko key)
//	tare serve
//	tare record-synthetic   make fixtures/synthetic from the synthetic world
//	tare record             record a dated set from CoinGecko and the node
//
// Configuration comes from the environment; see .env.example.
package main

import (
	"context"
	"errors"
	"fmt"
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
	SOLUSDPool  string
	MaxTxs      int
	// SecureCookies marks cookies Secure (set on the HTTPS hosted copy).
	SecureCookies bool
	// TrustProxy reads the client address from X-Forwarded-For (behind a proxy).
	TrustProxy bool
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
		SOLUSDPool:  env(app.EnvPrefix+"SOLUSD_POOL", DefaultSOLUSDPool),
	}
	c.Public, _ = strconv.ParseBool(env(app.EnvPrefix+"PUBLIC_MODE", "false"))
	c.MaxTxs, _ = strconv.Atoi(env(app.EnvPrefix+"MAX_TXS", "3000"))
	c.SecureCookies, _ = strconv.ParseBool(env(app.EnvPrefix+"SECURE_COOKIES", "false"))
	c.TrustProxy, _ = strconv.ParseBool(env(app.EnvPrefix+"TRUST_PROXY", "false"))
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is not set")
	}
	switch c.Mode {
	case "auto":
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
	var c *cg.Client
	var r *chain.Reader
	pcfg := pipeline.Config{SOLUSDPool: cfg.SOLUSDPool, MaxTxs: cfg.MaxTxs}
	var manifest *fixture.Manifest
	if cfg.Mode == "replay" {
		dir, err := fixture.Pick(cfg.Fixtures)
		if err != nil {
			return err
		}
		m, err := fixture.Load(dir)
		if err != nil {
			return err
		}
		manifest = &m
		c, r = cg.NewReplay(dir), chain.NewReplay(dir)
		pcfg.SOLUSDPool = m.SOLUSDPool
		now := m.Now
		pcfg.Now = func() time.Time { return now }
		pcfg.MaxTxs = 0
		info.DataLabel, info.RecordedOn, info.Synthetic, info.RPCHost = m.Label, m.RecordedOn, m.Synthetic, "replay"
		log.Printf("replay: %s (%s, %d files)", m.Label, dir, m.Files)
	} else {
		c = cg.NewLive(clients.New(""), cgKey.Get)
		every := 120 * time.Millisecond
		if !rpcURL.Present() {
			every = 400 * time.Millisecond // the public node
		}
		r = chain.NewLiveURL(rpcNow, every)
		info.RPCHost = clients.HostOnly(rpcNow())
		log.Printf("live: CoinGecko Pro and %s", info.RPCHost)
	}
	sources.Counter{DB: db}.Hook(c, r)
	e := pipeline.New(db, c, r, store.Hasher{Salt: salt}, pcfg)

	if manifest != nil {
		if _, err := fixture.Prepare(ctx, db, e, *manifest); err != nil {
			return fmt.Errorf("replay set: %w", err)
		}
		if u, err := c.KeyUsage(ctx); err == nil {
			_ = sources.SaveUsage(ctx, db, &u, manifest.Now)
		}
	}

	wake := make(chan struct{}, 1)
	poke := func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
	loops.Supervise(ctx, "pipeline", func(ctx context.Context) {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			if !controls.Killed(ctx, db) {
				if err := e.RunUntilIdle(ctx); err != nil {
					log.Printf("pipeline: %v", err)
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
	if cfg.Mode == "live" {
		loops.Supervise(ctx, "cg-usage", func(ctx context.Context) {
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
	}

	acc := &accounts.Service{DB: db, Salt: salt, Secure: cfg.SecureCookies, TrustProxy: cfg.TrustProxy}
	loops.Supervise(ctx, "retention", func(ctx context.Context) {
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
	s := &api.Server{DB: db, Engine: e, Info: info, Wake: poke, Static: static(cfg.WebDir), Accounts: acc, AdminToken: adminToken.Get}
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
