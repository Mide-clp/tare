<!--
  The account button, last in the top bar, in the same spot on desk and phone. Signed out it is Sign in (the sign-in
  dialog). Signed in it is the wallet they signed in with (wallet glyph, short address, chevron; on the phone the
  glyph only, 44 px) and opens a menu: Signed in as…, Account, Your data, Admin for the operator, then Sign out.
  Account lights no rail item; while it shows, this button carries aria-current=page.
-->
<script lang="ts">
  import { Button, Menu, type MenuEntry } from '@platform/ui/components';
  import Icon from '../components/Icon.svelte';
  import { session } from '../session.svelte';
  import { shell } from './shell.svelte';
  import { router } from '../router.svelte';
  import { short } from '../format';
  import { signOutNow } from './signout';

  const here = $derived(router.route.id === 'account');
  const addr = $derived(short(session.me?.address));
  const items = $derived<MenuEntry[]>([
    { heading: `Signed in as ${addr}`, key: 'h' },
    { key: 'account', title: 'Account', href: '#/account' },
    { key: 'data', title: 'Your data', href: '#/account?tab=data' },
    ...(session.isAdmin ? [{ key: 'admin', title: 'Admin', href: '#/admin' } as MenuEntry] : []),
    { separator: true, key: 'sep' },
    { key: 'out', title: 'Sign out', onselect: () => void signOutNow() },
  ]);
</script>

{#if session.signedIn}
  <Menu label="Your account" {items} align="end">
    {#snippet trigger({ props })}
      <button {...props} type="button" class="tb-me" aria-current={here ? 'page' : undefined} aria-label="Your account, {addr}">
        <span class="av"><Icon name="wallet" size={14} /></span><span class="mono addr">{addr}</span><Icon name="chevron-down" size={14} class="chev" />
      </button>
    {/snippet}
  </Menu>
{:else}
  <Button variant="neutral" onclick={() => (shell.signIn = true)}>Sign in</Button>
{/if}

<style>
  .tb-me { display: inline-flex; align-items: center; gap: 8px; height: 36px; padding: 0 8px 0 6px; border-radius: 10px; background: var(--bg-card); box-shadow: inset 0 0 0 1px var(--border-subtle); color: var(--fg); font-weight: 500; cursor: pointer; }
  .tb-me:hover, .tb-me[data-state="open"] { background: var(--bg-hover); }
  .tb-me[aria-current="page"] { background: var(--bg-sunk); box-shadow: inset 0 0 0 1px var(--border); }
  .av { width: 24px; height: 24px; border-radius: var(--radius-pill); background: var(--bg-sunk); display: inline-flex; align-items: center; justify-content: center; flex: none; }
  .addr { font-size: 13px; white-space: nowrap; }
  .tb-me :global(.chev) { color: var(--fg-muted); }
  @media (width < 1024px) {
    .tb-me { width: 44px; height: 44px; padding: 0; justify-content: center; }
    .addr, .tb-me :global(.chev) { display: none; }
  }
</style>
