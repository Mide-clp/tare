<!--
  PracticeSwitch (HANDOFF section 4, Placing a trade and practice mode; the prototype's UI.practiceSwitch): one
  switch, the same on Plan a trade (in Place this trade) and at the head of Your limits.
  A row: "Practice mode" at the left; at the right a 36 by 20 switch (role switch, aria-checked) and a glyph and word,
  ✓ On or − Off (44 px target on the phone); the label carries its help mark. Under it one line saying what the setting does.
  - On (the default): turning it off asks once in a dialog, "Stay in practice mode" focused.
  - Off: turning it on is immediate.
  - A visitor sees it on and fixed, "On. Sign in to change it."; pressing it opens Sign in.
  It reads session.practice and calls setPractice (PUT /api/me/practice), then session.setMe with the answer. A failure
  is a toast in the API's own words and the switch stays where it was.

  Props
    onchange(on)    called after the change is saved (optional)
  <PracticeSwitch />
-->
<script lang="ts">
  import { ConfirmDialog } from '@platform/ui/components';
  import Icon from './Icon.svelte';
  import HelpMark from './HelpMark.svelte';
  import { session } from '../session.svelte';
  import { shell } from '../shell/shell.svelte';
  import { setPractice } from '../api';
  import { toast } from '../toast.svelte';

  let { onchange }: { onchange?: (on: boolean) => void } = $props();

  const id = $props.id();
  const visitor = $derived(!session.signedIn);
  const on = $derived(visitor ? true : session.practice);
  let asking = $state(false);
  let busy = $state(false);

  async function save(v: boolean, confirm: boolean) {
    session.setMe(await setPractice(v, confirm));
    onchange?.(v);
  }
  async function flip() {
    if (visitor) { shell.signIn = true; return; }
    if (busy) return;
    if (on) { asking = true; return; }
    busy = true;
    try { await save(true, false); } catch (e) { toast((e as Error).message); } finally { busy = false; }
  }
  async function leave() {
    try { await save(false, true); }
    catch (e) { toast((e as Error).message); throw { cancelled: true }; }
  }
</script>

<div class="pm" class:is-on={on}>
  <div class="pm-top">
    <span class="pm-l"><span id="{id}-l">Practice mode</span><HelpMark label="Practice mode" /></span>
    <button class="pm-sw" type="button" role="switch" aria-checked={on} aria-labelledby="{id}-l" aria-describedby="{id}-t"
      aria-disabled={visitor || busy ? 'true' : undefined} title={visitor ? 'Sign in to change this' : undefined} onclick={flip}>
      <span class="pm-track" aria-hidden="true"><span class="pm-knob"></span></span>
      <span class="pm-w"><Icon name={on ? 'check' : 'minus'} size={12} /><span>{on ? 'On' : 'Off'}</span></span>
    </button>
  </div>
  <p class="pm-t" id="{id}-t">
    {#if visitor}On. Sign in to change it.
    {:else if on}Tare builds and checks each order but does not open your wallet.
    {:else}Tare can open a checked order in your own wallet, where you approve it.{/if}
  </p>
</div>

<ConfirmDialog bind:open={asking} key="practice-off" kind="Practice mode" title="Leave practice mode?"
  body="Plan a trade will be able to open a checked order in your own wallet. You approve each trade there, one at a time. Tare never holds your key."
  backOut="Stay in practice mode" confirm="Leave practice mode" variant="primary" pendingLabel="Leaving practice mode" onconfirm={leave} />

<style>
  .pm { display: grid; gap: 4px; padding: 12px 0; }
  .pm-top { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
  .pm-l { font: 500 var(--text-body)/1.3 var(--font-sans); color: var(--fg); }
  .pm-sw { display: inline-flex; align-items: center; gap: 8px; min-height: 32px; padding: 0 4px; border: 0; background: none; color: var(--fg); cursor: pointer; border-radius: var(--radius-pill); }
  .pm-sw[aria-disabled="true"] { cursor: default; }
  .pm-track { position: relative; width: 36px; height: 20px; border-radius: 10px; background: var(--border-strong); transition: background var(--motion-fast) var(--ease-in-place); }
  .pm-knob { position: absolute; top: 2px; left: 2px; width: 16px; height: 16px; border-radius: 8px; background: var(--bg-card); box-shadow: var(--shadow-card); transition: transform var(--motion-fast) var(--ease-in-place); }
  .pm-sw[aria-checked="true"] .pm-track { background: var(--fg); }
  .pm-sw[aria-checked="true"] .pm-knob { transform: translateX(16px); }
  .pm-sw[aria-disabled="true"] .pm-track { opacity: .7; }
  .pm-w { display: inline-flex; align-items: center; gap: 4px; min-width: 34px; font: 500 var(--text-small)/1 var(--font-sans); }
  .pm-t { margin: 0; font-size: var(--text-small); line-height: var(--text-small-lh); color: var(--fg-muted); }
  @media (prefers-reduced-motion: reduce) { .pm-track, .pm-knob { transition: none; } }
  @media (width < 1024px) { .pm-sw { min-height: 44px; } }
</style>
