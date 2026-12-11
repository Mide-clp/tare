# Tare

Tare shows where your Solana trading makes and loses money, and what each trade really cost you.

**Live:** https://tare.35.238.233.75.sslip.io

## Run it

1. Copy the settings file:

   ```sh
   cp .env.example .env
   ```

2. Put your keys in `.env`, after each equals sign:

   | Key | What it is | Where to get it | Needed? |
   | --- | --- | --- | --- |
   | `COINGECKO_API_KEY` | CoinGecko API key, Analyst plan or higher. | https://www.coingecko.com/en/api/pricing | Yes |
   | `SOLANA_RPC_URL` | Solana mainnet RPC address. | Any Solana RPC provider. | Optional, but recommended. Without it Tare uses Solana's public node, which is slow. |
   | `TARE_ADMIN_TOKEN` | Token for the operator controls. | Any long random string, for example from `openssl rand -hex 32`. | Optional |

3. Start Tare:

   ```sh
   docker compose up -d
   ```

   Open http://127.0.0.1:8801.

The first start builds the image, which takes a few minutes, and makes the database tables. Postgres runs in Docker beside Tare and keeps its data in `./data`. Without the CoinGecko key, Tare shows one setup page that names it. If you change a key in `.env` later, run `docker compose up -d` again.

**Your own Postgres.** Uncomment these two lines in `.env`, fill in your database, and run `docker compose up -d`. No Postgres container starts. The database user must be able to create tables. A database on the same machine is reached as `host.docker.internal`.

```sh
COMPOSE_FILE=compose.yaml:compose.db-external.yaml
DATABASE_URL=postgres://USER:PASSWORD@HOST:5432/DBNAME?sslmode=require
```

**Keys as files.** You can leave a key empty in `.env` and put it in a one-line file in `./data/keys` instead: `coingecko_api_key`, `solana_rpc_url` or `tare_admin_token`. A value in `.env` wins over its file. Tare reads a file again before each use, so a file added while it runs is picked up within a few seconds.

**After an update.** Run `docker compose up -d --build` to rebuild the image.

**A second copy.** Set another `TARE_PORT` and `TARE_COMPOSE_PROJECT` in its `.env`.

**Backups.** Everything Tare keeps is in `./data`: the database, the key files and the share pictures. Stop the stack and copy the folder. Or run `docker compose exec postgres pg_dump -U tare tare > tare.sql` while it runs.

## What it does

- Paste a wallet address. Tare reads the wallet's trades from Solana and pairs each buy with its sale.
- It shows what the wallet made or lost, and where: by hold time, trade size, time of day, token age and trading app.
- It compares each trade with the price other people got in the same pool at that moment. That gives what trading cost: slippage (price impact and delay) plus fees and tips.
- It checks your selling against simple exits, such as selling after 1 hour or at +50%, and tells you which exit would have suited you.
- Plan a trade shows what a trade of a given size would cost now, and whether splitting it would cost less.
- Tare never holds your key and never sends anything to Solana.

## What it looks like

The live app on 9 December 2026, with one wallet's last year. The wallet's address is blurred.

![Profit and loss: what the wallet made in the dates, and how it adds up](screenshots/money.png)

![What it cost: slippage, fees and tips, each part with its share](screenshots/costs.png)

![Review: what the buys it has since sold made or lost, and where](screenshots/review.png)

## How CoinGecko API is used

Every price Tare shows comes from the CoinGecko API (`pro-api.coingecko.com/api/v3`), with the user's own key. The `/onchain` calls are GeckoTerminal's on-chain data. Tare's main figure, what each trade really cost, is the price you got against other people's trades in the same pool at the same moment. Only GeckoTerminal's pool trades give that.

