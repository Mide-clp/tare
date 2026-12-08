<!--
  One saved wallet in the Account detail panel: who can see it, the state of its report, and its costs.
  Then Open, and Share by link. Under "Change it":
  - Rename (PUT /api/wallets/{id}/label)
  - Make private or public (PUT .../privacy), only for a wallet the user signed in with
  - Check again (POST .../refresh)
  - Remove (DELETE /api/wallets/{id}), after a confirmation
  A share link (POST .../share) shows once, with Copy.
-->
<script lang="ts">
  import Credit from '../../lib/components/Credit.svelte';
  import { Button, ConfirmDialog } from '@platform/ui/components';
  import Icon from '../../lib/components/Icon.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';
  import Disclosure from '../../lib/components/Disclosure.svelte';
  import { api, ApiError, seg, type Wallet } from '../../lib/api';
  import { session } from '../../lib/session.svelte';
  import { shell } from '../../lib/shell/shell.svelte';
  import { router } from '../../lib/router.svelte';
  import { toast } from '../../lib/toast.svelte';
  import { dateLong, num, pct, short, THIN } from '../../lib/format';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import { nameOf, standing, statusLook, type Costs } from '../start/reports';
  import { copy, shares, type ShareLink } from './shares.svelte';

  let { w, costs, onremoved }: { w: Wallet; costs?: Costs | null; onremoved?: () => void } = $props();

  const st = $derived(standing(w));
  const look = $derived(statusLook(w));
  const t = $derived(costs?.totals ?? null);
  let renaming = $state(false);
  let label = $state('');
  let busy = $state<string | null>(null);
  let removing = $state(false);
  let link = $state<ShareLink | null>(null);
  let copied = $state(false);
  let changeOpen = $state(false);
  let nameField = $state<HTMLInputElement | null>(null);

  // A different wallet is picked: forget the open edits and link of the previous one.
  let lastId = '';
  $effect(() => { if (w.id !== lastId) { lastId = w.id; renaming = false; link = null; copied = false; changeOpen = false; } });

  async function run(key: string, fn: () => Promise<unknown>, done?: string) {
    busy = key;
    try { await fn(); if (done) toast(done); await session.refresh(); }
    catch (e) { toast(e instanceof ApiError ? e.message : 'That did not work. Try again.'); }
    finally { busy = null; }
  }
  function startRename() { label = w.label ?? ''; renaming = true; queueMicrotask(() => nameField?.focus()); }
  const saveName = () => run('label', async () => { await api.put(`/api/wallets/${seg(w.id)}/label`, { label: label.trim() }); renaming = false; }, 'Renamed.');
  const setPrivate = (on: boolean) => run('privacy', () => api.put(`/api/wallets/${seg(w.id)}/privacy`, { private: on }), on ? 'Only you can see it now.' : 'Anyone with its address can see it now.');
  const keep = (on: boolean) => run('save', () => api.put(`/api/wallets/${seg(w.id)}/saved`, { saved: on }), on ? 'Saved to your account.' : 'No longer saved. It stays in the list for 30 days after it was last opened.');
  const again = () => run('refresh', () => api.post(`/api/wallets/${seg(w.id)}/refresh`), 'Checking it again.');
  const share = () => run('share', async () => { link = await shares.make(w, nameOf(w)); copied = false; });
  async function copyLink() { if (link?.url) { copied = await copy(link.url); toast(copied ? 'Link copied.' : 'Select the link and copy it.'); } }
  function open() { session.useWallet(w.id); router.go('#/costs'); }
</script>

