<!--
  StateChip (HANDOFF section 4): a 22 px pill with a 12 px glyph and a sentence-case word on a soft ground, so a
  state is never colour alone. The platform Chip (radius.chip, control.xs, the state grounds from tokens) with Tare's
  glyph in front. Tones: ok, warning, danger, muted. The glyph defaults per tone; pass icon to name it.
  Help (HANDOFF section 4): the chip reads its own word and, when lib/copy/help.ts has a sentence for it (kind badge,
  on the page in view: Very sure, Rough, Sample data, Answering...), the word opens it on hover and focus (a plain face, no dotted underline: HANDOFF 5 Dec), so
  the chip keeps its shape, colour and glyph and every page gets the meaning of its status words. Pass help to name
  another key, or help={null} for none. Inside a Table's cells the word stays plain (a row is one tab stop and the
  column head explains it), and so it does inside a button or a link (a control in a control).
  <StateChip tone="warning">Rough</StateChip>
-->
<script lang="ts">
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
  // The chip's own word, read from what it prints (the words are the page's; the chip only looks them up).
  let el = $state<HTMLElement | null>(null);
  let word = $state('');
  let inControl = $state(false);
  $effect(() => {
    if (!el || inTable || help === null) return;
    // Inside a button or a link the chip stays plain: a control inside a control breaks the keyboard.
    if (el.parentElement?.closest('button, a, [role="tab"], [role="button"]')) { inControl = true; return; }
    // Only the words on show: the tip's own sentence (kept for screen readers) is not the chip's word.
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
  /* a plain face: no dotted word; it still explains itself on hover and focus (HANDOFF 5 Dec, design review 9) */
  .state :global(.infotip .word) { text-decoration: none; cursor: help; }
</style>
