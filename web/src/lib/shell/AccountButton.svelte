<!--
  The account button at the sidebar's foot (and the phone top bar's account control, compact). A visitor sees
  "Visitor, Sign in to save wallets" and it opens the sign-in dialog; a signed-in user sees their short address and
  a menu: Account, Your data, Admin (operator), Sign out.
-->
<script lang="ts">
  import { Menu, type MenuEntry } from '@platform/ui/components';
  import Icon from '../components/Icon.svelte';
  import { session } from '../session.svelte';
  import { shell } from './shell.svelte';
  import { signOut } from '../api';
  import { toast } from '../toast.svelte';
  import { short } from '../format';

  let { compact = false }: { compact?: boolean } = $props();

  async function out() {
    try { await signOut(); toast('Signed out.'); } catch (e) { toast((e as Error).message); }
    await session.refresh();
  }
  const items = $derived<MenuEntry[]>([
    { heading: 'Signed in', key: 'h' },
    { key: 'account', title: 'Account', href: '#/account' },
    { key: 'data', title: 'Your data', href: '#/account?tab=data' },
    ...(session.isAdmin ? [{ key: 'admin', title: 'Admin', href: '#/admin' } as MenuEntry] : []),
    { separator: true, key: 'sep' },
    { key: 'out', title: 'Sign out', onselect: () => void out() },
  ]);
</script>

{#if session.signedIn}
  <Menu label="Your account" {items} align="end">
    {#snippet trigger({ props })}
      {#if compact}
        <button {...props} type="button" class="tool me-tool" aria-label="Your account" title="Your account"><Icon name="circle-user" size={18} /></button>
      {:else}
        <button {...props} type="button" class="side-me">
          <span class="av"><Icon name="wallet" size={14} /></span>
          <span class="who"><b class="mono">{short(session.me?.address)}</b><small>Your account</small></span>
          <Icon name="chevrons-up-down" size={14} />
        </button>
      {/if}
    {/snippet}
  </Menu>
{:else if !compact}
  <button type="button" class="side-me" onclick={() => (shell.signIn = true)}>
    <span class="av"><Icon name="circle-user" size={14} /></span>
    <span class="who"><b>Visitor</b><small>Sign in to save wallets</small></span>
    <Icon name="chevrons-up-down" size={14} />
  </button>
{:else}
  <button type="button" class="tool me-tool" aria-label="Sign in" title="Sign in" onclick={() => (shell.signIn = true)}><Icon name="circle-user" size={18} /></button>
{/if}

<style>
  .side-me { display: flex; align-items: center; gap: 10px; padding: 6px; border-radius: var(--radius-md); width: 100%; text-align: left; color: var(--fg); background: none; cursor: pointer; }
  .side-me:hover, .side-me[data-state="open"] { background: var(--bg-hover); }
  .av { width: 28px; height: 28px; border-radius: var(--radius-pill); background: var(--bg-sunk); display: inline-flex; align-items: center; justify-content: center; flex: none; }
  .who { flex: 1; min-width: 0; }
  b { display: block; font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  b.mono { font-size: var(--text-small); }
  small { display: block; color: var(--fg-muted); font-size: var(--text-caption); line-height: var(--text-caption-lh); }
  .side-me > :global(.ic:last-child) { color: var(--fg-muted); }
  .me-tool { width: 40px; height: 40px; border-radius: var(--radius-md); }
</style>
