// Command tare serves the app.
//
//	tare          serve
//	tare serve
//	tare version
//
// Configuration comes from the environment; see .env.example.
// Without the keys it needs, Tare serves one setup page that names them.
// Tare restarts automatically when the keys arrive.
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

	pdb "github.com/mide-clp/longtail-platform/go/db"

	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/controls"
	"github.com/mide-clp/longtail-platform/go/loops"
	"github.com/mide-clp/longtail-platform/go/sharecard"
	"github.com/mide-clp/longtail-platform/go/sharecard/themes/tare"

	"github.com/mide-clp/tare/internal/accounts"
	"github.com/mide-clp/tare/internal/api"
	"github.com/mide-clp/tare/internal/app"
	"github.com/mide-clp/tare/internal/callctx"
	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/jupiter"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/secret"
	"github.com/mide-clp/tare/internal/sources"
	"github.com/mide-clp/tare/internal/store"
)

// DefaultRPC is the public mainnet node, used for reads only when no
// SOLANA_RPC_URL is set.
const DefaultRPC = "https://api.mainnet-beta.solana.com"

// rpcNow is the node to read from now: the configured URL, else the public node.
func rpcNow() string {
	if u := rpcURL.Get(); u != "" {
		return u
	}
	return DefaultRPC
}

// DefaultSOLUSDPool is the SOL/USDC pool whose candles give SOL's dollar
// price. Use a deep Raydium or Orca SOL/USDC pool.
const DefaultSOLUSDPool = "58oQChx4yWmvKdwLLZzBi4ChoCc2fqCUWBkwMihLYQo2"

// The service's own keys, re-read before each use (an empty file is absent).
var (
	cgKey      = secret.Source{Env: "COINGECKO_API_KEY"}
	rpcURL     = secret.Source{Env: "SOLANA_RPC_URL"}
	adminToken = secret.Source{Env: "TARE_ADMIN_TOKEN"}
)

// Retention is how long a report nobody signed-in follows is kept unopened.
const Retention = 30 * 24 * time.Hour

type config struct {
	DatabaseURL string
	Addr        string
	Public      bool
	WebDir      string
	Data        string // where the app writes (share cards); bind-mounted from DATA_DIR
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
		WebDir:      env(app.EnvPrefix+"WEB_DIR", "web/build"),
		Data:        env(app.EnvPrefix+"DATA", "data/app"),
		SOLUSDPool:  env(app.EnvPrefix+"SOLUSD_POOL", DefaultSOLUSDPool),
	}
	c.Public, _ = strconv.ParseBool(env(app.EnvPrefix+"PUBLIC_MODE", "false"))
	c.MaxTxs, _ = strconv.Atoi(env(app.EnvPrefix+"MAX_TXS", "20000"))
	c.SecureCookies, _ = strconv.ParseBool(env(app.EnvPrefix+"SECURE_COOKIES", "false"))
	c.TrustProxy, _ = strconv.ParseBool(env(app.EnvPrefix+"TRUST_PROXY", "false"))
	c.PublicURL = strings.TrimRight(env(app.EnvPrefix+"PUBLIC_URL", ""), "/")
	if c.PublicURL != "" && !strings.HasPrefix(c.PublicURL, "https://") && !strings.HasPrefix(c.PublicURL, "http://") {
		return c, errors.New(app.EnvPrefix + "PUBLIC_URL must start with https:// or http://")
	}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is not set")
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
	case "version":
		fmt.Println(app.DisplayName, app.Version)
	case "reset-today":
		err = resetToday(ctx)
	default:
		err = fmt.Errorf("unknown command %q (serve, version, reset-today)", cmd)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// resetToday starts today's counts again for everyone.
// The daily call ceilings count from zero. The calls made stay recorded.
// The new wallets of each visitor and user for today are not counted.
// The running app reads the change within one minute.
// The admin uses it to get more calls today. It spends from the key's monthly calls.
func resetToday(ctx context.Context) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := sources.ResetToday(ctx, db, sources.CoinGecko, sources.Solana); err != nil {
		return err
	}
	ct, err := db.Exec(ctx, `delete from allowances where kind in ('report_hour', 'report_day') and window_start >= date_trunc('day', now() at time zone 'utc') at time zone 'utc'`)
	if err != nil {
		return err
	}
	// Each wallet's count for today starts again. A report that waits for tomorrow continues now.
	if _, err := db.Exec(ctx, `delete from wallet_calls where day = (now() at time zone 'utc')::date and source = $1`, sources.CoinGecko); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `update wallets set resume_at = now() where resume_at is not null`); err != nil {
		return err
	}
	fmt.Printf("reset: today's call ceilings count from zero again; %d wallet allowance counts cleared\n", ct.RowsAffected())
	return nil
}

