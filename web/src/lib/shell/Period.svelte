<!--
  The period picker of the wallet pages (pages with period: true in lib/pages.ts): 7 days, 1 month, 3 months,
  6 months, 1 year. It sets shell.period, carried in the address as period=, and every figure on the page follows it.
  form="bar" (desk, 1100 px and wider, in the top bar): five segments with the full words, each with its dates as the
  tooltip. form="page" (narrower, at the head of the page): one full-width 44 px button with the chosen label and its
  dates, which opens a sheet of five rows.
  A period the report does not fully cover yet carries a small ring; while older history is read the sheet row and
  the button say how far back it has got.
-->
<script lang="ts">
  import { Dialog } from 'bits-ui';
  import Icon from '../components/Icon.svelte';
  import { shell } from './shell.svelte';
  import { session } from '../session.svelte';
  import { PERIODS, coveredSpan, periodDates, periodSpan, type Period } from '../period';
  import { dayMonthLong } from '../format';
  import { restWords } from '../history';

  let { form = 'bar' }: { form?: 'bar' | 'page' } = $props();
  const w = $derived(session.wallet);
  let open = $state(false);
  // a period the read has not reached yet
  const reading = (p: Period) => !!w && (w.status === 'queued' || w.status === 'reading') && coveredSpan(w, p).from.getTime() - periodSpan(w, p).from.getTime() > 864e5;
  const back = $derived(w ? dayMonthLong(coveredSpan(w, shell.period).from.toISOString()) : '');
  function pick(p: Period) { open = false; if (p !== shell.period) shell.period = p; }
</script>

{#if form === 'bar'}
  <div class="seg period" role="group" aria-label="Period">
    {#each PERIODS as p (p.id)}
      <button type="button" aria-pressed={shell.period === p.id} title={periodDates(w, p.id)} onclick={() => pick(p.id)}>
        {p.label}{#if reading(p.id)}<span class="ring pd-ring" role="img" aria-label="Still being read"></span>{/if}
      </button>
    {/each}
  </div>
{:else}
  <button type="button" class="pd-b" aria-haspopup="dialog" aria-label="Period: {PERIODS.find((p) => p.id === shell.period)?.label}" onclick={() => (open = true)}>
    <Icon name="calendar" size={16} />
    <b>{PERIODS.find((p) => p.id === shell.period)?.label}</b>
    <span class="pd-d">{reading(shell.period) ? `read back to ${back}` : periodDates(w, shell.period)}</span>
    <Icon name="chevron-down" size={14} class="pd-c" />
  </button>
  <Dialog.Root bind:open>
    <Dialog.Portal>
      <Dialog.Overlay class="sheet-scrim" />
      <Dialog.Content class="more-sheet" aria-describedby="pd-note">
        <span class="pd-grab" aria-hidden="true"></span>
        <Dialog.Title class="more-t">Period</Dialog.Title>
        <div role="radiogroup" aria-label="Period">
          {#each PERIODS as p (p.id)}
            <button type="button" class="pd-r" role="radio" aria-checked={shell.period === p.id} onclick={() => pick(p.id)}>
              <span class="pd-w"><b>{p.label}</b>
                <span class="pd-d">{#if reading(p.id) && w}Read back to {dayMonthLong(coveredSpan(w, p.id).from.toISOString())} so far. {restWords(w)}{:else}{periodDates(w, p.id)}{/if}</span></span>
              {#if reading(p.id)}<span class="ring" role="img" aria-label="Still being read"></span>{/if}
              {#if shell.period === p.id}<Icon name="check" size={16} />{/if}
            </button>
          {/each}
        </div>
        <p class="pd-note" id="pd-note">Every page follows the period you pick.</p>
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>
{/if}

<style>
  .period button { display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; }
  .pd-ring { width: 10px; height: 10px; }
  .pd-b { display: flex; align-items: center; gap: 8px; width: 100%; min-height: 44px; padding: 0 12px; border: 1px solid var(--border); border-radius: 12px; background: var(--bg-card); color: var(--fg); font: inherit; text-align: left; cursor: pointer; }
  .pd-b :global(.pd-c) { margin-left: auto; color: var(--fg-muted); }
  .pd-d { color: var(--fg-muted); font-size: var(--text-small); }
  .pd-grab { display: block; flex: none; width: 36px; height: 4px; border-radius: 2px; background: var(--border); margin: 0 auto 8px; }
  .pd-r { display: flex; align-items: center; gap: 10px; width: 100%; min-height: 52px; padding: 8px 10px; border: 0; border-radius: var(--radius-sm); background: none; color: var(--fg); font: inherit; text-align: left; cursor: pointer; }
  .pd-r:hover, .pd-r[aria-checked="true"] { background: var(--bg-hover); }
  .pd-w { display: flex; flex-direction: column; gap: 2px; flex: 1; min-width: 0; }
  .pd-note { margin: 8px 10px 0; font-size: var(--text-small); color: var(--fg-muted); }
</style>
