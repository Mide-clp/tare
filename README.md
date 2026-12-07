# Tare

See where your Solana trading makes and loses money, and what it really costs.

Paste a wallet address. Tare reads its trades from Solana and pairs each buy with its sale, so it can say what the wallet made or lost and where: by how long it held, how much it put in, the time of day, the token's age and the trading app it used. It compares each trade with the price other people got in the same pool at that moment (prices from CoinGecko) to show what trading itself cost: slippage (price impact and delay) plus fees and tips. It checks the selling against simple exits, and helps plan the next trade so it costs less.

Tare never holds your key. Trades you choose to place are approved in your own wallet.

![Review: what the buys since sold made or lost, and how much of it was slippage, fees and tips](screenshots/review.png)

![What it cost: slippage split into price impact and delay, next to fees and tips](screenshots/what-it-cost.png)

<img src="screenshots/review-phone.png" alt="Review on a phone" width="320">

The wallet's address is blurred in these pictures.

## Run it

```sh
cp .env.example .env
docker compose up --build
```

Then open http://127.0.0.1:8801 once the log says "Tare … on :8801". On first start Tare makes its database tables on its own; there is nothing to run by hand.

Tare needs a CoinGecko API key with onchain pool trade history (the Analyst plan or higher), and works best with your own Solana mainnet RPC URL (without one it reads from Solana's public node, slowly). Put each in a one-line file in the keys folder (`KEYS_DIR` in `.env`, default `./data/keys`): `coingecko_api_key` and `solana_rpc_url`. Until the CoinGecko key is there, every address shows one setup page naming what is missing; Tare looks for the key every few seconds and starts by itself. Tare reads the keys at each use and never writes them anywhere. Everything else it keeps is in `DATA_DIR`.

### Database

By default Postgres runs in Docker beside Tare, with its files in `DATA_DIR/postgres` (`./data/postgres`); set only `POSTGRES_PASSWORD`. To use your own Postgres instead, uncomment two lines in `.env`: `COMPOSE_FILE=compose.yaml:compose.db-external.yaml` (no Postgres container starts) and `DATABASE_URL` (a database Tare can create tables in). In either mode Tare waits up to `DATABASE_WAIT` (default 2m) for the database, makes or updates its tables, and starts reading on its own.

### Keeping data

- **Backups.** Everything is in `DATA_DIR`: stop the stack and copy the folder, or run `docker compose exec postgres pg_dump -U tare tare > tare.sql` while it runs. With an external database, back that database up as you already do.
- **How long reports stay.** A report that no signed-in user saved is removed after 30 days without being opened. Saved reports stay until their owner removes them or deletes their data on Your data.
- **Call ceilings.** Tare stops calling CoinGecko after `TARE_COINGECKO_DAILY` calls a day (default 4,000) and the Solana node after `TARE_RPC_DAILY` (default 200,000), across every visitor; both reset at 00:00 UTC. The day is shared: background work stops at half, reading wallets at 85%, and the rest is kept for plans and token checks, so those never stop because of wallet reads. One wallet's report uses at most `TARE_COINGECKO_WALLET_DAILY` CoinGecko calls a day (default 1,000): at the cap it opens with the trades checked so far and goes on the next day by itself. At a ceiling a new wallet is told when to come back, and wallets already read still open. `docker compose exec app tare reset-today` gives today back after a test.
- **How many wallets.** A visitor who is not signed in may check one wallet: the first address that browser checks. That wallet opens again as often as they like, and forgetting it on Your wallets lets them check a different one; a second address shows "Sign in with your wallet to check more wallets." with the sign-in button. A signed-in user may have 40 new wallets read a day, one network address 50 (`TARE_USER_WALLETS_DAY`, `TARE_IP_WALLETS_DAY`). Only a wallet read in full counts towards a day: a refusal, a bad address, opening a wallet already read and a read that fails never do. Every setting is listed with its default in `.env.example`.

### Operator controls

The app has no admin pages. The operator's controls are API only: put a long random token in `tare_admin_token` in the keys folder, then send it as a bearer token. Without that file, or with another token, every one of these answers 404.

```sh
T=$(cat data/keys/tare_admin_token)
curl -H "Authorization: Bearer $T" http://localhost:8801/api/admin/usage      # who used Tare today
curl -H "Authorization: Bearer $T" http://localhost:8801/api/admin/service    # calls, ceilings, the node, the database
curl -X POST -H "Authorization: Bearer $T" http://localhost:8801/api/admin/stop     # pause reading and pricing for everyone
curl -X POST -H "Authorization: Bearer $T" http://localhost:8801/api/admin/resume   # resume
curl -X POST -H "Authorization: Bearer $T" -d '{"address":"<wallet>","blocked":true}' http://localhost:8801/api/admin/block
```

## What you can do

The four places are Review, What it cost, Trades and Plan a trade. More holds the rest in three groups: Your results, Before you trade bigger, and About Tare.

| Page | What it answers |
| --- | --- |
| Review | The home page. Paste an address and the first trades show in under a minute (a busy wallet takes longer, and the page says how long): what the buys since sold made or lost, and how much of that was slippage, fees and tips. Where it went: the groups of buys that made or lost the most. Which exit would have suited the wallet, in one line. Visitors can check a few new wallets a day; signing in with a Solana wallet gives more. Looking at a wallet does not keep it: signed in, Save this wallet keeps it in your account. A busy wallet that uses its share of the day opens with the trades checked so far, says how many follow, and goes on by itself the next day. |
| What it cost | What every trade cost, in SOL, dollars and percent of what you traded: slippage (price impact, delay, and not sure which) plus fees and tips. Every trade, with its trading app, how exact its market price is and the other trades it was compared with. Download as CSV. |
| Trades | Your buys and sells of one token at the price each got, and what each cost. |
| Plan a trade | What a trade of a given size would cost now, from the pool's recent trades and, past them, from the pool's own size, and whether splitting it would cost less. A size too big for the pool says so, with the largest sizes under 1% and 5% price impact. Jupiter's quote for the same size is shown beside it as a second source. Check the token beside it. Nothing is sent. |
| More: Profit and loss | The wallet's trading result for the period, in SOL or dollars: made or lost on what it sold and on what it still holds (at the price now), at average cost per token with fees and tips included. Win rate, the biggest winner and loser, the result day by day, and a table of every token traded. Tokens with no known cost in SOL (sent to the wallet, got in a trade for another token, or bought with dollars on a day with no SOL price) are kept apart. The buys-since-sold groups by hold time, size, hour, token age and trading app are on Review. |
| More: Exits | At the top, what exit would have suited the wallet: each sold buy against simple exits: sell after 15 minutes, 1, 2, 6 or 24 hours, at +50%, at -30%, or at whichever of those came first. It leads with what the wallet did, then the best exit, how much better and how sure. Then the wallet's own habits: how long it held winners against losers, how often a buy was up and then sold at a loss, and how much of the gain it gave back. Below, optional: Plan your next sells, for the tokens still held. A new plan starts from the exit that suited the wallet best; once a plan exists, each sale shows against it. `#/rule` opens this page too. |
| More: Unexpected moves | Anything in the wallet that was not a trade: an approval, a send to a new address, an unknown program, tokens nobody asked for. |
| More: Your limits | Limits you set (largest trade, share of a pool, daily loss, price impact) and the trades that went over them. Limits, exit plans and the moves you mark as known are your own: someone else who checks the same wallet does not see them. |
| More: Ready for bigger trades? | Eight checks, worked out from your own trades, before trading one step above your largest size. |
| More: How it works | Tare drawn part by part, then one of your trades followed through it, and every term it uses. |
| More: Where the data comes from | Every source Tare reads, when it last read it, and the wallet's trades checked against CoinGecko's list for the same wallet. |
| You (rail foot, top bar account menu) | Account `#/account`, Your wallets `#/account/wallets`, Shared links `#/account/shares` (every link you made, each working for 30 days or until you turn it off), Your data `#/account/data` (copy or delete), then Sign in or Sign out. Signed out, each says what signing in adds. |

## How CoinGecko API is used

Every price comes from CoinGecko's onchain API (Solana network):

- `/onchain/networks/solana/pools/{pool}/trades/range`: other people's trades in your pool around each of your trades. The market price is the price just before yours; trades of about your size show how much size alone moves the price.
- `/onchain/networks/solana/pools/{pool}/ohlcv/minute`: the price at the start of the minute, when no trade was close enough, and the first hour after each buy in 5-minute steps, for the 15-minute and 1-hour exits, while CoinGecko still has the minutes.
- `/onchain/networks/solana/pools/{pool}/ohlcv/hour`: the price over the 24 hours after each buy, for Exits. One call covers about 1,000 hours of a pool, so it is read pool by pool: every buy in that pool over about six weeks shares one call.
- `/onchain/networks/solana/pools/{pool}`: when the pool was created, for the token's age at each buy.
- `/onchain/networks/solana/tokens/{token}/pools` and `/pools/multi/{addresses}`: which pools a token trades in, for matching each trade to its pool, the other pools at the same minute, and Plan a trade.
- `/onchain/simple/networks/solana/token_price/{tokens}`: today's value of what a wallet still holds.
- `/onchain/networks/solana/wallets/{address}/trades` and `/onchain/wallets/{address}/pnl`: CoinGecko's own list of the wallet's trades and its results, to check Tare's reading against.

Calls are cached and capped per report, and a report that reaches its share says so rather than guessing. Wherever this data shows, the page credits it in the words of CoinGecko's attribution guide: "On-chain data provided by GeckoTerminal", linked to GeckoTerminal. What Tare reads from Solana itself (the wallet's trades, a token's record) is credited to Solana.

## How Jupiter is used

Plan a trade asks Jupiter's free quote API (`lite-api.jup.ag/swap/v1/quote`, no key) for the size being planned and for a 0.05 SOL trade on the same token, and shows the price impact between the two with the exchanges the quote goes through. It is a quote only: nothing is signed or sent. Answers are kept for a minute and calls are spaced a quarter of a second apart.

## How Solana is used

Tare reads the wallet's own record from a Solana mainnet node: `getSignaturesForAddress` and `getTransaction` for each trade (what was swapped, on which exchange, through which trading app, and every fee and tip; the app is named from its fee account, and a trade with no fee to an app Tare knows reads "Direct or unknown"), `getMultipleAccounts`, `getTokenSupply` and `getTokenLargestAccounts` for tokens. Sign in is a signed message (never a transaction), checked on the server. Tare only reads from Solana; it never sends anything.

## Periods

Every wallet page follows one period: 7 days, 1 month (the default), 3 months, 6 months or 1 year. The choice is carried in the address (`period=7d|1m|3m|6m|1y`) and, signed in, kept with the account (Account, "Period when a page opens"). Tare reads the wallet's Solana history back to the start of the period once and stores it. One report reads at most `TARE_MAX_TXS` transactions (default 20,000), newest first; a very busy wallet's year stops there and the pages say which dates they cover. Picking a longer period reads only the missing older part, and the page shows what is read so far with a line saying when the rest follows. Profit and loss come from the wallet's own SOL in and out, so they work at any age. A long read of a busy wallet that reaches the day's call limit for one wallet goes on by itself on the following days.

## How sure the figures are

Each trade says how exact its market price is in time. **To the second**: another trade in the same pool seconds before it. **To the minute**: the pool's minute candle (CoinGecko keeps these for about 180 days). **To the hour** or **to the day**: an older trade, compared with the range of prices paid in that hour or day; its slippage is a guide and reads "about", and it is never split into price impact and delay. The summary counts the trades at each level, and the CSV has the same value for every trade. A trade is listed as "could not be checked" only when no candle of any length exists for it. When too few trades were nearby to tell price impact from delay, that part is shown as "not sure which". A trade with nothing to compare against is listed as "could not be checked", with the reason, and is in no total. Every page says what it counts: What it cost counts every trade; Review counts the buys since sold.

## Tests

```sh
cd core && TARE_TEST_DSN='postgres://postgres:<password>@127.0.0.1:<port>/<db>?sslmode=disable' go test -timeout 30m ./...
cd web && npm ci && npm run check && npm run check:dashes && npm run build
```

The Go tests that need a database skip without `TARE_TEST_DSN` (any scratch Postgres 16 will do; each test makes and drops its own schema). The rest run against a synthetic CoinGecko and Solana server in `core/internal/testdb/synth`. The API tests take about ten minutes, which is Go's default limit, so the command gives them longer.


## The web app

`web/` is Svelte 5, Vite and TypeScript, one page app on hash routes (`#/costs`, `#/wallet/...`). Components come from
`@platform/ui`, which Vite reads straight from `../platform/ui/src`. Nothing from the platform is copied here.

```sh
cd web
npm ci
npm run dev      # http://127.0.0.1:5801, /api goes to the Go app on 127.0.0.1:18801 (TARE_DEV_API to change)
npm run check    # svelte-check, 0 problems in web/ required
npm run check:dashes
npm run build    # writes build/, which the Go app serves from TARE_WEB_DIR
```

Run the Go app with its keys on 18801 (TARE_ADDR=127.0.0.1:18801) alongside the dev server, or use `docker compose up --build` from the repo
root. The Dockerfile builds this folder in a node stage and copies `web/build/` to `/app/web`.

### Tokens

`brand/brand.tokens.json` holds Tare's colours, type, sizes, shadows and layers for paper (light, the
default) and night. `npm run tokens` runs before dev, build and check. It calls the platform's builder
(`platform/design/scripts/build-tokens.mjs`), which merges the brand onto the platform's tokens and writes
`src/generated/tokens.css` (`:root` and `:root[data-theme="night"]`), `tokens.json` and `fonts.css`, then copies
the Plex fonts to `public/fonts`. Both outputs are gitignored. `src/app.css` loads them in the `tokens` and `base`
layers, then Tare's own CSS (`styles/tare.css`, `styles/platform.css` for restyled platform parts, and
`styles/charts.css`). Use the CSS variables, never raw colours or sizes.

