// Package apps names the trading app a trade went through, from the fee it
// paid in the same transaction (PLAN-v3 T3). An account is named only from
// evidence: at least 20 transactions through the app's own router, at least
// 90% of them paying this account (core/cmd/feescan; the scan of 5 Dec 2026
// is in the private notes). A trade that paid no listed account is "direct
// or unknown": it went straight to the pool, or through an app Tare does
// not recognise.
package apps

// Known maps a fee account (a public on-chain address) to its app's name.
var Known = map[string]string{
	// Pump.fun app: 91 of 91 swaps through its router (6Vo3245e…cTAB) paid
	// this account, about 0.45% of the trade.
	"KfHbT5Jrr5SV3CDkQVCLiSNWyVv5DmuVaCzbAHrzMFQ": "Pump.fun app",
	// Bitget Wallet (router s7Sun…exNC) paid 69xpHRvB…bLar in 15 of 15,
	// about 0.5%: under the 20 the gate needs, so not named yet.
}

// Name is the app paid by this account, or "".
func Name(account string) string { return Known[account] }
