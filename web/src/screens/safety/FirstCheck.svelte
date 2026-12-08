<!--
  Check a token, first visit: no token picked, and none to offer.
  One field on the page (the same on desk and phone), the format of a token address, and what Tare checks.
  No verdict, chart or table, because there is nothing to show yet.
  A wallet address pasted here shows as a wallet, with a link to check it as one.
  Props: tokens (the tokens of the wallet in view, if any: a short list to pick from), onpick(mint).
-->
<script lang="ts">
  import { Button } from '@platform/ui/components';
  import Icon from '../../lib/components/Icon.svelte';
  import { addressKind } from '../../lib/api';
  import { looksLikeMint } from './model';

  let { tokens = [], onpick }: { tokens?: { mint: string; label: string }[]; onpick: (mint: string) => void } = $props();
  let typed = $state('');
  let msg = $state<string | null>(null);
  let wallet = $state<string | null>(null);
  let busy = $state(false);
  async function check(e: SubmitEvent) {
    e.preventDefault();
    const t = typed.trim();
    wallet = null;
    if (!t) { msg = 'Paste a token address first.'; return; }
    if (!looksLikeMint(t)) { msg = 'A token address is 32 to 44 letters and numbers. Check it was copied whole.'; return; }
    msg = null; busy = true;
    const kind = await addressKind(t);
    busy = false;
    if (kind === 'wallet') { wallet = t; return; }
    onpick(t);
  }
  const TILES = [
    ['Can you sell it?', 'Whether anyone can freeze the token, take a fee when it moves, or make more of it.'],
    ['Who holds it?', 'How much of it the largest holders have between them.'],
    ['How does it trade?', 'Whether its pools hold real money and people are trading it.'],
  ] as const;
</script>

<section class="card card-pad fc" aria-labelledby="fc-t">
  <h2 class="sr" id="fc-t">Check a token</h2>
  <form class="fc-f" onsubmit={check}>
    <label class="sr" for="fc-in">Token address</label>
    <div class="field field-lg"><Icon name="shield-check" size={18} /><input id="fc-in" placeholder="Paste a token address" autocomplete="off" spellcheck="false" bind:value={typed} aria-describedby="fc-msg" /></div>
    <Button variant="primary" size="lg" type="submit" pending={busy} pendingLabel="Checking">Check this token</Button>
  </form>
  <p class="field-msg" id="fc-msg" role="status" class:is-danger={!!msg} class:is-limit={!!wallet}>
    {#if wallet}<Icon name="info" size={12} />This is a wallet, not a token. <a class="lnk" href="#/review?paste={encodeURIComponent(wallet)}">Check this wallet</a>
    {:else if msg}<Icon name="triangle-alert" size={12} />{msg}
    {:else}A token address is 32 to 44 letters and numbers. Your trading app shows it on the token's page.{/if}
  </p>
  {#if tokens.length}
    <p class="fc-own">Or one this wallet traded: {#each tokens.slice(0, 6) as t (t.mint)}<button type="button" class="lnk fc-tok" onclick={() => onpick(t.mint)}>{t.label}</button>{' '}{/each}</p>
  {/if}
</section>

<section class="fc-what" aria-labelledby="fc-w">
  <h2 class="fc-h" id="fc-w">What Tare checks</h2>
  <ul class="fc-tiles">
    {#each TILES as [name, what] (name)}<li class="card card-pad"><b>{name}</b><span>{what}</span></li>{/each}
  </ul>
  <p class="note">The answer is never "safe". Tare says what it found, and what it could not check.</p>
</section>

<style>
  .fc { display: flex; flex-direction: column; gap: 8px; max-width: 720px; }
  .fc-f { display: flex; gap: 8px; }
  .fc-f .field { flex: 1; min-width: 0; height: 52px; }
  .fc-f :global(button[type='submit']) { height: 52px; }
  .field-msg { margin: 0; display: flex; gap: 6px; align-items: center; flex-wrap: wrap; font-size: var(--text-small); color: var(--fg-muted); }
  .field-msg.is-danger { color: var(--danger); }
  .field-msg.is-limit { color: var(--warning); }
  .fc-own { margin: 0; font-size: var(--text-small); color: var(--fg-muted); }
  .fc-tok { background: none; border: 0; padding: 0 4px 0 0; font: inherit; cursor: pointer; }
  .fc-what { margin-top: var(--space-gap, 16px); max-width: 960px; }
  .fc-h { margin: 0 0 8px; font: 600 var(--text-body)/1.4 var(--font-sans); }
  .fc-tiles { list-style: none; margin: 0 0 8px; padding: 0; display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--space-gap, 16px); }
  .fc-tiles li { display: flex; flex-direction: column; gap: 4px; font-size: var(--text-small); color: var(--fg-muted); }
  .fc-tiles b { color: var(--fg); font-size: var(--text-body); }
  @media (max-width: 720px) { .fc-f { flex-direction: column; } .fc-f .field { flex: none; width: 100%; } .fc-f :global(button[type='submit']) { width: 100%; height: 48px; justify-content: center; } .fc-tiles { grid-template-columns: 1fr; } }
</style>
