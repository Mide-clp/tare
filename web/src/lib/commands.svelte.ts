/**
 * What the command bar (/ or the sidebar's search) can find beyond the pages: a screen adds its own items while it
 * is open (its tokens, its trades) and removes them when it closes.
 *
 *   $effect(() => addCommands('Tokens', tokens.map((t) => ({ value: 'token:' + t.mint, trail: ['Tokens', t.symbol],
 *     keywords: [t.name], run: () => router.go('#/token/' + encodeURIComponent(t.symbol)) }))));
 *
 * addCommands returns the function that removes them, so returning it from an $effect cleans up on its own.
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
  // untracked: called from an $effect, reading the sets it writes would rerun that effect for ever
  untrack(() => { commands.sets = [...commands.sets, { id, heading, items, typedOnly }]; });
  return () => untrack(() => { commands.sets = commands.sets.filter((s) => s.id !== id); });
}
