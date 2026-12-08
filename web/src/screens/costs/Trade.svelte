<!--
  The detail panel for one trade (?swap=): when and where, the trade and its certainty.
  Then the result at the market price against the actual result, the cost split, See the moment and Plan this size.
  Then disclosures: certainty, the fees line by line, the same trade in other pools, and the proof
  (pool, trade and price record).
  Reads GET /api/wallets/{id}/swaps/{sig}. Until it answers, the figures of the row show, with rings for the rest.
-->
<script lang="ts">
  import Credit from '../../lib/components/Credit.svelte';
  import { listD, partsAt, partWords, pct, solD, solIn } from '../../lib/format';
  import { Button } from '@platform/ui/components';
  import CostBar from '../../lib/components/CostBar.svelte';
  import Disclosure from '../../lib/components/Disclosure.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';
  import Fig from '../../lib/components/Fig.svelte';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import { num, plural, short, sol, usd, THIN } from '../../lib/format';
  import { session } from '../../lib/session.svelte';
  import { DIRECT_HOVER, FEE_WORDS, PART_HELP, PART_WORDS, EXACT, exactOf, isAbout, dFor, price, sideWord, symbolOf, weigh, type Swap, type SwapDetail } from './data';

  let { swap, detail, error = null, onclose: onmoment, canPlan = true }: { swap: Swap; detail: SwapDetail | null; error?: string | null; onclose: () => void; canPlan?: boolean } = $props();
  const x = $derived(detail?.swap ?? swap);
  const priced = $derived(x.status === 'priced' && x.cost_bps != null);
  const w = $derived(weigh(x));
  const ex = $derived(exactOf(x));
  /** An hourly or daily market price makes the slippage a guide, so it reads "about". */
  const about = $derived(isAbout(x));
  const unitOf = (u: string) => (u === 'USD' ? 'USD' : u);
  // The split in the order of the term list. A price move in favour of the trade is not a bare negative row.
  // It is said in words under the rows (yourWay).
  const all = $derived.by(() => {
    const s = detail?.split;
    if (!s) return [];
    return s.joined
      ? [['joined', s.impact_sol + s.timing_sol], ['fees', s.fees_sol]] as const
      : [['impact', s.impact_sol], ['timing', s.timing_sol], ['fees', s.fees_sol]] as const;
  });
  const parts = $derived(all.filter(([k, v]) => !(k === 'timing' && v < 0)));
  const yourWay = $derived(-(all.find(([k, v]) => k === 'timing' && v < 0)?.[1] ?? 0));
  // One rule for the figures of this trade: the decimals of the cost (3 under 1 SOL), and the same for its parts.
  const d = $derived(solD(x.cost_sol));
  /** Dollars per SOL at this trade, from its cost in both units. The fee lines use it for dollars. */
  const solUsd = $derived(x.cost_sol && x.cost_usd ? x.cost_usd / x.cost_sol : null);
  /** Parts at the decimals of the total, rounded to add up to it when possible. A trace reads "under 0.01". */
  const partsWords = (vs: number[], total: number, d: number) =>
    Math.abs(vs.reduce((a, v) => a + v, 0) - total) < 10 ** -d ? partsAt(vs, total, d).parts : vs.map((v) => partWords(v, d));
  const pw = $derived(partsWords(parts.map(([, v]) => v), x.cost_sol ?? 0, d));
  /** The listed rows. A part that rounds to zero at the shown decimals is not listed, as on the cost card. */
  const rows = $derived(parts.map(([k, v], i) => ({ k, v, w: pw[i] })).filter((p) => Math.round(Math.abs(p.v) * 10 ** d) !== 0 && !/^[0.,]+$/.test(p.w)));
  const tokenParam = $derived(x.symbol?.replace(/[\sㅤᅟᅠ​]/g, '') ? symbolOf(x) : x.mint);
  const planHref = $derived(`#/planner?token=${encodeURIComponent(tokenParam)}&size=${x.size_sol == null ? '' : +x.size_sol.toPrecision(3)}&side=${x.side}`);
  const feeSum = $derived((detail?.fees ?? []).reduce((a, f) => a + f.sol, 0));
  // One reason for each panel. Use the plainer one when the API has it.
  const reasonWords = $derived(x.left_out_reason === 'call_budget' ? 'This trade is still to check. Sign in, or check this wallet again, and Tare checks it.'
    : x.left_out_reason === 'too_small' ? 'This trade is under 0.01 SOL, too small to compare prices fairly. Its fees and tips are still counted.'
    : detail?.grade_reason ? detail.grade_reason : `${(x.left_out_words ?? 'no market price to compare it with').replace(/^./, (c) => c.toUpperCase())}.`);
