<!--
  StateChip: a 22 px pill with a 12 px glyph and a sentence-case word on a soft ground.
  Thus a state is never shown by colour alone.
  It is the platform Chip (radius.chip, control.xs, the state grounds from tokens) with a Tare glyph in front.
  Tones: ok, warning, danger, muted. Each tone has a default glyph. Pass icon to name another.
  Help: the chip reads its own word. If lib/copy/help.ts has a sentence for it (kind badge, on the page in view:
  Very sure, Rough, Answering...), the word opens it on hover and focus.
  The chip keeps its shape, colour and glyph, and each page explains its status words.
  Pass help to name another key, or help={null} for none.
  In Table cells the word stays plain, because a row is one tab stop and the column head explains it.
  In a button or a link it also stays plain, because a control in a control breaks the keyboard.
  <StateChip tone="warning">Rough</StateChip>
-->
<script lang="ts">
  import { liftTips } from './tipLayer';
  liftTips();
  import { getContext, type Snippet } from 'svelte';
  import { Chip } from '@platform/ui/components';
  import Icon, { type IconName } from './Icon.svelte';
  import { InfoTip } from '@platform/ui/components';
  import { helpKey, type HelpKey } from '../copy/help';
  import { router } from '../router.svelte';

  type Tone = 'ok' | 'warning' | 'danger' | 'muted';
  let { tone = 'ok', icon, help, children }: { tone?: Tone; icon?: IconName; help?: HelpKey | null; children: Snippet } = $props();
  const glyph = $derived<IconName>(icon ?? (tone === 'ok' ? 'check' : tone === 'warning' ? 'triangle-alert' : tone === 'danger' ? 'octagon-x' : 'minus'));
  const chipTone = $derived(tone === 'ok' ? 'ok' : tone === 'warning' ? 'warn' : tone === 'danger' ? 'danger' : 'neutral');

  const inTable = getContext<boolean>('tare-in-table') ?? false;
  // The word of the chip, read from what it prints. The page owns the words; the chip only looks them up.
  let el = $state<HTMLElement | null>(null);
  let word = $state('');
  let inControl = $state(false);
  $effect(() => {
    if (!el || inTable || help === null) return;
    // In a button or a link the chip stays plain, because a control in a control breaks the keyboard.
    if (el.parentElement?.closest('button, a, [role="tab"], [role="button"]')) { inControl = true; return; }
    // Use only the visible words. The tip sentence (kept for screen readers) is not the word of the chip.
    const read = () => {
      let t = '';
      const walk = document.createTreeWalker(el!, NodeFilter.SHOW_TEXT);
      for (let n = walk.nextNode(); n; n = walk.nextNode()) if (!n.parentElement?.closest('.sr-only, [data-infotip-bubble]')) t += n.textContent;
      const w = t.replace(/\s+/g, ' ').trim();
      if (w !== word) word = w;
    };
    read();
    const mo = new MutationObserver(read);
    mo.observe(el, { childList: true, characterData: true, subtree: true });
    return () => mo.disconnect();
  });
  const key = $derived(inTable || inControl || help === null || !el ? undefined : (help ?? helpKey(word, router.route.id, 'badge')));
</script>

<span class="state" data-tone={tone} bind:this={el}><Chip tone={chipTone}><Icon name={glyph} size={12} />{#if key}<InfoTip helpKey={key} label={word}>{@render children()}</InfoTip>{:else}{@render children()}{/if}</Chip></span>

<style>
  .state { display: inline-flex; vertical-align: middle; }
  .state :global([data-component="Chip"]) { gap: 4px; padding: 0 8px 0 6px; font-weight: 500; font-variant-numeric: tabular-nums; }
  .state[data-tone="muted"] :global([data-component="Chip"]) { background: var(--bg-sunk); color: var(--fg-muted); }
  /* a plain face with no dotted word. It still shows its help on hover and focus. */
  .state :global(.infotip .word) { text-decoration: none; cursor: help; }
</style>
