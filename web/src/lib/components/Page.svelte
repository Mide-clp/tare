<!--
  Page: the order of every screen. First the verdict (lede), then the top card (one figure, the split, one action).
  Then, on desk, the stage and the table on the left, with the detail panel at the right.
  On the phone, one column, with the panel as a bottom sheet. Max 1200 px wide, gutter 32 (16 on the phone),
  20 px between cards.
  <Page>
    {#snippet lede()}<Lede ...>...</Lede>{/snippet}
    {#snippet top()}<CostCard ... />{/snippet}
    <Stage ...>...</Stage>
    <Table ... />
    {#snippet aside()}<DetailPanel kind="This trade" bind:open>...</DetailPanel>{/snippet}
  </Page>
  All snippets are optional. A page with no aside gets one full-width column.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  let { lede, top, aside, children, wide = false }: { lede?: Snippet; top?: Snippet; aside?: Snippet; children?: Snippet; wide?: boolean } = $props();
</script>

<div class="page" class:wide>
  {#if lede}{@render lede()}{/if}
  {#if top}<div class="page-top">{@render top()}</div>{/if}
  {#if children || aside}
    <div class="page-main" class:no-aside={!aside}>
      <div class="page-left">{#if children}{@render children()}{/if}</div>
      {#if aside}{@render aside()}{/if}
    </div>
  {/if}
</div>

<style>
  .page.wide { max-width: none; }
</style>
