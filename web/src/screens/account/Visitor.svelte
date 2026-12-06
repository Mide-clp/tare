<!--
  The You places for someone not signed in, one state per place (section): what the place is, what this browser
  holds now (GET /api/me, the wallets checked here), and Sign in. None is hidden and none is a dead end. Someone who
  opened a share link sees that the report is read only. Signing in moves the reports this browser made into the account (the API does it).
-->
<script lang="ts">
  import { Button, ConfirmDialog } from '@platform/ui/components';
  import { api, seg, type Wallet } from '../../lib/api';
  import { toast } from '../../lib/toast.svelte';
  import Page from '../../lib/components/Page.svelte';
  import Lede from '../../lib/components/Lede.svelte';
  import Icon from '../../lib/components/Icon.svelte';
  import Disclosure from '../../lib/components/Disclosure.svelte';
  import { session } from '../../lib/session.svelte';
  import { shell } from '../../lib/shell/shell.svelte';
  import { router } from '../../lib/router.svelte';
  import { num, plural } from '../../lib/format';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import type { YouSection } from '../../lib/shell/you';
  import { nameOf, statusLook } from '../start/reports';

  let { shared = false, section = 'overview' }: { shared?: boolean; section?: YouSection } = $props();
  const me = $derived(session.me);
  const reports = $derived(me?.reports ?? 0);
  const checked = $derived(session.wallets.filter((w) => w.yours));
  const KEPT_NOTE = 'A wallet checked here and not opened for 30 days is removed. When you sign in, these move into your account, where you can take a copy or delete all of it.';
  const sentence = $derived(shared ? 'You are reading a report someone shared with you. Nothing of yours is saved.'
    : section === 'wallets' ? 'Wallets you check stay in this browser until you sign in.'
    : section === 'shares' ? 'Sign in to see your shared links and turn them off.'
    : section === 'data' ? 'Until you sign in, what you check is kept with this browser only.'
    : reports ? `You have checked ${plural(reports, 'wallet')} as a visitor. ${reports === 1 ? 'It is' : 'They are'} kept with this browser only.`
    : 'You are using Tare as a visitor. Nothing of yours is saved yet.');
  function open(id: string) { session.useWallet(id); router.go('#/review'); }
  // Remove: this browser forgets the wallet (DELETE /api/wallets/{id}); asked first
  let removing = $state(false);
  let target = $state<Wallet | null>(null);
</script>