| Endpoint | What Tare uses it for |
| --- | --- |
| `/onchain/networks/solana/pools/{pool}/trades/range` | Other people's trades in your pool when you traded. This gives the market price, and so your slippage. |
| `/onchain/networks/solana/pools/{pool}/ohlcv/{timeframe}` | A pool's price candles: older trades, the price path after each buy (Exits) and tokens' value on the first day of the dates. |
| `/onchain/networks/solana/tokens/{token}/pools` | A token's pools, for pricing, Plan a trade and Check a token. |
| `/onchain/networks/solana/pools/multi/{pools}` | How much the pools of tokens you still hold could pay, so a dead pool does not overvalue them. |
| `/onchain/simple/networks/solana/token_price/{tokens}` | Today's price of tokens you still hold. |
| `/onchain/networks/solana/tokens/multi/{tokens}` | Names, symbols and logos of the tokens you traded. |
| `/onchain/networks/solana/wallets/{wallet}/trades` | A second list of the wallet's trades, to cross-check what Tare read from Solana. |
| `/onchain/wallets/{wallet}/pnl` | A second profit and loss per token, to cross-check Tare's own. |
| `/coins/{id}/market_chart/range` | SOL's price over time, to show every cost in dollars too. |
| `/key` | How many calls the key has left this month. |

Where this data shows, the page says "On-chain data provided by GeckoTerminal" or "Price data by CoinGecko", linked.

## How Solana is used

- Tare reads a wallet's history straight from a Solana node: `getSignaturesForAddress` lists its transactions and `getTransaction` reads each one. From each, it reads what was swapped, on which exchange, and every fee, tip and failed transaction.
- Check a token reads the token on Solana: `getMultipleAccounts` for who can mint or freeze it, and `getTokenLargestAccounts` for its largest holders.
- You can sign in with a Solana wallet by signing a short message. No transaction is sent.
- Tare never holds your key and never sends anything to Solana.

Plan a trade also asks Jupiter's free quote API (`lite-api.jup.ag`, no key) for the same trade, as a second source. It is a quote only.

## What you need

- Docker, and Docker Compose 2.24.4 or later. The compose files use `env_file` with `required` and `!override`, which need that version.
- The keys listed in Run it.

## Settings

Put these in `.env`. Docker Compose reads the ones marked *compose*. The app reads the rest.

| Variable | What it does | Default | Required |
| --- | --- | --- | --- |
| `COINGECKO_API_KEY` | CoinGecko API key. Empty: the file `coingecko_api_key` in the keys folder. | none | Yes |
| `SOLANA_RPC_URL` | Solana mainnet RPC address. Empty: the file `solana_rpc_url`, else Solana's public node. | the public node | No |
| `TARE_ADMIN_TOKEN` | Token for the operator controls. Empty: the file `tare_admin_token`, else the controls are off. | none | No |
| `POSTGRES_PASSWORD` | Password of the bundled Postgres. `.env.example` sets one that works. *compose* | none | Yes |
| `DATA_DIR` | Folder for the database and the files Tare writes. *compose* | `./data` | No |
| `KEYS_DIR` | Folder of the key files. *compose* | `./data/keys` | No |
| `TARE_PORT` | Port on 127.0.0.1 that Tare answers on. *compose* | `8801` | No |
| `TARE_COMPOSE_PROJECT` | Compose project name. Change it to run a second copy. *compose* | `tare` | No |
| `TARE_IMAGE` | Name of the image that is built. *compose* | `tare:local` | No |
| `COMPOSE_FILE` | Set to `compose.yaml:compose.db-external.yaml` to use your own Postgres. *compose* | bundled Postgres | No |
| `DATABASE_URL` | Your own Postgres. Used with the line above. With the bundled Postgres, compose sets it. | set by compose | With your own Postgres |
| `DATABASE_WAIT` | How long Tare waits for the database at start. | `2m` | No |
| `TARE_COINGECKO_DAILY` | CoinGecko calls a day across every visitor. `0` turns the ceiling off. | `4000` | No |
| `TARE_COINGECKO_WALLET_DAILY` | CoinGecko calls one wallet's report may use a day. | `1000` | No |
| `TARE_RPC_DAILY` | Solana node calls a day across every visitor. `0` turns the ceiling off. | `200000` | No |
| `TARE_RPC_EVERY_MS` | Gap between calls to the Solana node, in milliseconds. | `120` with your own RPC, `400` on the public node | No |
| `TARE_RPC_BATCH` | Transactions asked for in one call to the Solana node. | `100` | No |
| `TARE_VISITOR_WALLETS_DAY` | New wallets one signed-out browser may have read a day. It still keeps one wallet at a time. | `5` | No |
| `TARE_USER_WALLETS_DAY` | New wallets one signed-in user may have read a day. | `40` | No |
| `TARE_IP_WALLETS_DAY` | New wallets one network address may have read a day. | `50` | No |
| `TARE_MAX_TXS` | The most transactions one report reads, newest first. | `20000` | No |
| `TARE_SOLUSD_POOL` | SOL and USDC pool that gives SOL's dollar price. | `58oQChx4yWmvKdwLLZzBi4ChoCc2fqCUWBkwMihLYQo2` | No |
| `TARE_PUBLIC_URL` | The address people use to reach Tare, for share links. Must start with `https://` or `http://`. | each request's own host | No |
| `TARE_PUBLIC_MODE` | Set `true` for a read-only copy: shared reports open, but nobody adds a wallet or signs in. Leave `false` for an open copy with sign-in. | `false` | No |
| `TARE_SECURE_COOKIES` | Set `true` behind HTTPS. | `false` | No |
| `TARE_TRUST_PROXY` | Set `true` behind a reverse proxy. The visitor's address is then the last `X-Forwarded-For` entry. | `false` | No |

