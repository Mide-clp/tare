<!--
  Reading older trades: the band at the head of a wallet page while the report's older history is read for the
  period picked. The page does not wait: it shows what is read so far, and this says which dates that is and when the
  rest follows. A bar shows the read part (ink, newest on the right) and the part to come (hatched). It goes when the
  read ends. Never a count of calls or a limit.
-->
<script lang="ts">
  import StateChip from '../components/StateChip.svelte';
  import { shell } from './shell.svelte';
  import { session } from '../session.svelte';
  import { coveredSpan, periodLabel, periodSpan, shortOf } from '../period';
  import { dayMonth, dayMonthLong } from '../format';
  import { overDays, restWords } from '../history';

  const w = $derived(session.wallet);
  const show = $derived(!!w && !!w.extending && !session.shared && (shortOf(w, shell.period) || (w.swaps_waiting ?? 0) > 0 || w.status !== 'ready'));
  const span = $derived(periodSpan(w, shell.period));
  const got = $derived(coveredSpan(w, shell.period));
  // how far back the stored transactions go, when that is known and inside the period
  const back = $derived.by(() => {
    const r = w?.read_back_to ? new Date(w.read_back_to) : got.from;
    return r < span.from ? span.from : r > span.to ? span.to : r;
  });
  const frac = $derived(Math.max(0.04, Math.min(1, (span.to.getTime() - back.getTime()) / Math.max(1, span.to.getTime() - span.from.getTime()))));
  const whole = $derived(back.getTime() - span.from.getTime() < 864e5);
</script>

{#if show && w}
  <section class="hist card" aria-label="Reading older trades" role="status">
    <p class="hist-h"><span class="ring" role="img" aria-label="Reading"></span><b>Reading older trades</b>
      <StateChip tone="warning" icon="minus">Part of {periodLabel(shell.period)}</StateChip></p>
    <p class="hist-p">
      {#if whole}Tare has read back to {dayMonthLong(span.from.toISOString())} and is still checking the older trades' prices.
      {:else}These numbers cover {dayMonthLong(back.toISOString())} to {dayMonthLong(span.to.toISOString())} so far, not the whole {shell.period === '1y' ? 'year' : periodLabel(shell.period)}.{/if}
      {#if overDays(w)}{' '}This wallet has a long history, so Tare reads a part of it each day.{/if}
      {' '}{restWords(w)} You can leave this page; the numbers fill in on their own.
    </p>
    <div class="hist-bar" aria-hidden="true"><span class="todo" style:width="{(1 - frac) * 100}%"></span><span class="done" style:width="{frac * 100}%"></span></div>
    <p class="hist-l" aria-hidden="true"><span>{dayMonth(span.from.toISOString())}{span.from.getUTCFullYear() !== span.to.getUTCFullYear() ? ` ${span.from.getUTCFullYear()}` : ''}</span>{#if !whole}<span>Read back to {dayMonthLong(back.toISOString())}</span>{/if}<span>Today</span></p>
  </section>
{/if}

<style>
  .hist { margin: 12px var(--space-gutter-desk) 0 calc(var(--space-gutter-desk) - 12px); padding: 12px 16px; display: flex; flex-direction: column; gap: 6px; }
  @media (width < 1024px) { .hist { margin: 12px var(--space-gutter) 0; } }
  .hist-h { margin: 0; display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .hist-p { margin: 0; font-size: var(--text-small); color: var(--fg-muted); max-width: 86ch; }
  .hist-bar { display: flex; height: 6px; border-radius: 3px; overflow: hidden; background: var(--bg-sunk); }
  .hist-bar .done { background: var(--fg); }
  .hist-bar .todo { background: repeating-linear-gradient(135deg, var(--border) 0 3px, transparent 3px 6px); }
  .hist-l { margin: 0; display: flex; justify-content: space-between; gap: 8px; font-size: var(--text-caption); color: var(--fg-muted); }
</style>
