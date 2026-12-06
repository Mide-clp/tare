<!--
  Notice: the platform Banner as one card line above the page, never a bar. At most one of:
  Tare's server not answering (GET /api/status failed, with Try again), a share link whose report did not open
  (turned off by its owner, with Check a wallet), a wallet in the address that this visitor has no report for, the operator's pause for everyone, or a limit on new wallets
  reached (one neutral line: never the limit or the count). Reads GET /api/status and GET /api/me.
-->
<script lang="ts">
  import { Banner } from '@platform/ui/shell';
  import { session } from '../session.svelte';
  import { shell } from './shell.svelte';
  import { router } from '../router.svelte';
  import { walletsAgain } from '../when';

  const capped = $derived.by(() => {
    const a = session.me?.allowances ?? [];
    return a.find((x) => x.kind === 'report_day' && x.used >= x.limit) ?? a.find((x) => x.kind === 'report_hour' && x.used >= x.limit) ?? null;
  });
</script>

{#if session.loaded && !session.status}
  <Banner kind="unavailable" inset heading="Tare is not answering right now." text="The pages fill in as soon as it does."
    action={{ label: 'Try again', onclick: () => void session.refresh() }} />
{:else if session.shareError}
  <Banner kind="info" inset heading="This share link does not open a report." text="{session.shareError} Its owner may have turned the link off."
    action={{ label: 'Check a wallet', onclick: () => router.go('#/review') }} />
{:else if session.unknownWallet}
  <Banner kind="info" inset heading="Tare does not know this wallet." text={session.wallet ? 'The address names a wallet that is not on your list, so this page shows the wallet you last opened.' : 'The address names a wallet that is not on your list.'}
    action={{ label: 'Check a wallet', onclick: () => { session.unknownWallet = null; router.go('#/review'); } }} />
{:else if session.status?.stopped}
  <Banner kind="paused" inset heading="Not reading new wallets right now." text="Try again in a little while. Every report already made stays open." />
{:else if capped}
  <Banner kind="info" inset
    heading={capped.kind === 'report_day' ? 'You have checked all the new wallets you can for today.' : 'You have checked all the new wallets you can for now.'}
    text="{walletsAgain(capped)} Every wallet already checked still opens."
    action={{ label: 'Wallets you checked', onclick: () => router.go('#/account/wallets') }} />
{/if}
