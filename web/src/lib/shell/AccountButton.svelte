<!--
  The account control in the top bar, in the same spot on desk and phone. A visitor sees Sign in (the sign-in
  dialog). Signed in, it is the wallet they signed in with, short, and opens Account: that wallet, the saved wallets,
  share links, Delete my data and Sign out. Account lights no place in the navigation; this button shows it is open.
-->
<script lang="ts">
  import { Button } from '@platform/ui/components';
  import Icon from '../components/Icon.svelte';
  import { session } from '../session.svelte';
  import { shell } from './shell.svelte';
  import { router } from '../router.svelte';
  import { short } from '../format';

  const here = $derived(router.route.id === 'account');
</script>

{#if session.signedIn}
  <a class="acct" href="#/account" aria-current={here ? 'page' : undefined} title="Account (G then A)" aria-label="Account, signed in as {short(session.me?.address)}">
    <span class="av"><Icon name="wallet" size={14} /></span><span class="mono addr">{short(session.me?.address)}</span>
  </a>
{:else}
  <Button variant="primary" onclick={() => (shell.signIn = true)}>Sign in</Button>
{/if}

<style>
  .acct { display: inline-flex; align-items: center; gap: 8px; min-height: 40px; padding: 0 12px 0 6px; border-radius: var(--radius-pill); background: var(--bg-card); box-shadow: inset 0 0 0 1px var(--border-subtle); color: var(--fg); text-decoration: none; font-weight: 500; }
  .acct:hover { background: var(--bg-hover); }
  .acct[aria-current="page"] { background: var(--bg-sunk); box-shadow: inset 0 0 0 1px var(--border); }
  .av { width: 28px; height: 28px; border-radius: var(--radius-pill); background: var(--bg-sunk); display: inline-flex; align-items: center; justify-content: center; flex: none; }
  .addr { font-size: var(--text-small); white-space: nowrap; }
  @media (width < 1024px) {
    .acct { min-height: 44px; padding: 0 8px 0 4px; gap: 6px; }
    .addr { font-size: var(--text-caption); }
  }
  @media (width < 480px) {
    .acct { padding: 0 4px; }
    .addr { display: none; }
  }
</style>
