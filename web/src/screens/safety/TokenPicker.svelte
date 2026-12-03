<!--
  Check a token's picker: the tokens of the wallet in view (most traded first), or a pasted token address. Nothing is
  checked from here; onpick(mint) changes the page's address and the page checks it.
  Props: tokens ({ mint, label }), mint (the token in view), sample (the install shows sample data: the paste line says
  which tokens it can check), idp (ids), onpick.
-->
<script lang="ts">
  import { looksLikeMint } from './model';

  let { tokens, mint, sample = false, idp = 'sf', onpick, input = $bindable(null) }: {
    tokens: { mint: string; label: string }[]; mint: string | null; sample?: boolean; idp?: string;
    onpick: (mint: string) => void; input?: HTMLInputElement | null;
  } = $props();

  let typed = $state('');
  let msg = $state<string | null>(null);
  const inList = $derived(!!mint && tokens.some((t) => t.mint === mint));
  function paste(e: SubmitEvent) {
    e.preventDefault();
    const t = typed.trim();
    if (!t) return;
    if (!looksLikeMint(t)) { msg = 'A token address is 32 to 44 letters and numbers. Check it was copied whole.'; return; }
    msg = null; typed = '';
    onpick(t);
  }
</script>

<div class="pick">
  {#if tokens.length}
    <label class="lab" for="{idp}-token">Your tokens</label>
    <div class="field sel">
      <select id="{idp}-token" value={inList ? mint : ''} onchange={(e) => { const v = (e.currentTarget as HTMLSelectElement).value; if (v) onpick(v); }}>
        {#if !inList}<option value="" disabled>{mint ? 'A pasted token' : 'Pick a token'}</option>{/if}
        {#each tokens as t (t.mint)}<option value={t.mint}>{t.label}</option>{/each}
      </select>
    </div>
  {/if}
  <form class="paste" onsubmit={paste}>
    <label class="sr" for="{idp}-paste">Or paste a token address</label>
    <div class="field"><input id="{idp}-paste" bind:this={input} placeholder={tokens.length ? 'Or paste a token address' : 'Paste a token address'} autocomplete="off" spellcheck="false" bind:value={typed} aria-describedby={msg ? `${idp}-paste-msg` : sample ? `${idp}-paste-note` : undefined} /></div>
    <button class="go" type="submit">Check</button>
  </form>
  {#if msg}<p class="field-msg is-danger" id="{idp}-paste-msg" role="alert">{msg}</p>
  {:else if sample}<p class="note" id="{idp}-paste-note">Sample data: Tare can check the tokens the sample wallet traded.</p>{/if}
</div>

<style>
  .pick { display: flex; flex-direction: column; gap: 8px; }
  .lab { font-size: var(--text-small); color: var(--fg-muted); }
  .sel { padding: 0 8px 0 4px; }
  .sel select { flex: 1; min-width: 0; height: 100%; border: 0; background: none; color: var(--fg); font: 500 var(--text-body)/1 var(--font-sans); cursor: pointer; }
  .sel select:focus-visible { outline: none; }
  .sel:focus-within { border-color: var(--fg-muted); box-shadow: 0 0 0 3px var(--tare-soft); }
  .paste { display: flex; gap: 8px; }
  .paste .field { flex: 1; min-width: 0; }
  .go { height: var(--control-md); padding: 0 14px; border-radius: var(--radius-control); border: 1px solid var(--border); background: var(--bg-card); color: var(--fg); font: 500 var(--text-small)/1 var(--font-sans); cursor: pointer; box-shadow: var(--shadow-card); }
  .go:hover { background: var(--bg-hover); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
  .field-msg, .note { margin: 0; }
  .note { font-size: var(--text-small); color: var(--fg-muted); }
</style>
