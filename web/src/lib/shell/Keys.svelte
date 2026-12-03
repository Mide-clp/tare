<!--
  The keys sheet (?): the platform ShortcutSheet with every key the shell answers. Screens list their own keys by
  adding rows here when they add a handler (keep the sheet and the handlers in step).
-->
<script lang="ts">
  import { ShortcutSheet, type ShortcutRow } from '@platform/ui/shell';
  import { shell } from './shell.svelte';
  import { PAGES } from '../pages';

  const rows: ShortcutRow[] = [
    { group: 'Everywhere', label: 'Find a page or a wallet', keys: ['/', 'mod+k'] },
    { group: 'Everywhere', label: 'Light or dark', keys: ['t'] },
    { group: 'Everywhere', label: 'This sheet', keys: ['?'] },
    { group: 'Everywhere', label: 'Close, or step back', keys: ['esc'] },
    ...PAGES.filter((p) => p.keys && p.place !== 'admin').map((p) => ({ group: 'Go to', label: p.name, keys: [`g ${p.keys}`] })),
  ];
</script>

<ShortcutSheet bind:open={shell.keys} {rows} />
