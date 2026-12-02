-- The priced-swap pipeline: wallets, their transactions and ledger, swaps,
-- pools, CoinGecko trades and candles, benchmarks and their evidence.
-- Amounts in raw token units are numeric(40,0). Times are UTC.

create table wallets (
    id           bigserial primary key,
    address      text not null unique,
    label        text,
    private      boolean not null default false,
    demo         boolean not null default false,
    window_from  timestamptz,
    window_to    timestamptz,
    cursor_sig   text,
    oldest_sig   text,
    status       text not null default 'queued' check (status in ('queued','reading','pricing','ready','error')),
    status_note  text,
    txs_read     int not null default 0,
    txs_total    int not null default 0,
    swaps_found  int not null default 0,
    viewed_at    timestamptz,
    created_at   timestamptz not null default now(),
    updated_at   timestamptz not null default now()
);

create table txs (
    wallet_id    bigint not null references wallets(id) on delete cascade,
    signature    text not null,
    slot         bigint not null,
    block_time   timestamptz,
    failed       boolean not null default false,
    fee_lamports bigint not null default 0,
    fee_payer    boolean not null default false,
    route        text,
    sol_delta    bigint not null default 0,
    sol_after    bigint,
    raw          jsonb not null,
    raw_hash     text not null,
    fetched_at   timestamptz not null default now(),
    primary key (wallet_id, signature)
);
create index txs_time on txs (wallet_id, block_time);

create table ledger (
    id                bigserial primary key,
    wallet_id         bigint not null references wallets(id) on delete cascade,
    signature         text not null,
    at                timestamptz,
    kind              text not null check (kind in ('swap','transfer_in','transfer_out','fee','tip','rent','other')),
    mint              text not null default '',
    amount_raw        numeric(40,0) not null,
    decimals          int not null default 9,
    counterparty_hash text,
    venue             text
);
create index ledger_wallet on ledger (wallet_id, at);

create table swaps (
    id               bigserial primary key,
    wallet_id        bigint not null references wallets(id) on delete cascade,
    signature        text not null,
    mint             text not null,
    side             text not null check (side in ('buy','sell')),
    token_raw        numeric(40,0) not null,
    token_decimals   int not null,
    quote_mint       text not null,
    quote_raw        numeric(40,0) not null,
    quote_decimals   int not null,
    swap_price       double precision,
    size_usd         double precision,
    slot             bigint not null,
    block_time       timestamptz not null,
    router           text,
    venue            text,
    venue_program    text,
    route_label      text,
    pool_address     text,
    pool_source      text,
    multi_pool       boolean not null default false,
    fee_base         bigint not null default 0,
    fee_priority     bigint not null default 0,
    tip              bigint not null default 0,
    front_end_fee    bigint not null default 0,
    rent_delta       bigint not null default 0,
    status           text not null default 'pending' check (status in ('pending','priced','left_out')),
    left_out_reason  text check (left_out_reason in ('token_to_token','pool_not_found','no_benchmark','failed_tx')),
    estimated_bps    double precision,
    unique (wallet_id, signature, mint)
);
create index swaps_wallet_time on swaps (wallet_id, block_time);
create index swaps_pending on swaps (status) where status = 'pending';

create table tokens (
    mint       text primary key,
    symbol     text,
    name       text,
    decimals   int,
    fetched_at timestamptz
);

create table pools (
    address        text primary key,
    dex            text,
    name           text,
    base_mint      text,
    quote_mint     text,
    reserve_usd    double precision,
    volume_24h_usd double precision,
    created_at     timestamptz,
    fetched_at     timestamptz not null,
    snapshot_hash  text
);

create table token_pools (
    mint         text not null,
    pool_address text not null,
    rank         int not null,
    fetched_at   timestamptz not null,
    primary key (mint, pool_address)
);

create table token_pools_read (
    mint       text primary key,
    fetched_at timestamptz not null,
    pools      int not null
);

create table cg_trades (
    trade_id       text primary key,
    pool_address   text not null,
    tx_hash        text not null,
    block_number   bigint not null,
    block_time     timestamptz not null,
    kind           text not null,
    from_token     text not null,
    to_token       text not null,
    from_amount    double precision not null,
    to_amount      double precision not null,
    price_from_usd double precision,
    price_to_usd   double precision,
    volume_usd     double precision,
    sender_hash    text,
    anomalous      boolean not null default false,
    snapshot_hash  text
);
create index cg_trades_pool on cg_trades (pool_address, block_number);
create index cg_trades_tx on cg_trades (tx_hash);

