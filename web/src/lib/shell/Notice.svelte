<!--
  Notice: the platform Banner as one card line above the page, never a bar. It shows one of these at most:
  - the server does not answer (GET /api/status failed), with Try again
  - the report of a share link did not open (its owner turned it off), with Check a wallet
  - the address names a wallet with no report for this visitor
  - a pause for all users
  - the limit on new wallets is reached (one neutral line, never the limit or the count)
  It reads GET /api/status and GET /api/me.
-->
<script lang="ts">
  import { Banner } from '@platform/ui/shell';
  import { session } from '../session.svelte';
  import { shell } from './shell.svelte';
  import { router } from '../router.svelte';
  import { walletLimitWords, walletsAgain } from '../when';

  const capped = $derived.by(() => {
    const a = session.me?.allowances ?? [];
    return a.find((x) => x.kind === 'report_day' && x.used >= x.limit) ?? a.find((x) => x.kind === 'report_hour' && x.used >= x.limit) ?? null;
  });
</script>

{#if session.loaded && !session.status}
  <Banner kind="unavailable" inset heading="Tare is not answering right now." text="The pages fill in as soon as it does."
    action={{ label: 'Try again', onclick: () => void session.refresh() }} />
{:else if session.shareError}
  <Banner kind="info" inset heading="This link no longer opens a report." text="Its owner turned it off, or it ended. You can check a wallet of your own."
    action={{ label: 'Check a wallet', onclick: () => router.go('#/review') }} />
{:else if session.unknownWallet}
  <Banner kind="info" inset heading="Tare has no report for this wallet." text={session.wallet ? 'This page shows the wallet you last opened.' : 'Check it to see its trades.'}
    action={{ label: 'Check this wallet', onclick: () => { session.unknownWallet = null; router.go('#/review'); } }} />
{:else if session.status?.stopped}
  <Banner kind="paused" inset heading="Not reading new wallets right now." text="Try again in a little while. Every report already made stays open." />
{:else if capped}
  <Banner kind="info" inset
    heading={walletLimitWords(capped)}
    text="{walletsAgain(capped)} Every wallet already checked still opens."
    action={{ label: 'Wallets you checked', onclick: () => router.go('#/account/wallets') }} />
{/if}
