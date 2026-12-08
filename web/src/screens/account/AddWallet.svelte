<!--
  Save a wallet to the account: one address field and "Save this wallet" (POST /api/wallets {address, label}).
  The check as you type is the same as on Review. A refusal shows the API message under the field.
  When Tare cannot add a wallet (GET /api/status can_add_wallet false, or paused), the field is off and says why.
  Props: large (the first-use card), onsaved(wallet), field (bindable, to focus it from "Add a wallet").
-->
<script lang="ts">
  import { Button } from '@platform/ui/components';
  import Icon from '../../lib/components/Icon.svelte';
  import { api, ApiError, type Wallet } from '../../lib/api';
  import { session } from '../../lib/session.svelte';
  import { checkAddress, cappedBy } from '../start/reports';
  import { newWalletRefused, walletLimitWords, walletsAgain } from '../../lib/when';

  let { large = false, onsaved, field = $bindable(null) }: { large?: boolean; onsaved?: (w: Wallet) => void; field?: HTMLInputElement | null } = $props();

  let value = $state('');
  let shown = $state(false);
  let busy = $state(false);
  let error = $state<string | null>(null);
  const check = $derived(checkAddress(value));
  const closed = $derived(!!session.status && (!session.status.can_add_wallet || session.status.stopped));
  const capped = $derived(cappedBy(session.me));
  const bad = $derived(!closed && ((shown && check.ok === false) || !!error));

  const closedWords = $derived(session.status?.stopped ? 'New wallets cannot be read for now. Wallets already saved stay open.' : 'Tare cannot save a new wallet here yet. Wallets already saved stay open.');

  async function save(e: SubmitEvent) {
    e.preventDefault();
    shown = true;
    if (!check.ok) { field?.focus(); return; }
    busy = true; error = null;
    try {
      const w = await api.post<Wallet>('/api/wallets', { address: value.trim(), label: '', save: true });
      value = ''; shown = false;
      await session.refresh();
      onsaved?.(w);
    } catch (err) {
      // one plain line. The field and button stay open for the next try.
      error = err instanceof ApiError && err.status === 429 ? newWalletRefused(err.why, err.retryAfter, true)
        : err instanceof ApiError ? err.message : 'Tare did not answer. Check your connection, then try again.';
    } finally { busy = false; }
  }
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
    {#if !closed}
      <Button variant="primary" size={large ? 'lg' : 'md'} type="submit" pending={busy} pendingLabel="Saving">Save this wallet</Button>
    {/if}
  </div>
  <p class="field-msg" id="acct-add-msg" role="status" class:is-danger={bad} class:is-ok={!closed && !error && shown && check.ok === true}>
    {#if closed}{closedWords}
    {:else if error}<Icon name="triangle-alert" size={12} />{error}
    {:else if shown && check.ok === false}<Icon name="triangle-alert" size={12} />{check.words}
    {:else if shown && check.ok}<Icon name="check" size={12} />{check.words}
    {:else if capped}{walletLimitWords(capped)} {walletsAgain(capped)} Wallets already saved stay open.
    {:else}<Icon name="shield-check" size={12} class="calm" />Tare reads its public trades only. Tare never holds your key. Trades you choose to place are approved in your own wallet.{/if}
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