create table cg_windows (
    pool_address text not null,
    from_ts      timestamptz not null,
    to_ts        timestamptz not null,
    complete     boolean not null default false,
    pages        int not null default 0,
    trades       int not null default 0,
    fetched_at   timestamptz not null default now(),
    primary key (pool_address, from_ts, to_ts)
);

create table cg_candles (
    pool_address  text not null,
    timeframe     text not null,
    currency      text not null,
    ts            timestamptz not null,
    open          double precision,
    high          double precision,
    low           double precision,
    close         double precision,
    volume        double precision,
    snapshot_hash text,
    primary key (pool_address, timeframe, currency, ts)
);

create table candle_windows (
    pool_address text not null,
    timeframe    text not null,
    currency     text not null,
    before_ts    timestamptz not null,
    bars         int not null,
    fetched_at   timestamptz not null default now(),
    primary key (pool_address, timeframe, currency, before_ts)
);

create table benchmarks (
    swap_id              bigint primary key references swaps(id) on delete cascade,
    engine_version       text not null,
    method               text,
    grade                text not null check (grade in ('A','B','C','none')),
    grade_reason         text,
    in_usd               boolean not null default false,
    arrival_trade_id     text,
    arrival_price        double precision,
    arrival_gap_s        double precision,
    shortfall_bps        double precision,
    shortfall_bps_lo     double precision,
    shortfall_bps_hi     double precision,
    comparable_n         int not null default 0,
    comparable_median_bps double precision,
    comparable_mad_bps   double precision,
    impact_bps           double precision,
    timing_bps           double precision,
    fees_bps             double precision,
    total_bps            double precision,
    total_bps_lo         double precision,
    total_bps_hi         double precision,
    joined               boolean not null default false,
    impact_usd           double precision,
    timing_usd           double precision,
    routing_usd          double precision,
    explicit_usd         double precision,
    total_usd            double precision,
    notional_usd         double precision,
    sol_usd              double precision,
    same_slot_flag       boolean not null default false,
    snapshot_hashes      text[] not null default '{}',
    computed_at          timestamptz not null default now()
);

create table benchmark_trades (
    swap_id       bigint not null references swaps(id) on delete cascade,
    trade_id      text not null,
    role          text not null check (role in ('arrival','comparable','other_pool','adjacent','tie')),
    shortfall_bps double precision,
    primary key (swap_id, trade_id, role)
);

create table other_pools (
    swap_id      bigint not null references swaps(id) on delete cascade,
    pool_address text not null,
    cost_bps     double precision not null,
    trades_in_minute int not null,
    primary key (swap_id, pool_address)
);

create table snapshots (
    hash        text primary key,
    url         text not null,
    endpoint    text,
    fetched_at  timestamptz not null,
    source      text not null check (source in ('live','replay')),
    recorded_on date
);

create table source_calls (
    day       date not null,
    source    text not null,
    endpoint  text not null,
    calls     int not null default 0,
    errors    int not null default 0,
    last_at   timestamptz,
    last_error text,
    primary key (day, source, endpoint)
);

create table cg_usage (
    read_at       timestamptz primary key,
    plan          text,
    monthly_limit bigint,
    used          bigint,
    remaining     bigint
);

create table sol_usd (
    minute timestamptz primary key,
    price  double precision not null
);

create table positions (
    wallet_id    bigint not null references wallets(id) on delete cascade,
    mint         text not null,
    state        text not null,
    qty_raw      numeric(40,0) not null,
    decimals     int not null,
    cost_usd     double precision,
    realised_usd double precision,
    mark_usd     double precision,
    marked_at    timestamptz,
    primary key (wallet_id, mint)
);

create table position_log (
    id        bigserial primary key,
    wallet_id bigint not null references wallets(id) on delete cascade,
    mint      text not null,
    signature text not null,
    side      text not null check (side in ('buy','sell','in','out')),
    qty_raw   numeric(40,0) not null,
    decimals  int not null,
    usd       double precision,
    at        timestamptz not null,
    unique (wallet_id, mint, signature, side)
);

create table reader_runs (
    id         bigserial primary key,
    wallet_id  bigint not null references wallets(id) on delete cascade,
    kind       text not null,
    started_at timestamptz not null default now(),
    finished_at timestamptz,
    txs_read   int not null default 0,
    error      text
);

create table app_state (
    key   text primary key,
    value jsonb not null
);
