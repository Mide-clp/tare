<!--
  Sidebar (desk, 1024 px and up; HANDOFF section 3): a floating card 12 px in from the window, radius 20, the raised
  shadow. Brand; the wallet switcher (the report wallet pages show, and its trades); search, which opens the command
  bar; the places from the page config; More, which expands in place and is open while the current page is inside
  it; Admin for the operator; the foot with the CoinGecko attribution and the account button.
-->
<script lang="ts">
  import { CoinGeckoAttribution } from '@platform/ui/components';
  import Icon from '../components/Icon.svelte';
  import WalletSwitch from './WalletSwitch.svelte';
  import AccountButton from './AccountButton.svelte';
  import { navPages, hrefOf, placeOf, type PageDef } from '../pages';
  import { router } from '../router.svelte';
  import { session } from '../session.svelte';
  import { shell } from './shell.svelte';

  const main = navPages().filter((p) => p.place === 'main');
  const more = navPages().filter((p) => p.place === 'more');
  // How it works opens two parts under it in the rail: The Guide and Account (Where the data comes from is in More, HANDOFF 5 Dec)
  const parts = navPages().filter((p) => p.under === 'guide' && p.place === 'none');
  const adminPage = navPages().find((p) => p.place === 'admin');
  const cur = $derived(router.route.id);
  const inMore = $derived(more.some((p) => p.id === cur));
  let opened = $state<boolean | null>(null);
  const moreOpen = $derived(opened ?? inMore);
  const tipOf = (p: PageDef) => (p.keys ? `${p.name} (G then ${p.keys.toUpperCase()})` : p.name);
</script>

{#snippet item(p: PageDef)}
  <a class="nav-i" href={hrefOf(p)} aria-current={cur === p.id ? 'page' : undefined} data-here={cur !== p.id && placeOf(cur) === p.id ? '' : undefined} title={tipOf(p)}>
    <Icon name={p.icon} size={18} /><span class="nav-l">{p.name}</span>
  </a>
  {#if p.id === 'guide' && placeOf(cur) === 'guide'}
    <div class="nav-more">
      <a class="nav-i" href={hrefOf(p)} aria-current={cur === p.id ? 'page' : undefined}><span class="nav-l">The Guide</span></a>
      {#each parts as q (q.id)}<a class="nav-i" href={hrefOf(q)} aria-current={cur === q.id ? 'page' : undefined}><span class="nav-l">{q.name}</span></a>{/each}
    </div>
  {/if}
{/snippet}

<nav class="side no-hand" aria-label="Pages">
  <div class="side-head">
    <a class="brand" href="#/review"><span class="brand-mark"><Icon name="scale" size={16} /></span>Tare</a>
  </div>
  <WalletSwitch />
  <button class="side-search" type="button" onclick={() => (shell.search = true)} title="Find a page, a report or an action (/)">
    <Icon name="search" size={16} /><span>Find a page or a wallet</span>
  </button>
  <div class="side-nav">
    {#each main as p (p.id)}{@render item(p)}{/each}
    {#if more.length}
      <button class="nav-i" type="button" aria-expanded={moreOpen} aria-controls="nav-more" onclick={() => (opened = !moreOpen)}>
        <Icon name="ellipsis" size={18} /><span>More</span><Icon name="chevron-down" size={14} class="chev" />
      </button>
      {#if moreOpen}
        <div class="nav-more" id="nav-more">{#each more as p (p.id)}{@render item(p)}{/each}</div>
      {/if}
    {/if}
    {#if adminPage && session.isAdmin}
      <div class="nav-sep"></div>
      {@render item(adminPage)}
    {/if}
  </div>
  <div class="side-foot">
    <p class="side-data"><span>Prices:</span> <CoinGeckoAttribution variant="compact" /></p>
    <AccountButton />
  </div>
</nav>

<style>
  .side { grid-area: side; margin: 12px; background: var(--bg-card); border-radius: var(--radius-xl); box-shadow: var(--shadow-raised); display: flex; flex-direction: column; min-height: 0; overflow: hidden; }
  .side-head { display: flex; align-items: center; gap: 10px; padding: 16px 16px 8px; }
  .brand { display: inline-flex; align-items: center; gap: 10px; text-decoration: none; font: 600 17px/1 var(--font-sans); letter-spacing: -.01em; color: var(--fg); }
  .brand-mark { width: 28px; height: 28px; border-radius: var(--radius-sm); background: var(--primary); color: var(--on-primary); display: inline-flex; align-items: center; justify-content: center; }
  .side-search { margin: 0 12px 8px; display: flex; align-items: center; gap: 8px; height: var(--control-md); padding: 0 10px; border-radius: var(--radius-md); background: var(--bg-sunk); color: var(--fg-muted); width: calc(100% - 24px); text-align: left; cursor: pointer; }
  .side-search:hover { background: var(--bg-hover); color: var(--fg); }
  .side-nav { flex: 1; overflow-y: auto; padding: 4px 12px 12px; scrollbar-width: none; }
  .nav-i { display: flex; align-items: center; gap: 10px; min-height: 38px; padding: 7px 10px; line-height: 20px; border-radius: var(--radius-md); color: var(--fg-muted); text-decoration: none; font-weight: 500; width: 100%; text-align: left; cursor: pointer; }
  .nav-i:hover { background: var(--bg-hover); color: var(--fg); }
  .nav-i[aria-current="page"] { background: var(--bg-sunk); color: var(--fg); box-shadow: inset 0 0 0 1px var(--border-subtle); }
  .nav-i[aria-current="page"] :global(.ic) { color: var(--tare); }
  /* a page outside the five lights its place, more quietly than the page itself */
  .nav-i[data-here] { color: var(--fg); }
  .nav-i[data-here] :global(.ic) { color: var(--tare); }
  .nav-i :global(.chev) { margin-left: 2px; transition: transform var(--motion-base) var(--ease-in-place); }
  .nav-i[aria-expanded="true"] :global(.chev) { transform: rotate(180deg); }
  .nav-more { padding-left: 18px; margin: 2px 0 4px 19px; border-left: 1px solid var(--border-subtle); }
  /* A row grows with its label: a two-line name never touches the next (review finding 17). */
  .nav-more .nav-i { min-height: 34px; padding-block: 6px; font-weight: 400; margin-bottom: 2px; }
  .nav-l { min-width: 0; }
  .nav-sep { height: 1px; background: var(--border-subtle); margin: 8px 4px; }
  .side-foot { padding: 12px; border-top: 1px solid var(--border-subtle); display: flex; flex-direction: column; gap: 6px; }
  .side-data { display: flex; gap: 4px; align-items: center; margin: 0 0 0 0; padding-left: 0; font-size: var(--text-caption); line-height: var(--text-caption-lh); color: var(--fg-muted); }
  .side-data :global([data-component="CoinGeckoAttribution"] .src) { color: var(--fg); font-weight: 500; text-decoration: none; }
  @media (prefers-reduced-motion: reduce) { .nav-i :global(.chev) { transition: none; } }
</style>
