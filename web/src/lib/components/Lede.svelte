<!--
  Lede (HANDOFF section 4): a page's answer first. A kicker in small muted text (wallet label · period), then the
  verdict in title type (28/36, 600, measure 46 ch; 22/30 on the phone), and an optional meta line right under it at
  body size, on desk too (HANDOFF 5 Dec, design review 17), that says what it counts or the rule it names. Figures inside the verdict go in <Fig> (or any .n / .fig span) and print in --tare-ink.
  The sentence comes from the data (a screen composes it from the API's figures); never write a fixed one.
  <Lede kicker={[wallet.label, 'November 2026']} meta="A closed trade is a buy you have since sold.">
    Your {n} trades lost <Fig>{sol(cost)}</Fig> to costs.
  </Lede>
  Placeholder screens pass only `sentence`.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  let { kicker = [], sentence, meta, children }: { kicker?: (string | null | undefined)[]; sentence?: string; meta?: string | Snippet; children?: Snippet } = $props();
  const parts = $derived(kicker.filter((k): k is string => !!k));
</script>

<header class="lede">
  {#if parts.length}
    <p class="lede-k">{#each parts as k, i (i)}{#if i}<span class="lede-sep" aria-hidden="true">·</span>{/if}<span>{k}</span>{/each}</p>
  {/if}
  <div class="lede-row">
    <h1 class="lede-s">{#if children}{@render children()}{:else}{sentence}{/if}</h1>
    {#if meta}<p class="lede-m">{#if typeof meta === 'string'}{meta}{:else}{@render meta()}{/if}</p>{/if}
  </div>
</header>

<style>
  .lede { margin: 8px 0 20px; }
  .lede-k { display: flex; gap: 6px; align-items: center; flex-wrap: wrap; margin: 0 0 6px; font-size: var(--text-small); line-height: var(--text-small-lh); color: var(--fg-muted); }
  .lede-sep { color: var(--fg-faint); }
  /* under 600 px: one item a line, no dot, so none is left hanging at a line's end (HANDOFF 5 Dec, kicker on the phone) */
  @media (width < 600px) { .lede-k { display: flex; flex-direction: column; align-items: flex-start; gap: 2px; } .lede-sep { display: none; } }
  .lede-row { display: block; }
  .lede-s { margin: 0; font: 600 var(--text-title)/var(--text-title-lh) var(--font-sans); letter-spacing: var(--tracking-title); max-width: 46ch; text-wrap: balance; }
  .lede-s :global(.fig), .lede-s :global(.n) { font-weight: 600; color: var(--tare-ink); }
  .lede-m { margin: 8px 0 0; font-size: var(--text-body); line-height: var(--text-body-lh); color: var(--fg-muted); max-width: 64ch; }
  @media (width < 1024px) {
    .lede { margin: 4px 0 16px; }
    .lede-m { margin-top: 6px; max-width: none; }
    .lede-s :global(.n) { white-space: nowrap; }
  }
</style>
