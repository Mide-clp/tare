<!--
  The keys sheet (?): the platform ShortcutSheet with all keys of the shell, then the keys of the open screen.
  The screen adds them with addKeys from lib/keys.svelte.ts while it is open, so the sheet and the handlers agree.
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
    ...navPages().filter((p) => p.keys).map((p) => ({ group: 'Go to', label: p.name, keys: [`g ${p.keys}`] })),
  ];
  // The keys of the screen come first, because the person looks at that screen.
  const rows = $derived([...screenKeys.rows, ...base]);
</script>

<ShortcutSheet bind:open={shell.keys} {rows} />
