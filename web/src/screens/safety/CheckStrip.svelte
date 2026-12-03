<!--
  Check a token's stage view (the prototype's js/screens/safety.js, drawStrip): every check as a square, one row per
  question a person asks (Can you sell it? Who holds it? How does it trade?). Green passed, amber is a warning, red
  failed, a dashed square could not run; a ring is a check still waiting for its answer. On desk the question and its
  count sit at the left; on the phone above the squares. A click picks a check; the picked one carries the ring that
  breathes, and on desk its name and what it means are written under the strip.
  Props: groups, checks (null while loading: the squares wait), picked (a check id), only (ids shown at full
  strength; the others dim, for the Problems tab), onpick(id).
-->
<script lang="ts">
  import type { Check } from './model';

  let { groups, checks, picked, only, onpick }: {
    groups: { key: string; name: string }[]; checks: Check[] | null; picked: string | null; only: Set<string> | null; onpick: (id: string) => void;
  } = $props();

  let w = $state(0);
  let h = $state(0);
  const GL: Record<string, string> = { passed: 'M-5 0.5L-1.5 4L5 -3.5', warning: 'M0 -5V1.5M0 4.6V4.8', failed: 'M-4 -4L4 4M4 -4L-4 4' };
  const CLS: Record<string, string> = { passed: 'is-pass', warning: 'is-warn', failed: 'is-fail', not_known: 'is-nr' };
  /** the shape of the checks while they load: four, two and six squares, as the API's groups hold them */
  const WAIT: Record<string, number> = { sell: 4, holders: 2, market: 6 };

  const layout = $derived.by(() => {
    const hand = w < 600, z = hand ? 26 : 30, gap = hand ? 6 : 8, x0 = hand ? 8 : 252, right = hand ? 8 : 24;
    const per = Math.max(4, Math.floor((w - x0 - right + gap) / (z + gap)));
    const lineH = z + 10, headH = hand ? 22 : 0;
    const rows = groups.map((g) => {
      const items = checks ? checks.filter((c) => c.group === g.key) : Array.from({ length: WAIT[g.key] ?? 4 }, () => null);
      return { g, items, lines: Math.max(1, Math.ceil(items.length / per)) };
    });
    const total = rows.reduce((a, r) => a + Math.max(r.lines * lineH, hand ? 0 : 36) + headH + 18, 0);
    let y = Math.max(14, Math.round((h - total) / 2) - (picked && !hand ? 14 : 0));
    const out = rows.map((r, gi) => {
      const top = y;
      const bad = r.items.filter((c) => c && (c.result === 'failed' || c.result === 'warning')).length;
      const ran = r.items.filter((c) => c && c.result !== 'not_known').length;
      const n = r.items.length;
      const sub = !checks ? `${n} checks` : bad ? `${bad} of ${n} found a problem` : ran < n ? `No problem in the ${ran} that could run` : `No problem in ${n}`;
      const cy0 = top + headH;
      const cells = r.items.map((c, i) => ({ c, x: x0 + (i % per) * (z + gap), y: cy0 + Math.floor(i / per) * lineH }));
      y += Math.max(r.lines * lineH, hand ? 0 : 36) + headH + 18;
      return { ...r, top, sub, cells, rule: gi > 0 ? top - 9.5 : null };
    });
    return { hand, z, gap, lineH, rows: out, right };
  });
  const sel = $derived(checks?.find((c) => c.id === picked) ?? null);
</script>

<div class="strip" bind:clientWidth={w} bind:clientHeight={h}>
  {#if w > 0}
    <svg width={w} height={h} role="img" aria-label={checks ? `The ${checks.length} checks, as squares` : 'The checks, still waiting for their answers'}>
      {#each layout.rows as r (r.g.key)}
        {#if r.rule != null}<line class="rule" x1="8" x2={w - layout.right} y1={r.rule} y2={r.rule} />{/if}
        {#if layout.hand}
          <text class="lbl" x="8" y={r.top + 10}>{r.g.name}<tspan class="lbl-m" dx="8">{r.sub}</tspan></text>
        {:else}
          <text class="lbl" x="12" y={r.top + 13}>{r.g.name}</text>
          <text class="lbl-m" x="12" y={r.top + 30}>{r.sub}</text>
        {/if}
        {#each r.cells as { c, x, y }, i (c?.id ?? i)}
          {@const z = layout.z}
          {#if c}
            <!-- svelte-ignore a11y_click_events_have_key_events -->
            <!-- svelte-ignore a11y_no_static_element_interactions -->
            <g class="cell" class:is-dim={only && !only.has(c.id)} onclick={() => onpick(c.id)}>
              <title>{c.name} {c.word}</title>
              <rect class="sq {CLS[c.result]}" x={x + 0.5} y={y + 0.5} width={z - 1} height={z - 1} rx="8" />
              {#if GL[c.result]}<path class="gl {CLS[c.result]}" d={GL[c.result]} transform="translate({x + z / 2} {y + z / 2})" />{/if}
              <rect class="hit" x={x - layout.gap / 2} y={y - 4} width={z + layout.gap} height={layout.lineH} />
            </g>
            {#if picked === c.id}<rect class="sel breathes" x={x - 3.5} y={y - 3.5} width={z + 7} height={z + 7} rx="10" />{/if}
          {:else}
            <rect class="sq is-pending" x={x + 0.5} y={y + 0.5} width={z - 1} height={z - 1} rx="8" />
            <circle class="ring" cx={x + z / 2} cy={y + z / 2} r="5" />
          {/if}
        {/each}
      {/each}
      {#if sel && !layout.hand}
        <text class="lbl" x="12" y={h - 14}>{sel.name}<tspan class="lbl-m" dx="6">{sel.says}</tspan></text>
      {/if}
    </svg>
  {/if}
</div>

<style>
  .strip { position: absolute; inset: 0; }
  svg { display: block; }
  .rule { stroke: var(--border-subtle); stroke-width: 1; }
  .lbl { font-size: 13px; font-weight: 600; fill: var(--fg); }
  .lbl-m { font-size: 12px; font-weight: 400; fill: var(--fg-muted); }
  .cell { cursor: pointer; }
  .cell.is-dim { opacity: 0.3; }
  .hit { fill: transparent; }
  .sq { stroke-width: 1; }
  .sq.is-pass { fill: var(--ok-soft); stroke: transparent; }
  .sq.is-warn { fill: var(--warning-soft); stroke: transparent; }
  .sq.is-fail { fill: var(--danger-soft); stroke: var(--danger); }
  .sq.is-nr { fill: var(--bg-card); stroke: var(--border); stroke-dasharray: 3 3; }
  .sq.is-pending { fill: var(--bg-card); stroke: var(--border); }
  .gl { fill: none; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
  .gl.is-pass { stroke: var(--ok); } .gl.is-warn { stroke: var(--warning); } .gl.is-fail { stroke: var(--danger); }
  .ring { fill: none; stroke: var(--fg-muted); stroke-width: 1.5; stroke-dasharray: 4 3; }
  .sel { fill: none; stroke: var(--fg); stroke-width: 1.5; }
</style>