func serve(ctx context.Context) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	// Both database modes (bundled or DATABASE_URL) wait up to DATABASE_WAIT (default 2m).
	// Then they open Tare's pool.
	probe, err := pdb.ConnectWait(ctx, cfg.DatabaseURL, pdb.Wait())
	if err != nil {
		return err
	}
	probe.Close()
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := store.Migrate(ctx, db, log.Printf); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	salt, err := store.Salt(ctx, db)
	if err != nil {
		return err
	}

	if need := missingKeys(); len(need) > 0 {
		log.Printf("setup: waiting for %s", strings.Join(need, " and "))
		return serveSetup(ctx, cfg, need)
	}

	info := api.Info{Mode: "live", PublicMode: cfg.Public, Keys: keysPresent}
	counter := sources.Counter{DB: db}
	c := cg.NewLive(clients.New(""), cgKey.Get)
	r := chain.NewLiveURL(rpcNow, rpcPace(), envInt(app.EnvPrefix+"RPC_BATCH", 100))
	counter.Hook(c, r)
	// The daily call ceilings apply to all visitors and jobs. They reset at 00:00 UTC.
	// source_calls keeps the counts across restarts.
	// One wallet's report uses at most a quarter of the daily CoinGecko calls.
	// The report continues automatically on the next day.
	cgCeil := &sources.Ceiling{DB: db, Source: sources.CoinGecko, Daily: envInt(app.EnvPrefix+"COINGECKO_DAILY", 4000),
		PerWallet: envInt(app.EnvPrefix+"COINGECKO_WALLET_DAILY", 1000)}
	rpcCeil := &sources.Ceiling{DB: db, Source: sources.Solana, Daily: envInt(app.EnvPrefix+"RPC_DAILY", 200000)}
	c.Allow, r.Allow = cgCeil.Allow, rpcCeil.Allow
	api.SetWalletLimits(envInt(app.EnvPrefix+"VISITOR_WALLETS_DAY", 0), envInt(app.EnvPrefix+"USER_WALLETS_DAY", 0), envInt(app.EnvPrefix+"IP_WALLETS_DAY", 0))
	info.RPCHost = clients.HostOnly(rpcNow())
	e := pipeline.New(db, c, r, store.Hasher{Salt: salt}, pipeline.Config{SOLUSDPool: cfg.SOLUSDPool, MaxTxs: cfg.MaxTxs})
	log.Printf("live: CoinGecko and the node at %s", info.RPCHost)
	// each CoinGecko call made for a wallet is timed in its read steps
	count := c.OnCall
	c.OnCall = func(call cg.Call) {
		count(call)
		if call.Wallet != 0 {
			e.TimePriceCall(call.Wallet, call.Took)
		}
	}
	loops.Go(ctx, "cg-usage", func(ctx context.Context) {
		for {
			if u, err := c.KeyUsage(callctx.WithBackground(ctx)); err == nil {
				_ = sources.SaveUsage(ctx, db, &u, time.Now())
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Hour): // background work: once an hour, so it never eats the visitors' share
			}
		}
	})
	// Name the trading app on payments that were stored before the app's account was known.
	if err := e.LabelApps(ctx); err != nil {
		log.Printf("trading apps: %v", err)
	}
	if err := e.Rederive(ctx); err != nil {
		log.Printf("derive stored trades again: %v", err)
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
	runLoop("pipeline", e, wake)
	loops.Go(ctx, "key-watch", func(ctx context.Context) { keyWatch(ctx, true) })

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
	s := &api.Server{DB: db, Engine: e, Jupiter: jupiter.New(), Info: info, Wake: poke, Static: static(cfg.WebDir), Accounts: acc, AdminToken: adminToken.Get,
		Cards: cards, PublicURL: cfg.PublicURL, Ceiling: func() bool { return cgCeil.Reached() || rpcCeil.Reached() },
		ReadsFull: func() bool { return cgCeil.ReadsReached() || rpcCeil.ReadsReached() }, CallsCap: cgCeil.PerWallet}
	return listen(ctx, cfg.Addr, s.Handler())
}

// listen serves h on addr until ctx ends.
func listen(ctx context.Context, addr string, h http.Handler) error {
	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sh)
	}()
	log.Printf("%s %s on %s", app.DisplayName, app.Version, addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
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

// keyWatch restarts the app when a key it needs appears or goes.
// Thus the app moves between setup and running without a rebuild.
// Compose restarts the container.
func keyWatch(ctx context.Context, running bool) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
		if (len(missingKeys()) == 0) != running {
			log.Printf("keys changed: restarting")
			os.Exit(0)
		}
	}
}

// rpcPace is the gap between node calls, from TARE_RPC_EVERY_MS.
// The default is 120 ms on a configured node and 400 ms on the public node.
// The reader slows more when the node answers 429.
func rpcPace() time.Duration {
	if ms, err := strconv.Atoi(os.Getenv(app.EnvPrefix + "RPC_EVERY_MS")); err == nil && ms > 0 {
		return time.Duration(ms) * time.Millisecond
	}
	if !rpcURL.Present() {
		return 400 * time.Millisecond
	}
	return 120 * time.Millisecond
}

// envInt is an integer variable, or def when unset or not a number.
func envInt(k string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(k))); err == nil {
		return n
	}
	return def
}