{#snippet keptHere()}
  <dl class="rows">
    <div class="rows-r"><dt>Wallets you checked<HelpMark label="Wallets you checked" kind="figure" /></dt><dd class="fig">{num(reports)}</dd></div>
    <div class="rows-r"><dt>Your limits and exit plans</dt><dd>Until you clear this browser</dd></div>
    <div class="rows-r"><dt>Moves you marked as known</dt><dd>Until you clear this browser</dd></div>
    <div class="rows-r"><dt>This browser</dt><dd>Remembered, so your wallets come back</dd></div>
  </dl>
{/snippet}

{#snippet signIn()}
  <div class="acct-foot">
    <Button variant="primary" size="lg" onclick={() => (shell.signIn = true)}>Sign in with a Solana wallet</Button>
    <p class="calm"><Icon name="shield-check" size={14} />You sign a message, not a transaction. No key, no fee.</p>
  </div>
{/snippet}

<Page>
  {#snippet lede()}<Lede kicker={shared ? ['Account'] : ['You', 'Not signed in']} {sentence} />{/snippet}
  <div class="solo">
    {#if shared}
      <section class="card acct-card" aria-labelledby="sh-t">
        <h2 id="sh-t">This report is read only</h2>
        <p>It shows one wallet's trades, as its owner chose to share them. You can look around freely; nothing you do here changes it.</p>
        <div class="acct-foot">
          <Button variant="primary" size="lg" glyph="arrow-right" onclick={() => router.go('#/review')}>Check your own wallet</Button>
          <Button variant="neutral" size="lg" onclick={() => (shell.signIn = true)}>Sign in</Button>
        </div>
      </section>
    {:else if section === 'wallets'}
      <section class="card acct-card" aria-labelledby="vw-t">
        <h2 id="vw-t">Checked in this browser</h2>
        {#if checked.length}
          <ul class="here">
            {#each checked as w (w.id)}
              <li><span class:mono={!w.label} class="nm">{nameOf(w)}</span><span class="muted">{plural(w.swaps_found, 'trade')}</span>
                {#if w.status === 'ready'}<a class="lnk" href="#/review" onclick={(e) => { e.preventDefault(); open(w.id); }}>Open</a>{:else}<span class="muted">{statusLook(w).word}</span>{/if}
                <button type="button" class="lnk rm" aria-label={`Remove ${nameOf(w)}`} onclick={() => { target = w; removing = true; }}>Remove</button></li>
            {/each}
          </ul>
        {:else}
          <p>None yet. <a class="lnk" href="#/review">Paste a wallet on Review</a> to check it.</p>
        {/if}
        <p>Sign in to save them, name them and keep them private.</p>
        {@render signIn()}
      </section>
    {:else if section === 'shares'}
      <section class="card acct-card" aria-labelledby="vs-t">
        <h2 id="vs-t">Links made without signing in</h2>
        <p>A link you make as a visitor opens one report, read only, and stops after 30 days. It cannot be listed here or turned off sooner. Signed in, every link you make is listed here and you can turn it off at any time.</p>
        {@render signIn()}
      </section>
    {:else if section === 'data'}
      <section class="card acct-card" aria-labelledby="vd-t">
        <h2 id="vd-t">What this browser keeps for now</h2>
        {@render keptHere()}
        <p>{KEPT_NOTE}</p>
        {@render signIn()}
      </section>
    {:else}
      <section class="card acct-card" aria-labelledby="vi-t">
        <h2 id="vi-t">Sign in to keep your wallets</h2>
        <ul class="gains">
          <li><Icon name="wallet" size={16} /><div><b>Save your wallets</b><span>Tare keeps them and their reports for you.</span></div></li>
          <li><Icon name="lock" size={16} /><div><b>Keep reports private</b><span>Share one by link, only when you choose.</span></div></li>
          <li><Icon name="circle-user" size={16} /><div><b>Use any browser</b><span>Sign in anywhere and your wallets are there.</span></div></li>
        </ul>
        {@render signIn()}
      </section>
      {#if section === 'overview'}<section class="card kept" aria-label="What this browser keeps for now">
        <Disclosure summary="What this browser keeps for now">
          {@render keptHere()}
          <p class="note">{KEPT_NOTE}</p>
        </Disclosure>
      </section>{/if}
    {/if}
  </div>
</Page>

<ConfirmDialog bind:open={removing} key="remove-wallet" kind="This browser only" title={target ? `Remove ${nameOf(target)}?` : 'Remove this wallet?'}
  body={`Tare forgets this wallet${target?.swaps_found ? ` and its ${num(target.swaps_found)} trades` : ''}, unless someone else keeps it too. The wallet itself is not touched.`}
  backOut="Keep it" confirm="Remove" pendingLabel="Removing"
  onconfirm={async () => { const w = target; if (!w) return; await api.del(`/api/wallets/${seg(w.id)}`); toast(`${nameOf(w)} is removed.`); await session.refresh(); }} />

<style>
  .rm { background: none; border: 0; padding: 0; font: inherit; color: var(--fg-muted); cursor: pointer; }
  .solo { max-width: 860px; display: flex; flex-direction: column; gap: var(--space-section); }
  .acct-card { padding: var(--space-card); display: flex; flex-direction: column; gap: 16px; }
  .acct-card h2 { margin: 0; font: 600 var(--text-h1)/var(--text-h1-lh) var(--font-sans); letter-spacing: -0.01em; }
  .acct-card > p { margin: 0; color: var(--fg-muted); max-width: 60ch; }
  .gains { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; margin: 0; padding: 0; list-style: none; }
  .gains li { display: flex; gap: 10px; align-items: flex-start; padding: 14px; border-radius: var(--radius-md); background: var(--bg-sunk); font-size: var(--text-small); line-height: var(--text-small-lh); }
  .gains li :global(.ic) { color: var(--fg-muted); margin-top: 1px; }
  .gains b { display: block; font-weight: 600; font-size: var(--text-body); margin-bottom: 2px; }
  .gains span { color: var(--fg-muted); }
  .here { margin: 0; padding: 0; list-style: none; }
  .here li { display: grid; grid-template-columns: minmax(0, 1fr) auto auto auto; gap: 16px; align-items: center; min-height: 44px; border-bottom: 1px solid var(--border-subtle); }
  .here .nm { font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .acct-foot { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
  .calm { display: flex; gap: 8px; align-items: center; margin: 0; font-size: var(--text-small); color: var(--fg-muted); }
  .calm :global(.ic) { color: var(--ok); }
  .kept { padding: 0 var(--space-card); }
  .kept :global(.disc) { border-top: 0; }
  .kept .note { margin: 4px 0 0; }
  @media (width < 1024px) {
    .gains { grid-template-columns: minmax(0, 1fr); }
    .acct-card { padding: 16px; }
    .kept { padding: 0 16px; }
    .acct-foot { flex-direction: column; align-items: stretch; }
    .acct-foot :global(.btn-wrap), .acct-foot :global(.btn) { width: 100%; }
  }
</style>
