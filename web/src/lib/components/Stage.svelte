<!--
  Stage (HANDOFF section 4): the card every chart sits in. Padding 12. A segmented switch (sunk track, the selected
  segment white with a contact shadow; the row fades at its edge on the phone to show it scrolls); the chart well
  340 px, r10, --bg-sunk; tool buttons 32 px r10 at the well's top right (the tooltip carries the key); a hint pill
  above the plot (beside the switch on desk, under it on the phone), never over the ticks, that fades on the first
  input; a stepper and a one-line caption under it (on the phone the caption takes its own line under the stepper).
  Tabs are 44 px high on the phone. Switching tabs turns the view
  (out 160 ms 24 px, in 320 ms the other way); a 120 ms fade under reduced motion. After 1.8 s without input the well
  gets data-idle="true" (the selected dot's ring breathes, charts.css).
  The platform's Stage (stage/Stage.svelte) puts a rail beside the stage and the panel inside it; Tare's layout keeps
  the tools inside the well and the panel as the page's own detail panel, so this is Tare's own.

  Props
    label                 the region's name ("Cost of every trade")
    tabs: { key, label, n? }[] and tab (bindable); tabs take no help mark (a control in a control; HANDOFF section 4)
    tools: { key, label, icon or text, keys?, pressed?, disabled?, onclick }[]   (a { sep: true } entry spaces a group;
                          text is a short face in place of a glyph, as "1 d", "7 d", "30 d"; label stays the name)
    hint                  the pill's words ("Click a dot to see that trade")
    step: { label, noun?, prev, next }  the stepper: label names what it steps and where ("Trade 3 of 151",
                          "Token 2 of 8"); noun names one ("trade") for the buttons, "Previous trade" and "Next
                          trade". No label (or no step) and the stepper is hidden: it has nothing to step.
    caption               snippet or string: one line in Tare's voice; add <CoinGeckoAttribution variant="compact" />
    legend: { label, help?, swatch? }[]
                          the chart's key, under the well: a swatch (a class from charts.css: sw-impact, sw-timing,
                          sw-fees, sw-ink, sw-joined, or any class the chart defines) and the words, each with its help
                          mark when lib/copy/help.ts has a sentence (kind legend; help names another key)
    Axis titles drawn in the chart's SVG take their marks from ChartMark, placed by the chart itself.
    height                the well's height (default the layout.stage token)
    children              snippet({ tab, dir }): the chart
-->
<script lang="ts" module>
  import type { IconName } from './Icon.svelte';
  type ToolBase = { key: string; label: string; keys?: string; pressed?: boolean; disabled?: boolean; onclick: () => void };
  export type StageTool = (ToolBase & ({ icon: IconName; text?: never } | { text: string; icon?: never })) | { sep: true; key: string };
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import { fade, fly } from 'svelte/transition';
  import { Tip } from '@platform/ui/components';
  import Icon from './Icon.svelte';
  import { reducedMotion } from '../theme.svelte';
  import HelpMark from './HelpMark.svelte';
  import type { HelpKey } from '../copy/help';

  let { label, tabs = [], tab = $bindable(tabs[0]?.key ?? ''), tools = [], hint, step, caption, legend = [], height, children }: {
    label: string; tabs?: { key: string; label: string; n?: number }[];
    legend?: { label: string; help?: HelpKey; swatch?: string }[]; tab?: string; tools?: StageTool[]; hint?: string;
    step?: { label?: string | null; noun?: string; prev: () => void; next: () => void }; caption?: Snippet | string; height?: string;
    children: Snippet<[{ tab: string; dir: number }]>;
  } = $props();

  let dir = $state(0);
  let touched = $state(false);
  let idle = $state(false);
  let idleT: ReturnType<typeof setTimeout> | undefined;
  const wake = () => { touched = true; idle = false; clearTimeout(idleT); idleT = setTimeout(() => (idle = true), 1800); };
  $effect(() => { idleT = setTimeout(() => (idle = true), 1800); return () => clearTimeout(idleT); });

  function choose(k: string) {
    if (k === tab) return;
    const ids = tabs.map((t) => t.key);
    dir = Math.sign(ids.indexOf(k) - ids.indexOf(tab));
    tab = k;
  }
  function tabKey(e: KeyboardEvent) {
    const ids = tabs.map((t) => t.key), i = ids.indexOf(tab);
    if (e.key === 'ArrowRight' && i < ids.length - 1) { choose(ids[i + 1]); e.preventDefault(); }
    if (e.key === 'ArrowLeft' && i > 0) { choose(ids[i - 1]); e.preventDefault(); }
  }
  const out = (node: Element) => (reducedMotion() ? fade(node, { duration: 120 }) : fly(node, { x: -24 * dir, duration: 160, opacity: 0 }));
  const inn = (node: Element) => (reducedMotion() ? fade(node, { duration: 120 }) : fly(node, { x: 24 * dir, duration: 320, opacity: 0 }));
