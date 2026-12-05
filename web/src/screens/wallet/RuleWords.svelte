<!--
  The simple rule in words (PLAN-v3 T5; HANDOFF 4 Dec): the sentence, then the note with the base and the doubt. One
  wording for Review's block and You against a simple rule's lede, so the two never say it differently.
-->
<script lang="ts">
  import Fig from '../../lib/components/Fig.svelte';
  import { num, plural, THIN } from '../../lib/format';
  import type { RuleCompare } from './data';

  let { r, hold, you = false, part, total = 0 }: { r: RuleCompare; hold: number; you?: boolean; part: 'sentence' | 'note'; total?: number } = $props();
  const unsure = $derived(r.lo_sol <= 0 && r.hi_sol >= 0);
</script>

{#if part === 'sentence'}If {you ? 'you' : 'this wallet'} had sold {r.left_out ? `each of the ${r.trades} buys Tare could price` : 'every buy'} {hold} hours after making it, {you ? 'you' : 'it'} would have {r.rule_sol < 0 ? 'lost' : 'made'} <Fig>{num(Math.abs(r.rule_sol), 2)}{THIN}SOL</Fig>.
  {#if unsure}<b>Too close to call:</b> {r.diff_sol >= 0 ? (you ? 'your own selling' : 'its own selling') : 'the rule'} came out <Fig>{num(Math.abs(r.diff_sol), 2)}{THIN}SOL</Fig> ahead, inside what Tare cannot be sure of.
  {:else}<b>{r.diff_sol >= 0 ? (you ? 'Your own selling did better' : 'Its own selling did better') : 'The rule did better'}</b>, by <Fig>{num(Math.abs(r.diff_sol), 2)}{THIN}SOL</Fig>.{/if}
{:else}{#if total > r.trades}Both bars are the same {num(r.trades)} of the {plural(total, 'buy')}, with the same slippage, fees and tips.{:else}On the same {plural(r.trades, 'buy')}, with the same slippage, fees and tips.{/if} {#if r.lo_sol > 0}The gap is likely between {num(r.lo_sol, 2)} and {num(r.hi_sol, 2)} SOL.{:else if r.hi_sol < 0}The gap is likely between {num(-r.hi_sol, 2)} and {num(-r.lo_sol, 2)} SOL.{:else}The gap is likely between {num(-r.lo_sol, 2)} SOL in the rule’s favour and {num(r.hi_sol, 2)} SOL in {you ? 'yours' : 'this wallet’s'}, so Tare cannot say which is better.{/if}{#if r.left_out}{' '}{plural(r.left_out, 'buy')} {r.left_out === 1 ? 'is' : 'are'} left out: Tare has no price 2 hours after {r.left_out === 1 ? 'it' : 'them'}.{/if}{/if}
