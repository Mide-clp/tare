<!--
  A check drawn as two dots on one track: the Tare figure filled, the CoinGecko figure open.
  Each has its name above its dot, with ticks under the track. Ink only, because a check is not a cost.
  64 px high (56 px on the phone).
  Props: tare, coingecko (the two figures), d (decimals for the ticks), unit (printed after each tick, optional),
  label (what the two figures are, for the screen reader).
-->
<script lang="ts">
  import { num } from '../../lib/format';
  let { tare, coingecko, d = 0, unit = '', label }: { tare: number; coingecko: number; d?: number; unit?: string; label: string } = $props();
  let w = $state(0);
  const R = $derived.by(() => {
    const lo = Math.min(tare, coingecko), hi = Math.max(tare, coingecko);
    const pad = Math.max((hi - lo) * 1.5, Math.abs(hi) * 0.04, d ? 10 ** -d : 1);
    const raw = (hi - lo + 2 * pad) / 4, mag = 10 ** Math.floor(Math.log10(raw)), step = [1, 2, 2.5, 5, 10].map((k) => k * mag).find((s) => s >= raw) ?? raw;
    const a = Math.floor((lo - pad) / step) * step, b = Math.ceil((hi + pad) / step) * step;
    const ticks: number[] = []; for (let v = a; v <= b + step / 2; v += step) ticks.push(+v.toPrecision(10));
    return { a, b, ticks };
  });
  const x = (v: number) => 12 + ((v - R.a) / (R.b - R.a || 1)) * (w - 24);
  const right = $derived(tare >= coingecko);
</script>

<div class="cs" bind:clientWidth={w}>
  {#if w > 0}
    <svg class="chart" width={w} height="64" role="img" aria-label="{label}: Tare {num(tare, d)}{unit}, CoinGecko {num(coingecko, d)}{unit}">
      <rect class="tr" x="12" y="26" width={Math.max(0, w - 24)} height="8" rx="4" />
      {#each R.ticks as v (v)}<text x={x(v)} y="54" text-anchor="middle">{num(v, d)}{unit}</text>{/each}
      <circle class="cg" cx={x(coingecko)} cy="30" r="6" />
      <circle class="tare" cx={x(tare)} cy="30" r="6" />
      <text class="lbl" x={x(tare)} y="16" text-anchor={right ? 'start' : 'end'}>Tare</text>
      <text class="lbl-m" x={x(coingecko)} y="16" text-anchor={right ? 'end' : 'start'}>CoinGecko</text>
    </svg>
  {/if}
</div>

<style>
  .cs { height: 64px; margin: 4px 0 8px; }
  .tr { fill: var(--bg-sunk); }
  .tare { fill: var(--fg); stroke: var(--bg-card); stroke-width: 1.5; }
  .cg { fill: var(--bg-card); stroke: var(--fg-muted); stroke-width: 1.5; }
</style>