### Navigation and shared state

Navigation is client side on hash routes. The wallet in view and the period (7 days to 1 year) are carried in the
address as `?wallet=` and `?period=` (`router.carry` in `src/lib/router.svelte.ts`), so Back, Forward and a copied
link keep them. Each page remembers its last address, so a page link returns to the tab and item you left. The
period switch is the shell's (`shell.period`); on the phone it sits in `lib/shell/Period.svelte`. Practice mode is
per user (`PUT /api/me/practice`) and has one control, `lib/components/PracticeSwitch.svelte`, used on Plan a trade
and, once built, Your limits; Account lists its state.

The theme comes from `?theme=night` or `?theme=paper`, then from localStorage (`tare.theme`). `index.html` sets it
before first paint.

### Adding a screen

1. Write `web/src/screens/YourScreen.svelte`. Compose it from `Page` (snippets `lede`, `top`, `aside` and the page
   body) and the shared parts in `src/lib/components`: `Lede`, `CostCard`, `CostBar`, `Stage`, `Table`,
   `DetailPanel`, `Disclosure`, `Tip`, `StateChip`, `Fig`, `Icon`. The props are documented at the top of each file.
   Run the dev server and open `#/kit` to see every part with example values.
2. Add it to `PAGES` in `src/lib/pages.ts`, or point the existing placeholder entry's `screen` at it. The fields are
   `id` (the route, `#/<id>`), `name` (the page name in the top bar and the title), `icon`, `place` (`main`,
   `more` or `none`), `tab` (the phone tab label, if any), `wallet` (the page reads a wallet and gets the
   period switch), `period` (the page shows the period switch), `keys` (G then this letter), and
   `screen: () => import('../screens/YourScreen.svelte')`. The sidebar, the tab bar, the More sheet, search and the
   keys sheet all read this list (through `navPages()` and `tabPages()`), so nothing else needs editing. A page not
   built yet carries `soon: true`: its address opens Coming soon and it is left out of every list.
   An old address that now opens another page (`#/start`, `#/wallet`) carries `moved: true`; `App.svelte` redirects it.
