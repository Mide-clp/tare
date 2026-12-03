<!--
  Phone tab bar (under 1024 px; HANDOFF section 3): the four tabs from the page config (Cost, Wallet, Plan, Token;
  Add, opening Check a wallet, stands in for Token until Check a token is built; pages.ts tabPages), then More, which opens the More sheet with every other page. The current
  tab's glyph is berry. Each tab is the full height of the bar (64 px).
-->
<script lang="ts">
  import Icon from '../components/Icon.svelte';
  import { tabPages, hrefOf } from '../pages';
  import { router } from '../router.svelte';
  import { shell } from './shell.svelte';

  const tabs = tabPages();
  const cur = $derived(router.route.id);
  const inMore = $derived(!tabs.some((t) => t.id === cur));
</script>

<nav class="tabbar hand-only" aria-label="Pages" style:--tabs={tabs.length + 1}>
  {#each tabs as t (t.id)}
    <a href={hrefOf(t)} aria-current={cur === t.id ? 'page' : undefined}><Icon name={t.tabIcon ?? t.icon} size={20} /><span>{t.tab}</span></a>
  {/each}
  <button type="button" aria-current={inMore ? 'page' : undefined} aria-haspopup="dialog" aria-expanded={shell.more} onclick={() => (shell.more = true)}>
    <Icon name="menu" size={20} /><span>More</span>
  </button>
</nav>

<style>
  .tabbar { grid-area: tabbar; display: grid !important; grid-template-columns: repeat(var(--tabs), 1fr); border-top: 1px solid var(--border-subtle); background: var(--bg-card); padding-bottom: env(safe-area-inset-bottom); position: relative; z-index: 25; }
  a, button { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 4px; font: 500 11px/12px var(--font-sans); color: var(--fg-muted); text-decoration: none; background: none; cursor: pointer; }
  [aria-current="page"] { color: var(--fg); }
  [aria-current="page"] :global(.ic) { color: var(--tare); }
  @media (width >= 1024px) { .tabbar { display: none !important; } }
</style>
