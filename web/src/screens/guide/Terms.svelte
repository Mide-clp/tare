<!--
  All terms: the Guide's glossary in a dialog, four groups (WORDS in model.ts). Opened from the one line under the
  drawing. Escape or Close shuts it, and focus returns to the All terms link (Bits Dialog). Holds the page's keys while
  open (ui.block). Props: open (bindable).
-->
<script lang="ts">
  import { Dialog } from 'bits-ui';
  import { Button } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import { WORDS } from './model';

  let { open = $bindable(false) }: { open?: boolean } = $props();
  $effect(() => { if (open) return ui.block(); });
  const slug = (w: string) => 'term-' + w.toLowerCase().replace(/[^a-z0-9]+/g, '-');
</script>

<Dialog.Root bind:open>
  <Dialog.Portal>
    <Dialog.Overlay class="tare-scrim" />
    <Dialog.Content class="tare-dialog gd-terms-d" tabindex={-1}
      onOpenAutoFocus={(e) => { e.preventDefault(); const el = document.querySelector<HTMLElement>('.gd-terms-d'); el?.focus({ preventScroll: true }); if (el) el.scrollTop = 0; }}>
      <Dialog.Title class="d-title">Words in Tare</Dialog.Title>
      <Dialog.Description class="sr">What each word means, in four groups.</Dialog.Description>
      {#each Object.entries(WORDS) as [group, list] (group)}
        <h3>{group}</h3>
        <dl class="gd-gl">
          {#each list as [w, d] (w)}<div id={slug(w)}><dt>{w}</dt><dd>{d}</dd></div>{/each}
        </dl>
      {/each}
      <div class="d-buttons"><Button variant="neutral" onclick={() => (open = false)}>Close</Button></div>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>