Inside the container compose also sets `TARE_ADDR` (`:8801`), `TARE_DATA` (`/data`), `TARE_WEB_DIR` (`/app/web`) and a `_FILE` variable for each key file. You do not need to change these.

## Operator controls

Tare has no admin pages. The operator controls are API only. To turn them on, set `TARE_ADMIN_TOKEN` in `.env` (or the file `data/keys/tare_admin_token`) to a long random string, and send it as a bearer token. Without a token, or with another one, every control answers 404.

```sh
T=$(grep '^TARE_ADMIN_TOKEN=' .env | cut -d= -f2-)
curl -H "Authorization: Bearer $T" http://127.0.0.1:8801/api/admin/usage            # who used Tare today
curl -H "Authorization: Bearer $T" http://127.0.0.1:8801/api/admin/service          # calls, ceilings, the node and the database
curl -X POST -H "Authorization: Bearer $T" http://127.0.0.1:8801/api/admin/stop     # pause reading and pricing for everyone
curl -X POST -H "Authorization: Bearer $T" http://127.0.0.1:8801/api/admin/resume   # start again
curl -X POST -H "Authorization: Bearer $T" -d '{"address":"<wallet>","blocked":true}' http://127.0.0.1:8801/api/admin/block   # block a wallet
```

`docker compose exec app tare reset-today` starts today's counts again from zero.

## Daily limits

- **Signed out:** you can check one wallet. You can open it again as often as you like. To check another, forget the first on Your wallets, or sign in.
- **Signed in:** you can have 40 new wallets read a day, and 10 an hour. Saved wallets open again at any time.
- **One network address:** 50 new wallets a day, shared by every browser on it.
- Only a wallet read in full counts. A refusal, a wrong address, a wallet already read and a failed read never count.
- A busy wallet's report uses at most 1,000 CoinGecko calls a day. At that point it opens with the trades checked so far and goes on by itself the next day.
- Across all visitors, Tare stops calling CoinGecko after 4,000 calls a day and the Solana node after 200,000. New wallets are then told when to come back. Wallets already read still open.
- Daily limits reset at 00:00 UTC. The hourly limit resets at the start of each hour.

The numbers above are the defaults. Settings lists the variables that change them.

## Development

Go 1.26 and Node 22.12 or later.

```sh
# Go tests. The tests that need a database skip without TARE_TEST_DSN.
# Any scratch Postgres 16 will do. Each test makes and drops its own schema.
cd core && TARE_TEST_DSN='postgres://USER:PASSWORD@127.0.0.1:5432/DBNAME?sslmode=disable' go test -timeout 30m ./...

# Web checks and build
cd web && npm ci && npm run check && npm run check:dashes && npm run build

# Plain-words check over what users read
make copy-lint
```

`core/cmd/feescan` lists the accounts that trades paid outside the trade, to help name trading apps. It reads a Tare database from `TARE_DSN`: `cd core && TARE_DSN=... go run ./cmd/feescan`.

The web dev server runs on http://127.0.0.1:5801. It sends `/api` to the Go app on 127.0.0.1:18801 (`TARE_DEV_API` changes that address):

```sh
cd web && npm run dev
cd core && DATABASE_URL=... TARE_ADDR=127.0.0.1:18801 COINGECKO_API_KEY=... go run ./cmd/tare
```

`web/` is Svelte 5, Vite and TypeScript. Its shared parts come from `../platform/ui/src`.

## Licence

Apache License 2.0. See [LICENSE](LICENSE).
