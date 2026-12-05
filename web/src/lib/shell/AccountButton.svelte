<!--
  The account button, last in the top bar, in the same spot on desk and phone. It opens the You list in both states
  (you.ts): signed in, "Signed in as…", Account, Your wallets, Shared links, Your data, Admin for the operator, then
  Sign out; signed out, "Not signed in", Sign in with a Solana wallet, then the same four places. The button is the
  neutral one either way: the short address and a wallet glyph signed in (the glyph only on the phone, 44 px), the
  words Sign in signed out. While an Account place shows it carries aria-current=page.
-->
<script lang="ts">
  import { Menu, type MenuEntry } from '@platform/ui/components';
  import Icon from '../components/Icon.svelte';
  import { session } from '../session.svelte';
  import { shell } from './shell.svelte';
  import { router } from '../router.svelte';
  import { short } from '../format';
  import { signOutNow } from './signout';
  import { YOU, youOpen } from './you';

  const here = $derived(youOpen(router.route) !== null);
  const addr = $derived(short(session.me?.address));
  const places = $derived<MenuEntry[]>(YOU.map((y) => ({ key: y.key, title: y.name, href: y.href })));
  const items = $derived<MenuEntry[]>(session.signedIn
    ? [
      { heading: `Signed in as ${addr}`, key: 'h' },
      ...places,
      ...(session.isAdmin ? [{ key: 'admin', title: 'Admin', href: '#/admin' } as MenuEntry] : []),
      { separator: true, key: 'sep' },
      { key: 'out', title: 'Sign out', onselect: () => void signOutNow() },
    ]
    : [
      { heading: 'Not signed in', key: 'h' },
      { key: 'in', title: 'Sign in with a Solana wallet', onselect: () => { shell.signIn = true; } },
      { separator: true, key: 'sep' },
      ...places,
    ]);
</script>

<Menu label="You" {items} align="end">
  {#snippet trigger({ props })}
    {#if session.signedIn}
      <button {...props} type="button" class="tb-me" aria-current={here ? 'page' : undefined} aria-label="You, signed in as {addr}">
        <span class="av"><Icon name="wallet" size={14} /></span><span class="mono addr">{addr}</span><Icon name="chevron-down" size={14} class="chev" />
      </button>
    {:else}
      <button {...props} type="button" class="tb-me is-out" aria-current={here ? 'page' : undefined} aria-label="You, not signed in">
        <Icon name="circle-user" size={16} class="out-ic" /><span class="words">Sign in</span><Icon name="chevron-down" size={14} class="chev" />
      </button>
    {/if}
  {/snippet}
</Menu>

<style>
  .tb-me { display: inline-flex; align-items: center; gap: 8px; height: 36px; padding: 0 8px 0 6px; border-radius: 10px; background: var(--bg-card); box-shadow: inset 0 0 0 1px var(--border-subtle); color: var(--fg); font-weight: 500; cursor: pointer; }
  .tb-me.is-out { padding: 0 8px 0 10px; }
  .tb-me:hover, .tb-me[data-state="open"] { background: var(--bg-hover); }
  .tb-me[aria-current="page"] { background: var(--bg-sunk); box-shadow: inset 0 0 0 1px var(--border); }
  .av { width: 24px; height: 24px; border-radius: var(--radius-pill); background: var(--bg-sunk); display: inline-flex; align-items: center; justify-content: center; flex: none; }
  .addr { font-size: 13px; white-space: nowrap; }
  .words { white-space: nowrap; }
  .tb-me :global(.chev), .tb-me :global(.out-ic) { color: var(--fg-muted); }
  @media (width < 1024px) {
    .tb-me { height: 44px; }
    .tb-me:not(.is-out) { width: 44px; padding: 0; justify-content: center; }
    .tb-me.is-out { padding: 0 12px; }
    .addr, .tb-me :global(.chev) { display: none; }
  }
</style>
