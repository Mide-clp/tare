<!--
  Unexpected moves' detail panel (moves.js slipFor). Nothing picked: what to look at (each move a link, with its
  state), the one tip when something needs a look, and "What Tare looks for" with the count of each kind. A move
  picked: its name and state, what happened, why it matters, "I know this one" (or "Move back to look at"), and its
  details. On the sample wallet and on a report the reader does not follow, the button is off and the reason shows.
-->
<script lang="ts">
  import { Button } from '@platform/ui/components';
  import Disclosure from '../../lib/components/Disclosure.svelte';
  import Tip from '../../lib/components/Tip.svelte';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';
  import { num, short } from '../../lib/format';
  import { KIND, KINDS, stateOf, whyOf, type Move, type Moves } from './data';

  let { view, data, sel = null, error = null, when, you, busy = false, onpick, ontoggle, onretry }: {
    view: 'ready' | 'loading' | 'error'; data: Moves | null; sel?: Move | null; error?: string | null; when: string; you: boolean; busy?: boolean;
    onpick: (sig: string) => void; ontoggle: (m: Move) => void; onretry: () => void;
  } = $props();

  const look = $derived((data?.moves ?? []).filter((m) => !m.known));
  const SHOW = 8;
</script>

{#if view === 'error'}
  <h2 class="slip-t">Moves</h2>
  <p class="slip-s">{error}</p>
  <div class="acts"><Button variant="neutral" glyph="rotate-cw" onclick={onretry}>Try again</Button></div>
{:else if view === 'loading' || !data}
  <h2 class="slip-t">Nothing picked yet</h2>
  <p class="note">Flagged moves show here once this wallet’s transactions are read.</p>
{:else if !sel}
  <h2 class="slip-t">{data.moves.length ? 'What to look at' : 'Nothing flagged'}{#if data.moves.length}<HelpMark label="What to look at" kind="heading" />{/if}</h2>
  {#if !data.moves.length}<p class="slip-s">Nothing in this wallet needs a look {when}.</p>{/if}
  {#if look.length}
    <ul class="look blk">
      {#each look.slice(0, SHOW) as m (m.signature)}
        {@const st = stateOf(m)}
        <li><a class="lnk" href="#/moves" onclick={(e) => { e.preventDefault(); onpick(m.signature); }}>{m.title}</a><StateChip tone={st.tone} icon={st.icon}>{st.word}</StateChip></li>
      {/each}
    </ul>
    {#if look.length > SHOW}<p class="note">And {num(look.length - SHOW)} more in the table.</p>{/if}
  {:else if data.moves.length}
    <p class="slip-s">You have marked every move as known.</p>
  {/if}
  {#if data.need_you > 0}<div class="blk"><Tip>Until you know what a move was, do not sign anything new from this wallet.</Tip></div>{/if}
  <Disclosure summary="What Tare looks for">
    <dl class="rows">
      {#each KINDS as k (k)}<div class="rows-r"><dt>{KIND[k]}<HelpMark label={KIND[k]} kind="figure" /></dt><dd>{num(data.counts[k] ?? 0)}</dd></div>{/each}
    </dl>
    <p class="note">Other addresses are shown as short codes, never in full. Tare only shows these here and sends no messages about them.</p>
  </Disclosure>
  {#if data.read_only}<p class="note">{data.read_only}</p>{/if}
{:else}
  {@const st = stateOf(sel)}
  <h2 class="slip-t">{sel.title}</h2>
  <div class="chip"><StateChip tone={st.tone} icon={st.icon}>{st.word}</StateChip></div>
  <section class="blk">
    <p class="ink">{sel.words}</p>
    <p>{whyOf(sel.kind, you)}</p>
  </section>
  {#if data.can_mark}
    <div class="acts">
      <Button variant={sel.known ? 'neutral' : 'primary'} glyph={sel.known ? 'rotate-ccw' : 'check'} onclick={() => ontoggle(sel)} disabled={busy} title={sel.known ? 'Move back (M)' : 'Mark as known (M)'}>{sel.known ? 'Move back to look at' : 'I know this one'}</Button>
    </div>
  {:else if data.read_only}
    <p class="note">{data.read_only}</p>
  {/if}
  <Disclosure summary="Details">
    <p class="note">{sel.detail}</p>
    <dl class="rows">
      <div class="rows-r"><dt>Transaction</dt><dd><span class="mono">{short(sel.signature)}</span></dd></div>
      <div class="rows-r"><dt>Token</dt><dd>{sel.symbol ?? (sel.mint ? short(sel.mint) : 'None')}</dd></div>
    </dl>
  </Disclosure>
{/if}

<style>
  .slip-t { font: 600 var(--text-h1)/var(--text-h1-lh) var(--font-sans); margin: 0; overflow-wrap: anywhere; display: flex; align-items: center; gap: 4px; }
  .slip-s { margin: 4px 0 0; font-size: var(--text-small); color: var(--fg-muted); }
  .chip { margin-top: 8px; }
  .blk { margin-top: 16px; padding-top: 12px; border-top: 1px solid var(--border-subtle); }
  .blk p { margin: 0 0 8px; }
  .ink { color: var(--fg); font-weight: 500; }
  .look { list-style: none; margin: 16px 0 0; padding: 12px 0 0; display: flex; flex-direction: column; gap: 10px; }
  .look li { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
  .acts { display: flex; gap: 8px; flex-wrap: wrap; margin: 16px 0 4px; }
  .note { margin: 12px 0 0; }
  @media (width < 1024px) { .acts :global(.btn-wrap), .acts :global(.btn) { width: 100%; } }
</style>
