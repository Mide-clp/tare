<!--
  The report the user just asked for, while Tare makes it (HANDOFF section 5, Check a wallet: queued, reading, error).
  Polls GET /api/wallets/{id} every 2 s until it is ready or failed: status, queue_position, txs_read, txs_total,
  swaps_found, swaps_priced, max_txs, status_note. "Try again" on a failed read is POST /api/wallets/{id}/refresh.
  Ready: "Open the report" picks it for the wallet pages and goes to What it cost.
-->
<script lang="ts">
  import { Button } from '@platform/ui/components';
  import Icon from '../../lib/components/Icon.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';
  import { api, ApiError, getWallet, seg, type Wallet } from '../../lib/api';
  import { session } from '../../lib/session.svelte';
  import { shell } from '../../lib/shell/shell.svelte';
  import { router } from '../../lib/router.svelte';
  import { toast } from '../../lib/toast.svelte';
  import { num, plural, short } from '../../lib/format';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import { statusLook, working } from './reports';

  let { id, initial = null, onclose, onchange }: { id: string; initial?: Wallet | null; onclose?: () => void; onchange?: (w: Wallet) => void } = $props();

  let w = $state<Wallet | null>(null);
  let error = $state<string | null>(null);
  let retrying = $state(false);
  let tick = $state(0);
  $effect(() => { if (initial && initial.id === id && !w) w = initial; });

  $effect(() => {
    const rid = id;
    void tick;
    let live = true;
    let t: ReturnType<typeof setTimeout> | undefined;
    const ctl = new AbortController();
    async function poll() {
      try {
        const next = await getWallet(rid, { signal: ctl.signal });
        if (!live) return;
        const was = w?.status;
        w = next; error = null; onchange?.(next);
        if (was && was !== next.status && next.status === 'ready') void session.refresh();
        if (working(next)) t = setTimeout(poll, 2000);
      } catch (e) {
        if (!live || (e as Error).name === 'AbortError') return;
        error = e instanceof ApiError ? e.message : 'Tare did not answer. Try again.';
        if (!(e instanceof ApiError) || e.status === 0 || e.status >= 500) t = setTimeout(poll, 5000);
      }
    }
    void poll();
    return () => { live = false; clearTimeout(t); ctl.abort(); };
  });

  const look = $derived(w ? statusLook(w) : null);
  const name = $derived(w ? w.label || short(w.address) : '');
  const frac = $derived.by(() => {
    if (!w) return null;
    if (w.status === 'reading') return w.txs_total > 0 ? Math.min(1, w.txs_read / w.txs_total) : null;
    if (w.status === 'pricing') return w.swaps_found > 0 ? Math.min(1, w.swaps_priced / w.swaps_found) : null;
    if (w.status === 'ready') return 1;
    return null;
  });
  const you = $derived(!!w?.yours && !w?.demo);
  const noTrades = $derived(!!w && w.status === 'ready' && w.swaps_found === 0);
  const partial = $derived(!!w && w.status === 'ready' && (w.swaps_unchecked ?? 0) > 0);
  const title = $derived(!w ? 'Checking this wallet'
    : w.status === 'queued' ? `Waiting to check ${name}`
    : w.status === 'reading' || w.status === 'pricing' ? `Reading ${name}`
    : noTrades ? ((w.txs_total || w.txs_read) ? `Tare read this wallet's last ${plural(w.txs_total || w.txs_read, 'transaction')} and found no trades in them.` : 'This wallet has no transactions on Solana, so there is nothing to check.')
    : w.status === 'ready' && w.swaps_priced === 0 && w.swaps_too_small > 0 && w.swaps_too_small >= w.swaps_found - (w.swaps_unchecked ?? 0)
      ? `Tare found ${plural(w.swaps_found, 'trade')}, all under 0.01 SOL. That is too small to check prices on, so only their fees are counted.`
    : partial ? `${num(w.swaps_priced)} of ${plural(w.swaps_found, 'trade')} checked`
    : w.status === 'ready' ? (you ? 'Your report is ready' : 'The report is ready')
    : w.status === 'error' ? 'This wallet could not be read just now'
    : 'Checking this wallet');

  // Measured on the preview, 4 Dec 2026 (product review 4, B5): 39 transactions were ready in 50 seconds, 1,000 in
  // 6 minutes 42; the first priced trade came in 11 to 38 seconds. So: about 30 seconds plus 0.37 s a transaction for
  // the whole report, promised only once the count is known; before that, only the first trades.
  const mins = (secs: number) => { const m = Math.max(1, Math.round(secs / 60)); return m === 1 ? 'a minute' : `${m} minutes`; };
  function etaWords(x: Wallet): string {
    const total = x.txs_total;
    if (x.status === 'queued' || (x.status === 'reading' && x.swaps_priced === 0)) {
      return total ? `Your first trades show in under a minute. The full report takes about ${mins(30 + 0.37 * total)}.` : 'Your first trades show in under a minute.';
    }
    if (x.status === 'reading' && !total) return 'Your first trades are showing.';
    if (x.status === 'reading') return `About ${mins(30 + 0.37 * Math.max(0, (total ?? 0) - x.txs_read))} left.`;
    const priceLeft = Math.max(0, (x.swaps_found || 0) - (x.swaps_priced || 0));
    return `About ${mins(30 + 2 * priceLeft)} left.`;
  }

  function open() {
    if (!w) return;
    session.useWallet(w.id, w);
    router.go('#/costs');
  }
  async function retry() {
    if (!w) return;
    retrying = true;
    try {
      w = await api.post<Wallet>(`/api/wallets/${seg(w.id)}/refresh`);
      toast('Trying again.');
      tick += 1;
    } catch (e) {
      toast(e instanceof ApiError ? e.message : 'That did not work. Try again.');
    } finally { retrying = false; }
  }
