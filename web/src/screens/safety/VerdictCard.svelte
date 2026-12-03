<!--
  Check a token's top card (the prototype's sf-verdict): the verdict word with its glyph and colour (Avoid, Be
  careful, No problems found, Not known; never "safe"), the counts it rests on, the one action, up to three reasons in
  plain words (failed first), and one line under it: how many checks ran and how many are not available yet.
  Props: rep (null while checking or when nothing could be checked), busy, hint (the foot's words when nothing came back),
  action (snippet: the page's one button).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Icon from '../../lib/components/Icon.svelte';
  import StateChip from '../../lib/components/StateChip.svelte';
  import { GLYPH, TONE, VERDICT, type Report } from './model';

  let { rep, busy, hint = null, action }: { rep: Report | null; busy: boolean; hint?: string | null; action?: Snippet } = $props();
  const v = $derived(rep ? VERDICT[rep.verdict] : VERDICT[busy ? 'pending' : 'unknown']);
  const word = $derived(rep ? rep.verdict_word : busy ? 'Checking' : 'Not known');
  const bad = $derived(rep ? [...rep.checks.filter((c) => c.result === 'failed'), ...rep.checks.filter((c) => c.result === 'warning')].slice(0, 3) : []);
</script>

<section class="card verdict is-{v.tone}" aria-label="Verdict" aria-busy={busy}>
  <div class="word">
    <span class="ic"><Icon name={v.icon} size={22} /></span>
    <span class="w">
      <span class="vw">{word}</span>
      {#if rep}<span class="tally">{rep.tally}</span>
      {:else if busy}<span class="tally">Each check settles as its answer arrives.</span>{/if}
    </span>
  </div>
  {#if action}<div class="act">{@render action()}</div>{/if}
  {#if bad.length}
    <ul class="why">
      {#each bad as c (c.id)}<li><StateChip tone={TONE[c.result]} icon={GLYPH[c.result]}>{c.word}</StateChip><span>{c.says}</span></li>{/each}
    </ul>
  {/if}
  <p class="foot"><Icon name="info" size={14} /><span>
    {#if rep}{rep.ran_words} {rep.not_yet_words}
    {:else if busy}Tare reads the token's record on Solana and its pools on CoinGecko.
    {:else}{hint ?? 'Nothing has been checked for this token.'} Nothing is shown as passed.{/if}
  </span></p>
</section>

<style>
  .verdict { padding: 20px var(--space-card) 16px; display: grid; grid-template-columns: 1fr auto; grid-template-areas: "word act" "why why" "foot foot"; gap: 14px 16px; align-items: center; }
  .word { grid-area: word; display: flex; align-items: center; gap: 12px; min-width: 0; }
  .act { grid-area: act; }
  .why { grid-area: why; display: flex; flex-direction: column; gap: 10px; margin: 0; padding: 0; list-style: none; }
  .foot { grid-area: foot; }
  .w { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .vw { font: 600 var(--text-hero) var(--font-sans); line-height: 1.1; letter-spacing: -0.025em; color: var(--ok); }
  .is-danger .vw { color: var(--danger); } .is-warning .vw { color: var(--warning); } .is-muted .vw { color: var(--fg-muted); }
  .tally { font-size: var(--text-small); color: var(--fg-muted); }
  .ic { width: 44px; height: 44px; border-radius: var(--radius-pill); display: inline-flex; align-items: center; justify-content: center; flex: none; background: var(--ok-soft); color: var(--ok); }
  .is-danger .ic { background: var(--danger-soft); color: var(--danger); } .is-warning .ic { background: var(--warning-soft); color: var(--warning); } .is-muted .ic { background: var(--bg-sunk); color: var(--fg-muted); }
  .why li { display: grid; grid-template-columns: 112px 1fr; gap: 12px; align-items: baseline; font-size: var(--text-body); }
  .why li :global(> :first-child) { justify-self: start; }
  .foot { display: flex; gap: 8px; align-items: center; margin: 0; font-size: var(--text-small); color: var(--fg-muted); padding-top: 12px; border-top: 1px solid var(--border-subtle); }
  @media (width < 1024px) {
    .verdict { padding: 16px; grid-template-columns: 1fr; grid-template-areas: "word" "why" "foot" "act"; }
    .vw { font-size: 30px; }
    .ic { width: 36px; height: 36px; }
    .act, .act :global(a), .act :global(button) { width: 100%; }
    .why li { grid-template-columns: 1fr; gap: 4px; }
  }
</style>
