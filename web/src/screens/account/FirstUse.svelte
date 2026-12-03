<!--
  Account for a new user (HANDOFF section 5, as=new): signed in, nothing saved yet. One example row (the sample
  report, from the API: its label, trades and cost) shows what a saved wallet looks like, then one field to save the
  first wallet. Reads session.wallets (the demo report) and GET /api/wallets/{id}/costs for its cost.
-->
<script lang="ts">
  import Page from '../../lib/components/Page.svelte';
  import Lede from '../../lib/components/Lede.svelte';
  import Icon from '../../lib/components/Icon.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';
  import { session } from '../../lib/session.svelte';
  import { pct, plural, short, windowWords } from '../../lib/format';
  import type { Wallet } from '../../lib/api';
  import { costsOf, type Costs } from '../start/reports';
  import AddWallet from './AddWallet.svelte';

  let { onsaved }: { onsaved?: (w: Wallet) => void } = $props();
  const sample = $derived(session.wallets.find((w) => w.demo) ?? null);
  let costs = $state<Costs | null>(null);
  $effect(() => {
    const w = sample;
    if (!w) return;
    let live = true;
    costsOf(w).then((c) => { if (live) costs = c; }).catch(() => {});
    return () => { live = false; };
  });
</script>

<Page>
  {#snippet lede()}<Lede kicker={['Account', `Signed in as ${short(session.me?.address)}`]} sentence="Welcome. Save a wallet and Tare keeps track of what its trades cost." />{/snippet}
  <div class="solo">
    <section class="card acct-card" aria-labelledby="fu-t">
      <h2 id="fu-t">Your saved wallets will look like this</h2>
      {#if sample}
        <div class="ex" aria-label="An example, not your data">
          <span class="ex-chip"><StateChip tone="muted" icon="box">Example</StateChip></span>
          <div class="ex-r">
            <span class="av"><Icon name="wallet" size={14} /></span>
            <span class="ex-n"><b>{sample.label || 'Sample wallet'}</b><small>{plural(sample.swaps_found, 'trade')}{#if sample.window_from}, {windowWords(sample.window_from, sample.window_to)}{/if}</small></span>
            <span class="no-hand"><StateChip tone="muted" icon="box">Sample</StateChip></span>
            {#if costs?.totals.cost_bps != null}<span class="fig is-tare ex-c">{pct(costs.totals.cost_bps)} cost</span>{:else}<span class="ring" role="img" aria-label="Loading"></span>{/if}
          </div>
        </div>
      {/if}
      <AddWallet large {onsaved} />
    </section>
    <p class="foot"><a class="lnk" href="#/account?tab=data">What Tare keeps about you <Icon name="arrow-right" size={14} /></a></p>
  </div>
</Page>

<style>
  .solo { max-width: 860px; display: flex; flex-direction: column; gap: var(--space-section); }
  .acct-card { padding: var(--space-card); display: flex; flex-direction: column; gap: 16px; }
  .acct-card h2 { margin: 0; font: 600 var(--text-h1)/var(--text-h1-lh) var(--font-sans); letter-spacing: -0.01em; }
  .ex { border: 1px dashed var(--border); border-radius: var(--radius-md); padding: 8px 16px 4px; position: relative; margin-top: 8px; }
  .ex-chip { position: absolute; top: -12px; left: 12px; background: var(--bg-card); border-radius: var(--radius-pill); }
  .ex-r { display: grid; grid-template-columns: 28px minmax(0, 1fr) auto auto; gap: 12px; align-items: center; min-height: 52px; }
  .av { width: 28px; height: 28px; border-radius: var(--radius-pill); background: var(--tare-soft); color: var(--tare-ink); display: inline-flex; align-items: center; justify-content: center; }
  .ex-n b { display: block; font-weight: 500; }
  .ex-n small { color: var(--fg-muted); font-size: var(--text-caption); }
  .ex-c { font-weight: 500; }
  .foot { margin: 0; }
  @media (width < 1024px) {
    .acct-card { padding: 16px; }
    .ex-r { grid-template-columns: 28px minmax(0, 1fr) auto; }
  }
</style>
