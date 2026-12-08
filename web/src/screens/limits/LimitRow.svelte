<!--
  One row of Your limits (a meter and a stepper): the name of the limit and what it guards.
  A track shows how far the trades of the wallet went over the report dates. The part past the limit is red.
  The limit is a marker. While a change is not saved, the saved limit stays as a faint mark.
  Then the reading in words with its dates, and minus and plus when the reader can change it.
  To move the limit, drag along the track, or use the arrow keys on it.
-->
<script lang="ts">
  import { Button } from '@platform/ui/components';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';
  import { dayMonth, plural } from '../../lib/format';
  import { capWords, NAME, nudge, readingLead, SAYS, stepsOf, UNIT, valWords, type Key, type Reading } from './data';

  let { k, reading, draft, saved, weighed = draft, editable, selected = false, dates, you, trades, onpick, onset }: {
    k: Key; reading: Reading | null; draft: number; saved: number; editable: boolean; selected?: boolean; dates: string; you: boolean;
    /** the limit used for the check (the one answer of the page). It is the draft until the answer comes. */
    weighed?: number;
    /** the trades over the dates read, for "checked on 7 of 58 trades" */
    trades: number;
    /** open: true for a click on the row (opens the sheet on a phone), false for the controls */
    onpick: (open: boolean) => void;
    /** a new value. commit is true when the change is complete (release, a key, a button). */
    onset: (v: number, commit: boolean) => void;
  } = $props();

  const unit = $derived(UNIT[k]);
  const value = $derived(reading?.value ?? null);
  const over = $derived(value != null && value > weighed * (1 + 1e-9));
  // the end of the track: room for the limit and the reading, on a round step
  const scale = $derived.by(() => {
    const need = Math.max(saved * 2, draft * 1.15, (value ?? 0) * 1.1);
    return stepsOf(k).find((s) => s >= need) ?? need;
  });
  const at = (v: number) => `${(Math.min(Math.max(v, 0), scale) / scale) * 100}%`;
  const changed = $derived(Math.abs(draft - saved) > 1e-9);

  /** the reading in words: "Your largest trade, from 5 Nov to 5 Dec: 19.91 SOL" */
  const lead = $derived(`${readingLead(k, you)}, ${dates}`);
  const fig = $derived.by(() => {
    if (!reading) return '';
    if (k === 'daily_loss') {
      if (reading.value == null) return 'no token sold in full';
      if (reading.value <= 0) return 'no day lost money';
      return `${valWords(reading.value, 'SOL')} lost${reading.day ? ` on ${dayMonth(reading.day + 'T00:00:00Z')}` : ''}`;
    }
    if (reading.value == null) return k === 'pool_share' ? 'not known, no pool’s size from near these trades' : 'not known, no trade’s price impact checked';
    return valWords(reading.value, unit);
  });
  const base = $derived(reading && (k === 'pool_share' || k === 'price_impact') && reading.counted > 0 && reading.counted < trades
    ? `checked on ${reading.counted} of ${plural(trades, 'trade')}` : '');

  let track = $state<HTMLElement | null>(null);
  let dragging = false;
  function snap(px: number): number {
    const r = track!.getBoundingClientRect();
    const v = ((px - r.left) / r.width) * scale;
    const s = stepsOf(k);
    let best = s[0];
    for (const x of s) if (Math.abs(x - v) < Math.abs(best - v)) best = x;
    return best;
  }
  function down(e: PointerEvent) {
    if (!editable || e.button !== 0) return;
    (e.currentTarget as Element).setPointerCapture(e.pointerId);
    dragging = true;
    onpick(false);
    onset(snap(e.clientX), false);
  }
  function move(e: PointerEvent) { if (dragging) onset(snap(e.clientX), false); }
  function up(e: PointerEvent) { if (!dragging) return; dragging = false; onset(snap(e.clientX), true); }
  function key(e: KeyboardEvent) {
    if (!editable) return;
    if (e.key === 'ArrowRight' || e.key === 'ArrowUp') { onset(nudge(k, draft, 1), true); e.preventDefault(); }
    else if (e.key === 'ArrowLeft' || e.key === 'ArrowDown') { onset(nudge(k, draft, -1), true); e.preventDefault(); }
  }
  const stepsK = $derived(stepsOf(k));
</script>

