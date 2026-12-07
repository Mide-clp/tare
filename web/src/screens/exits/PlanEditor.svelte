<!--
  Exits, writing a plan (a new one may start from suggested steps, fresh): up to 8 targets, each a price as a multiple of the average buy price
  and how much to sell there (a share of what was bought, or enough to take the stake back). The sum of the shares
  is shown as it is typed; over 100% the save is refused here and by the server, with the sum. Saving makes a new
  version; the one before is kept. Cancel, or Escape, leaves the plan as it was.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { Button } from '@platform/ui/components';
  import { ApiError } from '../../lib/api';
  import { num } from '../../lib/format';
  import { plannedPct, putExit, share, times, type ExitOne, type Step } from './data';

  let { walletId, mint, sym, steps, fresh = false, max = 8, onsaved, oncancel }: {
    walletId: string; mint: string; sym: string; steps: Step[]; fresh?: boolean; max?: number; onsaved: (x: ExitOne) => void; oncancel: () => void;
  } = $props();

  type Row = { at: string; sell: 'share' | 'stake'; pct: string };
  const id = $props.id();
  const toRow = (s: Step): Row => ({ at: String(s.at_multiple), sell: s.sell, pct: s.share_pct == null ? '' : String(s.share_pct) });
  // the plan in force, or a first target to start from
  let rows = $state<Row[]>(untrack(() => (steps.length ? steps.map(toRow) : [{ at: '2', sell: 'share', pct: '50' }])));
  let busy = $state(false);
  let error = $state<string | null>(null);

  const numOf = (s: string) => Number(s.replace(/[×x%,\s]/g, ''));
  const parsed = $derived<Step[]>(rows.map((r) => ({ at_multiple: numOf(r.at), sell: r.sell, share_pct: r.sell === 'share' ? numOf(r.pct) : null })));
  const sum = $derived(parsed.reduce((a, s) => a + (Number.isFinite(plannedPct(s)) ? plannedPct(s) : 0), 0));
  const stakes = $derived(rows.filter((r) => r.sell === 'stake').length);
  const problem = $derived.by(() => {
    for (const [i, s] of parsed.entries()) {
      if (!Number.isFinite(s.at_multiple) || s.at_multiple <= 1 || s.at_multiple > 1000) return `Target ${i + 1}: the price must be above 1× what you paid and at most 1,000×.`;
      if (i > 0 && !(s.at_multiple > parsed[i - 1].at_multiple)) return `Target ${i + 1}: its price must be higher than target ${i}'s.`;
      if (s.sell === 'share' && (!Number.isFinite(s.share_pct!) || s.share_pct! <= 0 || s.share_pct! > 100)) return `Target ${i + 1}: say how much to sell, above 0% and at most 100%.`;
    }
    if (stakes > 1) return 'Only one target can take your stake back.';
    if (sum > 100 + 1e-9) return `These targets add up to ${num(sum, sum % 1 ? 1 : 0)}% of what you bought. A plan can sell at most 100%.`;
    return null;
  });

  function add() {
    const last = parsed[parsed.length - 1];
    const at = last && Number.isFinite(last.at_multiple) ? Math.max(2, Math.ceil(last.at_multiple * 2)) : 2;
    rows = [...rows, { at: String(at), sell: 'share', pct: String(Math.max(0, Math.min(25, Math.floor(100 - sum)))) }];
  }
  const drop = (i: number) => { rows = rows.filter((_, j) => j !== i); };

  async function save(clear = false) {
    // over 100% the sum line already says so, in red
    if (!clear && problem) { error = sum > 100 + 1e-9 && stakes <= 1 ? null : problem; return; }
    busy = true; error = null;
    try { onsaved(await putExit(walletId, mint, clear ? [] : parsed)); }
    catch (e) { error = e instanceof ApiError ? e.message : 'Tare could not save the plan. Try again.'; }
    finally { busy = false; }
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<section class="card card-pad ed" aria-labelledby="{id}-t" onkeydown={(e) => { if (e.key === 'Escape') oncancel(); }}>
  <h2 class="card-t" id="{id}-t">{steps.length && !fresh ? 'Edit the plan for' : 'Write a plan for'} {sym}</h2>
  <p class="note">Each target is a price, as times what you paid on average, and how much to sell there. Tare never sells for you. Earlier versions are kept.</p>
  <ol class="steps">
    {#each rows as r, i (i)}
      <li>
        <span class="n">Target {i + 1}</span>
        <label class="field f-at"><span class="sr">Price for target {i + 1}, times what you paid</span>
          <input id="{id}-at{i}" inputmode="decimal" bind:value={r.at} autocomplete="off" /><span>×</span></label>
        <div class="seg" role="group" aria-label="What target {i + 1} sells">
          <button type="button" aria-pressed={r.sell === 'share'} onclick={() => (r.sell = 'share')}>A share</button>
          <button type="button" aria-pressed={r.sell === 'stake'} onclick={() => { r.sell = 'stake'; r.pct = ''; }}>My stake back</button>
        </div>
        {#if r.sell === 'share'}
          <label class="field f-pct"><span class="sr">Share of what you bought for target {i + 1}</span>
            <input inputmode="decimal" bind:value={r.pct} autocomplete="off" /><span>%</span></label>
        {:else}
          {@const m = numOf(r.at)}
          <span class="stake note">{Number.isFinite(m) && m > 1 ? `about ${num(100 / m, 1)}% at ${times(m)}` : ''}</span>
        {/if}
        <span class="rm"><Button variant="ghost" size="sm" glyph="x" iconOnly aria-label="Remove target {i + 1}" onclick={() => drop(i)}>Remove target {i + 1}</Button></span>
      </li>
    {/each}
  </ol>
  <p class="sum" class:is-over={sum > 100 + 1e-9} aria-live="polite">{sum > 100 + 1e-9 ? `These targets add up to ${share(sum)} of what you bought. A plan can sell at most 100%.` : `These targets sell ${share(sum)} of what you bought${sum < 99.95 ? `, and keep ${share(100 - sum)}` : ''}.`}</p>
  {#if error}<p class="field-msg is-danger" role="alert">{error}</p>{/if}
  <div class="acts">
    {#if rows.length < max}<Button variant="neutral" size="sm" glyph="plus" onclick={add}>Add a target</Button>{/if}
    <span class="grow"></span>
    {#if steps.length}<Button variant="link" size="sm" disabled={busy} onclick={() => save(true)}>Take the plan off</Button>{/if}
    <Button variant="neutral" size="sm" onclick={oncancel}>Cancel</Button>
    <Button variant="primary" size="sm" pending={busy} pendingLabel="Saving" disabled={!rows.length} onclick={() => save()}>Save the plan</Button>
  </div>
</section>

<style>
  .ed .note { margin: 0 0 12px; }
  .steps { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  .steps li { display: grid; grid-template-columns: 72px 112px max-content minmax(112px, max-content) auto; justify-content: start; gap: 8px 12px; align-items: center; }
  .n { font-size: var(--text-small); color: var(--fg-muted); }
  .field input { font-variant-numeric: tabular-nums; }
  .stake { margin: 0; }
  .sum { margin: 12px 0 0; font-size: var(--text-small); }
  .sum.is-over { color: var(--danger); font-weight: 600; }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-top: 12px; }
  .grow { flex: 1; }
  .seg button { white-space: nowrap; }
  @media (width < 600px) {
    .steps li { grid-template-columns: minmax(0, 1fr) auto; grid-template-areas: "n rm" "at at" "seg seg" "pct pct"; padding-bottom: 8px; border-bottom: 1px solid var(--border-subtle); }
    .n { grid-area: n; }
    .rm { grid-area: rm; }
    .f-at { grid-area: at; }
    .seg { grid-area: seg; justify-self: start; }
    .f-pct, .stake { grid-area: pct; }
  }
</style>
