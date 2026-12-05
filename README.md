# Tare

See where your Solana trading makes and loses money, and what it really costs.

Paste a wallet address. Tare reads its trades from Solana, compares each one with the price other people got in the same pool at that moment (prices from CoinGecko), and shows where the cost came from: your trade size moving the price, the price moving before your trade landed, and network fees and tips. Then it helps you plan the next trade so it costs less.

Tare never holds your key. Trades you choose to place are approved in your own wallet.

![What it cost, on the sample wallet](assets/what-it-cost.png)

## Run it

```sh
cp .env.example .env
docker compose up --build
```

Then open http://127.0.0.1:8801 once the log says "Tare … on :8801" (the first start loads the sample first, about 15 seconds). With no keys it opens on a sample wallet: the first screen labels it "Sample wallet", and every other page that shows it carries the chip "Sample data".

To check any wallet, give Tare a CoinGecko API key (Analyst plan or higher) and, ideally, your own Solana mainnet RPC URL. Put each in a one-line file in a keys folder and point `KEYS_DIR` in `.env` at it (`coingecko_api_key`, `solana_rpc_url`). Tare reads them at each use and never writes them anywhere. Everything else it keeps is in `DATA_DIR`.

## What you can do

| Page | What it answers |
| --- | --- |
| Check a wallet | Paste an address and get a report in about a minute. Visitors can check a few wallets an hour; signing in with a Solana wallet gives more and lets you save and share reports. |
| What it cost | What your trades lost to costs, in SOL, dollars and percent of what you traded; the split by cause; every trade, with how sure the figure is and the other trades it was compared with. Download as CSV. |
| Your wallet | What your closed trades made or lost after costs, token by token, day by day, and the fees and tips you paid. |
| Your trades in one token | Your buys and sells of one token at the price each got, and what each cost. |
| Plan a trade | What a trade of a given size would cost now, from the pool's recent trades, and whether splitting it would cost less. Nothing is sent. |
| Check a token | What Tare can check about a token before you trade it, and what it found. |
| Where the data comes from | The sources, and Tare's own trades and results checked against CoinGecko's lists for the same wallet. |
| How it works | Tare drawn part by part, then one of your trades followed through it. |
| Account | Your saved wallets, share links, practice mode and your data (download or delete it). |

## How CoinGecko API is used

Every price comes from CoinGecko's onchain API (Solana network):

- `/onchain/networks/solana/pools/{pool}/trades/range`: other people's trades in your pool around each of your trades. The fair price is the price just before yours; trades of about your size show how much size alone moves the price.
- `/onchain/networks/solana/pools/{pool}/ohlcv/minute`: the price at the start of the minute, when no trade was close enough.
- `/onchain/networks/solana/tokens/{token}/pools` and `/pools/multi/{addresses}`: which pools a token trades in, for matching each trade to its pool, the other pools at the same minute, and Plan a trade.
- `/onchain/simple/networks/solana/token_price/{tokens}`: today's value of what a wallet still holds.
- `/onchain/networks/solana/wallets/{address}/trades` and `/onchain/wallets/{address}/pnl`: CoinGecko's own list of the wallet's trades and its results, to check Tare's reading against.

Calls are cached and capped per report, and a report that reaches its share says so rather than guessing. "Data by CoinGecko API" is shown wherever its data is.

## How Solana is used

Tare reads the wallet's own record from a Solana mainnet node: `getSignaturesForAddress` and `getTransaction` for each trade (what was swapped, on which exchange, through which app, and every fee and tip), `getMultipleAccounts`, `getTokenSupply` and `getTokenLargestAccounts` for tokens. Sign in is a signed message (never a transaction), checked on the server. Tare only reads from Solana; it never sends anything.

## How sure the figures are

Each trade says how sure its fair price is: very sure (other trades in the same pool within seconds), fairly sure (within a minute) or rough (the price at the start of that minute). When too few trades were nearby to tell your size from the wait, that cost is shown as "size or waiting, can't tell which". A trade with nothing to compare against is listed as "could not be priced", with the reason, and is in no total.

## Tests

```sh
cd core && TARE_TEST_DSN='postgres://postgres:<password>@127.0.0.1:<port>/<db>?sslmode=disable' go test ./...
cd web && npm ci && npm run check && npm run check:dashes && npm run build
```

The Go tests that need a database skip without `TARE_TEST_DSN` (any scratch Postgres 16 will do; each test makes and drops its own schema). The rest run against a synthetic CoinGecko and Solana server in `core/internal/synth`.

## What is carried and what is new

Tare starts from an existing project, `crypto-research-harness`. The hackathon allows that when the new work is clearly separate and described.

