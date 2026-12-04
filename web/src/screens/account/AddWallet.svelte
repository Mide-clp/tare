<!--
  Save a wallet to the account: one address field and "Save this wallet" (POST /api/wallets {address, label}). The
  check as you type is Start's; a refusal shows the API's own words under the field. When Tare cannot add a
  wallet (GET /api/status can_add_wallet false, or paused) the field is off and says why, with the sample instead.
  Props: large (the first-use card), onsaved(wallet), field (bindable, to focus it from "Add a wallet").
-->
<script lang="ts">
  import { Button } from '@platform/ui/components';
  import Icon from '../../lib/components/Icon.svelte';
  import { api, ApiError, type Wallet } from '../../lib/api';
  import { session } from '../../lib/session.svelte';
  import { router } from '../../lib/router.svelte';
  import { checkAddress, cappedBy, left } from '../start/reports';

  let { large = false, onsaved, field = $bindable(null) }: { large?: boolean; onsaved?: (w: Wallet) => void; field?: HTMLInputElement | null } = $props();

  let value = $state('');
  let shown = $state(false);
  let busy = $state(false);
  let error = $state<string | null>(null);
  const check = $derived(checkAddress(value));
  const closed = $derived(!!session.status && (!session.status.can_add_wallet || session.status.stopped));
  const capped = $derived(cappedBy(session.me));
  const day = $derived(session.me?.allowances.find((a) => a.kind === 'report_day'));
  const bad = $derived(!closed && ((shown && check.ok === false) || !!error));
  const sample = $derived(session.wallets.find((w) => w.demo) ?? null);

  const closedWords = $derived(session.status?.mode === 'replay'
    ? 'Tare is showing sample data here, so it cannot save a wallet yet.'
    : session.status?.stopped ? 'New wallets cannot be read for now. Wallets already saved stay open.' : 'Tare cannot save a new wallet here yet. Wallets already saved stay open.');

  async function save(e: SubmitEvent) {
    e.preventDefault();
    shown = true;
    if (!check.ok) { field?.focus(); return; }
    busy = true; error = null;
    try {
      const w = await api.post<Wallet>('/api/wallets', { address: value.trim(), label: '' });
      value = ''; shown = false;
      await session.refresh();
      onsaved?.(w);
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'That did not work. Try again.';
    } finally { busy = false; }
  }
  function openSample() { if (sample) { session.useWallet(sample.id); router.go('#/costs'); } }
</script>

<form class="add" class:large onsubmit={save} novalidate>
  <div class="add-row">
    <label class="field" class:field-lg={large} class:is-bad={bad} class:is-off={closed}>
      <Icon name={closed ? 'lock' : 'wallet'} size={large ? 18 : 16} />
      <span class="sr">Wallet address to save</span>
      <input bind:this={field} type="text" id="acct-add" bind:value placeholder="Paste a Solana wallet address" autocomplete="off" spellcheck="false" autocapitalize="off"
        disabled={closed} aria-invalid={bad} aria-describedby="acct-add-msg"
        oninput={() => { error = null; if (value.trim().length >= 32) shown = true; }} onblur={() => { if (value.trim()) shown = true; }} />
    </label>
    {#if closed}
      {#if sample}<Button variant={large ? 'primary' : 'neutral'} size={large ? 'lg' : 'md'} onclick={openSample}>See the sample wallet</Button>{/if}
    {:else}
      <Button variant="primary" size={large ? 'lg' : 'md'} type="submit" pending={busy} pendingLabel="Saving" unavailable={capped ? 'You have saved the most wallets allowed for now' : undefined}>Save this wallet</Button>
    {/if}
  </div>
  <p class="field-msg" id="acct-add-msg" role="status" class:is-danger={bad} class:is-ok={!closed && !error && shown && check.ok === true}>
    {#if closed}{closedWords}
    {:else if error}<Icon name="triangle-alert" size={12} />{error}
    {:else if shown && check.ok === false}<Icon name="triangle-alert" size={12} />{check.words}
    {:else if shown && check.ok}<Icon name="check" size={12} />{check.words}
    {:else if capped}You have saved {capped.limit} wallets {capped.kind === 'report_hour' ? 'this hour' : 'today'}. You can save more {capped.kind === 'report_hour' ? 'within the hour' : 'tomorrow'}.
    {:else}<Icon name="shield-check" size={12} class="calm" />Tare reads its public trades only. Tare never holds your key. Trades you choose to place are approved in your own wallet.{#if day} You can save {left(day)} more today.{/if}{/if}
  </p>
</form>

<style>
  .add-row { display: flex; gap: 10px; }
  .add:not(.large) .add-row { flex-direction: column; align-items: flex-start; }
  .add-row .field { flex: 1 1 auto; min-width: 0; width: 100%; }
  .field.is-bad { border-color: var(--danger); }
  .field.is-bad:focus-within { box-shadow: 0 0 0 3px var(--danger-soft); }
  .field.is-off { background: var(--bg-sunk); box-shadow: none; }
  .field-msg { display: flex; gap: 6px; align-items: flex-start; margin: 10px 0 0; }
  .field-msg :global(.ic) { margin-top: 3px; }
  .field-msg :global(.calm) { color: var(--ok); }
  @media (width < 1024px) {
    .add-row { flex-direction: column; }
    .add-row :global(.btn-wrap), .add-row :global(.btn) { width: 100%; }
  }
</style>
