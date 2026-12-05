<!--
  The wallet switcher (where BoardUI puts its team menu): the report wallet pages show, with its trade count, on the
  platform Menu. Lists the user's reports, then the sample, then Check another wallet and Manage your wallets (or
  Sign in to save wallets). Choosing a report makes it the one every wallet page reads (session.wallet).
-->
<script lang="ts">
  import { Menu, type MenuEntry } from '@platform/ui/components';
  import Icon from '../components/Icon.svelte';
  import { session } from '../session.svelte';
  import { shell } from './shell.svelte';
  import { plural, short, tradesWords } from '../format';
  import type { Wallet } from '../api';

  let { compact = false }: { compact?: boolean } = $props();

  const nameOf = (w: Wallet) => w.label || short(w.address);
  const stateOf = (w: Wallet) =>
    w.status === 'queued' ? 'Waiting to be read' : w.status === 'reading' || w.status === 'pricing' ? 'Being read' : plural(w.swaps_found, 'trade');
  const w = $derived(session.wallet);
  const items = $derived.by<MenuEntry[]>(() => {
    const mine = session.wallets.filter((x) => x.yours && !x.demo);
    const sample = session.wallets.filter((x) => x.demo);
    const pick = (x: Wallet): MenuEntry => ({ key: x.id, title: nameOf(x), description: stateOf(x), onselect: () => session.useWallet(x.id) });
    return [
      ...(mine.length ? [{ heading: 'Your wallets', key: 'h-mine' } as MenuEntry, ...mine.map(pick)] : []),
      ...(sample.length ? [{ heading: 'Sample', key: 'h-sample' } as MenuEntry, ...sample.map(pick)] : []),
      { separator: true, key: 'sep' },
      { key: 'add', title: 'Check another wallet', href: '#/review' },
      session.signedIn
        ? { key: 'manage', title: 'Manage your wallets', href: '#/account' }
        : { key: 'signin', title: 'Sign in to save wallets', onselect: () => { shell.signIn = true; } },
    ];
  });
</script>

<Menu label="Choose a wallet" {items}>
  {#snippet trigger({ props })}
    <button {...props} type="button" class="side-wallet" class:compact>
      <span class="av"><Icon name={w?.demo ? 'box' : 'wallet'} size={14} /></span>
      <span class="who">
        {#if w}
          <b>{session.shared ? 'Shared report' : nameOf(w)}</b><small>{(w.status === 'queued' || w.status === 'reading') && !w.swaps_found ? 'Reading' : tradesWords(w.swaps_found, w.window_from, w.window_to)}</small>
        {:else if session.loaded}
          <b>No wallet yet</b><small>Check a wallet to start</small>
        {:else}
          <b>Loading</b><small><span class="ring" role="img" aria-label="Loading"></span></small>
        {/if}
      </span>
      <Icon name="chevrons-up-down" size={14} />
    </button>
  {/snippet}
</Menu>

<style>
  .side-wallet { margin: 4px 12px 8px; display: flex; align-items: center; gap: 10px; padding: 8px 10px; border: 1px solid var(--border-subtle); border-radius: var(--radius-md); text-align: left; width: calc(100% - 24px); color: var(--fg); background: none; cursor: pointer; }
  .side-wallet:hover, .side-wallet[data-state="open"] { background: var(--bg-hover); }
  .av { width: 28px; height: 28px; border-radius: var(--radius-pill); background: var(--tare-soft); color: var(--tare-ink); display: inline-flex; align-items: center; justify-content: center; flex: none; }
  .who { flex: 1; min-width: 0; }
  b { display: block; font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  small { display: block; font-size: var(--text-caption); line-height: var(--text-caption-lh); color: var(--fg-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .side-wallet :global(.ic:last-child) { color: var(--fg-muted); }
  .compact { margin: 0; width: 100%; }
</style>
