<!--
  ExampleAnswer (HANDOFF section 4, Start): a finished answer for the sample wallet, so a newcomer sees what Tare gives
  back before pasting anything. Card: the "Sample wallet" chip and its period; the headline; the split bar; the legend
  (the cost parts' names from costs/data.ts PART_WORDS); a tip from the sample's own size bands; "Open the sample
  wallet" (left out with link={false}, when the page's own button already goes there) and the CoinGecko line.
  Reads GET /api/wallets/{id}/costs for the sample report (the wallet with demo: true; its id is "demo"): totals
  (priced, cost_sol, cost_usd, cost_bps, impact_sol, timing_sol, impact_timing_joined_sol, fees_sol), by_size, range.
-->
<script lang="ts">
  import { CoinGeckoAttribution } from '@platform/ui/components';
  import Icon from '../../lib/components/Icon.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';
  import Tip from '../../lib/components/Tip.svelte';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import { session } from '../../lib/session.svelte';
  import { router } from '../../lib/router.svelte';
  import { ApiError } from '../../lib/api';
  import { num, usd, windowWords, THIN } from '../../lib/format';
  import { helpKey, type HelpKey } from '../../lib/copy/help';
  import { pct, solD, partWords } from '../figures';
  import { PART_WORDS } from '../costs/data';
  import { bandWords, costsOf, type Costs } from './reports';

  let { link = true }: { link?: boolean } = $props();

  const sample = $derived(session.wallets.find((w) => w.demo) ?? null);
  let costs = $state<Costs | null>(null);
  let error = $state<string | null>(null);
  let tries = $state(0);

  $effect(() => {
    const w = sample;
    void tries;
    if (!w) return;
    let live = true;
    error = null;
    costsOf(w).then((c) => { if (live) costs = c; }).catch((e) => { if (live) error = e instanceof ApiError ? e.message : 'Tare could not load the sample wallet.'; });
    return () => { live = false; };
  });

  const t = $derived(costs?.totals ?? null);
  type Part = { key: string; label: string; value: number };
  const parts = $derived.by<Part[]>(() => {
    if (!t) return [];
    const all: Part[] = [
      { key: 'impact', label: PART_WORDS.impact, value: t.impact_sol ?? 0 },
      { key: 'timing', label: PART_WORDS.timing, value: t.timing_sol ?? 0 },
      { key: 'joined', label: PART_WORDS.joined, value: t.impact_timing_joined_sol ?? 0 },
      { key: 'fees', label: PART_WORDS.fees, value: t.fees_sol ?? 0 },
    ];
    return all.filter((p) => p.key !== 'joined' || p.value > 0);
  });
  const sum = $derived(parts.reduce((a, p) => a + Math.max(0, p.value), 0));
  // Parts take the total's decimals; a part too small for them reads "under 0.01".
  const d = $derived(solD(t?.cost_sol));
  const solWords = (x: number) => partWords(x, d);
  // The help sentence for a part: its own label, else the name the copy file still has for it.
  const OLD: Record<string, HelpKey> = { impact: 'Your size moved the price', timing: 'Price moved while waiting', joined: 'Size and waiting, not told apart', fees: 'Fees and tips' };
  const helpOf = (p: Part): HelpKey | undefined => (helpKey(p.label, 'costs', 'legend') ? undefined : OLD[p.key]);

  /** One sentence on how to pay less, from the sample's size bands: where most of the cost sat, and a cheaper size. */
  const tip = $derived.by(() => {
    const bands = (costs?.by_size ?? []).filter((b) => b.n > 0 && b.median_bps != null);
    const total = bands.reduce((a, b) => a + b.cost_sol, 0);
    if (!bands.length || total <= 0) return null;
    const top = bands.reduce((a, b) => (b.cost_sol > a.cost_sol ? b : a));
    const cheaper = bands.filter((b) => b.lo < top.lo && (b.median_bps ?? Infinity) < (top.median_bps ?? 0)).sort((a, b) => a.lo - b.lo)[0];
    const lead = `Trades of ${bandWords(top)} lost about ${pct(top.median_bps)} each.`;
    return cheaper ? `${lead} Trades of ${bandWords(cheaper)} lost about ${pct(cheaper.median_bps)}. Smaller trades would have cost less.` : lead;
  });

  function open() {
    if (!sample) return;
    session.useWallet(sample.id);
    router.go('#/costs');
  }
</script>

{#if sample}
  <section class="card example" aria-label="The sample wallet's answer">
    <div class="ex-head">
      <StateChip tone="muted" icon="box">Sample wallet</StateChip>
      {#if costs}<span class="muted">{windowWords(costs.range.from, costs.range.to)}</span>{/if}
    </div>
    {#if t && t.cost_sol != null}
      <p class="ex-t">{num(t.priced)} trades lost <span class="fig is-tare">{num(t.cost_sol, d)}{THIN}SOL</span> to costs</p>
      <p class="ex-sub">{usd(t.cost_usd, Math.abs(t.cost_usd ?? 0) < 100 ? 2 : 0)}, or {pct(t.cost_bps)} of what it traded</p>
      <div class="ex-bar" role="img" aria-label={'Split: ' + parts.map((p) => `${p.label} ${solWords(p.value)} SOL`).join(', ')}>
        {#each parts as p (p.key)}<span class="ex-p ex-{p.key}" style:flex-grow={sum > 0 ? Math.max(0, p.value) / sum : 0}></span>{/each}
      </div>
      <ul class="ex-legend">
        {#each parts as p (p.key)}
          <li><span class="sw ex-{p.key}"></span><span>{p.label}<HelpMark label={p.label} kind="legend" screen="costs" key={helpOf(p)} /></span><b class="fig">{solWords(p.value)}{THIN}SOL</b></li>
        {/each}
      </ul>
      {#if tip}<Tip>{tip}</Tip>{/if}
      <div class="ex-foot" class:no-link={!link}>
        {#if link}<button type="button" class="lnk" onclick={open}>Open the sample wallet <Icon name="arrow-right" size={14} /></button>{/if}
        <CoinGeckoAttribution variant="compact" />
      </div>
    {:else if error}
      <div class="err" role="alert">
        <p class="err-t"><Icon name="triangle-alert" size={16} />The sample wallet did not load</p>
        <p>{error}</p>
        <button type="button" class="lnk" onclick={() => (tries += 1)}>Try again</button>
      </div>
    {:else}
      <div class="ex-wait" aria-busy="true" aria-label="Loading the sample wallet">
        <span class="bone w60"></span><span class="bone w40"></span><span class="bone bar"></span><span class="bone w80"></span>
      </div>
    {/if}
  </section>
{/if}

<style>
  .example { padding: 24px; display: flex; flex-direction: column; gap: 10px; }
  .ex-head { display: flex; align-items: center; gap: 10px; font-size: var(--text-small); flex-wrap: wrap; }
  .ex-t { margin: 6px 0 0; font: 600 24px/32px var(--font-sans); letter-spacing: -0.01em; }
  .ex-t .fig { font-weight: 600; }
  .ex-sub { margin: -6px 0 0; color: var(--fg-muted); }
  .ex-bar { display: flex; gap: 2px; height: 16px; border-radius: 8px; overflow: hidden; margin: 8px 0 2px; background: var(--bg-sunk); }
  .ex-p { display: block; min-width: 0; flex-basis: 0; }
  .ex-impact { background: var(--tare); }
  .ex-timing { background: var(--tare-2); }
  .ex-fees { background: var(--tare-3); }
  /* Swaps where the size and the wait could not be told apart: both hues, striped, and named in the legend. */
  .ex-joined { background: repeating-linear-gradient(135deg, var(--tare) 0 3px, var(--tare-2) 3px 6px); }
  .ex-legend { display: flex; flex-wrap: wrap; gap: 6px 24px; margin: 0; padding: 0; list-style: none; font-size: var(--text-small); color: var(--fg-muted); }
  .ex-legend li { display: inline-flex; align-items: center; gap: 8px; }
  .ex-legend b { color: var(--fg); font-weight: 500; }
  .ex-foot { display: flex; justify-content: space-between; align-items: center; gap: 12px; flex-wrap: wrap; margin-top: 6px; padding-top: 14px; border-top: 1px solid var(--border-subtle); }
  .ex-foot.no-link { justify-content: flex-end; }
  .ex-foot .lnk { background: none; padding: 0; font: inherit; font-weight: 500; }
  .err { max-width: none; }
  .ex-wait { display: flex; flex-direction: column; gap: 12px; padding: 6px 0 4px; }
  .bone { display: block; height: 14px; border-radius: 7px; background: var(--bg-sunk); }
  .bone.w60 { width: 60%; height: 24px; } .bone.w40 { width: 40%; } .bone.w80 { width: 80%; } .bone.bar { height: 16px; border-radius: 8px; }
  @media (prefers-reduced-motion: no-preference) { .bone { animation: ex-pulse 1.6s ease-in-out infinite; } }
  @keyframes ex-pulse { 50% { opacity: 0.55; } }
  @media (width < 1024px) {
    .example { padding: 18px; }
    .ex-t { font-size: 20px; line-height: 28px; }
    .ex-legend { flex-direction: column; }
  }
</style>
