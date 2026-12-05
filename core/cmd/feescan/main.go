// Command feescan is a working tool for naming trading apps: over the stored
// transactions of the reports in a Tare database, it lists every account a
// trade paid outside the trade (swaps.Derive's payments), with how often,
// the median amount, the median share of the trade and the outer programs
// of those transactions, so each can be named from evidence. It prints no
// wallet address. Usage: TARE_DSN=... go run ./cmd/feescan [-min 3]
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/tare/internal/solana/decode"
	"github.com/mide-clp/tare/internal/swaps"
)

func main() {
	min := flag.Int("min", 3, "fewest payments to list an account")
	flag.Parse()
	ctx := context.Background()
	db, err := pgx.Connect(ctx, os.Getenv("TARE_DSN"))
	if err != nil {
		log.Fatal(err)
	}
	rows, err := db.Query(ctx, `select w.address, t.raw from txs t join wallets w on w.id = t.wallet_id
		where not t.failed and exists (select 1 from payments p where p.wallet_id = t.wallet_id and p.signature = t.signature)`)
	if err != nil {
		log.Fatal(err)
	}
	type acct struct {
		n       int
		wallets map[string]bool
		lam     []float64
		share   []float64
		outer   map[string]int
	}
	by := map[string]*acct{}
	progTx := map[string]int{}              // transactions per outer program
	progPaid := map[string]map[string]int{} // program -> fee account -> transactions
	for rows.Next() {
		var addr string
		var raw json.RawMessage
		if err := rows.Scan(&addr, &raw); err != nil {
			log.Fatal(err)
		}
		f, err := swaps.Derive(raw, addr, nil)
		if err != nil || len(f.Legs) == 0 {
			continue
		}
		tx, _ := decode.ParseNotification(raw)
		var outer []string
		if tx != nil {
			seen := map[string]bool{}
			for _, ix := range tx.Outer {
				if !seen[ix.Program] && !strings.HasPrefix(ix.Program, "ComputeBudget") && ix.Program != "11111111111111111111111111111111" {
					seen[ix.Program] = true
					outer = append(outer, ix.Program)
				}
			}
			sort.Strings(outer)
		}
		var size float64
		for _, l := range f.Legs {
			if decode.IsSOLQuote(l.QuoteMint) {
				var q float64
				fmt.Sscan(l.QuoteRaw, &q)
				size += q
			}
		}
		for _, o := range outer {
			progTx[o]++
			if progPaid[o] == nil {
				progPaid[o] = map[string]int{}
			}
			seen := map[string]bool{}
			for _, p := range f.Payments {
				if !seen[p.Account] {
					seen[p.Account] = true
					progPaid[o][p.Account]++
				}
			}
		}
		for _, p := range f.Payments {
			a := by[p.Account]
			if a == nil {
				a = &acct{wallets: map[string]bool{}, outer: map[string]int{}}
				by[p.Account] = a
			}
			a.n++
			a.wallets[addr] = true
			a.lam = append(a.lam, float64(p.Lamports))
			if size > 0 {
				a.share = append(a.share, float64(p.Lamports)/size)
			}
			a.outer[strings.Join(outer, "+")]++
		}
	}
	fmt.Println("# by outer program: swap transactions, and the account paid most often in them")
	for o, n := range progTx {
		best, bn := "", 0
		for a, c := range progPaid[o] {
			if c > bn {
				best, bn = a, c
			}
		}
		fmt.Printf("%s txs=%d top_paid=%s in=%d\n", o, n, best, bn)
	}
	var keys []string
	for k, a := range by {
		if a.n >= *min {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return by[keys[i]].n > by[keys[j]].n })
	for _, k := range keys {
		a := by[k]
		fmt.Printf("%s payments=%d wallets=%d median_sol=%.6f median_share=%.4f%%\n", k, a.n, len(a.wallets), med(a.lam)/1e9, med(a.share)*100)
		for o, n := range a.outer {
			fmt.Printf("    outer %d× %s\n", n, o)
		}
	}
}

func med(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return s[len(s)/2]
}
