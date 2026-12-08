/**
 * The items that the command bar (/ or the sidebar search) finds in addition to pages.
 * A screen adds its own items (its tokens, its trades) while it is open, and removes them when it closes.
 *
 *   $effect(() => addCommands('Tokens', tokens.map((t) => ({ value: 'token:' + t.mint, trail: ['Tokens', t.symbol],
 *     keywords: [t.name], run: () => router.go('#/token/' + encodeURIComponent(t.symbol)) }))));
 *
 * addCommands returns the function that removes them. Return it from an $effect, and cleanup is automatic.
 */
import { untrack } from 'svelte';
import type { CommandItem } from '@platform/ui/shell';

export type CommandSet = { id: string; heading: string; items: CommandItem[]; typedOnly?: boolean };

class Commands {
  sets = $state<CommandSet[]>([]);
}
export const commands = new Commands();

let n = 0;
export function addCommands(heading: string, items: CommandItem[], typedOnly = true): () => void {
  const id = `screen-${++n}`;
  // untracked: this runs in an $effect. If it read the sets it writes, that effect would run again forever.
  untrack(() => { commands.sets = [...commands.sets, { id, heading, items, typedOnly }]; });
  return () => untrack(() => { commands.sets = commands.sets.filter((s) => s.id !== id); });
}
