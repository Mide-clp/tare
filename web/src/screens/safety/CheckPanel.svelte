<!--
  Check a token's detail panel (the prototype's slip): with no check picked, the token itself (its verdict, the counts
  by result, how the verdict is reached, its pools, the checks not available yet) and the picker; with a check picked,
  that check: its result, what it means for you, and the evidence one click away (what was found, read from, when).
-->
<script lang="ts">
  import { Button, CoinGeckoAttribution } from '@platform/ui/components';
  import StateChip from '../../lib/components/StateChip.svelte';
  import HelpMark from '../../lib/components/HelpMark.svelte';
  import Disclosure from '../../lib/components/Disclosure.svelte';
  import Fig from '../../lib/components/Fig.svelte';
  import TokenPicker from './TokenPicker.svelte';
  import { short, usd, dateLong } from '../../lib/format';
  import { GLYPH, ORDER, TONE, VERDICT, checkedWords, type Check, type Report } from './model';

  let { rep, sel, sym, busy, tokens, mint, sample, onpick, input = $bindable(null) }: {
    rep: Report | null; sel: Check | null; sym: string; busy: boolean;
    tokens: { mint: string; label: string }[]; mint: string | null; sample: boolean; onpick: (mint: string) => void;
    input?: HTMLInputElement | null;
  } = $props();

  const groupName = (k: string) => rep?.groups.find((g) => g.key === k)?.name ?? '';
  const nOf = (k: string) => rep?.checks.findIndex((c) => c.id === k) ?? -1;
  const planHref = $derived(mint ? `#/planner?token=${encodeURIComponent(mint)}` : '#/planner');
</script>

{#if sel && rep}
  <h2 class="slip-t">{sel.name}</h2>
  <p class="slip-s">Check {nOf(sel.id) + 1} of {rep.total}, {groupName(sel.group)}</p>
  <div class="blk">
    <p class="chip"><StateChip tone={TONE[sel.result]} icon={GLYPH[sel.result]}>{sel.word}</StateChip></p>
    <p class="ink">{sel.says}</p>
  </div>
  <Disclosure summary="Evidence" open={sel.result !== 'passed'}>
    <dl class="rows">
      <div class="rows-r is-words"><dt>What was found<HelpMark label="What was found" kind="figure" /></dt><dd>{sel.found}</dd></div>
      <div class="rows-r is-words"><dt>Read from<HelpMark label="Read from" kind="figure" /></dt><dd>{sel.read_from}</dd></div>
      <div class="rows-r"><dt>When</dt><dd>{checkedWords(rep.checked_at)}</dd></div>
    </dl>
    {#if sel.source === 'coingecko'}<p class="note"><CoinGeckoAttribution variant="compact" /></p>{/if}
  </Disclosure>
  <div class="acts"><Button variant="neutral" glyph="arrow-right" href={planHref}>Plan a trade of {sym}</Button></div>
{:else}
  <h2 class="slip-t">{sym}{#if rep}{' '}<StateChip tone={VERDICT[rep.verdict].tone} icon={VERDICT[rep.verdict].icon}>{rep.verdict_word}</StateChip>{/if}</h2>
  <p class="slip-s">{rep ? `Checked ${checkedWords(rep.checked_at)}` : busy ? 'Checking now' : 'Not checked'}</p>
  {#if rep}
    <dl class="rows blk">
      {#each ORDER as r (r)}
        {#if r !== 'not_known' || rep.counts.not_known}
          <div class="rows-r"><dt><StateChip tone={TONE[r]} icon={GLYPH[r]}>{rep.checks.find((c) => c.result === r)?.word ?? { passed: 'Passed', warning: 'Warning', failed: 'Failed', not_known: 'Not known' }[r]}</StateChip></dt><dd><Fig value={rep.counts[r]} d={0} /></dd></div>
        {/if}
      {/each}
    </dl>
    <p class="note pick">Pick a square or a row to see one check.</p>
    <Disclosure summary="How the verdict is reached">
      <p class="note">One failed check is enough to say avoid. A warning says be careful. A check that could not run changes nothing: it is never counted as passed.</p>
      <p class="note">{rep.ran_words}</p>
    </Disclosure>
    {#if rep.pools.length}
      <Disclosure summary="Its pools">
        <dl class="rows">
          {#each rep.pools as p (p.name + p.exchange + p.created_at)}
            <div class="rows-r is-words"><dt>{p.name}{p.exchange ? `, ${p.exchange}` : ''}</dt><dd>{usd(p.liquidity_usd)} in the pool, {usd(p.volume_24h_usd)} traded in the last day{p.created_at && !p.created_at.startsWith('0001') ? `, opened ${dateLong(p.created_at)}` : ''}</dd></div>
          {/each}
        </dl>
        <p class="note"><CoinGeckoAttribution variant="compact" /></p>
      </Disclosure>
    {/if}
    <Disclosure summary={rep.not_yet_words.replace(/\.$/, '')}>
      <p class="note">These need data from the token's launch, or from other services, that Tare does not read today. None of them is counted as passed.</p>
      <ul class="later">{#each rep.not_yet_list as n (n)}<li>{n}</li>{/each}</ul>
    </Disclosure>
    <dl class="rows">
      <div class="rows-r"><dt>Token address</dt><dd><span class="mono">{short(rep.mint)}</span></dd></div>
      <div class="rows-r is-words"><dt>Kind</dt><dd>{rep.kind}</dd></div>
    </dl>
  {/if}
  <section class="blk another" aria-label="Check another token">
    <h3 class="sub-t">Check another token</h3>
    <TokenPicker {tokens} {mint} {sample} {onpick} bind:input />
  </section>
{/if}

<style>
  .chip { margin: 0 0 8px; }
  .ink { margin: 0; color: var(--fg); }
  .is-words dd { text-align: right; max-width: 62%; }
  .later { margin: 8px 0 0; padding-left: 18px; font-size: var(--text-small); color: var(--fg-muted); display: grid; gap: 4px; }
  .another { margin-top: 16px; padding-top: 16px; border-top: 1px solid var(--border-subtle); }
  .sub-t { margin: 0 0 8px; font-size: var(--text-body); font-weight: 600; }
  .acts { margin-top: 16px; }
  .pick { margin-top: 0; }
</style>