</script>

{#snippet feeList()}
  {#if detail}
    <Disclosure summary="Fees and tips, line by line">
      <dl class="rows">
        {#each detail.fees as f (f.kind)}
          <div class="rows-r"><dt>{FEE_WORDS[f.kind] ?? f.kind}<HelpMark label={FEE_WORDS[f.kind] ?? f.kind} kind="figure" />{#if f.source}<span class="src">{f.source}</span>{/if}</dt><dd>{#if f.sol}<Fig>{solIn(f.sol, listD(detail.fees.map((g) => g.sol)))}</Fig>{#if solUsd}<span class="muted">, {f.sol * solUsd < 0.005 ? 'under $0.01' : usd(f.sol * solUsd, 2)}</span>{/if}{:else}<span class="muted">none</span>{/if}</dd></div>
        {/each}
      </dl>
      <p class="note">{detail.pool_fee_note}</p>
    </Disclosure>
  {/if}
{/snippet}

<div class="rise">
  <header class="slip-head">
    <h2 class="slip-t">
      <span>{sideWord(x)} {symbolOf(x)}</span>
      {#if priced && ex}<span title={EXACT[ex].why}><StateChip tone={EXACT[ex].tone} icon={EXACT[ex].icon}>{EXACT[ex].word}</StateChip></span>{/if}
      {#if x.status === 'left_out'}<StateChip tone="muted">{x.left_out_reason === 'call_budget' ? 'Still to check' : x.left_out_reason === 'too_small' ? 'Too small to check' : 'Could not be checked'}</StateChip>{/if}
    </h2>
    {#if x.size_sol != null}<p class="slip-sub">{x.size_sol < 0.01 ? 'under 0.01 SOL' : `${num(x.size_sol, 2)} SOL`}</p>{/if}
    <!-- the trading app in its own place, never in the exchange's line -->
    <p class="slip-sub" title={x.app ? undefined : DIRECT_HOVER}>{x.app ? `Through ${x.app}` : 'Direct or unknown app'}</p>
  </header>

  {#if error}
    <p class="err-line" role="alert">{error}</p>
  {:else if x.status === 'left_out'}
    <section class="blk">
      <p class="ink">{reasonWords}</p>
    </section>
    <dl class="rows">
      {#if x.size_sol != null}<div class="rows-r"><dt>Size<HelpMark label="Size" kind="figure" /></dt><dd>{#if x.size_sol < 0.01}under 0.01 SOL{:else}<Fig value={x.size_sol} d={2} unit="SOL" />{/if}</dd></div>{/if}
      <div class="rows-r"><dt>Fees and tips<HelpMark label="Fees and tips" kind="figure" /></dt><dd>{#if detail}{sol(feeSum)}{:else}<Fig value={null} />{/if}</dd></div>
    </dl>
    {#if detail && detail.fees.length}{@render feeList()}{/if}
  {:else if x.status === 'pending'}
    <p class="note">Tare is still getting this pool's prices. This trade's cost shows when they arrive.</p>
  {:else}
    <div class="gtn">
      <div class="gtn-r"><span class="gtn-l">You got<HelpMark label="You got" kind="figure" /></span>{#if w}<Fig value={w.net} d={solD(w.net)} unit={unitOf(w.unit)} />{:else}<span class="muted">Not known</span>{/if}</div>
      <div class="gtn-r gtn-t"><span class="gtn-l">Cost<HelpMark label="Cost" kind="figure" /></span>{#if about}<span class="muted abt">about </span>{/if}<Fig value={x.cost_sol} {d} unit="SOL" /></div>
      <div class="gtn-r gtn-n"><span class="gtn-l">Of the trade<HelpMark label="Of the trade" kind="figure" /></span><span class="fig">{pct(x.cost_bps)}</span></div>
    </div>
    <section class="blk split">
      <div class="bar"><CostBar impact={x.impact_bps} timing={x.timing_bps} fees={x.fees_bps} joined={x.impact_timing_joined} max={0} width="100%" /></div>
      <dl class="rows">
        {#if detail}
          {#each rows as { k, v, w } (k)}
            <div class="rows-r"><dt><span class="sw sw-{k}"></span>{PART_WORDS[k]}<HelpMark label={PART_WORDS[k]} kind="figure" key={PART_HELP[k]} />{#if v < 0}<span class="fav">in your favour</span>{/if}</dt><dd><span class="fig"><span class="fig-v">{w}</span><span class="fig-u"> SOL</span></span></dd></div>
          {/each}
        {:else}
          <div class="rows-r"><dt>Working out the split</dt><dd><Fig value={null} /></dd></div>
        {/if}
        <div class="rows-r is-total"><dt>Trading cost<HelpMark label="Trading cost" kind="figure" /></dt><dd class="is-tare"><Fig value={x.cost_sol} {d} unit="SOL" /></dd></div>
      </dl>
      <!-- A price move in the trade's favour is said under the rows, never as a row with a minus -->
      {#if detail && yourWay > 0}<p class="note way">The price moved <span class="fig">{partWords(yourWay, d)}{THIN}SOL</span> your way while your trade was waiting to land, so the slippage is that much lower.</p>{/if}
    </section>
    <div class="btn-row">
      <Button glyph="scan-search" onclick={onmoment}>See the price around this trade</Button>
      {#if canPlan}<Button glyph="arrow-right" href={planHref}>Plan a trade this size</Button>{/if}
    </div>
    {#if detail}
      <Disclosure summary="How sure is this?">
        <p class="note">{ex ? EXACT[ex].why : detail.grade_line}</p>
        <dl class="rows">
          <div class="rows-r"><dt>Your price<HelpMark label="Your price" kind="figure" /></dt><dd>{price(x.swap_price)} {unitOf(x.price_unit)}</dd></div>
          <div class="rows-r"><dt>Market price<HelpMark label="Market price" kind="figure" /></dt><dd>{price(x.fair_price)} {unitOf(x.price_unit)}</dd></div>
          <!-- One row for the trades of about this size: what they usually cost, and how many -->
          {#if detail.median_bps != null && detail.median_bps >= 0}<div class="rows-r"><dt>What trades this size usually cost here<HelpMark label="Other trades of about your size" kind="figure" key="Trades your size, typical cost" /></dt><dd>{pct(detail.median_bps)}<span class="muted">, from {plural(detail.comparables.length, 'trade')}</span></dd></div>
          {:else if detail.median_bps != null}<p class="note">Other trades of about your size usually got a better price than the market price here ({plural(detail.comparables.length, 'trade')}).</p>{/if}
        </dl>
      </Disclosure>
      {@render feeList()}
      <Disclosure summary="What other pools would have given you">
        {#if detail.other_pools.length}
          <dl class="rows">
            {#each detail.other_pools as p (p.address)}
              <div class="rows-r"><dt>{p.name ?? short(p.address)}{p.dex ? ` on ${p.dex}` : ''}</dt><dd>{pct(p.cost_bps)}</dd></div>
            {/each}
          </dl>
        {:else}
          <p class="note">{x.size_sol != null && x.size_sol < 1 ? 'Tare compares other pools for trades of 1 SOL or more. For a smaller trade, it lists them only when it already holds their trades for that minute.' : 'No other pool for this token had trades in the same minute.'}</p>
        {/if}
        <p class="note">{detail.other_pools_note}</p>
      </Disclosure>
      <Disclosure summary="Check it yourself">
        <dl class="rows">
          {#if detail.pool && detail.explorer.pool}<div class="rows-r"><dt>Pool<HelpMark label="Pool" kind="figure" /></dt><dd><a class="lnk mono" href={detail.explorer.pool} target="_blank" rel="noopener noreferrer" title={detail.pool.address}>{short(detail.pool.address)}</a></dd></div>{/if}
          <div class="rows-r"><dt>Trade<HelpMark label="Trade" kind="figure" /></dt><dd>{#if session.wallet && !session.wallet.address}<span class="mono">{short(x.signature)}</span>{:else}<a class="lnk mono" href={detail.explorer.tx} target="_blank" rel="noopener noreferrer" title={x.signature}>{short(x.signature)}</a>{/if}</dd></div>
        </dl>
        <Credit />
      </Disclosure>
    {/if}
  {/if}
</div>

<style>
  .split { margin-top: 16px; }
  .bar { padding: 0 0 8px; display: flex; }
  .bar :global(.cbar) { flex: 1; }
  .way { margin: 10px 0 0; }
  .fav { font-size: var(--text-caption); color: var(--fg-faint); margin-left: 4px; }
  .btn-row { display: flex; flex-wrap: wrap; gap: 8px; margin: 4px 0 12px; }
  .err-line { color: var(--danger); font-size: var(--text-small); }
  .src { display: block; font-size: 13px; line-height: 18px; color: var(--fg-muted); font-weight: 400; }
</style>
