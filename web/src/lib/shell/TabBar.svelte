<!--
  Phone tab bar (under 1024 px; HANDOFF section 3, redraw item 7): the five places (Review, Cost, Trades, Plan, How it
  works; pages.ts tabPages). A page outside the five lights the tab it belongs to. The menu button in the top bar holds
  the rest (PhoneMenu). The current tab's glyph is berry. Each tab is the full height of the bar (64 px).
-->
<script lang="ts">
  import Icon from '../components/Icon.svelte';
  import { tabPages, hrefOf, placeOf } from '../pages';
  import { router } from '../router.svelte';

  const tabs = tabPages();
  const cur = $derived(router.route.id);
</script>

<nav class="tabbar hand-only" aria-label="Pages" style:--tabs={tabs.length}>
  {#each tabs as t (t.id)}
    <a href={hrefOf(t)} aria-current={cur === t.id ? 'page' : undefined} data-here={cur !== t.id && placeOf(cur) === t.id ? '' : undefined}><Icon name={t.tabIcon ?? t.icon} size={20} /><span>{t.tab}</span></a>
  {/each}
</nav>

<style>
  .tabbar { grid-area: tabbar; display: grid !important; grid-template-columns: repeat(var(--tabs), 1fr); border-top: 1px solid var(--border-subtle); background: var(--bg-card); padding-bottom: env(safe-area-inset-bottom); position: relative; z-index: 25; }
  a { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 4px; font: 500 11px/12px var(--font-sans); color: var(--fg-muted); text-decoration: none; background: none; cursor: pointer; }
  [aria-current="page"], [data-here] { color: var(--fg); }
  [aria-current="page"] :global(.ic), [data-here] :global(.ic) { color: var(--tare); }
  @media (width >= 1024px) { .tabbar { display: none !important; } }
</style>
