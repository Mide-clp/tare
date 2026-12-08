<!--
  The one status of the wallet (lib/readstate): "Up to date to 12:41", or "Reading older trades: 3 of 12 months,
  about 2 minutes left", with a progress bar. form="bar" is in the top bar (one line, a short bar).
  form="page" is at the head of a wallet page: the line and the bar.
  While a period is only partly read, it also tells which dates the numbers cover so far.
  It changes to done when the read ends. The numbers of the page fill in automatically.
-->
<script lang="ts">
  import { session } from '../session.svelte';
  import { shell } from './shell.svelte';
  import { readState } from '../readstate';
  import { coveredSpan, partRead, partWords } from '../period';
  import { dayMonthLong } from '../format';

  let { form = 'page' }: { form?: 'bar' | 'page' } = $props();
  const w = $derived(session.wallet);
  const st = $derived(session.shared ? null : readState(w));
  // while a period is only partly read (lib/period partRead): the dates that its numbers cover so far
  const part = $derived.by(() => {
    const x = w ? partRead(w, shell.period) : null;
    if (!w || !x) return null;
    const got = coveredSpan(w, shell.period);
    return `These numbers cover ${dayMonthLong(got.from.toISOString())} to ${dayMonthLong(got.to.toISOString())} so far: ${partWords(x)}.`;
  });
</script>

{#if st}
  {#if form === 'bar'}
    <span class="rs-bar" role="status" aria-live="polite">
      {#if st.reading}<span class="ring" aria-hidden="true"></span>{:else}<span class="dot" aria-hidden="true"></span>{/if}
      <span class="rs-w">{st.words}</span>
      {#if st.frac != null}<span class="meter" aria-hidden="true"><span style:width="{Math.max(4, st.frac * 100)}%"></span></span>{/if}
    </span>
  {:else}
    <section class="rs card" class:quiet={!st.reading && !st.more} aria-label="Read status" role="status" aria-live="polite">
      <p class="rs-h">{#if st.reading}<span class="ring" aria-hidden="true"></span>{:else}<span class="dot" aria-hidden="true"></span>{/if}<b>{st.words}</b></p>
      {#if st.frac != null}
        <div class="rs-meter" role="progressbar" aria-label="Read so far" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(st.frac * 100)}><span style:width="{Math.max(2, st.frac * 100)}%"></span></div>
      {/if}
      {#if part || st.more}<p class="rs-p">{part ?? ''}{part ? ' You can leave this page; the numbers fill in on their own.' : ''}{part && st.more ? ' ' : ''}{st.more ?? ''}</p>{/if}
    </section>
  {/if}
{/if}

<style>
  .rs-bar { display: inline-flex; align-items: center; gap: 8px; font-size: var(--text-small); color: var(--fg-muted); white-space: nowrap; min-width: 0; }
  .rs-w { overflow: hidden; text-overflow: ellipsis; min-width: 0; font-variant-numeric: tabular-nums; }
  .meter { display: inline-block; width: 64px; height: 4px; border-radius: 2px; background: var(--bg-sunk); overflow: hidden; flex: none; }
  .meter span, .rs-meter span { display: block; height: 100%; background: var(--fg); transition: width 400ms ease; }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--fg-muted); flex: none; }
  .rs { margin: 12px var(--space-gutter-desk) 0 calc(var(--space-gutter-desk) - 12px); padding: 12px 16px; display: flex; flex-direction: column; gap: 6px; }
  .rs.quiet { padding: 8px 16px; }
  .rs.quiet .rs-h { font-weight: 400; color: var(--fg-muted); font-size: var(--text-small); }
  .rs.quiet .rs-h b { font-weight: 400; }
  @media (width < 1024px) { .rs { margin: 12px var(--space-gutter) 0; } }
  .rs-h { margin: 0; display: flex; align-items: center; gap: 8px; flex-wrap: wrap; font-variant-numeric: tabular-nums; }
  .rs-meter { height: 6px; border-radius: 3px; overflow: hidden; background: var(--bg-sunk); }
  .rs-p { margin: 0; font-size: var(--text-small); color: var(--fg-muted); max-width: 86ch; }
  @media (prefers-reduced-motion: reduce) { .meter span, .rs-meter span { transition: none; } }
</style>
