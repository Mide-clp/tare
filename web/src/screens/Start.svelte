<!--
  Check a wallet (#/start), the landing page for a new visitor (HANDOFF section 5): the promise line, the address
  field and one finished example answer. #/start?report=<id> follows the report the user asked for (queued, reading,
  checking prices, ready, or failed); while it is read the field shows its address, locked. On sample data only
  (replay, can_add_wallet false) there is no field: one button, Open the sample wallet. The field is off, and says
  why, when can_add_wallet is false otherwise or the service is paused; when the user's own allowance is used up
  (GET /api/me allowances, or a 429 from POST /api/wallets) it says so and offers Sign in or Your wallets.
  Reads: GET /api/status, GET /api/me, GET /api/wallets (session), POST /api/wallets, GET /api/wallets/{id},
  GET /api/wallets/{sample}/costs.
-->
<script lang="ts">
  import { MediaQuery } from 'svelte/reactivity';
  import Page from '../lib/components/Page.svelte';
  import { api, ApiError, type Wallet } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { shell } from '../lib/shell/shell.svelte';
  import { router } from '../lib/router.svelte';
  import Hero from './start/Hero.svelte';
  import ExampleAnswer from './start/ExampleAnswer.svelte';
  import ReportProgress from './start/ReportProgress.svelte';
  import YourWallets from './start/YourWallets.svelte';
  import { allowanceWords, cappedBy, working } from './start/reports';

  const desk = new MediaQuery('(width >= 1024px)', true);
  let value = $state('');
  let error = $state<string | null>(null);
  let refused = $state<string | null>(null);
  let busy = $state(false);
  let made = $state<Wallet | null>(null);
  let field = $state<HTMLInputElement | null>(null);

  const status = $derived(session.status);
  const reportId = $derived(router.route.query.get('report'));
  const capped = $derived(cappedBy(session.me));
  const sample = $derived(session.wallets.find((w) => w.demo) ?? null);
  const mine = $derived(session.wallets.filter((w) => w.yours && !w.demo && w.id !== reportId));

  // Sample data only: no address field at all, one button to the sample wallet (product review finding 8).
  const sampleOnly = $derived(!!status && status.mode === 'replay' && !status.can_add_wallet);
  const closed = $derived(!!status && (!status.can_add_wallet || status.stopped));
  const mode = $derived<'open' | 'sample' | 'closed' | 'capped'>(sampleOnly ? 'sample' : closed ? 'closed' : capped || refused ? 'capped' : 'open');

  const closedWords = $derived.by(() => {
    if (!status) return '';
    if (sampleOnly) return 'Tare is showing sample data here, so it cannot check your own wallet yet.';
    if (status.stopped) return 'New wallets cannot be read for now. Reports already made stay open.';
    return 'Tare cannot check a new wallet here yet. Reports already made stay open.';
  });

  // The wallet being read: its address stays in the field, locked, until the report is ready.
  let current = $state<Wallet | null>(null);
  $effect(() => { void reportId; current = null; });
  const readingWallet = $derived.by(() => {
    if (!reportId) return null;
    const w = current?.id === reportId ? current : made?.id === reportId ? made : session.wallets.find((x) => x.id === reportId) ?? null;
    return w && working(w) ? w.address : null;
  });
  const cappedWords = $derived.by(() => {
    if (refused) return refused;
    if (!capped) return '';
    const hour = capped.kind === 'report_hour';
    return session.signedIn
      ? `You have checked ${capped.limit} wallets ${hour ? 'this hour' : 'today'}. You can check more ${hour ? 'within the hour' : 'tomorrow'}; everything already read stays open.`
      : `That is ${capped.limit} wallets ${hour ? 'this hour' : 'today'} without signing in. Sign in to check more, or come back ${hour ? 'within the hour' : 'tomorrow'}.`;
  });
  const reassure = $derived(session.signedIn
    ? 'It is saved to your account. Tare reads public trades only. Tare never holds your key. Trades you choose to place are approved in your own wallet.'
    : `No sign-in needed: Tare reads public trades only. Tare never holds your key. Trades you choose to place are approved in your own wallet.${allowanceWords(session.me) ? ` Visitors can check ${allowanceWords(session.me).replace(/^(\d+) /, '$1 wallets ')}, with prices for each wallet's latest trades. Sign in for more.` : ''}`);

  const action = $derived(mode === 'sample' || mode === 'closed'
    ? (sample ? { label: 'Open the sample wallet', run: openSample } : undefined)
    : mode === 'capped'
      ? (session.signedIn ? { label: 'Your wallets', run: () => router.go('#/account') } : { label: 'Sign in', run: () => (shell.signIn = true) })
      : undefined);

  function openSample() {
    if (!sample) return;
    session.useWallet(sample.id);
    router.go('#/costs');
  }

  async function check(address: string) {
    busy = true; error = null;
    try {
      const w = await api.post<Wallet>('/api/wallets', { address, label: '' });
      made = w;
      value = '';
      router.setQuery({ report: w.id });
      void session.refresh();
    } catch (e) {
      const err = e instanceof ApiError ? e : null;
      if (err?.status === 429) refused = err.message;
      else if (err?.code === 'replay') { error = err.message; void session.refreshMe(); }
      else error = err ? err.message : 'That did not work. Try again.';
    } finally { busy = false; }
  }

  function another() {
    made = null;
    router.setQuery({ report: null });
    queueMicrotask(() => field?.focus());
  }

  // A signed-in user is not capped by the visitor's count: forget a visitor's 429 after sign-in.
  $effect(() => { void session.signedIn; refused = null; });
  // The field takes the keys on a desk when there is something to type.
  $effect(() => { if (desk.current && mode === 'open' && !reportId && field) field.focus({ preventScroll: true }); });
</script>

<Page>
  <div class="start">
    <Hero bind:value bind:error bind:field {mode} reading={readingWallet} words={mode === 'sample' || mode === 'closed' ? closedWords : cappedWords} {reassure} {busy} {action} onsubmit={check} />
    {#if reportId}
      <ReportProgress id={reportId} initial={made} onclose={another} onchange={(w) => (current = w)} />
    {:else}
      <ExampleAnswer link={mode !== 'sample' && mode !== 'closed'} />
    {/if}
    {#if mine.length && !sampleOnly}<YourWallets wallets={mine} />{/if}
  </div>
</Page>

<style>
  .start { max-width: 760px; width: 100%; margin: 0 auto; padding-top: 48px; display: flex; flex-direction: column; gap: 20px; }
  @media (width < 1024px) { .start { padding-top: 8px; gap: 16px; } }
</style>
