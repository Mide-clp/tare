<!--
  The detail panel of one token. With no trade picked: the cost of the token trades, and its parts.
  With a trade picked: that trade. GET /api/wallets/{id}/swaps/{sig} adds its split in SOL, the pool,
  the certainty and the proof.
-->
<script lang="ts">
  import Credit from '../../lib/components/Credit.svelte';
  import { partsAt, partWords, pct, solD, THIN } from '../../lib/format';
  import { Button } from '@platform/ui/components';
  import Disclosure from '../../lib/components/Disclosure.svelte';
  import Tip from '../../lib/components/Tip.svelte';
  import Fig from '../../lib/components/Fig.svelte';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';
  import { num, plural, short, usd } from '../../lib/format';
  import { EXACT, exactOf } from '../costs/data';
  import { PART_WORDS } from '../costs/data';
  import type { Swap, SwapDetail, TokenView } from '../../lib/api';
  import { dOf, stateWord } from '../wallet/data';

  let { view, tok, sym, sel = null, detail = null, detailBusy = false, when, error, onretry, onmoment, you = false }: {
    view: 'ready' | 'loading' | 'empty' | 'error'; tok: TokenView | null; sym: string; sel?: Swap | null; detail?: SwapDetail | null; detailBusy?: boolean; you?: boolean;
    when: string; error?: string | null; onretry?: () => void; onmoment: () => void;
  } = $props();

  const t = $derived(tok?.totals);
  const joined = $derived((t?.impact_timing_joined_sol ?? 0) > 0);
  /** Parts at the decimals of the total, rounded to add up to it when possible. A trace reads "under 0.01". */
  function pw(vs: number[], total: number): string[] {
    const d = solD(total);
    return Math.abs(vs.reduce((a, v) => a + v, 0) - total) < 10 ** -d ? partsAt(vs, total, d).parts : vs.map((v) => partWords(v, d));
  }
  const tw = $derived(t ? (joined ? pw([t.impact_sol + t.timing_sol + t.impact_timing_joined_sol, t.fees_sol], t.cost_sol) : pw([t.impact_sol, t.timing_sol, t.fees_sol], t.cost_sol)) : []);
  const sw = $derived(detail?.split && sel ? (detail.split.joined ? pw([detail.split.impact_sol + detail.split.timing_sol, detail.split.fees_sol], sel.cost_sol ?? 0) : pw([detail.split.impact_sol, detail.split.timing_sol, detail.split.fees_sol], sel.cost_sol ?? 0)) : []);
  const tip = $derived(t && t.cost_sol > 0 && t.impact_sol / t.cost_sol > 0.5
    ? 'Most of it was price impact. Smaller trades, or one trade split in steps, would have cost less.'
    : t && t.cost_sol > 0 && t.timing_sol / t.cost_sol > 0.5
      ? 'Most of it was delay. Trading at a quieter hour, or with a lower max slippage, would have cost less.' : null);
  const name = $derived(tok?.name && tok.name !== sym ? `${sym}, ${tok.name}` : sym);
  // the buttons name a token by its symbol, or "this token" when it has none, so they fit on one line
  const btnSym = $derived(sym.startsWith('Unnamed token') ? '' : sym);
</script>

