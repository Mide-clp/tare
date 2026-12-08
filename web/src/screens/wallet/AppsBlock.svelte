<!--
  What the trading apps charged: one sentence for the app used most, then a table, largest first.
  The table has one row for each named app (Trading app, Trades, Paid to it, Rate paid, Its own rate, At Jupiter, Less).
  Under 600 px, each app is a card of labelled lines.
  The trades are the same as in What it cost (its dates, one for each transaction that paid the app).
  Thus the two pages give the same counts. A note gives the rest, so they add up.
  Each published rate names its page and the day read. It has an Assumed tag when the source does not state it plainly.
  Props: apps (trips.apps), you (the "you" form).
-->
<script lang="ts">
  import Fig from '../../lib/components/Fig.svelte';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import Disclosure from '../../lib/components/Disclosure.svelte';
  import { fromTo, dayMonth, num, plural, THIN } from '../../lib/format';
  import type { AppCompare } from './data';

  let { apps, you = false }: { apps: AppCompare; you?: boolean } = $props();
  const named = $derived(apps.apps.filter((a) => a.app && a.trades > 0));
  const other = $derived(apps.apps.find((a) => !a.app) ?? null);
  const top = $derived(named[0] ?? null);
  const r = $derived(apps.route);
  /** the number rule: one decimal place, two only under 0.1% */
  const pct = (v: number) => `${num(v, v < 0.1 ? 2 : 1)}%`;
  const longDay = (d: string) => new Date(d + 'T00:00:00Z').toLocaleDateString('en-GB', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' });
  let w = $state(0);
  const cards = $derived(w > 0 && w < 600);
  const COLS: [string, string?][] = [['Trading app'], ['Trades', 'Trades through it'], ['Paid to it'], ['Rate paid'], ['Its own rate'], ['At Jupiter'], ['Less']];
</script>

{#if top}
  <section class="card apps" aria-label="What the trading apps charged" bind:clientWidth={w}>
    <h2 class="apps-t">What the trading apps charged<HelpMark label="What the trading apps charged" kind="heading" /></h2>
    <p class="muted cover">Trades from {fromTo(apps.range.from, apps.range.to)}, the same trades as What it cost.</p>
    <p>{you ? 'Your' : 'This wallet’s'} {plural(top.trades, 'trade')} through the {top.app} paid it <Fig>{num(top.fee_sol, 2)}{THIN}SOL</Fig>{#if top.fee_pct != null}, {pct(top.fee_pct)} of the SOL traded{/if}.
      {#if top.saved_sol > 0}Through {r.name}’s own swap, the same trades would have paid about <Fig>{num(top.route_sol, 2)}{THIN}SOL</Fig>: <b><Fig>{num(top.saved_sol, 2)}{THIN}SOL</Fig> less</b>.
      {:else}{r.name}’s own swap would not have been cheaper for these trades.{/if}</p>

    {#if cards}
      {#each named as a (a.app)}
        <dl class="app-card">
          <dt class="ac-name">{a.app}</dt><dd></dd>
          <dt>Trades</dt><dd>{num(a.trades)}</dd>
          <dt>Paid to it</dt><dd>{num(a.fee_sol, 2)}{THIN}SOL</dd>
          <dt>Rate paid</dt><dd>{a.fee_pct == null ? 'Not known' : pct(a.fee_pct)}</dd>
          <dt>Its own rate</dt><dd>{a.published ? pct(a.published.pct) : 'Not known'}{#if a.published?.assumed}{' '}<span class="tag">Assumed</span>{/if}</dd>
          <dt>At Jupiter</dt><dd>{num(a.route_sol, 2)}{THIN}SOL</dd>
          <dt>Less</dt><dd><b>{a.saved_sol > 0 ? `${num(a.saved_sol, 2)}${THIN}SOL` : 'None'}</b></dd>
        </dl>
      {/each}
    {:else}
      <table class="apps-tb">
        <thead><tr>{#each COLS as [c, k], i (c)}<th class:num={i > 0} scope="col">{c}{#if k}<HelpMark label={c} key={k as never} kind="column" />{:else}<HelpMark label={c} kind="column" />{/if}</th>{/each}</tr></thead>
        <tbody>
          {#each named as a (a.app)}
            <tr>
              <th scope="row">{a.app}</th>
              <td class="num">{num(a.trades)}</td>
              <td class="num">{num(a.fee_sol, 2)}{THIN}SOL</td>
              <td class="num">{a.fee_pct == null ? 'Not known' : pct(a.fee_pct)}</td>
              <td class="num">{a.published ? pct(a.published.pct) : 'Not known'}{#if a.published?.assumed}{' '}<span class="tag">Assumed</span>{/if}</td>
              <td class="num">{num(a.route_sol, 2)}{THIN}SOL</td>
              <td class="num"><b>{a.saved_sol > 0 ? `${num(a.saved_sol, 2)}${THIN}SOL` : 'None'}</b></td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}

    <p class="muted note">{#if other && other.trades}The other {plural(other.trades, 'trade')} went straight to a pool or through an app Tare does not name{other.fee_sol > 0 ? `, and paid ${num(other.fee_sol, 2)} SOL to fee accounts Tare cannot name` : ''}.{/if}{#if apps.unchecked}{' '}{apps.unchecked === 1 ? 'One more trade through an app could not be checked, so it is not counted.' : `${num(apps.unchecked)} more trades through an app could not be checked, so they are not counted.`}{/if}</p>

    <Disclosure summary="Where these rates come from">
      <ul class="src">
        {#each named.filter((a) => a.published) as a (a.app)}
          <li><b>{a.app}: {pct(a.published!.pct)}</b>{#if a.published!.assumed} <span class="tag">Assumed</span>{/if}. {a.published!.note} <a class="lnk" href={a.published!.source} target="_blank" rel="noopener noreferrer">{a.app} fee page</a>, read {longDay(a.published!.read)}.</li>
        {/each}
        <li><b>{r.name}: {pct(r.pct)}, {pct(r.new_pct)} on tokens under a day old</b>{#if r.assumed} <span class="tag">Assumed</span>{/if}. {r.note} <a class="lnk" href={r.source} target="_blank" rel="noopener noreferrer">{r.name} fee page</a>, read {longDay(r.read)}.</li>
      </ul>
      <p class="muted">{apps.note} Rate paid is the SOL paid to the app over the SOL traded through it.</p>
    </Disclosure>
  </section>
{/if}

<style>
  .apps { padding: 20px 24px; margin-top: 16px; }
  .apps-t { margin: 0 0 8px; font: 600 18px/1.3 var(--font-sans); }
  .apps p { margin: 0 0 12px; }
  .cover { margin-top: -4px; font-size: var(--text-small); }
  .note { font-size: var(--text-small); }
  .muted { color: var(--fg-muted); }
  .apps-tb { width: 100%; border-collapse: collapse; margin: 4px 0 12px; font-size: var(--text-small); font-variant-numeric: tabular-nums; }
  .apps-tb th, .apps-tb td { padding: 10px 8px; border-bottom: 1px solid var(--border-subtle); text-align: left; white-space: nowrap; }
  .apps-tb thead th { background: var(--bg-sunk); color: var(--fg-muted); font-weight: 500; }
  .apps-tb tbody th { font-weight: 500; }
  .apps-tb .num { text-align: right; }
  .app-card { display: grid; grid-template-columns: 1fr max-content; gap: 6px 12px; margin: 0 0 12px; padding: 12px 14px; border: 1px solid var(--border-subtle); border-radius: var(--radius-sm); font-size: var(--text-small); }
  .app-card dt { color: var(--fg-muted); }
  .app-card dd { margin: 0; text-align: right; font-variant-numeric: tabular-nums; }
  .app-card .ac-name { color: var(--fg); font-weight: 600; }
  .src { margin: 0 0 8px; padding-left: 18px; display: grid; gap: 8px; font-size: var(--text-small); }
  .tag { padding: 1px 6px; border-radius: 999px; background: var(--bg-sunk); font-size: var(--text-caption); color: var(--fg-muted); }
  .lnk { color: var(--fg); }
</style>
