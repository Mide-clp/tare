<!--
  Hero: the brand, the promise line (36/44), the address field (48 px, r16) with its one
  large primary button, and one line under it: the field's check as you type, the API's own words when it refused,
  or a reassurance. When a new wallet cannot be checked (paused, or today's wallets used up) the field is off, the
  line says why, and the button offers what can be done instead. While a wallet is being read (`reading`, its address) the
  field shows that address, locked, and the line says so.

  Props
    value (bindable)   the field
    mode               'open' | 'closed' (can_add_wallet false or paused) | 'capped' (an allowance is used up)
    reading            the address being read, or null
    words              the line for closed and capped
    reassure           the line while the field is empty
    error              the API's words after a refused POST /api/wallets
    limit              the refusal is the day's limit, not a fault: amber with a clock, and the field stays as it is
    busy               the POST is on its way
    action             { label, run } for closed and capped
    onsubmit(address)  Check this wallet, with a valid address
-->
<script lang="ts">
  import { Button } from '@platform/ui/components';
  import Icon from '../../lib/components/Icon.svelte';
  import { checkAddress } from './reports';

  let { value = $bindable(''), mode = 'open', reading = null, words = '', reassure = '', error = $bindable(null), errorLink = null, limit = false, busy = false, action, onsubmit, field = $bindable(null) }: {
    value?: string; mode?: 'open' | 'closed' | 'capped'; reading?: string | null; words?: string; reassure?: string; error?: string | null; errorLink?: { href?: string; label: string; onclick?: () => void } | null; limit?: boolean; busy?: boolean;
    action?: { label: string; run: () => void }; onsubmit: (address: string) => void; field?: HTMLInputElement | null;
  } = $props();

  const check = $derived(checkAddress(value));
  /** The check message shows once the user has typed something; a bad paste shows at once. */
  let shown = $state(false);
  const locked = $derived(!!reading && mode === 'open');
  const bad = $derived(mode === 'open' && !locked && ((shown && check.ok === false) || (!!error && !limit && !errorLink)));

  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (locked) return;
    if (mode !== 'open') { action?.run(); return; }
    shown = true;
    if (!value.trim()) { error = 'Paste a Solana wallet address first.'; field?.focus(); return; }
    if (check.ok) onsubmit(value.trim());
    else field?.focus();
  }
</script>

<section class="hero" aria-labelledby="hero-t">
  <p class="hero-k"><span class="brand-mark"><Icon name="scale" size={16} /></span>Tare</p>
  <h1 class="hero-t" id="hero-t">See where your Solana trading makes and loses money, and what it really costs.</h1>
  <form class="hero-form" onsubmit={submit} novalidate>
    {#if locked}
      <label class="field field-lg is-off is-reading">
        <Icon name="lock" size={18} />
        <span class="sr">Reading</span>
        <input type="text" id="start-in" class="mono" value={reading} readonly aria-readonly="true" aria-describedby="start-msg" />
      </label>
    {:else}
    <label class="field field-lg" class:is-bad={bad} class:is-off={mode !== 'open'}>
      <Icon name={mode === 'open' ? 'wallet' : 'lock'} size={18} />
      <span class="sr">Solana wallet address</span>
      <input bind:this={field} type="text" id="start-in" bind:value placeholder="Paste a Solana wallet address" autocomplete="off" spellcheck="false"
        autocapitalize="off" disabled={mode !== 'open'} aria-invalid={bad} aria-describedby="start-msg"
        oninput={() => { if (value.trim().length >= 32 || /[^1-9A-HJ-NP-Za-km-z\s]/.test(value)) shown = true; error = null; }}
        onblur={() => { if (value.trim()) shown = true; }} />
    </label>
    {/if}
    {#if locked}
      <!-- the report below has the next step -->
    {:else if mode === 'open'}
      <Button variant="primary" size="lg" type="submit" pending={busy} pendingLabel="Checking">Check this wallet</Button>
    {:else if action}
      <Button variant="primary" size="lg" type="submit">{action.label}</Button>
    {/if}
  </form>
  <p class="field-msg" id="start-msg" role="status" class:is-danger={bad} class:is-limit={!bad && (limit || (!!errorLink && !errorLink.onclick)) && !!error && mode === 'open' && !locked} class:is-ok={mode === 'open' && !error && shown && check.ok === true}>
    {#if locked}<!-- the card below says what is being read -->
    {:else if mode !== 'open'}{words}
    {:else if error && limit && !(shown && check.ok === false)}<Icon name="clock" size={12} />{error}
    {:else if error && errorLink}<Icon name="info" size={12} />{error}{#if !errorLink.onclick}{' '}<a class="lnk" href={errorLink.href}>{errorLink.label}</a>{/if}
    {:else if error}<Icon name="triangle-alert" size={12} />{error}
    {:else if shown && check.ok === false}<Icon name="triangle-alert" size={12} />{check.words}
    {:else if shown && check.ok}<Icon name="check" size={12} />{check.words}
    {:else}{reassure}{/if}
  </p>
  {#if error && errorLink?.onclick && mode === 'open' && !locked}<p class="more"><Button variant="neutral" glyph="circle-user" onclick={errorLink.onclick}>{errorLink.label}</Button></p>{/if}
</section>

<style>
  .hero { padding: 8px 0; }
  .hero-k { display: inline-flex; align-items: center; gap: 10px; font: 600 17px/1 var(--font-sans); letter-spacing: -0.01em; margin: 0 0 20px; }
  .brand-mark { width: 28px; height: 28px; border-radius: var(--radius-sm); background: var(--primary); color: var(--on-primary); display: inline-flex; align-items: center; justify-content: center; }
  .hero-t { margin: 0; font: 600 36px/44px var(--font-sans); letter-spacing: -0.02em; text-wrap: balance; max-width: 22em; }
  .hero-form { display: flex; gap: 10px; margin-top: 24px; }
  .hero-form .field { flex: 1 1 auto; min-width: 0; }
  .field.is-bad { border-color: var(--danger); }
  .field.is-bad:focus-within { box-shadow: 0 0 0 3px var(--danger-soft); }
  .field.is-off { background: var(--bg-sunk); box-shadow: none; }
  .field.is-off input { cursor: not-allowed; }
  .field.is-reading input { cursor: default; color: var(--fg); text-overflow: ellipsis; font-family: var(--font-mono); font-size: var(--text-small); }
  .hero-form :global(.btn-wrap), .hero-form :global(.btn) { flex: none; }
  .hero .field-msg.is-limit { color: var(--warning); }
  .hero .field-msg { display: flex; gap: 6px; align-items: center; margin: 10px 0 0; min-height: 18px; }
  @media (width < 1024px) {
    .hero { padding: 0; }
    .hero-k { display: none; }
    .hero-t { font-size: 26px; line-height: 34px; }
    .hero-form { flex-direction: column; }
    .hero-form .field { flex: none; }
    .hero-form :global(.btn-wrap), .hero-form :global(.btn) { width: 100%; }
    .hero .field-msg { align-items: flex-start; }
    .hero .field-msg :global(.ic) { margin-top: 3px; }
  }
  .more { margin: 8px 0 0; }
</style>
