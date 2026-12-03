<!--
  Sign in with a Solana wallet (HANDOFF section 3): three numbered steps that settle (Pick a wallet, Sign the
  message, Signed in), the message printed in full once the API has written it, and "Tare never asks for your key,
  a transaction or a fee." With no wallet in the browser the steps are hidden (none of them can start): the dialog
  says so and offers to carry on as a visitor (product review 1, States checked). The connect, sign and verify run in the platform's WalletSignIn (its button, its pending,
  cancelled and error lines); this dialog draws the steps around it from the same callbacks.
  POST /api/auth/nonce {address} gives the message; POST /api/auth/verify {address, message, signature (base58)}
  starts the session and answers with /api/me.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { Dialog } from 'bits-ui';
  import { Button } from '@platform/ui/components';
  import { WalletSignIn } from '@platform/ui/shell';
  import Icon from '../components/Icon.svelte';
  import { shell } from './shell.svelte';
  import { session } from '../session.svelte';
  import { authNonce, authVerify } from '../api';
  import { base58, findWallets, type BrowserWallet } from '../solana';
  import { router } from '../router.svelte';

  let wallets = $state<BrowserWallet[] | null>(null);
  let chosen = $state<BrowserWallet | null>(null);
  let address = $state<string | null>(null);
  let message = $state<string | null>(null);
  let done = $state(false);
  let run = $state(0);

  $effect(() => {
    if (!shell.signIn) return;
    wallets = null; chosen = null; address = null; message = null; done = false; run = untrack(() => run) + 1;
    let live = true;
    void findWallets().then((w) => { if (!live) return; wallets = w; if (w.length === 1) chosen = w[0]; });
    return () => { live = false; };
  });

  const step = $derived(done ? 3 : address ? 2 : 1);
  const steps = [['Pick a wallet'], ['Sign the message'], ['Signed in']] as const;

  async function connect() { if (!chosen) throw new Error('pick a wallet first'); address = await chosen.connect(); return address; }
  async function fetchNonce(a: string) { const r = await authNonce(a); message = r.message; return { message: r.message }; }
  async function sign(m: string) { if (!chosen) throw new Error('pick a wallet first'); return chosen.signMessage(m); }
  async function verify(a: string, m: string, sig: Uint8Array | string) {
    const me = await authVerify(a, m, typeof sig === 'string' ? sig : base58(sig));
    session.setMe(me);
    done = true;
    void session.refresh();
  }
  const close = () => (shell.signIn = false);
</script>

