# Tare

Tare shows where your Solana trading makes and loses money, and what each trade really cost you.

## What it does

- Paste a wallet address. Tare reads the wallet's trades from Solana and pairs each buy with its sale.
- It shows what the wallet made or lost, and where: by hold time, trade size, time of day, token age and trading app.
- It compares each trade with the price other people got in the same pool at that moment. That gives what trading cost: slippage (price impact and delay) plus fees and tips.
- It checks your selling against simple exits, such as selling after 1 hour or at +50%, and tells you which exit would have suited you.
- Plan a trade shows what a trade of a given size would cost now, and whether splitting it would cost less.
- Tare never holds your key and never sends anything to Solana.

![Review: what the buys since sold made or lost, and how much of it was slippage, fees and tips](screenshots/review.png)

The wallet's address is blurred in this picture.

## What you need

- Docker, and Docker Compose 2.24.4 or later. The compose files use `env_file` with `required` and `!override`, which need that version.
- A CoinGecko API key with on-chain pool trade history (the Analyst plan or higher). Required. Get it at https://www.coingecko.com/en/api/pricing.
- A Solana mainnet RPC address, from any RPC provider. Optional, but recommended. Without it Tare reads from Solana's public node, which is slow.
- An admin token. Optional. It turns on the operator controls.

Tare reads each key from a one-line file in the keys folder (`./data/keys` by default):

| File | What goes in it |
| --- | --- |
| `coingecko_api_key` | Your CoinGecko API key. |
| `solana_rpc_url` | Your Solana RPC address. |
| `tare_admin_token` | A long random string of your choice. |

Tare reads a file again before each use, so you can add or change a key while it runs. An empty file counts as missing. Until the CoinGecko key is there, Tare shows one setup page that names it. It checks every 5 seconds and starts by itself once the key arrives.

## Run it

With the bundled Postgres, which keeps its data in `./data`:

```sh
git clone <this repo> tare && cd tare
cp .env.example .env                 # then set POSTGRES_PASSWORD in .env
mkdir -p data/keys
printf '%s' 'YOUR_COINGECKO_KEY' > data/keys/coingecko_api_key
docker compose up --build -d
```

Open http://127.0.0.1:8801. On first start Tare makes its database tables itself. There is nothing to run by hand.

With your own Postgres, uncomment these two lines in `.env` and fill in your database, then run the same `docker compose up --build -d`:

```sh
COMPOSE_FILE=compose.yaml:compose.db-external.yaml
DATABASE_URL=postgres://USER:PASSWORD@HOST:5432/DBNAME?sslmode=require
```

No Postgres container starts. The database user must be able to create tables. A database on the same machine is reached as `host.docker.internal`.

To run a second copy beside the first, set another `TARE_PORT` and `TARE_COMPOSE_PROJECT` in its `.env`.

Everything Tare keeps is in `./data`: the database, the keys and the share pictures. To back it up, stop the stack and copy the folder. Or run `docker compose exec postgres pg_dump -U tare tare > tare.sql` while it runs.

## Settings

Put these in `.env`. Docker Compose reads the ones marked *compose*. The app reads the rest.

| Variable | What it does | Default | Required |
| --- | --- | --- | --- |
| `POSTGRES_PASSWORD` | Password of the bundled Postgres. *compose* | none | Yes |
| `DATA_DIR` | Folder for the database and the files Tare writes. *compose* | `./data` | No |
| `KEYS_DIR` | Folder of the key files. *compose* | `./data/keys` | No |
| `TARE_PORT` | Port on 127.0.0.1 that Tare answers on. *compose* | `8801` | No |
| `TARE_COMPOSE_PROJECT` | Compose project name. Change it to run a second copy. *compose* | `tare` | No |
| `TARE_IMAGE` | Name of the image that is built. *compose* | `tare:local` | No |
| `COMPOSE_FILE` | Set to `compose.yaml:compose.db-external.yaml` to use your own Postgres. *compose* | bundled Postgres | No |
| `DATABASE_URL` | Your own Postgres. Used with the line above. With the bundled Postgres, compose sets it. | set by compose | With your own Postgres |
| `DATABASE_WAIT` | How long Tare waits for the database at start. | `2m` | No |
| `COINGECKO_API_KEY` | CoinGecko key, instead of the key file. | the key file | No |
| `SOLANA_RPC_URL` | Solana RPC address, instead of the key file. | the public node | No |
| `TARE_ADMIN_TOKEN` | Admin token, instead of the key file. | the key file | No |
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
| `TARE_PUBLIC_MODE` | Set `true` when Tare is open to the public. | `false` | No |
| `TARE_SECURE_COOKIES` | Set `true` behind HTTPS. | `false` | No |
| `TARE_TRUST_PROXY` | Set `true` behind a reverse proxy. The visitor's address is then the last `X-Forwarded-For` entry. | `false` | No |

Inside the container compose also sets `TARE_ADDR` (`:8801`), `TARE_DATA` (`/data`), `TARE_WEB_DIR` (`/app/web`) and a `_FILE` variable for each key file. You do not need to change these.

## Operator controls

Tare has no admin pages. The operator controls are API only. To turn them on, put a long random token in `data/keys/tare_admin_token` and send it as a bearer token. Without that file, or with another token, every control answers 404.

```sh
T=$(cat data/keys/tare_admin_token)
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

## Data sources

- **CoinGecko and GeckoTerminal.** Every price comes from CoinGecko's on-chain API: other people's trades in the same pool, the pool's minute and hour candles, pool details, a token's pools, today's token prices, and CoinGecko's own list of the wallet's trades to check Tare's reading against. Where this data shows, the page says "On-chain data provided by GeckoTerminal", linked to GeckoTerminal. Prices and coins say "Price data by CoinGecko".
- **Solana.** Tare reads the wallet's trades, fees and tips, and a token's records from a Solana mainnet node. The pages credit what it read there to Solana. Signing in is a signed message, never a transaction.
- **Jupiter.** Plan a trade asks Jupiter's free quote API (`lite-api.jup.ag`, no key) for the same trade, as a second source. It is a quote only. Nothing is signed or sent.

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