{#if view === 'empty'}
  <h2 class="slip-t">{sym}</h2>
  <p class="slip-s">No trades of this token {when}.</p>
  <p class="note">Pick another token above, or see what the buys since sold made.</p>
  <div class="acts"><Button variant="neutral" glyph="arrow-right" href="#/review">See the review</Button></div>
{:else if view === 'error'}
  <h2 class="slip-t">{sym}</h2>
  <p class="slip-s">{error}</p>
  {#if onretry}<div class="acts"><Button variant="neutral" glyph="rotate-cw" onclick={onretry}>Try again</Button></div>{/if}
{:else if !sel}
  <h2 class="slip-t">{name}</h2>
  <p class="slip-s">{#if tok}{plural(tok.buys, 'buy')} and {plural(tok.sells, 'sell')} {when}{:else}Checking its trades{/if}</p>
  <dl class="rows blk">
    <div class="rows-r"><dt>Traded<HelpMark label="Traded" kind="figure" /></dt><dd><Fig value={t?.volume_sol ?? null} d={solD(t?.volume_sol)} unit="SOL" /></dd></div>
    {#if view === 'ready' && t}
      <div class="rows-r"><dt>{you ? 'Your typical trade, on its own' : 'Its typical trade, on its own'}<HelpMark label="Your typical trade cost" kind="figure" /></dt><dd><Fig>{t.median_bps == null ? '' : pct(t.median_bps)}</Fig></dd></div>
    {/if}
  </dl>
  {#if view === 'ready' && t}
    <dl class="rows">
      {#if joined}
        <div class="rows-r"><dt><span class="sw sw-joined"></span>{PART_WORDS.joined}<HelpMark label={PART_WORDS.joined} kind="figure" /></dt><dd><span class="fig"><span class="fig-v">{tw[0]}</span><span class="fig-u">{THIN}SOL</span></span></dd></div>
      {:else}
        <div class="rows-r"><dt><span class="sw sw-impact"></span>{PART_WORDS.impact}<HelpMark label={PART_WORDS.impact} kind="figure" /></dt><dd><span class="fig"><span class="fig-v">{tw[0]}</span><span class="fig-u">{THIN}SOL</span></span></dd></div>
        <div class="rows-r"><dt><span class="sw sw-timing"></span>{PART_WORDS.timing}<HelpMark label={PART_WORDS.timing} kind="figure" /></dt><dd><span class="fig"><span class="fig-v">{tw[1]}</span><span class="fig-u">{THIN}SOL</span></span></dd></div>
      {/if}
      <div class="rows-r"><dt><span class="sw sw-fees"></span>{PART_WORDS.fees}<HelpMark label={PART_WORDS.fees} kind="figure" /></dt><dd><span class="fig"><span class="fig-v">{tw[joined ? 1 : 2]}</span><span class="fig-u">{THIN}SOL</span></span></dd></div>
      <div class="rows-r is-total"><dt>Trading cost<HelpMark label="Trading cost" kind="figure" /></dt><dd class="is-tare"><Fig value={t.cost_sol} d={solD(t.cost_sol)} unit="SOL" /></dd></div>
    </dl>
    {#if tip}<div class="blk"><Tip>{tip}</Tip></div>{/if}
  {:else}
    <dl class="rows"><div class="rows-r is-total"><dt>Trading cost<HelpMark label="Trading cost" kind="figure" /></dt><dd><Fig value={null} /></dd></div></dl>
  {/if}
  <p class="note pick">Pick a trade: a dot or a row.</p>
  {#if tok}
    <div class="acts">
      <Button variant="primary" glyph="arrow-right" href="#/planner?token={encodeURIComponent(tok.mint)}">{btnSym ? `Plan the next ${btnSym} trade` : 'Plan a trade of this token'}</Button>
      <Button variant="neutral" href="#/safety/{encodeURIComponent(tok.mint)}">Is {btnSym || 'this token'} safe to trade?</Button>
    </div>
  {/if}
  {#if tok}
    <Disclosure summary="About this token">
      <dl class="rows">
        {#if tok.position}<div class="rows-r"><dt>Now<HelpMark label="Now" kind="figure" /></dt><dd>{stateWord(tok.position.state)}</dd></div>{/if}
        {#if tok.price_move}<div class="rows-r"><dt>Market price, first to last trade<HelpMark label="Market price, first to last trade" kind="figure" /></dt><dd><Fig>{tok.price_move.pct >= 0 ? '+' : ''}{num(tok.price_move.pct, 0)}%</Fig></dd></div>{/if}
        {#if t && t.left_out}<div class="rows-r"><dt>Trades not checked<HelpMark label="Trades not checked" kind="figure" /></dt><dd><Fig value={t.left_out} d={0} /></dd></div>{/if}
        <div class="rows-r"><dt>Token address<HelpMark label="Token address" kind="figure" /></dt><dd><span class="mono">{short(tok.mint)}</span></dd></div>
      </dl>
      <p class="note"><Credit prices /></p>
    </Disclosure>
  {/if}
{:else}
  <h2 class="slip-t">{sel.side === 'buy' ? 'Buy' : 'Sell'} {sym}</h2>
  <p class="slip-s">{num(sel.size_sol, 2)} SOL{sel.route_label ? `, ${sel.route_label}` : ''}</p>
  {#if sel.status !== 'priced'}
    <div class="blk">
      <p><b>Could not be checked{sel.left_out_words ? `: ${sel.left_out_words}` : ''}.</b></p>
      <p class="note">Nobody else traded in this pool near your trade, so Tare could not check its price. Only its fees are counted.</p>
    </div>
  {:else}
    <dl class="rows blk">
      <div class="rows-r is-head"><dt>Cost, {pct(sel.cost_bps)} of the trade<HelpMark label="Cost" kind="figure" /></dt><dd class="is-tare"><Fig value={sel.cost_sol} d={solD(sel.cost_sol)} unit="SOL" /></dd></div>
    </dl>
    <dl class="rows">
      {#if detail?.split}
        {#if detail.split.joined}
          <div class="rows-r"><dt><span class="sw sw-joined"></span>{PART_WORDS.joined}<HelpMark label={PART_WORDS.joined} kind="figure" /></dt><dd><span class="fig"><span class="fig-v">{sw[0]}</span><span class="fig-u">{THIN}SOL</span></span></dd></div>
        {:else}
          <div class="rows-r"><dt><span class="sw sw-impact"></span>{PART_WORDS.impact}<HelpMark label={PART_WORDS.impact} kind="figure" /></dt><dd><span class="fig"><span class="fig-v">{sw[0]}</span><span class="fig-u">{THIN}SOL</span></span></dd></div>
          <div class="rows-r"><dt><span class="sw sw-timing"></span>{PART_WORDS.timing}<HelpMark label={PART_WORDS.timing} kind="figure" /></dt><dd><span class="fig"><span class="fig-v">{sw[1]}</span><span class="fig-u">{THIN}SOL</span></span></dd></div>
        {/if}
        <div class="rows-r"><dt><span class="sw sw-fees"></span>{PART_WORDS.fees}<HelpMark label={PART_WORDS.fees} kind="figure" /></dt><dd><span class="fig"><span class="fig-v">{sw[detail.split.joined ? 1 : 2]}</span><span class="fig-u">{THIN}SOL</span></span></dd></div>
      {:else}
        <div class="rows-r"><dt><span class="sw sw-impact"></span>{PART_WORDS.impact}<HelpMark label={PART_WORDS.impact} kind="figure" /></dt><dd><Fig>{sel.impact_bps == null ? '' : pct(sel.impact_bps)}</Fig></dd></div>
        <div class="rows-r"><dt><span class="sw sw-timing"></span>{PART_WORDS.timing}<HelpMark label={PART_WORDS.timing} kind="figure" /></dt><dd><Fig>{sel.timing_bps == null ? '' : pct(sel.timing_bps)}</Fig></dd></div>
        <div class="rows-r"><dt><span class="sw sw-fees"></span>{PART_WORDS.fees}<HelpMark label={PART_WORDS.fees} kind="figure" /></dt><dd><Fig>{sel.fees_bps == null ? '' : pct(sel.fees_bps)}</Fig></dd></div>
      {/if}
    </dl>
    {#if sel.size_usd != null}<p class="note">The trade was worth about {usd(sel.size_usd)}.</p>{/if}
  {/if}
  <div class="acts">
    <Button variant="neutral" glyph="zoom-in" onclick={onmoment} disabled={sel.status !== 'priced'} title="Other trades in the pool around yours (C)">See the price around this trade</Button>
    <Button variant="neutral" glyph="arrow-right" href="#/planner?token={encodeURIComponent(sel.mint)}{sel.size_sol ? `&size=${num(sel.size_sol, 2).replace(/,/g, '')}` : ''}&side={sel.side}">Plan a trade this size</Button>
  </div>
  {#if sel.grade}
    <Disclosure summary="How sure is this?">
      {@const e = exactOf(sel)}{#if e}<div><StateChip tone={EXACT[e].tone} icon={EXACT[e].icon}>{EXACT[e].word}</StateChip></div>{/if}
      {#if detail?.grade_line}<p class="note">{detail.grade_line}</p>{:else if detailBusy}<p class="note"><span class="ring" role="img" aria-label="Loading"></span></p>{/if}
    </Disclosure>
  {/if}
  <Disclosure summary="Check it yourself">
    <dl class="rows">
      {#if detail?.pool}<div class="rows-r"><dt>Pool<HelpMark label="Pool" kind="figure" />{detail.pool.name ? `, ${detail.pool.name}` : ''}</dt><dd>{#if detail.explorer?.pool}<a class="lnk mono" href={detail.explorer.pool} target="_blank" rel="noreferrer noopener">{short(detail.pool.address)}</a>{:else}<span class="mono">{short(detail.pool.address)}</span>{/if}</dd></div>{/if}
      <div class="rows-r"><dt>Trade<HelpMark label="Trade" kind="figure" /></dt><dd>{#if detail?.explorer?.tx}<a class="lnk mono" href={detail.explorer.tx} target="_blank" rel="noreferrer noopener">{short(sel.signature)}</a>{:else}<span class="mono">{short(sel.signature)}</span>{/if}</dd></div>
    </dl>
    <p class="note"><Credit /></p>
  </Disclosure>
{/if}

<style>
  .slip-t { font: 600 var(--text-h1)/var(--text-h1-lh) var(--font-sans); margin: 0; overflow-wrap: anywhere; }
  .slip-s { margin: 4px 0 0; font-size: var(--text-small); color: var(--fg-muted); }
  .blk { margin-top: 16px; }
  .blk:first-of-type { padding-top: 12px; border-top: 1px solid var(--border-subtle); }
  .blk p { margin: 0 0 6px; }
  .acts { display: flex; gap: 8px; flex-wrap: wrap; margin: 16px 0 4px; }
  .note { margin: 12px 0 0; }
  .pick { padding-bottom: 8px; }
  .is-head dt { color: var(--fg); font-weight: 600; }
</style>
