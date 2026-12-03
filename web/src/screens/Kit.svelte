<!--
  Kit (#/kit, dev server only; never in the build): every shared component with example props, laid out as a page
  so the shell and the parts can be compared with the prototype. The figures here are examples for building screens,
  not data: real screens take every figure from the API.
-->
<script lang="ts">
  import { Button, CoinGeckoAttribution } from '@platform/ui/components';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Fig from '../lib/components/Fig.svelte';
  import CostCard from '../lib/components/CostCard.svelte';
  import CostBar from '../lib/components/CostBar.svelte';
  import Stage from '../lib/components/Stage.svelte';
  import Table from '../lib/components/Table.svelte';
  import Disclosure from '../lib/components/Disclosure.svelte';
  import Tip from '../lib/components/Tip.svelte';
  import StateChip from '../lib/components/StateChip.svelte';
  import DetailPanel from '../lib/components/DetailPanel.svelte';
  import HelpMark from '../lib/components/HelpMark.svelte';
  import HelpTerm from '../lib/components/HelpTerm.svelte';
  import ChartMark from '../lib/components/ChartMark.svelte';
  import { toast } from '../lib/toast.svelte';

  type Row = { id: string; when: string; token: string; size: number; impact: number; timing: number; fees: number; sure: string };
  const rows: Row[] = Array.from({ length: 6 }, (_, i) => ({
    id: `ex${i}`, when: `${i + 3} Nov 14:0${i}`, token: ['EXA', 'EXB', 'EXC'][i % 3], size: 0.5 + i * 1.3,
    impact: 40 + i * 17, timing: 30 + ((i * 23) % 70), fees: 12 + i * 3, sure: ['A', 'B', 'C'][i % 3],
  }));
  let pick = $state<Row>(rows[0]);
  let sheet = $state(false);
  let tab = $state('every');
  let kw = $state(0), kh = $state(0);
  const dots = Array.from({ length: 60 }, (_, i) => ({ x: 40 + ((i * 97) % 600), y: 40 + ((i * 53) % 230) }));
</script>

<Page>
  {#snippet lede()}
    <Lede kicker={['Example wallet', 'Examples for building screens']} meta="Every figure on this page is an example.">
      Your <Fig>6</Fig> example trades lost <Fig>0.52 SOL</Fig> to costs. Most of it was <HelpTerm label="Your size moved the price">trade size moving the price</HelpTerm>.
    </Lede>
  {/snippet}
  {#snippet top()}
    <CostCard value={0.52} subject={pick.id} sub={['$81', '1.57% of what you traded']}
      parts={[{ key: 'impact', label: 'Your size moved the price', value: pick.impact / 100 }, { key: 'timing', label: 'Price moved while waiting', value: pick.timing / 100 }, { key: 'fees', label: 'Fees and tips', value: pick.fees / 100 }]}>
      {#snippet action()}<Button variant="primary" glyph="arrow-right" onclick={() => toast('An example action.')}>Plan a cheaper trade</Button>{/snippet}
    </CostCard>
  {/snippet}

  <Stage label="Example chart" tabs={[{ key: 'every', label: 'Every trade' }, { key: 'token', label: 'By token' }, { key: 'venue', label: 'By exchange' }, { key: 'hour', label: 'By time of day' }]} bind:tab
    tools={[{ key: 'in', label: 'Zoom in', icon: 'zoom-in', keys: '+', onclick: () => {} }, { key: 'out', label: 'Zoom out', icon: 'zoom-out', keys: '-', onclick: () => {} }, { key: 'reset', label: 'Fit', icon: 'rotate-ccw', keys: '0', onclick: () => {} }, { sep: true, key: 's' }, { key: 'focus', label: 'Focus on the chart', icon: 'maximize-2', keys: 'f', onclick: () => {} }]}
    hint="Click a dot to see that trade" legend={[{ label: 'Your size moved the price', swatch: 'sw-impact' }, { label: 'Fees and tips', swatch: 'sw-fees' }]} step={{ label: 'Trades', prev: () => {}, next: () => {} }}>
    {#snippet children({ tab: t })}
      <div style="position: absolute; inset: 0" bind:clientWidth={kw} bind:clientHeight={kh}>
      <svg class="chart" width={kw} height={kh} aria-label="Example dots">
        {#each [60, 120, 180, 240, 300] as y (y)}<line class="grid-line" x1="40" x2="660" y1={y} y2={y} />{/each}
        {#each dots as d, i (i)}<circle class="dot" class:is-on={i === 7} cx={d.x} cy={d.y} r={i === 7 ? 5 : 4} />{/each}
        <circle class="dot-ring" cx={dots[7].x} cy={dots[7].y} r="9" />
        <text class="ax-unit" x="44" y="24">{t === 'every' ? 'Cost' : 'Example view'}</text>
      </svg>
      {#if t === 'every'}<ChartMark label="Cost" x={44} y={24} anchor="start" />{/if}
      </div>
    {/snippet}
    {#snippet caption()}Each dot is one example trade. <CoinGeckoAttribution variant="compact" />{/snippet}
  </Stage>

  <Table title="Your trades" meta="Example rows" rows={rows} rowKey={(r) => r.id} attribution hideOnPhone={['when']}
    columns={[{ key: 'when', label: 'When' }, { key: 'token', label: 'Token' }, { key: 'size', label: 'Size', align: 'right', figure: true, sortable: true }, { key: 'split', label: 'Cost split' }, { key: 'sure', label: 'How sure' }]}
    onselect={(r) => { pick = r; sheet = true; }}>
    {#snippet cell(c, r)}
      {#if c.key === 'size'}{r.size.toFixed(2)}
      {:else if c.key === 'split'}<CostBar impact={r.impact} timing={r.timing} fees={r.fees} max={250} />
      {:else if c.key === 'sure'}<StateChip tone={r.sure === 'A' ? 'ok' : r.sure === 'B' ? 'muted' : 'warning'}>{r.sure === 'A' ? 'Very sure' : r.sure === 'B' ? 'Fairly sure' : 'Rough'}</StateChip>
      {:else}{r[c.key as keyof Row]}{/if}
    {/snippet}
    {#snippet foot()}6 example trades{/snippet}
  </Table>

  {#snippet aside()}
    <DetailPanel kind="This trade" bind:open={sheet}>
      <h2 class="slip-t">{pick.token} · {pick.when}</h2>
      <dl class="rows">
        <div class="rows-r"><dt><span class="sw sw-impact"></span>Your size moved the price</dt><dd>{(pick.impact / 100).toFixed(2)}%</dd></div>
        <div class="rows-r"><dt><span class="sw sw-timing"></span>Price moved while waiting</dt><dd>{(pick.timing / 100).toFixed(2)}%</dd></div>
        <div class="rows-r"><dt><span class="sw sw-fees"></span>Fees and tips</dt><dd>{(pick.fees / 100).toFixed(2)}%</dd></div>
        <div class="rows-r is-total"><dt>Total cost<HelpMark label="Total cost" kind="figure" /></dt><dd class="is-tare">{((pick.impact + pick.timing + pick.fees) / 100).toFixed(2)}%</dd></div>
      </dl>
      <div style="margin: 14px 0"><Tip>Most of it came from size. Splitting bigger trades would have cost less.</Tip></div>
      <Disclosure summary="How sure are these numbers?"><p class="note">An example disclosure body.</p></Disclosure>
      <p class="note" style="margin-top: 8px"><StateChip tone="ok">Very sure</StateChip> <StateChip tone="warning">Rough</StateChip> <StateChip tone="danger">Stopped</StateChip> <StateChip tone="muted" icon="box">Sample data</StateChip></p>
      <p class="note" style="margin-top: 8px"><span class="mono">2QUf…zRuR</span> <CoinGeckoAttribution variant="compact" /></p>
    </DetailPanel>
  {/snippet}
</Page>

<style>
  .slip-t { font: 600 var(--text-h1)/var(--text-h1-lh) var(--font-sans); margin: 0 0 10px; padding-bottom: 12px; border-bottom: 1px solid var(--border-subtle); }
</style>