3. Read data with `src/lib/api.ts`: the typed helpers, or `api.get<T>(path)` for routes not wrapped yet. Errors
   arrive as `ApiError` with the API's own words in `message`. Show those words, never an HTTP code. The signed-in
   user, `/api/status`, the wallets and the picked wallet are in `session` (`src/lib/session.svelte.ts`). The route
   and its params are in `router.route`.
4. Every figure and sentence comes from the API. Write plain words, with no em or en dashes. Use monospace only for
   addresses and signatures. Show a state as colour, word and glyph together (`StateChip`). Put the data credit
   (`Credit`, or `Table`'s `attribution` prop) beside every data set that shows CoinGecko's on-chain data, and say
   "from Solana" for what Tare read there.
5. Run `npm run check`, `npm run check:dashes` and `npm run build`.

Screen-level commands for search go through `addCommands(heading, items)` from `src/lib/commands.svelte.ts`. Call
it in the screen and return its remover from an `$effect` so the commands leave with the screen.

### Help marks

The help words live in `web/src/lib/copy`. `glossary.ts` holds the glossary
(`WORDS`, `TERMS`, `termOf`). `help.ts` holds `HELP`, a map from key to `[sentence, glossary word or null]`, plus
`helpKey(label, screen, kind)`. That function finds a label's key in this order: `screen:kind:Label`, then
`screen:Label`, then `kind:Label`, then `Label`, then the patterns for labels that carry a figure. It returns
nothing for data values. `App.svelte` hands the entries to the platform's `setHelp`, and the platform's `InfoTip`
draws each tip. A tip's glossary link (`#/guide?term=<word>`) opens All terms (`shell.terms`) at that word.

To add help to a label, give it a sentence in `help.ts`, then place it:

- `HelpMark label="..." kind="heading|figure|legend"` puts the (?) mark after a heading, a figure's label or a
  legend entry.
- `HelpTerm` makes a word dotted, for column heads and status words.
- `ChartMark` places a mark beside an SVG chart's axis or legend text.

Each looks its key up from the label and the screen in view, takes `key` to name another one, and draws nothing
when there is no sentence. Some shared parts mark themselves. `Table` marks its column heads and its `title`.
`StateChip` marks its word, except inside a table or a control. `CostCard` marks its parts. `Stage` marks its
`legend`. `DetailPanel` and `CostCard`'s hero take an explicit `help` key. Pass `help={null}` to leave a label plain.
