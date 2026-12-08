/**
 * The keys sheet (?) lists the keys of the shell. While a screen is open, it also lists the keys of that screen.
 * A screen adds its rows when it adds the handler, and they go with it:
 *
 *   $effect(() => addKeys('What it cost', [{ label: 'Next trade', keys: ['j', '↓'] }, { label: 'Zoom in', keys: ['+'] }]));
 *
 * addKeys returns the function that removes them. Return it from an $effect, and cleanup is automatic.
 * The write is untracked, so it is safe in an $effect (as addCommands).
 * keys: up to two ways to press the same action. Each is "j", "esc", "enter", "mod+k" or a chord "g c".
 * Write arrows as "←", "→", "↑", "↓".
 */
import { untrack } from 'svelte';
import type { ShortcutRow } from '@platform/ui/shell';

export type KeyRow = { label: string; keys: string[] };
type KeySet = { id: string; group: string; rows: KeyRow[] };

class Keys {
  sets = $state<KeySet[]>([]);
  /** All screen rows, in the order the screens added them. */
  readonly rows = $derived<ShortcutRow[]>(this.sets.flatMap((s) => s.rows.map((r) => ({ group: s.group, label: r.label, keys: r.keys }))));
}
export const screenKeys = new Keys();

let n = 0;
export function addKeys(group: string, rows: KeyRow[]): () => void {
  const id = `keys-${++n}`;
  untrack(() => { screenKeys.sets = [...screenKeys.sets, { id, group, rows }]; });
  return () => untrack(() => { screenKeys.sets = screenKeys.sets.filter((s) => s.id !== id); });
}
