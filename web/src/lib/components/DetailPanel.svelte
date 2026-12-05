<!--
  DetailPanel (HANDOFF section 3): whatever is picked, in the platform's Inspector, restyled. Desk (1024 px and up):
  a sticky white card 360 px wide in the page's right column, always there (closable false), its kind line on top.
  Phone: a bottom sheet 56 dvh above the tab bar with a grab handle and a Close control; `open` raises it (a row or a
  dot picked) and it goes down on Close, Escape or a tap outside, up in 240 ms (at once under reduced motion).
  Put it in <Page>'s aside snippet. Props: kind (the panel's first line: "This trade"), open (bindable, the phone
  sheet), onclose, help (a key in lib/copy/help.ts: a help mark (?) right after the kind line, desk and phone alike;
  the kind line is often a value, a date or a period, so it is never looked up), children. Inside, headings and named figures take a HelpMark after their words
  (<dt>Market price<HelpMark label="Market price" kind="figure" /></dt>).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { Inspector } from '@platform/ui/components';
  import HelpMark from './HelpMark.svelte';
  import type { HelpKey } from '../copy/help';

  let { kind = 'Detail', open = $bindable(false), onclose, help, children }: { kind?: string; open?: boolean; onclose?: () => void; help?: HelpKey; children?: Snippet } = $props();
  const helpId = $derived(help ?? undefined);
  // The Inspector prints the kind line itself, so the mark is drawn here and moved in beside it.
  let mark = $state<HTMLElement | null>(null);
  $effect(() => {
    const m = mark;
    if (!m) return;
    const kindEl = m.closest('[data-component="Inspector"]')?.querySelector(':scope > .head > .kind');
    if (kindEl && m.previousElementSibling !== kindEl) kindEl.after(m);
    return () => m.remove();
  });
  const desk = new MediaQuery('(width >= 1024px)', true);
  let deskOpen = $state(true);
</script>

{#if desk.current}
  <div class="tare-panel">
    <Inspector bind:open={deskOpen} {kind} mode="docked" closable={false} width="inspector" wideWidth="inspector" emptyText="Nothing picked yet." emptyHint="Pick a row or a dot to see it here.">
      {#if helpId}<span class="dp-help" bind:this={mark}><HelpMark key={helpId} label={kind} /></span>{/if}{#if children}{@render children()}{/if}
    </Inspector>
  </div>
{:else}
  <Inspector bind:open {kind} mode="sheet" {onclose} closeLabel="Close">
    {#if helpId}<span class="dp-help" bind:this={mark}><HelpMark key={helpId} label={kind} /></span>{/if}{#if children}{@render children()}{/if}
  </Inspector>
{/if}

<style>
  /* Beside the kind line, in the panel's head: kind, mark, then (on the phone) Close at the far end. */
  :global([data-component="Inspector"] .head > .dp-help) { display: inline-flex; margin-right: auto; margin-left: 2px; }
  .tare-panel { position: sticky; top: 8px; min-width: 0; }
  /* Desk: the Inspector's docked pane as a card. */
  .tare-panel :global([data-component="Inspector"].docked) { position: static; width: 100%; height: auto; max-height: calc(100dvh - var(--layout-topbar) - 32px); overflow-y: auto; border: 1px solid var(--border-subtle); border-radius: var(--radius-lg); background: var(--bg-card); box-shadow: var(--shadow-card); scrollbar-width: thin; }
  .tare-panel :global([data-component="Inspector"] .head) { height: auto; padding: var(--space-card) var(--space-card) 0; border-bottom: 0; }
  .tare-panel :global([data-component="Inspector"] .kind) { font-size: var(--text-small); line-height: var(--text-small-lh); color: var(--fg-muted); font-weight: 400; }
  .tare-panel :global([data-component="Inspector"] .body) { padding: 2px var(--space-card) var(--space-card); }
  /* Phone: the Inspector's full-screen sheet as a bottom sheet above the tab bar. */
  :global([data-component="Inspector"].sheet.full) { top: auto; bottom: calc(var(--layout-tabbar) + env(safe-area-inset-bottom)); height: var(--layout-sheet); width: 100vw; border-radius: var(--radius-xl) var(--radius-xl) 0 0; background: var(--bg-card); box-shadow: var(--shadow-dialog); }
  :global([data-component="Inspector"].sheet.full::before) { content: ""; display: block; width: 36px; height: 4px; border-radius: 2px; background: var(--border); margin: 8px auto 0; flex: none; }
  :global([data-component="Inspector"].sheet.full .head) { height: 44px; padding: 0 8px 0 16px; border-bottom: 0; }
  :global([data-component="Inspector"].sheet.full .kind) { font-size: var(--text-small); color: var(--fg-muted); font-weight: 400; }
  :global([data-component="Inspector"].sheet.full .body) { padding: 0 16px 16px; }
  @media (prefers-reduced-motion: no-preference) { :global([data-component="Inspector"].sheet.full[data-state="open"]) { animation: tare-sheet-up var(--motion-sheet) var(--ease-studio) both; } }
</style>
