<!--
  Delete my data (PRODUCT-PRINCIPLES: let a user delete their data): a dialog that says what goes, with the counts the
  API knows (GET /api/me reports and addresses), asks the user to type "delete", keeps "Keep my data" focused, and
  calls DELETE /api/me. The API deletes the user and every row they own, drops reports nobody else keeps, ends every
  share link (they go with the user) and signs out. On the phone it is a bottom sheet.
-->
<script lang="ts">
  import { Dialog } from 'bits-ui';
  import { Button } from '@platform/ui/components';
  import { api, ApiError } from '../../lib/api';
  import { session } from '../../lib/session.svelte';
  import { router } from '../../lib/router.svelte';
  import { toast } from '../../lib/toast.svelte';
  import { plural } from '../../lib/format';
  import { shares } from './shares.svelte';

  let { open = $bindable(false) }: { open?: boolean } = $props();
  let typed = $state('');
  let busy = $state(false);
  let error = $state<string | null>(null);
  let keep = $state<HTMLElement | null>(null);
  const ready = $derived(typed.trim().toLowerCase() === 'delete');
  $effect(() => { if (open) { typed = ''; error = null; } });

  async function go() {
    if (!ready || busy) return;
    busy = true; error = null;
    try {
      await api.del('/api/me');
      shares.forget();
      open = false;
      toast('Your data is deleted and you are signed out.');
      await session.refresh();
      router.go('#/review');
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not work. Nothing was deleted. Try again.';
    } finally { busy = false; }
  }
</script>

<Dialog.Root bind:open>
  <Dialog.Portal>
    <Dialog.Overlay class="tare-scrim" />
    <Dialog.Content class="tare-dialog del-dialog" aria-describedby="del-why" onOpenAutoFocus={(e) => { e.preventDefault(); keep?.querySelector('button')?.focus(); }}>
      <p class="kind">Your account only</p>
      <Dialog.Title class="d-title">Delete everything Tare keeps for you?</Dialog.Title>
      <p class="d-why" id="del-why">This removes, for good:</p>
      <ul class="gone">
        <li>{plural(session.me?.reports ?? 0, 'saved wallet')}, with their trades and prices, unless someone else keeps them too</li>
        <li>Every share link you made; they stop working</li>
        <li>{plural(session.me?.addresses.length ?? 0, 'wallet address', 'wallet addresses')} you signed in with, and your stop switch</li>
      </ul>
      <p class="d-why">Your wallets themselves are not touched. Nothing changes on Solana and no money moves. You are signed out at the end.</p>
      <form onsubmit={(e) => { e.preventDefault(); void go(); }}>
        <label class="typed"><span class="note">To confirm, type delete</span>
          <span class="field"><input bind:value={typed} autocomplete="off" spellcheck="false" autocapitalize="off" aria-describedby={error ? 'del-err' : undefined} /></span>
        </label>
        {#if error}<p class="field-msg is-danger" id="del-err" role="alert">{error}</p>{/if}
        <div class="d-buttons">
          <span bind:this={keep}><Button variant="neutral" onclick={() => (open = false)}>Keep my data</Button></span>
          <Button variant="destructive-solid" type="submit" pending={busy} pendingLabel="Deleting" unavailable={ready ? undefined : 'Type delete first'}>Delete my data</Button>
        </div>
      </form>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<style>
  .kind { margin: 0 0 6px; font-size: var(--text-caption); font-weight: 600; color: var(--danger); }
  .gone { margin: 0 0 12px 18px; padding: 0; list-style: disc; color: var(--fg-muted); font-size: var(--text-small); line-height: var(--text-small-lh); }
  .gone li { margin: 2px 0; }
  .typed { display: flex; flex-direction: column; gap: 6px; margin: 12px 0 4px; }
  .typed .note { margin: 0; }
  .d-buttons > span { display: contents; }
</style>
