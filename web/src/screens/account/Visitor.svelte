<!--
  Account for someone not signed in (HANDOFF section 5, as=visitor and as=shared). A visitor sees what signing in
  adds and what this browser keeps for now (GET /api/me: reports, allowances); someone who opened a share link sees
  that the report is read only. Signing in moves the reports this browser made into the account (the API does it).
-->
<script lang="ts">
  import { Button } from '@platform/ui/components';
  import Page from '../../lib/components/Page.svelte';
  import Lede from '../../lib/components/Lede.svelte';
  import Icon from '../../lib/components/Icon.svelte';
  import Disclosure from '../../lib/components/Disclosure.svelte';
  import { session } from '../../lib/session.svelte';
  import { shell } from '../../lib/shell/shell.svelte';
  import { router } from '../../lib/router.svelte';
  import { num, plural } from '../../lib/format';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import { left } from '../start/reports';

  let { shared = false }: { shared?: boolean } = $props();
  const me = $derived(session.me);
  const reports = $derived(me?.reports ?? 0);
  const hour = $derived(me?.allowances.find((a) => a.kind === 'report_hour'));
  const day = $derived(me?.allowances.find((a) => a.kind === 'report_day'));
  // On sample data only no wallet can be checked, so the counts of what is left are not shown (product review 15).
  const sampleOnly = $derived(session.status?.mode === 'replay' && !session.status.can_add_wallet);
  const sentence = $derived(shared ? 'You are reading a report someone shared with you. Nothing of yours is saved.'
    : reports ? `You have checked ${plural(reports, 'wallet')} as a visitor. ${reports === 1 ? 'It is' : 'They are'} kept with this browser only.`
    : 'You are using Tare as a visitor. Nothing of yours is saved yet.');
</script>

<Page>
  {#snippet lede()}<Lede kicker={['Account']} {sentence} />{/snippet}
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
    {:else}
      <section class="card acct-card" aria-labelledby="vi-t">
        <h2 id="vi-t">Sign in to keep your wallets</h2>
        <ul class="gains">
          <li><Icon name="wallet" size={16} /><div><b>Save your wallets</b><span>Tare keeps them and their reports for you.</span></div></li>
          <li><Icon name="lock" size={16} /><div><b>Keep reports private</b><span>Share one by link, only when you choose.</span></div></li>
          <li><Icon name="circle-user" size={16} /><div><b>Use any browser</b><span>Sign in anywhere and your wallets are there.</span></div></li>
        </ul>
        <div class="acct-foot">
          <Button variant="primary" size="lg" onclick={() => (shell.signIn = true)}>Sign in with a Solana wallet</Button>
          <p class="calm"><Icon name="shield-check" size={14} />You sign a message, not a transaction. No key, no fee.</p>
        </div>
      </section>
      <section class="card kept" aria-label="What this browser keeps for now">
        <Disclosure summary="What this browser keeps for now">
          <dl class="rows">
            <div class="rows-r"><dt>Wallets you checked<HelpMark label="Wallets you checked" kind="figure" /></dt><dd class="fig">{num(reports)}</dd></div>
            {#if hour && !sampleOnly}<div class="rows-r"><dt>Wallets you can still check this hour<HelpMark label="Wallets you can still check this hour" kind="figure" /></dt><dd><span class="fig">{num(left(hour))}</span><span class="muted">of {num(hour.limit)}</span></dd></div>{/if}
            {#if day && !sampleOnly}<div class="rows-r"><dt>Wallets you can still check today<HelpMark label="Wallets you can still check today" kind="figure" /></dt><dd><span class="fig">{num(left(day))}</span><span class="muted">of {num(day.limit)}</span></dd></div>{/if}
          </dl>
          <p class="note">When you sign in, the wallets you checked move into your account.</p>
        </Disclosure>
      </section>
    {/if}
  </div>
</Page>

<style>
  .solo { max-width: 860px; display: flex; flex-direction: column; gap: var(--space-section); }
  .acct-card { padding: var(--space-card); display: flex; flex-direction: column; gap: 16px; }
  .acct-card h2 { margin: 0; font: 600 var(--text-h1)/var(--text-h1-lh) var(--font-sans); letter-spacing: -0.01em; }
  .acct-card > p { margin: 0; color: var(--fg-muted); max-width: 60ch; }
  .gains { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; margin: 0; padding: 0; list-style: none; }
  .gains li { display: flex; gap: 10px; align-items: flex-start; padding: 14px; border-radius: var(--radius-md); background: var(--bg-sunk); font-size: var(--text-small); line-height: var(--text-small-lh); }
  .gains li :global(.ic) { color: var(--fg-muted); margin-top: 1px; }
  .gains b { display: block; font-weight: 600; font-size: var(--text-body); margin-bottom: 2px; }
  .gains span { color: var(--fg-muted); }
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
