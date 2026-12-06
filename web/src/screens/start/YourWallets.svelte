<!--
  The wallets this person keeps (signed in) or checked from this browser (visitor), under the example on Start: each
  with who can see it, its status or its cost as a percent of what it traded, and Open. Reads session.wallets
  (GET /api/wallets, yours: true) and, for each ready one, GET /api/wallets/{id}/costs (totals.cost_bps).
-->
<script lang="ts">
  import Icon from '../../lib/components/Icon.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';
  import { session } from '../../lib/session.svelte';
  import { shell } from '../../lib/shell/shell.svelte';
  import { router } from '../../lib/router.svelte';
  import { pct } from '../../lib/format';
  import type { Wallet } from '../../lib/api';
  import { costsOf, nameOf, standing, statusLook, working, type Costs } from './reports';

  let { wallets, note = '' }: { wallets: Wallet[]; note?: string } = $props();
  let costs = $state<Record<string, Costs | null>>({});

  $effect(() => {
    let live = true;
    for (const w of wallets) {
      if (w.status !== 'ready') continue;
      costsOf(w).then((c) => { if (live) costs[w.id] = c; }).catch(() => { if (live) costs[w.id] = null; });
    }
    return () => { live = false; };
  });

  // A wallet being read changes by itself: ask again while one is, so the list never shows an old status.
  $effect(() => {
    if (!wallets.some(working)) return;
    const t = setInterval(() => void session.refresh(), 5000);
    return () => clearInterval(t);
  });

  function open(w: Wallet) {
    session.useWallet(w.id);
    router.go('#/costs');
  }
</script>

<section class="card yw" aria-labelledby="yw-t">
  <div class="yw-head">
    <h2 class="card-t" id="yw-t">{session.signedIn ? 'Wallets you checked' : 'The wallet you checked'}</h2>
    {#if session.signedIn}<a class="lnk" href="#/account/wallets">Manage <Icon name="arrow-right" size={14} /></a>{/if}
  </div>
  {#if note}<p class="note yw-says">{note}</p>{/if}
  <ul class="yw-list">
    {#each wallets as w (w.id)}
      {@const st = standing(w)}
      {@const look = statusLook(w)}
      {@const c = costs[w.id]}
      <li>
        {#if session.signedIn && !w.saved}<span class="yw-ic" title="Checked, not saved to your account"><Icon name="minus" size={14} label="Not saved" /></span>
        {:else}<span class="yw-ic" title={st.title}><Icon name={st.icon} size={14} label={st.word} /></span>{/if}
        <span class="yw-n" class:mono={!w.label}>{nameOf(w)}</span>
        {#if w.status === 'ready' && c?.totals.cost_bps != null}
          <span class="fig is-tare yw-c">{pct(c.totals.cost_bps)} <span class="muted">cost</span></span>
        {/if}
        {#if w.status !== 'ready' || look.word === 'Partly checked'}
          <StateChip tone={look.tone} icon={look.icon}>{look.word}</StateChip>
        {/if}
        <button type="button" class="lnk yw-o" onclick={() => open(w)} disabled={w.status !== 'ready'} aria-label={`Open ${nameOf(w)}`}>Open</button>
      </li>
    {/each}
  </ul>
  {#if !session.signedIn}
    <p class="note yw-note">Only this browser remembers these. <button type="button" class="lnk" onclick={() => (shell.signIn = true)}>Sign in</button> to see them on any device.</p>
  {/if}
</section>

<style>
  .yw { padding: var(--space-card); }
  .yw-head { display: flex; align-items: baseline; justify-content: space-between; gap: 12px; }
  .yw-list { margin: 6px 0 0; padding: 0; list-style: none; }
  .yw-list li { display: grid; grid-template-columns: 20px minmax(0, 1fr) auto 48px; align-items: center; gap: 10px; min-height: 44px; border-bottom: 1px solid var(--border-subtle); }
  .yw-list li:last-child { border-bottom: 0; }
  .yw-ic { color: var(--fg-muted); display: inline-flex; }
  .yw-n { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 500; }
  .yw-c { font-weight: 500; }
  .yw-o { justify-self: end; background: none; padding: 0; font: inherit; font-weight: 500; }
  .yw-o:disabled { color: var(--fg-faint); text-decoration: none; cursor: default; }
  .yw-says { margin: 4px 0 0; }
  .yw-note { margin: 10px 0 0; }
  .yw-note .lnk { background: none; padding: 0; font: inherit; font-weight: 500; }
  @media (width < 1024px) { .yw-list li { min-height: 52px; } }
</style>
