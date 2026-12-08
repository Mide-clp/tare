<!--
  The controls of Plan a trade: the token (a token of the wallet in view, or a pasted token address),
  the size in SOL, and buy or sell. They are in the detail panel on desk, and above the chart on the phone.
  All changes go through the callbacks. Nothing is sent from here.
-->
<script lang="ts">
  import { looksLikeMint, sizeWords, MAX_SIZE, type Side, type TokenOption } from './model';

  let { tokens, mint, name = '', size, side, idp = 'pl', ontoken, onsize, onside, onbad }: {
    /** name: the symbol of the picked token when it is not a token of the wallet */
    tokens: TokenOption[]; mint: string | null; name?: string; size: number; side: Side; idp?: string;
    ontoken: (mint: string) => void; onsize: (v: number) => void; onside: (s: Side) => void;
    /** called while the size field has no usable size, so the page can say so */
    onbad?: (bad: boolean) => void;
  } = $props();

  let typed = $state('');
  let pasteMsg = $state<string | null>(null);
  let sizeText = $state('');
  $effect(() => { sizeText = sizeWords(size).replace(/,/g, ''); });
  let sizeMsg = $state<string | null>(null);

  const SIZE_HELP = 'Enter a size in SOL, such as 0.5.';
  const sizeOf = (t: string) => { const v = Number(t.replace(/,/g, '').trim()); return t.trim() && v > 0 && v <= MAX_SIZE ? v : null; };
  /** While typing, say at once when the text is not a usable size. Thus the field and the plan never silently disagree. */
  function liveSize() { sizeMsg = sizeOf(sizeText) == null ? SIZE_HELP : null; onbad?.(sizeMsg != null); }
  function commitSize() {
    const v = sizeOf(sizeText);
    if (v == null) { sizeMsg = SIZE_HELP; onbad?.(true); return; }
    onbad?.(false);
    sizeMsg = null;
    if (Math.abs(v - size) > 1e-12) onsize(v);
  }
  function paste(e: SubmitEvent) {
    e.preventDefault();
    const t = typed.trim();
    if (!t) return;
    if (!looksLikeMint(t)) { pasteMsg = 'That is not a token address. A token address has 32 to 44 letters and digits.'; return; }
    pasteMsg = null; typed = '';
    ontoken(t);
  }
  const inList = $derived(!!mint && tokens.some((t) => t.mint === mint));
</script>

<div class="ctl">
  {#if tokens.length || mint}
  <label class="lab" for="{idp}-token">Token</label>
  <div class="field sel">
    <select id="{idp}-token" value={inList ? mint : ''} onchange={(e) => { const v = (e.currentTarget as HTMLSelectElement).value; if (v) ontoken(v); }}>
      {#if !inList}<option value="" disabled>{mint ? (name || 'A pasted token') : 'Pick a token'}</option>{/if}
      {#each tokens as t (t.mint)}<option value={t.mint}>{t.label}</option>{/each}
    </select>
  </div>
  {:else}<label class="lab" for="{idp}-paste">Token</label>{/if}
  <form class="paste" onsubmit={paste}>
    {#if tokens.length || mint}<label class="sr" for="{idp}-paste">Or paste a token address</label>{/if}
    <div class="field"><input id="{idp}-paste" placeholder={tokens.length || mint ? 'Or paste a token address' : 'Paste a token address'} autocomplete="off" spellcheck="false" bind:value={typed} aria-describedby={pasteMsg ? `${idp}-paste-msg` : undefined} /></div>
    <button class="go" type="submit">Plan</button>
  </form>
  {#if pasteMsg}<p class="field-msg is-danger" id="{idp}-paste-msg" role="alert">{pasteMsg}</p>{/if}

  <div class="row">
    <label class="field size" for="{idp}-size">
      <span class="u">Size</span>
      <input id="{idp}-size" inputmode="decimal" bind:value={sizeText} oninput={liveSize} onchange={commitSize} aria-invalid={sizeMsg ? true : undefined} onkeydown={(e) => { if (e.key === 'Enter') commitSize(); }} aria-describedby={sizeMsg ? `${idp}-size-msg` : undefined} />
      <span class="u">SOL</span>
    </label>
    <div class="seg" role="group" aria-label="Buy or sell">
      <button type="button" aria-pressed={side === 'buy'} onclick={() => onside('buy')}>Buy</button>
      <button type="button" aria-pressed={side === 'sell'} onclick={() => onside('sell')}>Sell</button>
    </div>
  </div>
  {#if sizeMsg}<p class="field-msg is-danger" id="{idp}-size-msg" role="alert">{sizeMsg}</p>{/if}
</div>

<style>
  .ctl { display: flex; flex-direction: column; gap: 8px; }
  .lab { font-size: var(--text-small); color: var(--fg-muted); }
  .sel { padding: 0 8px 0 4px; }
  .sel select { flex: 1; min-width: 0; height: 100%; border: 0; background: none; color: var(--fg); font: 500 var(--text-body)/1 var(--font-sans); cursor: pointer; }
  .sel select:focus-visible { outline: none; }
  .sel:focus-within { border-color: var(--fg-muted); box-shadow: 0 0 0 3px var(--tare-soft); }
  .paste { display: flex; gap: 8px; }
  .paste .field { flex: 1; min-width: 0; }
  .go { height: var(--control-md); padding: 0 14px; border-radius: var(--radius-control); border: 1px solid var(--border); background: var(--bg-card); color: var(--fg); font: 500 var(--text-small)/1 var(--font-sans); cursor: pointer; box-shadow: var(--shadow-card); }
  .go:hover { background: var(--bg-hover); }
  .row { display: flex; gap: 8px; margin-top: 4px; }
  .size { flex: 1; min-width: 0; }
  .size input { text-align: right; font-variant-numeric: tabular-nums; }
  .u { font-size: var(--text-small); color: var(--fg-muted); }
  .field-msg { margin: 0; }
</style>
