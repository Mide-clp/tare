<!--
  ExampleAnswer (HANDOFF section 4, Start): a finished answer for the sample wallet, so a newcomer sees what Tare gives
  back before pasting anything. The shared CostCard (it names, orders and rounds the parts, legend above the bar): the
  figure, "$N, or X% of what it traded" and how many trades, the "Sample wallet" chip and its period at the right;
  "Open the sample wallet" (left out with link={false}, when the page's own button already goes there) and the
  CoinGecko line under the bar; then a tip from the sample's own size bands.
  Reads GET /api/wallets/{id}/costs for the sample report (the wallet with demo: true; its id is "demo"): totals
  (priced, cost_sol, cost_usd, cost_bps, impact_sol, timing_sol, impact_timing_joined_sol, fees_sol), by_size, range.
-->
<script lang="ts">
  import { pct } from '../../lib/format';
  import { CoinGeckoAttribution } from '@platform/ui/components';
  import Icon from '../../lib/components/Icon.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';
  import Tip from '../../lib/components/Tip.svelte';
  import CostCard, { type CostPart } from '../../lib/components/CostCard.svelte';
  import { session } from '../../lib/session.svelte';
  import { router } from '../../lib/router.svelte';
  import { ApiError } from '../../lib/api';
  import { plural, sol, usd, windowWords } from '../../lib/format';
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
  // The parts as they are; CostCard names them, folds a negative one and rounds them to add up at the figure's decimals.
  const parts = $derived<CostPart[]>(t ? [
    { key: 'impact', value: t.impact_sol ?? 0 },
    { key: 'timing', value: t.timing_sol ?? 0 },
    { key: 'joined', value: t.impact_timing_joined_sol ?? 0 },
    { key: 'fees', value: t.fees_sol ?? 0 },
  ] : []);

  /** One sentence on how to pay less, from the sample's size bands: where most of the cost sat, and a cheaper size. */
  const tip = $derived.by(() => {
    const bands = (costs?.by_size ?? []).filter((b) => b.n > 0 && b.median_bps != null);
    const total = bands.reduce((a, b) => a + b.cost_sol, 0);
    if (!bands.length || total <= 0) return null;
    const top = bands.reduce((a, b) => (b.cost_sol > a.cost_sol ? b : a));
    const cheaper = bands.filter((b) => b.lo < top.lo && (b.median_bps ?? Infinity) < (top.median_bps ?? 0)).sort((a, b) => a.lo - b.lo)[0];
    const lead = `Its trades of ${bandWords(top)} lost about ${pct(top.median_bps)} each to trading costs.`;
    return cheaper ? `${lead} Its trades of ${bandWords(cheaper)} lost about ${pct(cheaper.median_bps)}. Smaller trades cost it less.` : lead;
  });

  function open() {
    if (!sample) return;
    session.useWallet(sample.id);
    router.go('#/costs');
  }
</script>

{#snippet chip()}
  <span class="ex-head"><StateChip tone="muted" icon="box">Sample wallet</StateChip>{#if costs}<span class="muted">{windowWords(costs.range.from, costs.range.to)}</span>{/if}</span>
{/snippet}

{#snippet foot()}
  {#if link}<button type="button" class="lnk" onclick={open}>See the sample wallet's trades <Icon name="arrow-right" size={14} /></button>{:else}<span></span>{/if}
  <CoinGeckoAttribution variant="compact" />
{/snippet}

{#if sample}
  <div class="example">
    {#if error}
      <section class="card ex-err" aria-label="The sample wallet's answer">
        <div class="ex-head"><StateChip tone="muted" icon="box">Sample wallet</StateChip></div>
        <div class="err" role="alert">
          <p class="err-t"><Icon name="triangle-alert" size={16} />The sample wallet did not load</p>
          <p>{error}</p>
          <button type="button" class="lnk" onclick={() => (tries += 1)}>Try again</button>
        </div>
      </section>
    {:else}
      {#if t && costs}<p class="ex-lead">Trading cost this sample wallet {sol(t.cost_sol)} on {plural(t.swaps, 'trade')}, {windowWords(costs.range.from, costs.range.to).replace(/^./, (c) => c.toLowerCase()).replace(/^(\d)/, 'from $1')}.</p>{/if}
      <CostCard label="The sample wallet's answer" value={t?.cost_sol ?? null} {parts}
        sub={t ? [`${usd(t.cost_usd, Math.abs(t.cost_usd ?? 0) < 100 ? 2 : 0)}, or ${pct(t.cost_bps)} of the SOL it traded`] : []}
        note={chip} foot={t ? foot : undefined} />
      {#if tip}<Tip>{tip}</Tip>{/if}
    {/if}
  </div>
{/if}

<style>
  .example { display: flex; flex-direction: column; gap: 12px; }
  .ex-head { display: inline-flex; align-items: center; gap: 10px; font-size: var(--text-small); flex-wrap: wrap; }
  .ex-err { padding: 24px; display: flex; flex-direction: column; gap: 10px; }
  .err { max-width: none; }
  .lnk { background: none; padding: 0; font: inherit; font-weight: 500; display: inline-flex; align-items: center; gap: 4px; }
</style>