<Dialog.Root bind:open={shell.signIn}>
  <Dialog.Portal>
    <Dialog.Overlay class="tare-scrim" />
    <Dialog.Content class="tare-dialog signin-dialog" aria-describedby="signin-why">
      <Dialog.Title class="d-title">{done ? 'Signed in' : 'Sign in with a Solana wallet'}</Dialog.Title>
      {#if wallets && !wallets.length}
        <p class="d-why" id="signin-why">No Solana wallet was found in this browser. Install one, or open Tare in your wallet's own browser. Nothing needs a sign-in to try: you can carry on as a visitor.</p>
      {:else if !done}
        <p class="d-why" id="signin-why">Signing in lets you save wallets, keep a report private, share it by link, and keep your limits and plans. Trying Tare needs none of it.</p>
      {/if}

      {#if !(wallets && !wallets.length)}<ol class="steps">
        {#each steps as [text], i (text)}
          {@const n = i + 1}
          {@const state = step > n || (n === 3 && done) ? 'done' : step === n ? 'now' : 'wait'}
          <li data-state={state}>
            <span class="dot">{#if state === 'done'}<Icon name="check" size={12} />{:else if state === 'now' && n === 2}<span class="ring" role="img" aria-label="Working"></span>{:else}{n}{/if}</span>
            <span>{text}</span>
            {#if n === 1 && chosen && step > 1}<span class="muted">{chosen.name}</span>{/if}
          </li>
        {/each}
      </ol>{/if}

      {#if wallets === null}
        <p class="d-note"><span class="ring" role="img" aria-label="Looking for wallets"></span> Looking for wallets in this browser</p>
      {:else if wallets.length > 1 && !address}
        <div class="pick" role="group" aria-label="Wallets in this browser">
          {#each wallets as w (w.name)}
            <button type="button" class="pick-i" aria-pressed={chosen === w} onclick={() => (chosen = w)}>
              {#if w.icon}<img src={w.icon} alt="" width="16" height="16" />{:else}<Icon name="wallet" size={16} />{/if}
              <span>{w.name}</span>
              {#if chosen === w}<Icon name="check" size={14} />{/if}
            </button>
          {/each}
        </div>
      {/if}

      {#if message && !done}
        <p class="d-note">Your wallet will show this message. It is a message, not a transaction.</p>
        <pre class="msg">{message}</pre>
      {/if}

      {#if wallets?.length && chosen}
        {#key run}
          <WalletSignIn connect={connect} {fetchNonce} signMessage={sign} {verify}
            title="Sign in with your wallet" why="" connectLabel={`Connect ${chosen.name}`}
            assurance="Tare never asks for your key, a transaction or a fee."
            connectingText="Waiting for your wallet" nonceText="Getting the message to sign" signingText="Approve it in your wallet's window."
            verifyingText="Checking the signature" cancelledText="Nothing was signed. Try again, or carry on as a visitor."
            signedAs={(s) => `Signed in as ${s}`} />
        {/key}
      {:else}
        <p class="never"><Icon name="shield-check" size={14} />Tare never asks for your key, a transaction or a fee.</p>
      {/if}

      <div class="d-buttons">
        {#if done}
          <Button variant="neutral" onclick={close}>Close</Button>
          <Button variant="primary" onclick={() => { close(); router.go('#/account'); }}>Go to your account</Button>
        {:else}
          <Button variant="neutral" onclick={close}>{wallets && !wallets.length ? 'Carry on as a visitor' : 'Not now'}</Button>
        {/if}
      </div>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<style>
  .steps { margin: 4px 0 8px; padding: 0; list-style: none; }
  .steps li { display: grid; grid-template-columns: 22px 1fr auto; align-items: center; gap: 10px; min-height: 40px; border-bottom: 1px solid var(--border-subtle); }
  .steps li[data-state="wait"] { color: var(--fg-muted); }
  .dot { width: 22px; height: 22px; border-radius: 50%; display: inline-flex; align-items: center; justify-content: center; font: 600 var(--text-caption)/1 var(--font-sans); background: var(--bg-sunk); color: var(--fg-muted); }
  [data-state="done"] .dot { background: var(--ok-soft); color: var(--ok); }
  [data-state="now"] .dot { background: var(--primary); color: var(--on-primary); }
  .dot .ring { width: 10px; height: 10px; border-color: color-mix(in srgb, var(--on-primary) 35%, transparent); border-top-color: var(--on-primary); }
  .muted { font-size: var(--text-small); }
  .pick { display: grid; gap: 2px; margin: 4px 0 8px; }
  .pick-i { display: flex; align-items: center; gap: 10px; height: 40px; padding: 0 10px; border-radius: var(--radius-sm); text-align: left; color: var(--fg); background: none; cursor: pointer; }
  .pick-i span { flex: 1; }
  .pick-i:hover { background: var(--bg-hover); }
  .pick-i[aria-pressed="true"] { background: var(--bg-sunk); box-shadow: inset 0 0 0 1px var(--border-subtle); }
  .msg { font: 400 12px/18px var(--font-mono); background: var(--bg-sunk); border-radius: var(--radius-md); padding: 10px 12px; white-space: pre-wrap; overflow-wrap: anywhere; margin: 8px 0; }
  .never { display: flex; gap: 8px; align-items: center; font-size: var(--text-small); color: var(--fg-muted); border-top: 1px solid var(--border-subtle); padding-top: 12px; margin: 12px 0 0; }
  /* The platform's WalletSignIn sits in the dialog without its own card; the dialog's title replaces its kind line. */
  :global(.signin-dialog [data-component="WalletSignIn"]) { max-width: none; padding: 0; border: 0; background: none; box-shadow: none; gap: 10px; margin-top: 8px; }
  :global(.signin-dialog [data-component="WalletSignIn"] .kind), :global(.signin-dialog [data-component="WalletSignIn"] .why) { display: none; }
  /* While busy the button already says the step; its status line stays for screen readers only. */
  :global(.signin-dialog [data-component="WalletSignIn"]:not([data-phase="cancelled"]) [data-line]) { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; margin: 0; }
  :global(.signin-dialog [data-component="WalletSignIn"] .assure) { font-size: var(--text-small); line-height: var(--text-small-lh); padding-top: 12px; margin-top: 2px; align-items: center; }
</style>