</script>

<section class="card prog-card" aria-label="The wallet you asked for" data-status={w?.status ?? 'loading'}>
  {#if w?.status === 'error'}
    <div class="err" role="alert">
      <p class="err-t"><Icon name="triangle-alert" size={16} />{title}</p>
      <p>{w.status_note || "Tare could not read this wallet's transactions just now. Try again."}</p>
      <Button variant="neutral" glyph="rotate-cw" pending={retrying} pendingLabel="Trying" onclick={retry}>Try again</Button>
    </div>
  {:else}
    <div class="pc-head">
      <h2 class="card-t" aria-live="polite">{title}</h2>
      {#if look}<StateChip tone={look.tone} icon={look.icon}>{look.word}</StateChip>{/if}
    </div>

    {#if !w}
      <p class="note">{#if error}{error}{:else}<span class="ring" role="img" aria-label="Loading"></span> Loading{/if}</p>
    {:else if w.status === 'queued'}
      <p class="note">{w.queue_position ? `Tare is checking ${plural(w.queue_position, 'wallet')} before yours.` : 'Yours is next.'} {etaWords(w)} You can leave this page.</p>
    {:else}
      {#if w.status !== 'ready'}<p class="note">{etaWords(w)} You can leave this page.</p>{/if}
      {#if w.status === 'reading' && !w.txs_total}<p class="note"><span class="ring" role="img" aria-label="Loading"></span> Finding this wallet's transactions.</p>{/if}
      <div class="bar" class:busy={frac == null} role="progressbar" aria-label={title} aria-valuemin={0} aria-valuemax={100} aria-valuenow={frac == null ? undefined : Math.round(frac * 100)}>
        <span style:width={frac == null ? undefined : `${frac * 100}%`}></span>
      </div>
      <dl class="rows">
        <div class="rows-r"><dt>Transactions read<HelpMark label="Transactions read" kind="figure" /></dt><dd><span class="fig">{num(w.txs_read)}</span>{#if w.txs_total}<span class="muted">of {num(w.txs_total)}</span>{/if}</dd></div>
        <div class="rows-r"><dt>Trades found<HelpMark label="Trades found" kind="figure" /></dt><dd class="fig">{num(w.swaps_found)}</dd></div>
        <div class="rows-r"><dt>Prices checked<HelpMark label="Prices checked" kind="figure" /></dt><dd><span class="fig">{num(w.swaps_priced)}</span>{#if w.swaps_found}<span class="muted">of {num(w.swaps_found)}{#if w.status === 'ready' && w.swaps_too_small} · {num(w.swaps_too_small)} too small to measure{/if}</span>{/if}</dd></div>
      </dl>
      {#if w.max_txs && w.txs_total >= w.max_txs}
        <p class="note">Tare reads the latest {num(w.max_txs)} transactions of a wallet.</p>
      {/if}
      {#if w.status !== 'ready' && w.swaps_priced > 0}
        <div class="pc-act">
          <Button variant="neutral" glyph="arrow-right" onclick={open}>Open the {plural(w.swaps_priced, 'trade')} checked so far</Button>
        </div>
      {/if}
      {#if partial}
        <p class="note">{session.me?.signed_in ? `The other ${plural(w.swaps_unchecked, 'trade')} are checked when this report is next read.` : `Tare checked the first ${plural(w.swaps_priced, 'trade')}. Sign in and it checks the other ${num(w.swaps_unchecked ?? 0)}.`}</p>
      {/if}
      {#if noTrades}
        <div class="pc-act">
          {#if onclose}<Button variant="primary" onclick={onclose}>Check another wallet</Button>{/if}
        </div>
      {:else if w.status === 'ready'}
        <div class="pc-act">
          <Button variant="primary" glyph="arrow-right" onclick={open}>See what it cost</Button>
          {#if partial && !session.me?.signed_in}<Button variant="neutral" glyph="circle-user" onclick={() => (shell.signIn = true)}>Sign in with a Solana wallet</Button>{/if}
          {#if onclose}<Button variant="ghost" onclick={onclose}>Check another wallet</Button>{/if}
        </div>
      {/if}
    {/if}
  {/if}
</section>

<style>
  .prog-card { padding: var(--space-card); }
  .prog-card[data-status="error"] { padding: 0; border: 0; background: none; box-shadow: none; }
  .prog-card .err { max-width: none; }
  .pc-head { display: flex; justify-content: space-between; align-items: flex-start; gap: 12px; }
  .note { margin: 0; display: flex; gap: 8px; align-items: center; }
  .bar { height: 8px; border-radius: 4px; background: var(--bg-sunk); margin: 14px 0 8px; overflow: hidden; position: relative; }
  .bar span { display: block; height: 100%; background: var(--primary); border-radius: 4px; }
  .bar.busy span { width: 30%; }
  @media (prefers-reduced-motion: no-preference) {
    .bar span { transition: width 320ms var(--ease-in-place, ease); }
    .bar.busy span { animation: pc-slide 1.4s ease-in-out infinite; }
  }
  @keyframes pc-slide { from { transform: translateX(-100%); } to { transform: translateX(340%); } }
  .pc-act { display: flex; gap: 8px; flex-wrap: wrap; margin-top: 16px; }
  @media (width < 1024px) {
    .pc-act { flex-direction: column; }
    .pc-act :global(.btn-wrap), .pc-act :global(.btn) { width: 100%; }
  }
</style>
