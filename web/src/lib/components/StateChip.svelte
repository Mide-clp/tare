<!--
  StateChip (HANDOFF section 4): a 22 px pill with a 12 px glyph and a sentence-case word on a soft ground, so a
  state is never colour alone. The platform Chip (radius.chip, control.xs, the state grounds from tokens) with Tare's
  glyph in front. Tones: ok, warning, danger, muted. The glyph defaults per tone; pass icon to name it.
  <StateChip tone="warning">Rough</StateChip>
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { Chip } from '@platform/ui/components';
  import Icon, { type IconName } from './Icon.svelte';

  type Tone = 'ok' | 'warning' | 'danger' | 'muted';
  let { tone = 'ok', icon, children }: { tone?: Tone; icon?: IconName; children: Snippet } = $props();
  const glyph = $derived<IconName>(icon ?? (tone === 'ok' ? 'check' : tone === 'warning' ? 'triangle-alert' : tone === 'danger' ? 'octagon-x' : 'minus'));
  const chipTone = $derived(tone === 'ok' ? 'ok' : tone === 'warning' ? 'warn' : tone === 'danger' ? 'danger' : 'neutral');
</script>

<span class="state" data-tone={tone}><Chip tone={chipTone}><Icon name={glyph} size={12} />{@render children()}</Chip></span>

<style>
  .state { display: inline-flex; vertical-align: middle; }
  .state :global([data-component="Chip"]) { gap: 4px; padding: 0 8px 0 6px; font-weight: 500; font-variant-numeric: tabular-nums; }
  .state[data-tone="muted"] :global([data-component="Chip"]) { background: var(--bg-sunk); color: var(--fg-muted); }
</style>
