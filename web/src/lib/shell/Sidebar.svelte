<!--
  Sidebar (desk, 1024 px and up): a floating card 12 px in from the window, radius 20, the raised shadow.
  - Brand.
  - The wallet switcher: the report that wallet pages show, and its trades.
  - Search, which opens the command bar.
  - The four places from the page config.
  - More, which expands in place, in its three groups (pages.ts MORE_GROUPS). It is open while the current page is in it.
  - At the foot, the You row ("You" with the short address, or "Not signed in").
    It is a disclosure that opens upward to Account, Your wallets, Shared links, Your data, then Sign out or Sign in
    (you.ts). It is open while an account page shows, and it keeps its open state.
  - Then the CoinGecko line.
  The row sizes let the rail fit 1440 by 900 with More open. When the page list must scroll, its last 24 px fade.
-->
<script lang="ts">
  import Credit from '../components/Credit.svelte';
  import Icon from '../components/Icon.svelte';
  import WalletSwitch from './WalletSwitch.svelte';
  import { navPages, moreGroups, hrefOf, placeOf, type PageDef } from '../pages';
  import { router } from '../router.svelte';
  import { session } from '../session.svelte';
  import { shell } from './shell.svelte';
  import { short } from '../format';
  import { signOutNow } from './signout';
  import { YOU, youOpen } from './you';

  const main = navPages().filter((p) => p.place === 'main');
  const groups = moreGroups();
  const more = groups.flatMap((g) => g.pages);
  const cur = $derived(router.route.id);
  const inMore = $derived(more.some((p) => p.id === cur));
  let opened = $state<boolean | null>(null);
  const moreOpen = $derived(opened ?? inMore);
  const youHere = $derived(youOpen(router.route));
  const YOU_KEY = 'tare.side-you';
  let youKept = $state(typeof localStorage !== 'undefined' && localStorage.getItem(YOU_KEY) === '1');
  const youShown = $derived(!!youHere || youKept);
  function youToggle(e: Event) {
    const open = (e.currentTarget as HTMLDetailsElement).open;
    if (open === youShown) return;
    youKept = open;
    try { localStorage.setItem(YOU_KEY, open ? '1' : '0'); } catch { /* private mode */ }
  }
  // fade the foot of the list only while more is below
  let navEl = $state<HTMLElement>();
  let moreBelow = $state(false);
  const measure = () => { if (navEl) moreBelow = navEl.scrollTop + navEl.clientHeight < navEl.scrollHeight - 1; };
  $effect(() => {
    if (!navEl) return;
    void moreOpen;
    const ro = new ResizeObserver(measure);
    ro.observe(navEl);
    for (const c of navEl.children) ro.observe(c);
    measure();
    return () => ro.disconnect();
  });
  const tipOf = (p: PageDef) => (p.keys ? `${p.name} (G then ${p.keys.toUpperCase()})` : p.name);
</script>

