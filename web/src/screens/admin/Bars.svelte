<!--
  Admin's chart: one sorted horizontal bar per row (who used the service today, or each endpoint's calls), ink on the
  sunk well, the errors part in the warning colour with its word in the value, the picked row on a card ground with a
  berry edge. Each row is a button (click or Enter picks it); the list scrolls inside the well. Bars grow in once
  (ink-in, 120 ms each, 12 ms apart, opacity only under reduced motion).
  Props: rows ({ key, label, mono?, value, part?, value words }), picked (key), onpick(key), empty (the sentence).
-->
<script lang="ts" module>
  export type BarRow = { key: string; label: string; sub?: string; mono?: boolean; value: number; part?: number; words: string };
</script>

<script lang="ts">
  import { num } from '../../lib/format';
  let { rows, picked, onpick, empty = 'Nothing yet today.', label }: { rows: BarRow[]; picked: string | null; onpick: (k: string) => void; empty?: string; label: string } = $props();
  const max = $derived(Math.max(1, ...rows.map((r) => r.value)));
</script>

<div class="bars" role="group" aria-label={label}>
  {#each rows as r, i (r.key)}
    <button type="button" class="br" class:on={picked === r.key} style:--i={Math.min(i, 30)} aria-pressed={picked === r.key}
      aria-label="{r.label}{r.sub ? `, ${r.sub}` : ''}: {r.words}" onclick={() => onpick(r.key)}>
      <span class="bl"><span class:mono={r.mono}>{r.label}</span>{#if r.sub}<span class="bs">{r.sub}</span>{/if}</span>
      <span class="bt"><span class="bb" style:width="{Math.max(0.6, (r.value / max) * 100)}%">{#if r.part}<span class="bp" style:width="{(r.part / Math.max(1, r.value)) * 100}%"></span>{/if}</span></span>
      <span class="bv">{num(r.value)}{#if r.part}<span class="be">, {r.part === 1 ? '1 error' : `${num(r.part)} errors`}</span>{/if}</span>
    </button>
  {:else}
    <p class="none">{empty}</p>
  {/each}
</div>

<style>
  .bars { position: absolute; inset: 0; overflow: auto; padding: 12px 60px 12px 8px; display: flex; flex-direction: column; gap: 2px; }
  .br { flex: none; display: grid; grid-template-columns: minmax(120px, 34%) minmax(0, 1fr) 128px; gap: 12px; align-items: center; min-height: 40px; padding: 4px 8px; border-radius: var(--radius-sm); text-align: left; background: none; color: var(--fg); font: inherit; cursor: pointer; }
  .br:hover { background: var(--bg-hover); }
  .br.on { background: var(--bg-card); box-shadow: inset 3px 0 0 var(--tare), 0 0 0 1px var(--border-subtle); }
  .bl { display: flex; flex-direction: column; min-width: 0; font-size: var(--text-small); }
  .bl > span:first-child { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .bs { font-size: var(--text-caption); color: var(--fg-muted); }
  .bt { height: 10px; border-radius: 5px; background: var(--bg-card); box-shadow: inset 0 0 0 1px var(--border-subtle); overflow: hidden; }
  .bb { display: flex; justify-content: flex-end; height: 100%; border-radius: 5px; background: var(--fg-muted); transform-origin: left; }
  .on .bb { background: var(--fg); }
  .bp { height: 100%; min-width: 3px; background: var(--warning); }
  .bv { text-align: right; font-size: var(--text-small); font-variant-numeric: tabular-nums; font-weight: 500; }
  .be { color: var(--warning); font-weight: 400; }
  .none { margin: 40px auto; color: var(--fg-muted); font-size: var(--text-small); }
  @media (prefers-reduced-motion: no-preference) { .bb { animation: ad-ink 120ms var(--ease-enter, ease-out) both; animation-delay: calc(var(--i) * 12ms); } }
  @media (prefers-reduced-motion: reduce) { .bb { animation: ad-fade 120ms linear both; } }
  @keyframes ad-ink { from { transform: scaleX(0); } }
  @keyframes ad-fade { from { opacity: 0; } }
  @media (width < 1024px) {
    .bars { padding: 8px 52px 8px 4px; }
    .br { grid-template-columns: minmax(0, 1fr) 88px; grid-template-areas: "l v" "t t"; gap: 4px 8px; }
    .bl { grid-area: l; } .bt { grid-area: t; } .bv { grid-area: v; }
  }
</style>
