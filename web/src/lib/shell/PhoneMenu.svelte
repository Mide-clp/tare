<!--
  The phone's one menu button in the top bar (HANDOFF 5 Dec, design review 3): "Menu" for a visitor, "You" when signed
  in. It holds Sign in with a Solana wallet (visitor), Check another wallet, Light or Dark, Account, and for the
  signed-in Your data, Admin (operator) and Sign out. The desk keeps the sidebar's account button.
-->
<script lang="ts">
  import { Menu, type MenuEntry } from '@platform/ui/components';
  import Icon from '../components/Icon.svelte';
  import { session } from '../session.svelte';
  import { shell } from './shell.svelte';
  import { theme } from '../theme.svelte';
  import { signOut } from '../api';
  import { toast } from '../toast.svelte';

  async function out() {
    try { await signOut(); toast('Signed out.'); } catch (e) { toast((e as Error).message); }
    await session.refresh();
  }
  const items = $derived<MenuEntry[]>([
    ...(session.signedIn ? [] : [{ key: 'in', title: 'Sign in with a Solana wallet', onselect: () => (shell.signIn = true) } as MenuEntry]),
    { key: 'another', title: 'Check another wallet', href: '#/review' },
    { key: 'theme', title: theme.current === 'night' ? 'Light' : 'Dark', onselect: () => theme.toggle() },
    { key: 'account', title: 'Account', href: '#/account' },
    ...(session.signedIn
      ? [
          { key: 'data', title: 'Your data', href: '#/account?tab=data' } as MenuEntry,
          ...(session.isAdmin ? [{ key: 'admin', title: 'Admin', href: '#/admin' } as MenuEntry] : []),
          { separator: true, key: 'sep' } as MenuEntry,
          { key: 'out', title: 'Sign out', onselect: () => void out() } as MenuEntry,
        ]
      : []),
  ]);
  const word = $derived(session.signedIn ? 'You' : 'Menu');
</script>

<Menu label={word} {items} align="end">
  {#snippet trigger({ props })}
    <button {...props} type="button" class="pm"><Icon name={session.signedIn ? 'circle-user' : 'menu'} size={16} /><span>{word}</span></button>
  {/snippet}
</Menu>

<style>
  .pm { display: inline-flex; align-items: center; gap: 6px; min-height: 44px; padding: 0 10px; border-radius: var(--radius-md); background: none; color: var(--fg); font: 500 var(--text-small)/1 var(--font-sans); cursor: pointer; }
  .pm:hover, .pm[data-state="open"] { background: var(--bg-hover); }
</style>
