<!--
  Notice (HANDOFF section 3): the platform Banner as one card line above the page, never a bar. At most one of:
  Tare's server not answering (GET /api/status failed, with Try again), a share link whose report did not open
  (turned off by its owner, with Check a wallet), the user's own stop ("Signing is stopped.", with Resume), the operator's pause for everyone, or today's allowance
  of new wallets used up. Reads GET /api/status and GET /api/me.
-->
<script lang="ts">
  import { Banner } from '@platform/ui/shell';
  import { session } from '../session.svelte';
  import { shell } from './shell.svelte';
  import { router } from '../router.svelte';

  const capped = $derived.by(() => {
    const a = session.me?.allowances ?? [];
    return a.find((x) => x.kind === 'report_day' && x.used >= x.limit) ?? a.find((x) => x.kind === 'report_hour' && x.used >= x.limit) ?? null;
  });
</script>

{#if session.loaded && !session.status}
  <Banner kind="unavailable" inset heading="Tare cannot reach its server." text="The pages fill in once it answers."
    action={{ label: 'Try again', onclick: () => void session.refresh() }} />
{:else if session.shareError}
  <Banner kind="info" inset heading="This share link does not open a report." text="{session.shareError} Its owner may have turned the link off."
    action={{ label: 'Check a wallet', onclick: () => router.go('#/start') }} />
{:else if session.signedIn && session.stopped}
  <Banner kind="stopped" inset heading="Signing is stopped." text="Tare will not build orders for you. Reading and pricing carry on."
    action={{ label: 'Resume', onclick: () => (shell.resume = true) }} />
{:else if session.status?.stopped}
  <Banner kind="paused" inset heading="Paused for everyone." text="New wallets cannot be read for now. Reports already made stay open." />
{:else if capped}
  <Banner kind="info" inset
    heading={capped.kind === 'report_day' ? `That is today's ${capped.limit} wallets.` : `That is this hour's ${capped.limit} wallets.`}
    text={capped.kind === 'report_day' ? 'You can check more tomorrow. Everything already read stays open.' : 'You can check more within the hour. Everything already read stays open.'} />
{/if}