{#snippet item(p: PageDef)}
  <a class="nav-i" href={hrefOf(p)} aria-current={cur === p.id ? 'page' : undefined} data-here={cur !== p.id && placeOf(cur) === p.id ? '' : undefined} title={tipOf(p)}>
    <Icon name={p.icon} size={18} /><span class="nav-l">{p.name}</span>
  </a>
{/snippet}

<nav class="side no-hand" aria-label="Pages">
  <div class="side-head">
    <a class="brand" href="#/review"><span class="brand-mark"><Icon name="scale" size={16} /></span>Tare</a>
  </div>
  <WalletSwitch />
  <button class="side-search" type="button" onclick={() => (shell.search = true)} title="Find a page, a report or an action (/)">
    <Icon name="search" size={16} /><span>Find a page or a wallet</span>
  </button>
  <div class="side-nav" class:fade={moreBelow} bind:this={navEl} onscroll={measure}>
    {#each main as p (p.id)}{@render item(p)}{/each}
    {#if more.length}
      <button class="nav-i" type="button" aria-expanded={moreOpen} aria-controls="nav-more" onclick={() => (opened = !moreOpen)}>
        <Icon name="ellipsis" size={18} /><span>More</span><Icon name="chevron-down" size={14} class="chev" />
      </button>
      {#if moreOpen}
        <div class="nav-more" id="nav-more">
          {#each groups as g (g.id)}
            <div class="nav-g" role="group" aria-labelledby="nav-g-{g.id}"><p class="nav-gh" id="nav-g-{g.id}">{g.name}</p>{#each g.pages as p (p.id)}{@render item(p)}{/each}</div>
          {/each}
        </div>
      {/if}
    {/if}
  </div>
  <details class="side-you" open={youShown} ontoggle={youToggle}>
    <summary class="you-h"><span>You</span><span class:mono={session.signedIn} class="you-who">{session.signedIn ? short(session.me?.address) : 'Not signed in'}</span><Icon name="chevron-down" size={14} class="chev" /></summary>
    <div class="you-list">
      {#each YOU as y (y.key)}
        <a class="you-i" href={y.href} aria-current={youHere === y.key ? 'page' : undefined}><Icon name={y.icon} size={16} /><span>{y.name}</span></a>
      {/each}
      {#if session.signedIn}
        <button class="you-i" type="button" onclick={() => void signOutNow()}><Icon name="arrow-right" size={16} /><span>Sign out</span></button>
      {:else}
        <button class="you-i is-in" type="button" onclick={() => (shell.signIn = true)}><Icon name="wallet" size={16} /><span>Sign in</span></button>
      {/if}
    </div>
  </details>
  <div class="side-foot">
    <p class="side-data"><Credit words="powered" /></p>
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
  .side-nav.fade { mask-image: linear-gradient(to bottom, #000 calc(100% - 24px), transparent); }
  .nav-i { display: flex; align-items: center; gap: 10px; min-height: 34px; padding: 5px 10px; line-height: 20px; border-radius: var(--radius-md); color: var(--fg-muted); text-decoration: none; font-weight: 500; width: 100%; text-align: left; cursor: pointer; }
  .nav-i:hover { background: var(--bg-hover); color: var(--fg); }
  .nav-i[aria-current="page"] { background: var(--bg-sunk); color: var(--fg); box-shadow: inset 0 0 0 1px var(--border-subtle); }
  .nav-i[aria-current="page"] :global(.ic) { color: var(--tare); }
  /* a page outside the four lights its place, more quietly than a main page */
  .nav-i[data-here] { color: var(--fg); }
  .nav-i[data-here] :global(.ic) { color: var(--tare); }
  .nav-i :global(.chev), .you-h :global(.chev) { margin-left: 2px; flex: none; transition: transform var(--motion-base) var(--ease-in-place); }
  .nav-i[aria-expanded="true"] :global(.chev) { transform: rotate(180deg); }
  .nav-gh { margin: 8px 0 2px 10px; font-size: 11px; line-height: 16px; font-weight: 600; letter-spacing: .02em; color: var(--fg-muted); }
  .nav-g:first-child .nav-gh { margin-top: 4px; }
  .nav-more { padding-left: 14px; margin: 2px 0 4px 19px; border-left: 1px solid var(--border-subtle); }
  /* A row grows with its label, so a two-line name never touches the next row. */
  .nav-more .nav-i { min-height: 30px; padding-block: 5px; font-size: 13px; line-height: 18px; font-weight: 400; margin-bottom: 1px; }
  .nav-l { min-width: 0; }
  /* the You row opens upward, so the list is above its summary */
  .side-you { display: flex; flex-direction: column-reverse; padding: 6px 12px; border-top: 1px solid var(--border-subtle); }
  .you-h { display: flex; align-items: center; gap: 8px; margin: 0; padding: 8px 10px; border-radius: var(--radius-md); list-style: none; cursor: pointer; font-size: var(--text-caption); line-height: var(--text-caption-lh); font-weight: 600; color: var(--fg); }
  .you-h::-webkit-details-marker { display: none; }
  .you-h:hover { background: var(--bg-hover); }
  .you-h :global(.chev) { color: var(--fg-muted); transform: rotate(180deg); }
  .side-you[open] .you-h :global(.chev) { transform: none; }
  .you-who { margin-left: auto; color: var(--fg-muted); font-weight: 400; white-space: nowrap; }
  .you-i { display: flex; align-items: center; gap: 10px; min-height: 30px; padding: 5px 10px; border-radius: var(--radius-md); color: var(--fg-muted); text-decoration: none; font-size: var(--text-small); line-height: var(--text-small-lh); width: 100%; text-align: left; cursor: pointer; }
  .you-i:hover { background: var(--bg-hover); color: var(--fg); }
  .you-i[aria-current="page"] { background: var(--bg-sunk); color: var(--fg); box-shadow: inset 0 0 0 1px var(--border-subtle); }
  .you-i[aria-current="page"] :global(.ic) { color: var(--tare); }
  .you-i.is-in { color: var(--fg); font-weight: 600; }
  .side-foot { padding: 12px; border-top: 1px solid var(--border-subtle); display: flex; flex-direction: column; gap: 6px; }
  .side-data { display: flex; gap: 4px; align-items: center; margin: 0 0 0 0; padding-left: 0; font-size: var(--text-caption); line-height: var(--text-caption-lh); color: var(--fg-muted); }
  .side-data :global([data-component="Attribution"] .link) { color: var(--fg); font-weight: 500; text-decoration: none; }
  @media (prefers-reduced-motion: reduce) { .nav-i :global(.chev), .you-h :global(.chev) { transition: none; } }
</style>
