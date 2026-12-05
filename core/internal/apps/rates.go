package apps

// Rate is an app's own published fee on a swap (PLAN-v3 T6), with the page
// it was read from and the day it was read. Assumed says the rate is not
// stated plainly for this case on that page and Tare takes it as given;
// Note says what was assumed, in plain words.
type Rate struct {
	App     string  `json:"app"`
	Pct     float64 `json:"pct"` // percent of the trade
	Source  string  `json:"source"`
	Read    string  `json:"read"` // the day Tare read the page, YYYY-MM-DD
	Assumed bool    `json:"assumed"`
	Note    string  `json:"note"`
}

// Rates are the published rates of the apps Tare can name. Each was read
// from the app's own fee page on the day given.
var Rates = map[string]Rate{
	"Pump.fun app": {App: "Pump.fun app", Pct: 0.45, Source: "https://pump.fun/docs/fees", Read: "2026-12-05",
		Note: "The platform fee for trades in the pump.fun website or app: 0.45% of the trade, 0.40% with a referral code (page updated 4 December 2026). Tare uses 0.45%. The coin's own pool fee is a separate charge, in the price."},
	"Axiom": {App: "Axiom", Pct: 1, Source: "https://docs.axiom.trade/getting-started/fees/axiom-fees", Read: "2026-12-05", Assumed: true,
		Note: "The page lists a net fee of 0.95% down to 0.75% with SOL cashback that brings each tier to 1%. Tare takes 1% before cashback; the page shows no date."},
}

// Route is the cheaper route T6 compares with: Jupiter's own swap, at the
// rates its fee page publishes.
type Route struct {
	Name     string  `json:"name"`
	Pct      float64 `json:"pct"`       // most tokens
	NewPct   float64 `json:"new_pct"`   // tokens under a day old
	NewHours float64 `json:"new_hours"` // what "new" means, in hours
	Source   string  `json:"source"`
	Read     string  `json:"read"`
	Assumed  bool    `json:"assumed"`
	Note     string  `json:"note"`
}

// Jupiter is the route compared with.
var Jupiter = Route{Name: "Jupiter", Pct: 0.10, NewPct: 0.50, NewHours: 24, Source: "https://developers.jup.ag/docs/ultra/fees", Read: "2026-12-05", Assumed: true,
	Note: "Jupiter’s Ultra Swap fee table: 0.10% on most tokens and 0.50% on tokens under 24 hours old. The page says Ultra has been replaced by Swap V2 and gives no Swap V2 rates, so Tare assumes the same rates. A token whose age Tare does not know is counted at 0.50%. The page shows no date."}
