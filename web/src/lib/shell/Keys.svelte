<!--
  The keys sheet (?): the platform ShortcutSheet with every key the shell answers, then the open screen's own keys
  (added with addKeys from lib/keys.svelte.ts while the screen is open, so the sheet and the handlers stay in step).
-->
<script lang="ts">
  import { ShortcutSheet, type ShortcutRow } from '@platform/ui/shell';
  import { shell } from './shell.svelte';
  import { navPages } from '../pages';
  import { screenKeys } from '../keys.svelte';

  const base: ShortcutRow[] = [
    { group: 'Everywhere', label: 'Find a page or a wallet', keys: ['/', 'mod+k'] },
    { group: 'Everywhere', label: 'Light or dark', keys: ['t'] },
    { group: 'Everywhere', label: 'This sheet', keys: ['?'] },
    { group: 'Everywhere', label: 'Close, or step back', keys: ['esc'] },
    ...navPages().filter((p) => p.keys && p.place !== 'admin').map((p) => ({ group: 'Go to', label: p.name, keys: [`g ${p.keys}`] })),
  ];
  // The screen's own keys come first: they are what the person is looking at.
  const rows = $derived([...screenKeys.rows, ...base]);
</script>

<ShortcutSheet bind:open={shell.keys} {rows} />
