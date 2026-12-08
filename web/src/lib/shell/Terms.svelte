<!--
  All terms: the glossary (lib/copy/glossary.ts) in a dialog, in four groups, with the Guide design.
  There is one for the whole app, and any page can open it. shell.terms = '' opens it at the top.
  shell.terms = '<word or its key>' opens it scrolled to that word, highlighted and focused.
  #/guide?term=<word> does the same. The glossary link of each help tip points there.
  Escape or Close shuts it, and focus goes back to the previous element.
  While open, it blocks the keys of the page (ui.block).
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { Dialog } from 'bits-ui';
  import { Button } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import { shell } from './shell.svelte';
  import { GROUPS, termAnchor, termOf, termsIn } from '../copy/glossary';

  const open = $derived(shell.terms != null);
  const at = $derived(termOf(shell.terms)?.key ?? null);
  let back: HTMLElement | null = null;
  let box = $state<HTMLElement | null>(null);

  // On close, give focus back to the element that had it on open.
  $effect.pre(() => { if (open) { back = shell.termsBack ?? (document.activeElement as HTMLElement | null); shell.termsBack = null; return ui.block(); } });
  // A new word asked for while the dialog is open also scrolls to that word.
  $effect(() => { const k = at; if (open && box) void show(k); });

  async function show(k: string | null) {
    await tick();
    if (!box) return;
    const row = k ? box.querySelector<HTMLElement>('#' + termAnchor(k)) : null;
    if (row) { row.focus({ preventScroll: true }); row.scrollIntoView({ block: 'center' }); }
    else { box.focus({ preventScroll: true }); box.scrollTop = 0; }
  }
</script>

<Dialog.Root {open} onOpenChange={(o) => { if (!o) shell.terms = null; }}>
  <Dialog.Portal>
    <Dialog.Overlay class="tare-scrim" />
    <Dialog.Content class="tare-dialog terms-d" tabindex={-1} bind:ref={box}
      onOpenAutoFocus={(e) => { e.preventDefault(); void show(at); }}
      onCloseAutoFocus={(e) => { if (back?.isConnected) { e.preventDefault(); back.focus(); } back = null; }}>
      <Dialog.Title class="d-title">Words in Tare</Dialog.Title>
      <Dialog.Description class="sr">What each word means, in four groups.</Dialog.Description>
      {#each GROUPS as group (group)}
        <h3>{group}</h3>
        <dl class="terms-gl">
          {#each termsIn(group) as t (t.key)}
            <!-- svelte-ignore a11y_no_noninteractive_tabindex (only -1: the word asked for takes focus so it is read) -->
            <div id={termAnchor(t.key)} class:on={t.key === at} tabindex={t.key === at ? -1 : undefined} aria-current={t.key === at ? 'true' : undefined}><dt>{t.word}</dt><dd>{t.meaning}</dd></div>
          {/each}
        </dl>
      {/each}
      <div class="d-buttons"><Button variant="neutral" onclick={() => (shell.terms = null)}>Close</Button></div>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<style>
  :global(.terms-d) { width: min(640px, calc(100vw - 32px)) !important; }
  :global(.terms-d h3) { margin: 16px 0 6px; font: 600 var(--text-small)/18px var(--font-sans); color: var(--fg-muted); }
  .terms-gl { margin: 0; }
  .terms-gl div { display: grid; grid-template-columns: 150px 1fr; gap: 12px; padding: 6px 0; border-top: 1px solid var(--border-subtle); font-size: var(--text-small); line-height: 18px; scroll-margin: 24px; }
  .terms-gl dt { font-weight: 600; }
  .terms-gl dd { margin: 0; color: var(--fg-muted); }
  /* The word asked for: a soft berry ground a little wider than the text, so the rules do not move. */
  .terms-gl div.on { margin: 0 -8px; padding: 6px 8px; border-radius: var(--radius-sm); background: var(--tare-soft); border-top-color: transparent; }
  .terms-gl div.on + div { border-top-color: transparent; }
  .terms-gl div.on dd { color: var(--fg); }
  .terms-gl div:focus-visible { outline: 2px solid var(--ring); outline-offset: 0; }
  .terms-gl div:focus:not(:focus-visible) { outline: none; }
  @media (max-width: 1360px) { .terms-gl div { grid-template-columns: 1fr; gap: 2px; } }
</style>
