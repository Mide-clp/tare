<!--
  TokenLogo: the logo of a token (the GeckoTerminal token image), round, at `size` px.
  With no image, or an image that fails to load, it shows the first letter on a neutral disc, never in its own colour.
  It is decorative, because the symbol is always written beside it.
  Props: src (image URL or null), sym (the symbol, for the letter), size (default 24).
-->
<script lang="ts">
  let { src = null, sym = '', size = 24 }: { src?: string | null; sym?: string; size?: number } = $props();
  let broken = $state(false);
  $effect(() => { void src; broken = false; });
  const letter = $derived((sym.trim()[0] ?? '?').toUpperCase());
</script>

{#if src && !broken}
  <img class="tl" {src} alt="" width={size} height={size} loading="lazy" referrerpolicy="no-referrer" onerror={() => (broken = true)} style:width="{size}px" style:height="{size}px" />
{:else}
  <span class="tl tl-l" aria-hidden="true" style:width="{size}px" style:height="{size}px" style:font-size="{Math.round(size * 0.45)}px">{letter}</span>
{/if}

<style>
  .tl { display: inline-block; flex: none; border-radius: 50%; object-fit: cover; background: var(--bg-sunk); vertical-align: middle; }
  .tl-l { display: inline-flex; align-items: center; justify-content: center; color: var(--fg-muted); font-weight: 600; box-shadow: inset 0 0 0 1px var(--border-subtle); }
</style>