<div class="wp">
  <p class="wp-k"><span class="mono">{short(w.address)}</span></p>
  <h2 class="wp-t">{nameOf(w)}</h2>
  <p class="note wp-sub">{#if session.signedIn && !w.saved}You checked this wallet but have not saved it to your account.{:else}{st.title}.{/if}</p>

  <dl class="rows">
    <div class="rows-r"><dt>Who can see it<HelpMark label="Who can see it" kind="figure" /></dt><dd><StateChip tone={st.tone} icon={st.icon}>{st.word}</StateChip></dd></div>
    <div class="rows-r"><dt>Report<HelpMark label="Report" kind="figure" /></dt><dd><StateChip tone={look.tone} icon={look.icon}>{look.word}</StateChip></dd></div>
    <div class="rows-r"><dt>Trades found<HelpMark label="Trades found" kind="figure" /></dt><dd class="fig">{num(w.swaps_found)}</dd></div>
    <div class="rows-r"><dt>Prices checked<HelpMark label="Prices checked" kind="figure" /></dt><dd><span class="fig">{num(w.swaps_priced)}</span>{#if w.swaps_found}<span class="muted">of {num(w.swaps_found)}</span>{/if}</dd></div>
    <div class="rows-r"><dt>What costs took<HelpMark label="What costs took" kind="figure" /></dt><dd>
      {#if t?.cost_sol != null}<span class="fig is-tare">{num(t.cost_sol, 2)}{THIN}SOL</span><span class="muted">{pct(t.cost_bps)}</span>
      {:else if w.status === 'ready'}<span class="ring" role="img" aria-label="Loading"></span>
      {:else}<span class="muted">When the report is ready</span>{/if}
    </dd></div>
    <div class="rows-r"><dt>Saved<HelpMark label="Saved" kind="figure" /></dt><dd>{dateLong(w.created_at)}</dd></div>
  </dl>
  {#if t?.cost_sol != null}<p class="cg"><Credit /></p>{/if}
  {#if w.status === 'error' && w.status_note}<p class="note wp-err"><Icon name="triangle-alert" size={14} />{w.status_note}</p>{/if}

  <div class="acts">
    {#if session.signedIn && !w.saved}<Button variant="primary" onclick={() => keep(true)} pending={busy === 'save'} pendingLabel="Saving">Save this wallet</Button>{/if}
    <Button variant={session.signedIn && !w.saved ? 'neutral' : 'primary'} glyph="arrow-right" onclick={open} unavailable={w.status === 'ready' ? undefined : 'The report is not ready yet'}>Open its report</Button>
    <Button variant="neutral" onclick={share} pending={busy === 'share'} pendingLabel="Making a link">Share by link</Button>
  </div>

  {#if link}
    <div class="link" role="group" aria-label="The share link">
      <p class="note">Whoever has this link can see this wallet's address and trades, read only. It is shown once, so copy it now.</p>
      <div class="link-row">
        <input class="mono link-in" readonly value={link.url} aria-label="Share link" onfocus={(e) => (e.currentTarget as HTMLInputElement).select()} />
        <Button variant="neutral" glyph={copied ? 'check' : 'copy'} onclick={copyLink}>{copied ? 'Copied' : 'Copy'}</Button>
      </div>
    </div>
  {/if}

  <Disclosure summary="Change it" bind:open={changeOpen}>
    {#if renaming}
      <form class="rename" onsubmit={(e) => { e.preventDefault(); void saveName(); }}>
        <label class="field"><span class="sr">New name</span>
          <input bind:this={nameField} bind:value={label} maxlength="60" placeholder="A name only you see" onkeydown={(e) => { if (e.key === 'Escape') { e.stopPropagation(); renaming = false; } }} />
        </label>
        <div class="acts">
          <Button variant="primary" type="submit" pending={busy === 'label'} pendingLabel="Saving">Save the name</Button>
          <Button variant="ghost" onclick={() => (renaming = false)}>Cancel</Button>
        </div>
      </form>
    {:else}
      <div class="acts">
        <Button variant="neutral" onclick={startRename}>Rename</Button>
        {#if w.private}
          <Button variant="neutral" glyph="eye" pending={busy === 'privacy'} pendingLabel="Saving" onclick={() => setPrivate(false)}>Make public</Button>
        {:else if w.can_make_private}
          <Button variant="neutral" glyph="lock" pending={busy === 'privacy'} pendingLabel="Saving" onclick={() => setPrivate(true)}>Make private</Button>
        {/if}
        <Button variant="neutral" glyph="rotate-cw" pending={busy === 'refresh'} pendingLabel="Asking" onclick={again}>Check again</Button>
      </div>
      {#if !w.private && !w.can_make_private}
        <p class="note">Only the wallet's holder can make its report private. If it is yours, sign in with it too. <button type="button" class="lnk" onclick={() => (shell.signIn = true)}>Sign in with this wallet</button></p>
      {/if}
      <div class="acts"><Button variant="destructive" glyph="x" onclick={() => (removing = true)}>Remove this wallet</Button></div>
    {/if}
  </Disclosure>
</div>

<ConfirmDialog bind:open={removing} key="remove-wallet" kind="Your account only" title={`Remove ${nameOf(w)}?`}
  body={`Tare forgets this wallet${w.swaps_found ? ` and its ${num(w.swaps_found)} trades` : ''}, unless someone else keeps it too. Links to it stop working. The wallet itself is not touched.`}
  backOut="Keep it" confirm="Remove" pendingLabel="Removing"
  onconfirm={async () => { await api.del(`/api/wallets/${seg(w.id)}`); toast(`${nameOf(w)} is removed.`); await session.refresh(); onremoved?.(); }} />

<style>
  .wp-k { margin: 0 0 2px; font-size: var(--text-small); color: var(--fg-muted); }
  .wp-t { margin: 0; font: 600 var(--text-h1)/var(--text-h1-lh) var(--font-sans); overflow-wrap: anywhere; }
  .wp-sub { margin: 4px 0 10px; padding-bottom: 12px; border-bottom: 1px solid var(--border-subtle); }
  .cg { margin: 6px 0 0; }
  .wp-err { display: flex; gap: 8px; color: var(--danger); }
  .acts { display: flex; flex-wrap: wrap; gap: 8px; margin: 14px 0; }
  .link { background: var(--bg-sunk); border-radius: var(--radius-md); padding: 12px; margin-bottom: 14px; }
  .link .note { margin: 0 0 8px; }
  .link-row { display: flex; gap: 8px; }
  .link-in { flex: 1; min-width: 0; height: var(--control-md); border: 1px solid var(--border); border-radius: var(--radius-control); padding: 0 10px; background: var(--bg-card); color: var(--fg); }
  .rename .field { margin-top: 4px; }
  .note .lnk { background: none; padding: 0; font: inherit; font-weight: 500; }
  @media (width < 1024px) {
    .acts :global(.btn-wrap) { flex: 1 1 auto; }
    .acts :global(.btn) { width: 100%; }
  }
</style>
