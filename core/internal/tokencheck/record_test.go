package tokencheck

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/fixture"
	"github.com/mide-clp/tare/internal/secret"
	"github.com/mide-clp/tare/internal/solana/decode"
	"github.com/mide-clp/tare/internal/synth"
)

// A recording made from live replies replays to the same answers, holds no
// third-party address, and a token outside it is sample only.
func TestRecordingReplaysTheSameWithNoAddresses(t *testing.T) {
	ctx := context.Background()
	world := synth.New()
	srv := httptest.NewServer(world.Server())
	defer srv.Close()
	hc := clients.New("")
	hc.SetRate(srv.Listener.Addr().String(), time.Millisecond)
	c := cg.NewLive(hc, secret.Static("synthetic"))
	c.SetBase(srv.URL)
	r := chain.NewLiveURL(func() string { return srv.URL + "/rpc" }, 0)
	dir := t.TempDir()
	w := &fixture.Writer{Dir: dir}
	w.Hook(c, r)
	now := func() time.Time { return synth.Now }

	var mints []string
	for _, tk := range world.Tokens {
		mints = append(mints, tk.Mint)
	}
	mints = append(mints, synth.GripMint)
	live := map[string]Report{}
	for _, m := range mints {
		rep, err := Run(ctx, Sources{CG: c, Chain: r, Now: now}, m)
		if err != nil {
			t.Fatalf("%s live: %v", m, err)
		}
		live[m] = rep
	}
	if err := w.Err(); err != nil {
		t.Fatal(err)
	}

	replay := Sources{CG: cg.NewReplay(dir), Chain: chain.NewReplay(dir), Now: now}
	for _, m := range mints {
		rep, err := Run(ctx, replay, m)
		if err != nil {
			t.Fatalf("%s replay: %v", m, err)
		}
		for i, ck := range rep.Checks {
			if lc := live[m].Checks[i]; ck.Result != lc.Result || (ck.Found != lc.Found && ck.Result != NotKnown) {
				t.Errorf("%s %s: replay %s %q, live %s %q", rep.Symbol, ck.ID, ck.Result, ck.Found, lc.Result, lc.Found)
			}
		}
	}
	if _, err := Run(ctx, replay, synth.Key("a token nobody recorded")); err != ErrSampleOnly {
		t.Errorf("outside the recording: %v", err)
	}

	// no holder's token account, no authority, in any file
	var secrets []string
	for _, tk := range world.Tokens {
		for i := 0; i < 20; i++ {
			secrets = append(secrets, synth.Key("holder:"+tk.Symbol+":"+strconv.Itoa(i)))
		}
		for _, a := range []string{"freeze-authority:", "mint-authority:", "fee-authority:", "hook-authority:", "update-authority:"} {
			secrets = append(secrets, synth.Key(a+tk.Symbol))
		}
	}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		for _, s := range secrets {
			if strings.Contains(string(b), s) || strings.Contains(e.Name(), s) {
				t.Fatalf("%s holds %s", e.Name(), s)
			}
			raw, _ := decode.FromBase58(s)
			if strings.Contains(string(b), string(raw)) {
				t.Fatalf("%s holds the bytes of %s", e.Name(), s)
			}
		}
	}
	// the authorities sit inside base64 account data: read them back
	tarn := ""
	for _, tk := range world.Tokens {
		if tk.Symbol == "TARN" {
			tarn = tk.Mint
		}
	}
	accs, err := chain.NewReplay(dir).Accounts(ctx, []string{tarn})
	if err != nil || accs[0] == nil {
		t.Fatal(err)
	}
	real, _ := decode.FromBase58(synth.Key("freeze-authority:TARN"))
	if got := accs[0].Data[50:82]; string(got) == string(real) || isZero(got) {
		t.Fatal("the freeze authority was kept, or lost")
	}
}
