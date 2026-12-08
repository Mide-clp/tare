<!--
  Setup: the only page of a copy started with no CoinGecko key. It shows on every address, with no navigation.
  It lists the CoinGecko API key (needed) and the Solana RPC address (recommended).
  Each has its file in the keys folder and its .env name.
  Tare looks for the key every few seconds (GET /api/status). The page moves on automatically when the key is there.
  Never show the value of a key, a plan, a bill or a provider error.
-->
<script lang="ts">
  import Icon from '../lib/components/Icon.svelte';
  import { getStatus } from '../lib/api';

  let { keys }: { keys: { coingecko: boolean; solana_rpc: boolean } } = $props();
  let cg = $derived(keys.coingecko), rpc = $derived(keys.solana_rpc);

  // look again every few seconds. When the key is set, the app restarts and the page reloads into Tare.
  $effect(() => {
    const t = setInterval(async () => {
      try { const s = await getStatus(); if (!s.setup) location.reload(); } catch { /* the server is starting: ask again */ }
    }, 4000);
    return () => clearInterval(t);
  });

  type Step = { ok: boolean; need: boolean; name: string; why: string; file: string; env: string };
  const steps = $derived<Step[]>([
    { ok: cg, need: true, name: 'A CoinGecko API key', why: 'Needed. It gives Tare the market price at the moment of each trade. A paid key is needed, because Tare reads past trades in each pool.', file: 'coingecko_api_key', env: 'COINGECKO_API_KEY' },
    { ok: rpc, need: false, name: 'A Solana RPC address', why: 'Recommended. Without one, Tare reads wallets from Solana’s public address, which is slow.', file: 'solana_rpc_url', env: 'SOLANA_RPC_URL' },
  ]);
</script>

<div class="setup">
  <section class="card su-card" aria-labelledby="su-h">
    <p class="hero-k"><span class="brand-mark"><Icon name="scale" size={16} /></span>Tare</p>
    <h1 id="su-h" class="su-h">{cg ? 'Tare is ready to start' : 'Tare needs one key to start'}</h1>
    <p class="su-lead">Tare reads wallets from Solana and compares each trade with the market price from CoinGecko. Add the key below and Tare starts by itself.</p>
    <ol class="su-steps">
      {#each steps as s (s.env)}
        <li class="su-step" class:is-done={s.ok}>
          <div class="su-step-h"><b>{s.name}</b>
            {#if s.ok}<span class="state"><Icon name="check" size={12} /><span>Found</span></span>
            {:else if s.need}<span class="state is-danger"><Icon name="x" size={12} /><span>Missing</span></span>
            {:else}<span class="state is-warning"><Icon name="minus" size={12} /><span>Not set</span></span>{/if}
          </div>
          <p>{s.why}</p>
          {#if !s.ok}<p class="su-where">Save it in Tare’s keys folder as a file named <code>{s.file}</code>, or set <code>{s.env}</code> in <code>.env</code>.</p>{/if}
        </li>
      {/each}
    </ol>
    <p class="su-wait" role="status"><span class="ring" aria-hidden="true"></span><span>{cg ? 'Starting. This page moves on by itself.' : 'Tare looks for the key again every few seconds. There is no need to restart.'}</span></p>
    <p class="note"><Icon name="lock" size={12} /> Keys stay on this computer. No page ever shows them.</p>
  </section>
</div>

<style>
  .setup { min-height: 100vh; display: flex; align-items: flex-start; justify-content: center; padding: 64px 16px; }
  .su-card { width: 100%; max-width: 640px; padding: 32px; display: flex; flex-direction: column; gap: 16px; }
  .hero-k { margin: 0; display: flex; align-items: center; gap: 8px; font-weight: 600; }
  .brand-mark { width: 28px; height: 28px; border-radius: var(--radius-sm); background: var(--primary); color: var(--on-primary); display: inline-flex; align-items: center; justify-content: center; }
  .su-h { margin: 0; font: 600 var(--text-h1)/var(--text-h1-lh) var(--font-sans); }
  .su-lead { margin: 0; color: var(--fg-muted); max-width: 60ch; }
  .su-steps { margin: 0; padding: 0; list-style: none; display: grid; gap: 12px; }
  .su-step { border: 1px solid var(--border-subtle); border-radius: var(--radius-md); padding: 14px 16px; display: grid; gap: 6px; }
  .su-step.is-done { opacity: 0.8; }
  .su-step p { margin: 0; }
  .su-step-h { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
  .state { display: inline-flex; align-items: center; gap: 4px; font-size: var(--text-small); color: var(--fg-muted); }
  .state.is-danger { color: var(--danger, var(--fg)); }
  .state.is-warning { color: var(--warning, var(--fg)); }
  .su-where { font-size: var(--text-small); color: var(--fg-muted); }
  code { font-family: var(--font-mono); font-size: 0.95em; }
  .su-wait { margin: 0; display: flex; align-items: center; gap: 8px; }
  .ring { width: 12px; height: 12px; border-radius: 50%; border: 2px solid var(--border); border-top-color: var(--fg); animation: spin 1s linear infinite; }
  @keyframes spin { to { transform: rotate(360deg); } }
  @media (prefers-reduced-motion: reduce) { .ring { animation: none; } }
  .note { margin: 0; font-size: var(--text-small); color: var(--fg-muted); display: flex; align-items: center; gap: 6px; }
</style>
