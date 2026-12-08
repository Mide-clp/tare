/** Small chart helpers for What it cost's three views: scales, ticks, and the once-per-session first-view motions. */
import { reducedMotion } from '../../lib/theme.svelte';

export type Scale = ((v: number) => number) & { inv: (px: number) => number };

export function lin(d0: number, d1: number, r0: number, r1: number): Scale {
  const k = (r1 - r0) / (d1 - d0 || 1);
  const f = ((v: number) => r0 + (v - d0) * k) as Scale;
  f.inv = (px: number) => d0 + (px - r0) / k;
  return f;
}
export function log(d0: number, d1: number, r0: number, r1: number): Scale {
  const a = Math.log10(d0), b = Math.log10(d1), k = (r1 - r0) / (b - a || 1);
  const f = ((v: number) => r0 + (Math.log10(Math.max(v, 1e-9)) - a) * k) as Scale;
  f.inv = (px: number) => 10 ** (a + (px - r0) / k);
  return f;
}

/** 0.1, 0.2, 0.5, 1, 2, 5, 10, ... */
const LADDER = [0.01, 0.02, 0.05, 0.1, 0.2, 0.5, 1, 2, 5, 10, 20, 50, 100, 200, 500, 1000];
export const logTicks = (lo: number, hi: number) => LADDER.filter((t) => t >= lo * 0.999 && t <= hi * 1.001);
export const ladderBelow = (v: number) => [...LADDER].reverse().find((t) => t <= v) ?? LADDER[0];
export const ladderAbove = (v: number) => LADDER.find((t) => t >= v) ?? LADDER[LADDER.length - 1];

/** A step for a bps axis that gives at most `max` gridlines. */
export function bpsStep(span: number, max = 6): number {
  return [50, 100, 200, 500, 1000, 2000, 5000].find((s) => span / s <= max) ?? 10000;
}

/** Pixel-snapped coordinate for a 1 px line. */
export const px = (v: number) => Math.round(v) + 0.5;

/** True the first time a motion runs in this browser session. Never true under reduced motion for draw-ons. */
export function firstView(key: string): boolean {
  try {
    const k = `tare.seen.${key}`;
    if (sessionStorage.getItem(k)) return false;
    sessionStorage.setItem(k, '1');
    return true;
  } catch { return false; }
}
export const reduced = reducedMotion;
