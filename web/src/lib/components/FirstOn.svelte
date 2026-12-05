<!--
  FirstOn (HANDOFF 5 Dec, UI.firstOn): a page with no answer yet says when its first answer comes, as a product would.
  One card: a calendar glyph, "First results <when>", one sentence on what it waits for, an optional bar (so far, of
  what is needed, in words), and one way to carry on meanwhile (children).
  Props: when ("at 16:20 today", "on 28 December"), why, what (an optional line above), soFar ([n, of, words]).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Icon from './Icon.svelte';
  let { when, why, what, soFar, children }: { when: string; why: string; what?: string; soFar?: [number, number, string]; children?: Snippet } = $props();
</script>

<section class="card first-on" aria-label="First results">
  <span class="first-on-i"><Icon name="calendar" size={20} /></span>
  <div class="first-on-b">
    {#if what}<p class="first-on-k">{what}</p>{/if}
    <h2 class="first-on-h">First results {when}</h2>
    <p>{why}</p>
    {#if soFar}
      <div class="first-on-prog"><div class="prog" role="img" aria-label={soFar[2]}><div class="prog-bar" style:width="{Math.round((soFar[0] / soFar[1]) * 100)}%"></div></div><span class="muted">{soFar[2]}</span></div>
    {/if}
    {#if children}<div class="first-on-acts">{@render children()}</div>{/if}
  </div>
</section>

<style>
  .first-on { padding: 20px 24px; display: flex; gap: 16px; align-items: flex-start; }
  .first-on-i { width: 40px; height: 40px; border-radius: var(--radius-sm); background: var(--bg-sunk); display: inline-flex; align-items: center; justify-content: center; flex: none; }
  .first-on-b { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
  .first-on-b p { margin: 0; max-width: 60ch; }
  .first-on-k { color: var(--fg-muted); font-size: var(--text-small); }
  .first-on-h { margin: 0; font: 600 18px/1.3 var(--font-sans); }
  .first-on-prog { display: flex; align-items: center; gap: 12px; }
  .prog { width: 200px; height: 6px; border-radius: 999px; background: var(--bg-sunk); overflow: hidden; }
  .prog-bar { height: 100%; background: var(--fg); }
  .muted { color: var(--fg-muted); font-size: var(--text-small); }
  .first-on-acts { margin-top: 4px; display: flex; gap: 8px; flex-wrap: wrap; }
</style>