<!-- svelte-ignore a11y_click_events_have_key_events -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div class="lm-row" class:is-sel={selected} role="listitem" onclick={(e) => { if (!(e.target as HTMLElement).closest('button, .lm-track')) onpick(true); }}>
  <div class="lm-name">
    <h3>{NAME[k]}<HelpMark label={NAME[k]} kind="heading" screen="limits" /></h3>
    <p>{SAYS[k]}</p>
  </div>
  <div class="lm-meter">
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div class="lm-track" bind:this={track} class:is-edit={editable}
      role={editable ? 'slider' : 'img'} tabindex={editable ? 0 : undefined}
      aria-label={editable ? NAME[k] : `${NAME[k]}: ${capWords(draft, unit)}. ${lead}: ${fig}.`}
      aria-valuemin={editable ? stepsK[0] : undefined} aria-valuemax={editable ? stepsK[stepsK.length - 1] : undefined}
      aria-valuenow={editable ? draft : undefined} aria-valuetext={editable ? capWords(draft, unit) : undefined}
      onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={up} onkeydown={key}>
      {#if value != null && value > 0}
        <span class="lm-rec" style:width={at(Math.min(value, draft))}></span>
        {#if over}<span class="lm-past" style:left={at(draft)} style:width="calc({at(value)} - {at(draft)})"></span>{/if}
      {/if}
      {#if changed}<span class="lm-was" style:left={at(saved)} title="Saved: {capWords(saved, unit)}"></span>{/if}
      <span class="lm-cap" style:left={at(draft)}></span>
    </div>
    <p class="lm-rec-t">{lead}: <span class="lm-fig"><b>{fig}</b>{#if base}<span class="muted">, {base}</span>{/if}{#if over}<StateChip tone="warning">Over</StateChip>{/if}</span></p>
  </div>
  <div class="lm-step">
    {#if editable}
      <Button variant="ghost" size="sm" glyph="minus" iconOnly aria-label="Lower {NAME[k]}" disabled={draft <= stepsK[0] + 1e-9} onclick={() => { onpick(false); onset(nudge(k, draft, -1), true); }}>Lower {NAME[k]}</Button>
    {/if}
    <span class="lm-val" class:is-changed={changed}>{capWords(draft, unit)}</span>
    {#if editable}
      <Button variant="ghost" size="sm" glyph="plus" iconOnly aria-label="Raise {NAME[k]}" disabled={draft >= stepsK[stepsK.length - 1] - 1e-9} onclick={() => { onpick(false); onset(nudge(k, draft, 1), true); }}>Raise {NAME[k]}</Button>
    {/if}
  </div>
</div>

<style>
  .lm-row { display: grid; grid-template-columns: minmax(180px, 240px) minmax(0, 1fr) 148px; gap: 8px 24px; align-items: center; padding: 16px 20px; border-top: 1px solid var(--border-subtle); cursor: default; }
  .lm-row:first-child { border-top: 0; }
  .lm-row.is-sel { background: var(--layer-cursor, var(--bg-sunk)); box-shadow: inset 3px 0 0 var(--tare); }
  .lm-name h3 { display: flex; align-items: center; gap: 4px; margin: 0; font: 600 var(--text-body)/1.3 var(--font-sans); }
  .lm-name p { margin: 2px 0 0; font-size: var(--text-small); color: var(--fg-muted); }
  .lm-meter { min-width: 0; }
  .lm-track { position: relative; height: 10px; border-radius: 5px; background: var(--bg-sunk); margin: 8px 0; touch-action: none; }
  .lm-track.is-edit { cursor: ew-resize; }
  .lm-track:focus-visible { outline: 2px solid var(--ring); outline-offset: 4px; }
  .lm-rec { position: absolute; inset: 0 auto 0 0; border-radius: 5px; background: var(--border-strong); }
  .lm-past { position: absolute; top: 0; bottom: 0; border-radius: 0 5px 5px 0; background: var(--danger); }
  .lm-cap { position: absolute; top: -6px; bottom: -6px; width: 3px; margin-left: -1.5px; border-radius: 2px; background: var(--fg); }
  .lm-was { position: absolute; top: -4px; bottom: -4px; width: 0; margin-left: -1px; border-left: 2px dashed var(--fg-faint); }
  .lm-rec-t { margin: 0; font-size: var(--text-small); color: var(--fg-muted); }
  .lm-fig { display: inline-flex; flex-wrap: wrap; align-items: center; column-gap: 0; color: var(--fg); }
  .lm-fig b { font-weight: 600; font-variant-numeric: tabular-nums; white-space: nowrap; }
  .lm-fig :global(.state), .lm-fig :global([data-component="StateChip"]) { margin-left: 8px; }
  .lm-step { display: flex; align-items: center; justify-content: flex-end; gap: 4px; }
  .lm-val { min-width: 64px; text-align: center; font: 600 var(--text-body)/1 var(--font-sans); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .lm-val.is-changed { color: var(--tare-ink); }
  .muted { color: var(--fg-muted); }
  @media (width < 1024px) {
    .lm-row { grid-template-columns: minmax(0, 1fr) auto; grid-template-areas: "name step" "meter meter"; padding: 14px 16px; }
    .lm-name { grid-area: name; }
    .lm-step { grid-area: step; }
    .lm-meter { grid-area: meter; }
  }
</style>
