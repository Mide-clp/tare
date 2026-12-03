-- Many users (PRODUCT-PRINCIPLES.md): owners, sessions, follows, shares,
-- allowances, per-report call counts, and the queue that bounds each read.

-- A user is a wallet that signed in. Only the address is kept.
create table users (
    id           bigserial primary key,
    address      text not null unique,
    created_at   timestamptz not null default now(),
    last_seen_at timestamptz not null default now(),
    blocked      boolean not null default false,
    stopped      boolean not null default false   -- the user's own stop: their planner never signs
);

-- Other addresses a user proved they hold (signed with), for private reports.
create table user_addresses (
    user_id    bigint not null references users(id) on delete cascade,
    address    text not null,
    proved_at  timestamptz not null default now(),
    primary key (user_id, address)
);

-- Sessions: only the SHA-256 of the cookie value is stored.
create table sessions (
    id_hash      bytea primary key,
    user_id      bigint not null references users(id) on delete cascade,
    created_at   timestamptz not null default now(),
    expires_at   timestamptz not null,
    last_used_at timestamptz not null default now()
);

create table auth_nonces (
    nonce      text primary key,
    address    text not null,
    message    text not null,
    expires_at timestamptz not null,
    used       boolean not null default false
);

-- An owner is a user or an anonymous visitor (the hash of its cookie).
create table follows (
    id           bigserial primary key,
    wallet_id    bigint not null references wallets(id) on delete cascade,
    user_id      bigint references users(id) on delete cascade,
    visitor_hash text,
    label        text,
    created_at   timestamptz not null default now(),
    check ((user_id is null) <> (visitor_hash is null))
);
create unique index follows_user on follows (user_id, wallet_id) where user_id is not null;
create unique index follows_visitor on follows (visitor_hash, wallet_id) where visitor_hash is not null;

alter table wallets
    add column token         text unique,             -- the report's unguessable address in URLs
    add column public        boolean not null default false,  -- shown to anyone with the token, on purpose (the demo)
    add column private_owner bigint references users(id) on delete set null, -- only this user may read it
    add column max_txs       int not null default 1000,
    add column requested_by  text,                    -- owner key of who asked first (allowance accounting)
    add column txs_skipped   int not null default 0;  -- transactions that could not be decoded, left out

create table shares (
    token_hash  bytea primary key,
    wallet_id   bigint not null references wallets(id) on delete cascade,
    user_id     bigint not null references users(id) on delete cascade,
    created_at  timestamptz not null default now(),
    revoked_at  timestamptz
);

-- Allowances: what one owner (user:<id>, visitor:<hash>, ip:<hash>) used in a window.
create table allowances (
    owner      text not null,
    kind       text not null,
    window_start timestamptz not null,
    n          int not null default 0,
    primary key (owner, kind, window_start)
);

-- Calls per report and day, so costs can be counted per user.
create table wallet_calls (
    wallet_id bigint not null references wallets(id) on delete cascade,
    day       date not null,
    source    text not null,
    calls     int not null default 0,
    primary key (wallet_id, day, source)
);

-- Signatures found but not yet fetched: each pipeline step fetches a bounded batch.
create table sig_queue (
    wallet_id  bigint not null references wallets(id) on delete cascade,
    signature  text not null,
    slot       bigint not null,
    block_time timestamptz,
    err        boolean not null default false,
    primary key (wallet_id, signature)
);

-- The demo report is served from a replay set in any mode.
alter table wallets add column source text not null default 'live' check (source in ('live', 'replay'));

-- Recordings of the demo replay set (F7), made by the app on its own.
create table recordings (
    id          bigserial primary key,
    started_at  timestamptz not null default now(),
    finished_at timestamptz,
    status      text not null default 'running' check (status in ('running', 'done', 'failed')),
    note        text,
    folder      text,
    swaps       int,
    priced      int,
    cg_calls    int
);
