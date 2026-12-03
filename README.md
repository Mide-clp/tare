# Fillproof

Fillproof reads a Solana wallet's swaps from the chain and prices each one against what its pool was trading at in that moment, using CoinGecko's onchain trade data. It totals the hidden cost of execution in bps (hundredths of a percent) and dollars, shows the trades behind every number, and helps size the next trade.

**Status:** planning, 2 Dec 2026. No code yet.

**Track:** CoinGecko × Superteam "Long Tail" hackathon, Trading & Financial Markets.

## Who it serves

- An active Solana DEX trader who places 20 to 500 swaps a week in sizes that move thin pools.
- A small fund or treasury operator who has to show someone else how well trades were executed.
- A bot operator who wants to know which venues and settings cost the bot money.

## What is carried and what is new

Fillproof starts from an existing project, `crypto-research-harness` (read at commit `6053522e`). The hackathon allows that when the new work is clearly separate and described. These two lists are that description. Each name is a feature in [docs/FEATURES.md](docs/FEATURES.md). "Planned" means in the plan's dates; the others are designed and estimated but not scheduled before 15 Dec.

### Carried from crypto-research-harness

Each existed in the harness's Meme Desk or research console. Fillproof moves it and adapts it to a wallet you name. The harness files behind each are in [docs/HARNESS-PICKS.md](docs/HARNESS-PICKS.md), Layer 7.

| Feature | From the harness | What you can do | Planned |
| --- | --- | --- | --- |
| H1 Your wallet | My wallets | See a wallet's money in and out, P&L by token, fees and transactions | Yes |
| H2 What each swap really cost | Fill reconciliation | See every swap in one table and open the evidence behind its cost | Yes |
| H3 One swap, up close | Token page | See your swaps on the token's price chart, and the price afterwards | |
| H4 Try a size first | Paper fill model and pool maths | See what a size would cost before you trade it | |
| H5 Is this token safe to trade? | Rug screen | Run safety checks on a token, each with its evidence | |
| H6 Your limits | Rails | Set limits and see which past swaps broke them | |
| H7 Plan your exits | Exit ladders | Set an exit plan and see how your sells matched it | |
| H8 Where your money goes | Analytics | See P&L sliced by venue, size, hour, token and grade | |
| H9 Against a simple rule | Shadow book | Compare your trading with "hold for 2 hours" | |
| H10 Unexpected moves | Account watch | See transfers Fillproof cannot explain | |
| H11 Ready for size? | Go-live gate | See whether your record supports trading larger | |
| H12 Stop switch | Kill switch, mode switch, live drills | Stop all signing with one button | |
| H13 Suggested size | Sizing curve and authorization path | Get a suggested size, with the reasons | |
| H14 Cost basis | Portfolio | One cost method behind every P&L figure | Yes |
| H15 The Guide | The Guide | Read how Fillproof is built, one part at a time | Yes |
| H16 Words and data sources | Meme Desk About page | Look up any term and see where the data comes from | Yes |
| H17 Shell | Platform shell | The top bar, rail, status line and banners on every screen | Yes |

Lower layers are also taken from the harness: the HTTP client, the Solana RPC client, the transaction decoder and the design tokens. The shared ones arrive as a git subtree of `longtail-platform` under `platform/`. Every copied file will be listed in `COPIED.md` with its source path and commit.

### Built from 1 Dec

None of this exists in the harness. The harness measured its own paper trades against a model. It never priced a real wallet's swaps against CoinGecko's pool trades.

| Feature | What you can do | Planned |
| --- | --- | --- |
| F1 CoinGecko data layer | Every price comes from CoinGecko pool trades and candles, cached and saved | Yes |
| F2 Swap reader | Add any Solana address and have its swaps read from the chain | Yes |
| F3 Pool match | Each swap is matched to the pool it traded in | Yes |
| F4 Fair price | Each swap gets a fair price from the pool's own trades, with a grade A, B or C | Yes |
| F5 Cost split | Each cost is split into price impact, timing, and fees and tips | Yes |
| F6 Cost summary | See the total, and where it went | Yes |
| F7 Replay mode | Run it with no keys, on recorded data that is labelled as recorded | Yes |
| F8 Hosted copy | Open it at a public URL | Yes, on recorded data |
| F9 Private reports | Sign in with your wallet and share a report by link | |
| F10 Other pools | See what other pools were paying at the same moment | |
| F11 Size planner | See cost against size for a pool, from its recent trades | |
| F12 Quote check | Check a live quote against CoinGecko's price | |
| F13 CoinGecko cross-check | Compare the chain read with CoinGecko's wallet trades | |
| F14 Cost CSV | Export the costs | |
| F15 Sign from the Planner | Sign a planned swap in your own wallet | |
| F16 Tokenized stocks | See costs for tokenized stocks apart from the rest | |
| F17 P&L cross-check | Compare Fillproof's P&L with CoinGecko's | |

Fillproof also has its own design language, written from 1 Dec: [docs/DESIGN-LANGUAGE.md](docs/DESIGN-LANGUAGE.md).

## Plan documents

| Document | What it holds |
| --- | --- |
| [docs/USE-CASES.md](docs/USE-CASES.md) | The people, the ten use cases, and what Fillproof is not |
| [docs/FEATURES.md](docs/FEATURES.md) | All 34 features: what you can do, how it works, checks, routes, priority and estimate |
| [docs/HARNESS-PICKS.md](docs/HARNESS-PICKS.md) | Every piece taken from `crypto-research-harness`, with files, symbols, tables, screens and decisions |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Services, repo layout, tables, API routes, the 14 screens, loops and secrets |
| [docs/DESIGN-LANGUAGE.md](docs/DESIGN-LANGUAGE.md) | Fillproof's type, colour, measures, skeleton and voice |
| [docs/GUIDE.md](docs/GUIDE.md) | The in-app Guide: the construction plates, the lifecycle of a swap, the parts list, the glossary |
| [docs/FRAMES.md](docs/FRAMES.md) | The index of the 55 drawn frames in [docs/frames/](docs/frames/), with the flow map |
| [docs/PLAN.md](docs/PLAN.md) | Estimates against the days, what to cut first, spikes, milestones, checklist, demo script and risks |

The frames are generated: `python3 docs/frames/tools/draw.py` from the repo root redraws all of them and the index.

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
   keys sheet all read this list, so nothing else needs editing.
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

The help words live in `web/src/lib/copy`. They are ported word for word from the designer's
`docs/design/prototype/js/copy.js`, and `docs/design/HELP.md` lists them. `glossary.ts` holds the glossary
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

## Still to write

Setup steps, `.env.example`, two to four screenshots, and the sections "How CoinGecko API is used" and "How Solana is used" are written when the code exists (milestone M11 in docs/PLAN.md).