</script>

<section class="stage card" aria-label={label}>
  {#if tabs.length || hint}<div class="top">
  {#if tabs.length}
    <!-- svelte-ignore a11y_interactive_supports_focus -->
    <div class="tabs" role="tablist" aria-label={label} tabindex="-1" onkeydown={tabKey}>
      {#each tabs as t (t.key)}
        <button class="tab" role="tab" type="button" aria-selected={t.key === tab} tabindex={t.key === tab ? 0 : -1} onclick={() => choose(t.key)}>
          <span>{t.label}</span>{#if t.n != null}<span class="tab-n">{t.n}</span>{/if}
        </button>
      {/each}
    </div>
  {/if}
  {#if hint}<div class="hint" class:gone={touched} aria-hidden={touched}>{hint}</div>{/if}
  </div>{/if}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="well" data-idle={idle ? 'true' : undefined} style:height={height} onpointermove={wake} onpointerdown={wake} onkeydown={wake} onwheel={wake}>
    {#key tab}
      <div class="view" in:inn out:out>{@render children({ tab, dir })}</div>
    {/key}
    {#if tools.length}
      <div class="tools" role="toolbar" aria-label="Chart tools">
        {#each tools as t (t.key)}
          {#if 'sep' in t}<span class="tools-sep"></span>
          {:else}
            <Tip text={t.label} keys={t.keys}>
              {#snippet trigger(p)}
                <button {...p} class="tool" type="button" aria-label={t.label} aria-pressed={t.pressed == null ? undefined : t.pressed} disabled={t.disabled} onclick={t.onclick}>{#if t.icon}<Icon name={t.icon} size={16} />{:else}<span class="tool-t">{t.text}</span>{/if}</button>
              {/snippet}
            </Tip>
          {/if}
        {/each}
      </div>
    {/if}
  </div>
  {#if legend.length}
    <ul class="legend">
      {#each legend as l (l.label)}<li>{#if l.swatch}<span class="sw {l.swatch}" aria-hidden="true"></span>{/if}<span>{l.label}</span><HelpMark label={l.label} kind="legend" key={l.help} /></li>{/each}
    </ul>
  {/if}
  {#if step?.label || caption}
    <div class="foot">
      {#if step?.label}
        {@const prevName = step.noun ? `Previous ${step.noun}` : 'Previous'}
        {@const nextName = step.noun ? `Next ${step.noun}` : 'Next'}
        <div class="stepper">
          <button class="tool tool-sm" type="button" aria-label={prevName} title={prevName} onclick={step.prev}><Icon name="chevron-left" size={14} /></button>
          <span class="step-l" aria-live="polite">{step.label}</span>
          <button class="tool tool-sm" type="button" aria-label={nextName} title={nextName} onclick={step.next}><Icon name="chevron-right" size={14} /></button>
        </div>
      {/if}
      {#if caption}<div class="caption">{#if typeof caption === 'string'}{caption}{:else}{@render caption()}{/if}</div>{/if}
    </div>
  {/if}
</section>

<style>
  .stage { padding: 12px; }
  .top { display: flex; align-items: center; justify-content: space-between; gap: 8px 12px; flex-wrap: wrap; margin-bottom: 8px; min-width: 0; }
  .tabs { display: inline-flex; padding: 3px; gap: 2px; background: var(--bg-sunk); border-radius: var(--radius-md); max-width: 100%; overflow-x: auto; scrollbar-width: none; }
  .tab { display: inline-flex; align-items: center; gap: 6px; height: 30px; padding: 0 12px; border-radius: 7px; font: 500 var(--text-small)/1 var(--font-sans); color: var(--fg-muted); white-space: nowrap; background: none; cursor: pointer; }
  .tab:hover { color: var(--fg); }
  .tab[aria-selected="true"] { color: var(--fg); background: var(--bg-card); box-shadow: var(--shadow-card), 0 0 0 1px var(--border-subtle); }
  .tab-n { font-size: var(--text-caption); color: var(--fg-muted); font-weight: 400; }
  .legend { display: flex; flex-wrap: wrap; gap: 6px 20px; margin: 0; padding: 10px 4px 0; list-style: none; font-size: var(--text-small); line-height: var(--text-small-lh); color: var(--fg-muted); }
  .legend li { display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; }
  .well { position: relative; height: var(--layout-stage); overflow: hidden; border-radius: var(--radius-md); background: var(--bg-sunk); }
  .view { position: absolute; inset: 0; }
  .tools { position: absolute; top: 10px; right: 10px; display: flex; flex-direction: column; gap: 4px; z-index: 2; }
  .tools-sep { height: 6px; }
  .tool-t { font: 500 var(--text-caption)/1 var(--font-sans); white-space: nowrap; }
  /* The hint: above the plot, never over its ticks (review findings 13 and 19); it fades on the first input. */
  .hint { margin-left: auto; font-size: var(--text-small); line-height: var(--text-small-lh); color: var(--fg-muted); background: var(--bg-sunk); border-radius: var(--radius-pill); padding: 4px 12px; transition: opacity 400ms linear; pointer-events: none; }
  .hint.gone { opacity: 0; }
  .foot { display: flex; align-items: center; gap: 12px; min-height: 36px; padding: 10px 4px 2px; }
  .stepper { display: inline-flex; align-items: center; gap: 8px; flex: none; }
  .step-l { font-size: var(--text-small); color: var(--fg-muted); min-width: 64px; text-align: center; white-space: nowrap; font-variant-numeric: tabular-nums; }
  .caption { font-size: var(--text-small); line-height: var(--text-small-lh); color: var(--fg-muted); min-width: 0; }
  .caption :global(b), .caption :global(.fig) { font-weight: 500; color: var(--fg); }
  @media (prefers-reduced-motion: reduce) { .hint { transition: none; } }
  @media (width < 1024px) {
    .tab { height: 38px; } /* in a 3 px padded track: 44 px high (HANDOFF 5 Dec, item 19) */
    .stage { padding: 8px; }
    .well { height: 40dvh; min-height: 280px; }
    .tools { top: 8px; right: 8px; }
    .tab { height: 44px; }
    .top { display: block; }
    .hint { display: block; width: fit-content; margin: 8px 0 0; }
    /* The caption gets its own line under the stepper (review finding 19). */
    .foot { flex-direction: column; align-items: flex-start; gap: 8px; }
    /* A switch that runs past the edge fades out, so it reads as more, not as cut (Changes since approval). */
    .tabs { -webkit-mask-image: linear-gradient(to right, #000 calc(100% - 28px), transparent); mask-image: linear-gradient(to right, #000 calc(100% - 28px), transparent); padding-right: 24px; }
  }
</style>
