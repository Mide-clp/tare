<!--
  What the trading apps charged (PLAN-v3 T6): for each app Tare can name, its trades, what it took and its rate as
  measured, against its own published rate; then what the same trades would have paid in Jupiter's published fee.
  Every rate names its page and the day it was read, and says when it is assumed. Trades with no named app get one
  line. Props: apps (trips.apps), you (the "you" form), dates ("from 8 Jun to 5 Dec").
-->
<script lang="ts">
  import Fig from '../../lib/components/Fig.svelte';
  import Disclosure from '../../lib/components/Disclosure.svelte';
  import { num, plural, THIN } from '../../lib/format';
  import type { AppCompare } from './data';

  let { apps, you = false, dates = '' }: { apps: AppCompare; you?: boolean; dates?: string } = $props();
  const named = $derived(apps.apps.filter((a) => a.app));
  const other = $derived(apps.apps.find((a) => !a.app) ?? null);
  const r = $derived(apps.route);
  const pct = (v: number) => `${num(v, v < 0.1 ? 3 : 2)}%`;
  const longDay = (d: string) => new Date(d + 'T00:00:00Z').toLocaleDateString('en-GB', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' });
</script>

{#if named.length}
  <section class="card apps" aria-label="What the trading apps charged">
    <h2 class="apps-t">What the trading apps charged</h2>
    <p class="muted cover">Trades {dates}, buys and sales.</p>
    {#each named as a (a.app)}
      <p>{plural(a.trades, 'trade')} through the {a.app} paid it <Fig>{num(a.fee_sol, 2)}{THIN}SOL</Fig>{#if a.fee_pct != null}, {pct(a.fee_pct)} of the <Fig>{num(a.volume_sol, 1)}{THIN}SOL</Fig> traded{/if}.{#if a.published}{' '}Its fee page says {pct(a.published.pct)}{a.published.assumed ? ' (assumed, see below)' : ''}.{/if}
        {#if a.saved_sol > 0}Through {r.name}’s own swap, at its published {pct(r.pct)} ({pct(r.new_pct)} on tokens under a day old), the same trades would have paid about <Fig>{num(a.route_sol, 2)}{THIN}SOL</Fig>: <b><Fig>{num(a.saved_sol, 2)}{THIN}SOL</Fig> less</b>.
        {:else}{r.name}’s own swap, at its published rates, would not have been cheaper for these trades.{/if}</p>
    {/each}
    {#if other}<p class="muted">The other {plural(other.trades, 'trade')} went straight to a pool or through an app Tare does not name, and paid <Fig>{num(other.fee_sol, 2)}{THIN}SOL</Fig> in app fees.</p>{/if}
    <Disclosure summary="Where these rates come from">
      <ul class="src">
        {#each named.filter((a) => a.published) as a (a.app)}
          <li><b>{a.app}: {pct(a.published!.pct)}</b>{#if a.published!.assumed} <span class="tag">Assumed</span>{/if}. {a.published!.note} <a class="lnk" href={a.published!.source} target="_blank" rel="noopener noreferrer">{a.app} fee page</a>, read {longDay(a.published!.read)}.</li>
        {/each}
        <li><b>{r.name}: {pct(r.pct)}, {pct(r.new_pct)} on new tokens</b>{#if r.assumed} <span class="tag">Assumed</span>{/if}. {r.note} <a class="lnk" href={r.source} target="_blank" rel="noopener noreferrer">{r.name} fee page</a>, read {longDay(r.read)}.</li>
      </ul>
      <p class="muted">{apps.note} The rate Tare gives for {you ? 'your' : 'this wallet’s'} trades is the SOL paid to the app over the SOL traded.</p>
    </Disclosure>
  </section>
{/if}

<style>
  .apps { padding: 20px 24px; margin-top: 16px; }
  .apps-t { margin: 0 0 8px; font: 600 18px/1.3 var(--font-sans); }
  .apps p { margin: 0 0 12px; }
  .cover { margin-top: -4px; font-size: var(--text-small); }
  .muted { color: var(--fg-muted); }
  .src { margin: 0 0 8px; padding-left: 18px; display: grid; gap: 8px; font-size: var(--text-small); }
  .tag { padding: 1px 6px; border-radius: 999px; background: var(--bg-sunk); font-size: var(--text-caption); }
  .lnk { color: var(--fg); }
</style>