**Carried and adapted:** the Solana RPC client and transaction decoder, the HTTP client, the design tokens and shell components (now the shared `platform/` subtree), the cost basis, the token screen, the safety screen's idea, the Guide's form and the glossary.

**New for this hackathon:** pricing a real wallet's trades against CoinGecko's pool trades (the fair price, how sure it is, the split by cause), matching each trade to its pool, the other pools at the same minute, Plan a trade from a pool's recent trades, the checks against CoinGecko's wallet trades and results, Check a token's checks, accounts with Solana sign in, share links and practice mode, the sample data, and every screen of this web app.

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

Run the Go app in replay mode on 18801 (TARE_ADDR=127.0.0.1:18801) alongside the dev server, or use `docker compose up --build` from the repo
root. The Dockerfile builds this folder in a node stage and copies `web/build/` to `/app/web`.

### Tokens

`brand/brand.tokens.json` holds the designer's colours, type, sizes, shadows and layers for paper (light, the
default) and night. `npm run tokens` runs before dev, build and check. It calls the platform's builder
(`platform/design/scripts/build-tokens.mjs`), which merges the brand onto the platform's tokens and writes
`src/generated/tokens.css` (`:root` and `:root[data-theme="night"]`), `tokens.json` and `fonts.css`, then copies
the Plex fonts to `public/fonts`. Both outputs are gitignored. `src/app.css` loads them in the `tokens` and `base`
layers, then Tare's own CSS (`styles/tare.css`, `styles/platform.css` for restyled platform parts, and
`styles/charts.css`). Use the CSS variables, never raw colours or sizes.

### Navigation and shared state

Navigation is client side on hash routes. The wallet in view and the period (Day, Week, Month) are carried in the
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
   `more`, `admin` or `none`), `tab` (the phone tab label, if any), `wallet` (the page reads a wallet and gets the
   period switch), `sample` (show the "Sample data" chip in replay), `keys` (G then this letter), and
   `screen: () => import('../screens/YourScreen.svelte')`. The sidebar, the tab bar, the More sheet, search and the
   keys sheet all read this list (through `navPages()` and `tabPages()`), so nothing else needs editing. A page not
   built yet carries `soon: true`: its address opens Coming soon and it is left out of every list.
3. Read data with `src/lib/api.ts`: the typed helpers, or `api.get<T>(path)` for routes not wrapped yet. Errors
   arrive as `ApiError` with the API's own words in `message`. Show those words, never an HTTP code. The signed-in
   user, `/api/status`, the wallets and the picked wallet are in `session` (`src/lib/session.svelte.ts`). The route
   and its params are in `router.route`.
4. Every figure and sentence comes from the API. Write plain words, with no em or en dashes. Use monospace only for
   addresses and signatures. Show a state as colour, word and glyph together (`StateChip`). Put "Data by
   CoinGecko API" (`CoinGeckoAttribution`, or `Table`'s `attribution` prop) wherever CoinGecko's data shows.
5. Run `npm run check`, `npm run check:dashes` and `npm run build`.

Screen-level commands for search go through `addCommands(heading, items)` from `src/lib/commands.svelte.ts`. Call
it in the screen and return its remover from an `$effect` so the commands leave with the screen.

### Help marks

The help words live in `web/src/lib/copy`. They are the designer's words, kept word for word. `glossary.ts` holds the glossary
(`WORDS`, `TERMS`, `termOf`). `help.ts` holds `HELP`, a map from key to `[sentence, glossary word or null]`, plus
`helpKey(label, screen, kind)`. That function finds a label's key the way copy.js does: `screen:kind:Label`, then
`screen:Label`, then `kind:Label`, then `Label`, then the patterns for labels that carry a figure. It returns
nothing for data values. `App.svelte` hands the entries to the platform's `setHelp`, and the platform's `InfoTip`
draws each tip. A tip's glossary link (`#/guide?term=<word>`) opens All terms (`shell.terms`) at that word.
Entries at the end of `help.ts` marked `// draft: awaiting designer` are Tare's own sentences. Replace each one when
HELP.md gives it a sentence.

To add help to a label, give it a sentence in `help.ts` (a draft if the designer has none), then place it:

- `HelpMark label="..." kind="heading|figure|legend"` puts the (?) mark after a heading, a figure's label or a
  legend entry.
- `HelpTerm` makes a word dotted, for column heads and status words.
- `ChartMark` places a mark beside an SVG chart's axis or legend text.

Each looks its key up from the label and the screen in view, takes `key` to name another one, and draws nothing
when there is no sentence. Some shared parts mark themselves. `Table` marks its column heads and its `title`.
`StateChip` marks its word, except inside a table or a control. `CostCard` marks its parts. `Stage` marks its
`legend`. `DetailPanel` and `CostCard`'s hero take an explicit `help` key. Pass `help={null}` to leave a label plain.
