/**
 * The Guide's model: Tare as a user meets it, and every word of the Guide (docs/GUIDE.md; ported from the prototype's
 * js/guide-model.js). This is design content: the seven parts, their forms, the journey and the glossary. Every figure
 * the Guide prints comes in as Facts, read from the API by Guide.svelte; when a figure is not in yet, the words go
 * without it, never with a typed number.
 *
 * The slim Guide (5 Dec): paste a wallet, Tare reads its trades from Solana, compares each with other trades in the same
 * pool from CoinGecko, splits the slippage, shows the review, and the next trade is signed in your own wallet.
 * Seven parts, named from the user's side: your wallet, Solana, market trades from CoinGecko, Tare comparing, your
 * review, your next-trade plan, and your signature. Each kind has one form, used every time: what you bring is a folded
 * wallet with your name tag; an outside source stands on its own dark plinth off the Tare plate, its emblem on its top
 * face; Tare working is an open machine whose gear turns; what you get is a sheet in a tray; what needs your approval
 * is a hand stamp that comes down on a seal.
 * Paths carry the trade, with chevrons pointing the way it goes.
 * The journey is one number, t: first the build (the parts placed one at a time), then the life of one trade.
 * x runs with the trade (left to right), y is depth (0 at the front), z is up. Units are arbitrary.
 */
import { num, pct as pctBps, sol, sure } from '../../lib/format';
import { GROUPS, termsIn } from '../../lib/copy/glossary';

export type V3 = [number, number, number];
export type V2 = [number, number];
export type Mark = { n: V3; cls: string; pts: V3[][] };
export type Prim = {
  box?: [number, number, number, number, number, number];
  cyl?: { a: V3; b: V3; r: number; n: number };
  wedge?: { xz: V2[]; y0: number; y1: number };
  mat: string;
  exv?: V3;
  marks?: Mark[];
  fine?: boolean;
  pipe?: boolean;
  life?: boolean;
  tip?: string;
  n?: number;
  // the solid, worked out once (render.ts)
  _g?: unknown;
};
type PO = Partial<Omit<Prim, 'mat'>>;

/** The figures the Guide prints, all from the API. Anything missing is left out of the words. */
export type Trade = {
  signature: string; symbol: string | null; side: string; size_sol: number; cost_bps: number; cost_sol: number | null;
  impact_bps: number; timing_bps: number; fees_bps: number; grade: string | null; mint: string;
};
export type Facts = {
  /** False when the report in view is the user's own, not the sample. */
  demo?: boolean;
  label?: string | null;
  swaps?: number; priced?: number; leftOut?: number; shareA?: number | null; txsRead?: number; days?: number | null;
  costSol?: number | null;
  /** What the wallet made (or lost, below 0) on the buys it has since sold (GET /api/wallets/{id}/trips, totals.result_sol). */
  reviewSol?: number | null;
  reviewDates?: string;
  costDates?: string;
  trade?: Trade | null;
  /** The estimate for the trade's size in one trade and in three (POST /api/plan/estimate). */
  one?: number | null; three?: number | null;
};

/* ---------- primitives ---------- */
const box = (x0: number, y0: number, z0: number, x1: number, y1: number, z1: number, mat: string, o?: PO): Prim => ({ box: [x0, y0, z0, x1, y1, z1], mat, ...o });
const cyl = (a: V3, b: V3, r: number, mat: string, o?: PO): Prim => ({ cyl: { a, b, r, n: o?.n ?? 16 }, mat, ...o });
const zc = (x: number, y: number, z0: number, z1: number, r: number, mat: string, o?: PO) => cyl([x, y, z0], [x, y, z1], r, mat, o);
const wedge = (xz: V2[], y0: number, y1: number, mat: string, o?: PO): Prim => ({ wedge: { xz, y0, y1 }, mat, ...o });
export const PZ = 6, PH = 1.15; // pipes: centre height and half thickness
const ring = (cx: number, cz: number, r0: number, r1: number, a0: number, a1: number, step: number) => {
  const out: V2[][] = [];
  for (let a = a0; a <= a1 + 1e-6; a += step) { const g = a * Math.PI / 180; out.push([[cx + r0 * Math.sin(g), cz + r0 * Math.cos(g)], [cx + r1 * Math.sin(g), cz + r1 * Math.cos(g)]]); }
  return out;
};
const onFront = (y: number, pts2: V2[][]): V3[][] => pts2.map((ln) => ln.map((q) => [q[0], y, q[1]] as V3));

/* Tare working: an open machine on a plinth. Its front is open, so the large dial on the back panel and the large gear
   inside show from every side that faces you; a lamp on the roof lights while it works. Nothing about it is a closed block. */
type Machine = { prims: Prim[]; dial: V2; gear: V2; dr: number; gr: number; dy: number; gy: number; y0: number; top: number; x0: number; x1: number; y1: number };
function machine(x0: number, y0: number, x1: number, y1: number, h: number): Machine {
  const w = x1 - x0, dr = 3.4, gr = 4, ry = y0 + 9, dial: V2 = [x0 + 0.3 * w, h - 3.8], gear: V2 = [x1 - 0.27 * w, 0.4 * h], dy = ry - 0.8, gy = y0 + 3.5;
  const prims = [
    box(x0 - 1, y0 - 1, 0, x1 + 1, y1 + 1, 1.6, 'iron'),
    box(x0, y1 - 2, 1.6, x1, y1, h, 'card'),
    box(x0, y0, 1.6, x0 + 1.4, y1 - 2, h, 'card'),
    box(x1 - 1.4, y0, 1.6, x1, y1 - 2, h, 'card'),
    box(x0, ry, h, x1, y1, h + 1.4, 'steel', { exv: [0, 0, 3] }),
    box(x0 + 1.4, ry, h - 7.6, x0 + 0.5 * w, ry + 1, h, 'card'),
    cyl([dial[0], ry, dial[1]], [dial[0], ry - 0.5, dial[1]], dr + 0.7, 'steel', { n: 24, exv: [0, -4, 0] }),
    cyl([dial[0], ry - 0.5, dial[1]], [dial[0], dy, dial[1]], dr, 'card', { n: 24, exv: [0, -4, 0], marks: [{ n: [0, -1, 0], cls: 'mk', pts: onFront(dy, ring(dial[0], dial[1], dr - 1, dr - 0.3, 0, 330, 30)) }] }),
  ];
  return { prims, dial, gear, dr, gr, dy, gy, y0, top: h + 1.4, x0, x1, y1 };
}
function machineDyn(m: Machine, ang: number, hand: number, lit: boolean): Prim[] {
  const g = m.gear, gr = m.gr, Y = m.gy, out = [cyl([g[0], Y, g[1]], [g[0], Y - 1.2, g[1]], gr, 'steel', { n: 18, exv: [0, -9, 0] })];
  for (let i = 0; i < 10; i++) {
    const a = ang + i * Math.PI / 5, c = Math.cos(a), s = Math.sin(a), w = 0.6, r0 = gr - 0.4, r1 = gr + 1.3;
    const P = (rr: number, ww: number): V2 => [g[0] + rr * s + ww * c, g[1] + rr * c - ww * s];
    out.push(wedge([P(r0, -w), P(r1, -w * 0.7), P(r1, w * 0.7), P(r0, w)], Y - 1.2, Y, 'steel', { exv: [0, -9, 0], fine: true }));
  }
  out.push(cyl([g[0], Y - 1.2, g[1]], [g[0], Y - 1.8, g[1]], 0.9, 'iron', { n: 10, exv: [0, -9, 0], fine: true }));
  const d = m.dial, hl = m.dr - 0.9;
  out.push(cyl([d[0], m.dy, d[1]], [d[0], m.dy - 0.3, d[1]], 0.6, 'rubber', { n: 10, exv: [0, -4, 0], fine: true, marks: [{ n: [0, -1, 0], cls: 'mk-dark', pts: [[[d[0], m.dy - 0.3, d[1]], [d[0] + hl * Math.sin(hand), m.dy - 0.3, d[1] + hl * Math.cos(hand)]]] }] }));
  out.push(zc(m.x1 - 3.5, m.y1 - 3.5, m.top, m.top + 1.3, 1.1, lit ? 'ok' : 'steel', { n: 12, exv: [0, 0, 3] }));
  return out;
}
/* a pipe: square segments along a path at one height, with chevrons on top pointing the way the data goes */
function pipe(pts: V2[]): Prim[] {
  const out: Prim[] = [], z = PZ, hh = PH;
  for (let i = 1; i < pts.length; i++) {
    const a = pts[i - 1], b = pts[i], alongX = Math.abs(b[0] - a[0]) > Math.abs(b[1] - a[1]), dir = alongX ? Math.sign(b[0] - a[0]) : Math.sign(b[1] - a[1]);
    const lo = alongX ? Math.min(a[0], b[0]) : Math.min(a[1], b[1]), hi = alongX ? Math.max(a[0], b[0]) : Math.max(a[1], b[1]), e0 = i > 1 ? hh : 0, e1 = i < pts.length - 1 ? hh : 0;
    const L0 = lo - (dir > 0 ? e0 : e1), L1 = hi + (dir > 0 ? e1 : e0), marks: V3[][] = [], len = L1 - L0, nCh = Math.max(1, Math.floor(len / 7));
    for (let k = 0; k < nCh; k++) {
      const c = L0 + (k + 0.5) * len / nCh, tip = c + dir * 0.6, back = c - dir * 0.6, zt = z + hh + 0.01;
      marks.push(alongX ? [[back, a[1] - 0.75, zt], [tip, a[1], zt], [back, a[1] + 0.75, zt]] : [[a[0] - 0.75, back, zt], [a[0], tip, zt], [a[0] + 0.75, back, zt]]);
    }
    const bx = alongX ? box(L0, a[1] - hh, z - hh, L1, a[1] + hh, z + hh, 'steel') : box(a[0] - hh, L0, z - hh, a[0] + hh, L1, z + hh, 'steel');
    bx.marks = [{ n: [0, 0, 1], cls: 'mk-dark', pts: marks }]; bx.pipe = true; out.push(bx);
  }
  return out;
}

/* ---------- the forms of the kinds ---------- */
/* what you bring: a folded wallet standing up. Light grey, its fold a rounded spine on the left, a white flap with a clasp,
   cards showing at the top, and a name tag with your mark on the flap */
function walletForm(x0: number, y0: number, x1: number, y1: number, hh: number): Prim[] {
  const tag = [x0 + 3, y0 - 1.3, hh * 0.52, x0 + 9.5, y0 - 0.7, hh * 0.8], ym = (y0 + y1) / 2, rs = (y1 - y0) / 2;
  return [
    box(x0 + 2, y0 + 1.4, hh - 1, x1 - 4.5, y0 + 3, hh + 2.8, 'card', { exv: [0, 0, 3] }),
    box(x0 + 4.6, y0 + 3.4, hh - 1, x1 - 1.6, y0 + 5, hh + 1.8, 'iron', { exv: [0, 0, 2.2] }),
    box(x0, y0, 0, x1, y1, hh, 'steel'),
    zc(x0, ym, 0, hh, rs, 'steel', { n: 20 }),
    box(x0 + 0.4, y0 - 0.7, hh * 0.38, x1 + 0.3, y0, hh + 0.3, 'card', { exv: [0, -2.5, 0] }),
    cyl([x1 - 2.6, y0 - 0.7, hh * 0.6], [x1 - 2.6, y0 - 1.4, hh * 0.6], 1.1, 'iron', { n: 14, fine: true, exv: [0, -2.5, 0] }),
    box(tag[0], tag[1], tag[2], tag[3], tag[4], tag[5], 'steel', { fine: true, exv: [0, -2.5, 0], marks: [
      { n: [0, -1, 0], cls: 'mk-dark', pts: [[[tag[0] + 1, tag[1], tag[5] - 1], [tag[3] - 1.4, tag[1], tag[5] - 1]]] },
      { n: [0, -1, 0], cls: 'mk-dark', pts: [[[tag[0] + 1, tag[1], tag[2] + 1], [tag[3] - 2.8, tag[1], tag[2] + 1]]] }] }),
  ];
}
/* an outside source: its own form on a dark plinth, standing off the Tare plate, its emblem on the top face where every view
   shows it. Solana is three offset slabs (its three bars, stacked); CoinGecko is a round drum with price candles standing on top. */
function solanaForm(x0: number, y0: number, x1: number, y1: number): { prims: Prim[]; top: number } {
  const out = [box(x0 - 1, y0 - 1, 0, x1 + 1, y1 + 1, 1.6, 'iron')], off = [-1.6, 1.6, -1.6];
  let top = 0;
  off.forEach((d, i) => {
    const z0 = 1.6 + i * 6, z1 = z0 + 4.8;
    top = z1;
    const bars = i === 2 ? [0.28, 0.5, 0.72].map((f) => {
      const yy = y0 + 1 + f * (y1 - y0 - 2);
      return [[x0 + 3 + d, yy - 1, z1 + 0.01], [x1 - 4 + d, yy - 1, z1 + 0.01], [x1 - 2.6 + d, yy + 1, z1 + 0.01], [x0 + 4.4 + d, yy + 1, z1 + 0.01], [x0 + 3 + d, yy - 1, z1 + 0.01]] as V3[];
    }) : null;
    out.push(box(x0 + 1 + d, y0 + 1, z0, x1 - 1 + d, y1 - 1, z1, 'card', { exv: [0, 0, i * 2.4], ...(bars ? { marks: [{ n: [0, 0, 1] as V3, cls: 'mk-dark', pts: bars }] } : {}) }));
    if (i < 2) out.push(box(x0 + 2 + d, y0 + 2, z1, x1 - 2 + d, y1 - 2, z1 + 1.2, 'steel', { fine: true, exv: [0, 0, i * 2.4 + 1.2] }));
  });
  return { prims: out, top };
}
function geckoForm(cx: number, cy: number, r: number): { prims: Prim[]; top: number } {
  const out = [zc(cx, cy, 0, 1.6, r + 1, 'iron', { n: 28 }), zc(cx, cy, 1.6, 12, r, 'card', { n: 28 }), zc(cx, cy, 12, 13.2, r + 0.4, 'iron', { n: 28, exv: [0, 0, 2] })];
  ([[3.6, 'iron'], [5.8, 'steel'], [4.4, 'iron'], [7.2, 'steel']] as [number, string][]).forEach(([hgt, mat], i) => {
    const x = cx - 4.5 + i * 3, z0 = 13.2 + (i % 2 ? 0.8 : 0);
    out.push(box(x - 0.8, cy - 0.8, z0, x + 0.8, cy + 0.8, z0 + hgt, mat, { exv: [0, 0, 4] }));
    out.push(box(x - 0.15, cy - 0.15, z0 + hgt, x + 0.15, cy + 0.15, z0 + hgt + 1.2, 'iron', { fine: true, exv: [0, 0, 4] }));
  });
  return { prims: out, top: 13.2 + 0.8 + 7.2 + 1.2 };
}
/* what you get: a sheet standing in a tray, its corner folded, a title line and text lines on its face */
function sheetForm(x0: number, x1: number, y: number, hh: number): Prim[] {
  const top = 1.6 + hh;
  return [box(x0 - 1.5, y - 2, 0, x1 + 1.5, y + 3, 1.6, 'iron'),
    box(x0, y, 1.6, x1, y + 0.6, top, 'card', { exv: [0, 0, 3], marks: [
      { n: [0, -1, 0], cls: 'mk-dark', pts: [[[x0 + 1.6, y, top - 2.6], [x0 + 0.55 * (x1 - x0), y, top - 2.6]]] },
      { n: [0, -1, 0], cls: 'mk-lite', pts: [0.34, 0.24].map((f) => [[x0 + 1.6, y, 1.6 + f * hh], [x1 - 1.6, y, 1.6 + f * hh]] as V3[]) }] }),
    wedge([[x1 - 3.2, top], [x1, top - 3.2], [x1 - 3.2, top - 3.2]], y - 0.2, y, 'steel', { fine: true, exv: [0, 0, 3] })];
}
/* what needs your approval: a hand stamp over its seal pad, standing with your wallet. The seal turns green when you sign. */
function stampForm(cx: number, cy: number): Prim[] {
  return [zc(cx, cy, 0, 1.4, 5.4, 'iron', { n: 24 }), zc(cx, cy, 1.4, 2.0, 4.6, 'steel', { n: 24, fine: true })];
}
function stampDyn(cx: number, cy: number, drop: number, signed: boolean): Prim[] {
  const z = 2.4 + 6.5 * (1 - drop);
  return [
    zc(cx, cy, 2.0, 2.4, 4.2, signed ? 'ok' : 'card', { n: 24, fine: true }),
    zc(cx, cy, z, z + 2, 4, 'rubber', { n: 24, exv: [0, 0, 3] }),
    zc(cx, cy, z + 2, z + 6.5, 1.1, 'steel', { n: 12, exv: [0, 0, 3] }),
    zc(cx, cy, z + 6.5, z + 8.6, 2.2, 'rubber', { n: 16, exv: [0, 0, 3] }),
  ];
}

/* ---------- where things stand ---------- */
const WAL = [-104, 20, -88, 30, 11], SOL = [-70, 14, -54, 32], CGB = [-16, 76, 2, 92];
const CMP = machine(-24, 12, 4, 34, 16), SOLF = solanaForm(SOL[0], SOL[1], SOL[2], SOL[3]), CGF = geckoForm((CGB[0] + CGB[2]) / 2, (CGB[1] + CGB[3]) / 2, 8);
const REP = { x0: 18, x1: 32, y: 22, h: 18 }, PLN = { x0: 50, x1: 64, y: 8, h: 15 }, STP: V2 = [-96, 4];

/* the paths, in the order the trade uses them; each is drawn when the later of its two parts is placed */
export const PIPES: Record<string, V2[]> = {
  walletSol: [[-88, 25], [-70, 25]],
  solTare: [[-54, 23], [-24, 23]],
  cgTare: [[-7, 76], [-7, 34]],
  tareReport: [[4, 23], [16.5, 23]],
  reportPlan: [[33.5, 21.5], [40, 21.5], [40, 8.5], [48.5, 8.5]],
  /* the plan goes back out to you: along the front, outside Tare, to the stamp beside your wallet */
  planSign: [[57, 4.5], [57, -10], [-96, -10], [-96, -2]],
};
const PIPE_BY: Record<string, string> = { walletSol: 'solana', solTare: 'compare', cgTare: 'compare', tareReport: 'report', reportPlan: 'plan', planSign: 'sign' };
export type PartRef = { n: number; id: string; ex: V3 };
export const FLOW: PartRef = { n: 0, id: 'flow', ex: [0, 0, 0] }, ZONE: PartRef = { n: 0, id: 'zone', ex: [0, 0, 0] };
export const FLOWS = Object.keys(PIPES).map((k) => ({ id: k, by: PIPE_BY[k], prims: pipe(PIPES[k]) }));
export type Zone = { id: string; by: string; name: string; plate?: number[]; dashed?: number[]; prims?: Prim[]; lab?: V3; dir?: V2; quiet?: boolean };
export const ZONES: Zone[] = [
  { id: 'tare', by: 'compare', name: 'Tare', plate: [-30, -4, 74, 40], prims: [box(-30, -4, -1.4, 74, 40, 0, 'steel')], lab: [-30, -4, 0], dir: [-0.2, 1] },
  { id: 'solana', by: 'solana', name: 'Outside', dashed: [-76, 8, -48, 38], quiet: true },
  { id: 'coingecko', by: 'coingecko', name: 'Outside', dashed: [-22, 70, 8, 98], quiet: true },
  { id: 'you', by: 'wallet', name: 'You', dashed: [-110, -4, -82, 38], lab: [-110, -4, 0], dir: [-0.2, 1] },
];
export const FLOOR = { cx: -16, cy: 40, rx: 84, ry: 44, x0: -114, x1: 80 };
export const DIMS: [number, number, string][] = [[-110, -82, 'You'], [-76, -48, 'Outside'], [-30, 74, 'Tare']];
/* marks on the model where a promise applies: one or two words, no sentence. The slim Guide has none: the stamp says
   where your key stays. */
export const NOTES: { id: string; by: string; at: V3; dir: V2; text: string }[] = [];

/* ---------- words for figures ---------- */
/** Percent of the trade, 2 decimals; a part under 0.01% says so rather than print 0.00%. */
export const pct = (bps: number) => (bps > 0 && bps < 1 ? 'under 0.01%' : pctBps(bps));
export const sureWord = (g: string | null | undefined) => (g ? sure(g).toLowerCase() : '');
const sideWord = (s: string) => (s === 'sell' ? 'sell' : 'buy');
const tradeName = (t: Trade) => `${num(t.size_sol, t.size_sol < 10 ? 2 : 1)} SOL of ${t.symbol ?? 'a token'}`;

/* ---------- the parts ---------- */
export const KIND: Record<string, string> = { bring: 'What you bring', source: 'Outside source', working: 'Tare working', get: 'What you get', approve: 'Needs your approval' };
/** The four cost parts in the cost colours, in this order: price impact, delay, not sure which, fees and tips. */
export type Four = [number, number, number, number];
const FOUR_MATS = ['berry1', 'berry2', 'berry4', 'berry3'] as const;
export type Pose = {
  t: number; phase: 'build' | 'life'; step: string; i: number; k: number; built: Record<string, number>; spin: number; hand: number;
  item: V3 | null; others: V3[]; active: string | null; shown: boolean; planned: boolean; signed: boolean;
  /** how far the stamp head is down, 0 to 1 */
  stamp: number;
  /** how far the Slippage stop has run, 0 outside it */
  split: number;
  /** the trade's parts (bps) and the wallet's parts (SOL), each in the order of Four */
  trade: Four; wallet: Four;
};
export type Part = {
  n: number; id: string; kind: string; name: string; short: string; at: string; does: string; words: string;
  use: { action: string; href: string; where: string };
  live: (f: Facts) => [string, string][];
  ex: V3; lab: V3; labDir: V2; rest: V3; prims: Prim[]; dyn?: (p: Pose) => Prim[];
};

/* the split, made visible: while Tare splits this trade's cost, its parts rise out of the machine one after another, in the
   cost colours; a part that is zero for the trade does not rise, and fees and tips stand a little higher, a group of their own */
function splitDyn(k: number, parts: Four): Prim[] {
  if (!k) return [];
  const q = FOUR_MATS.map((mat, i) => ({ mat, v: parts[i], fees: i === 3 })).filter((x) => x.v > 0), tot = q.reduce((a, x) => a + x.v, 0), W3 = 24;
  let x = CMP.x0 + 2;
  const out: Prim[] = [];
  q.forEach((p, i) => {
    const w = W3 * p.v / tot, f = ez(k * (q.length + 1) - i), z = CMP.top + 0.4 + 4 * f + (p.fees ? 1.2 : 0);
    if (f > 0) out.push(box(x, 18, z, x + w - 0.6, 22, z + 2.4, p.mat, { fine: true, life: true }));
    x += w;
  });
  return out;
}
/* the review's face: what was made (ink), then the trading cost in its four parts, the wallet's own split */
function reviewDyn(p: Pose): Prim[] {
  const q = FOUR_MATS.map((mat, i) => ({ mat, v: p.wallet[i] })).filter((x) => x.v > 0), tot = q.reduce((a, x) => a + x.v, 0) || 1;
  const W2 = REP.x1 - REP.x0 - 3.2, y = REP.y - 0.35, z = 1.6 + REP.h * 0.42, zi = 1.6 + REP.h * 0.6;
  const out = [box(REP.x0 + 1.6, y, zi, REP.x0 + 1.6 + W2 * (p.shown ? 0.72 : 0.3), REP.y, zi + 2.2, p.shown ? 'rubber' : 'steel', { fine: true, exv: [0, 0, 3] })];
  let x = REP.x0 + 1.6;
  q.forEach((c, i) => {
    const w = W2 * c.v / tot;
    out.push(box(x, y, z, x + Math.max(0.3, w - (i < q.length - 1 ? 0.4 : 0)), REP.y, z + 2.2, p.shown ? c.mat : 'steel', { fine: true, exv: [0, 0, 3] }));
    x += w;
  });
  return out;
}

export const PARTS: Part[] = [
  { n: 1, id: 'wallet', kind: 'bring', name: 'Your wallet', short: 'Your wallet', at: 'your wallet',
    does: 'Paste its address. That is all Tare needs.',
    words: 'Paste your wallet’s address on the Review and Tare reads the trades it made. No sign-in, and never your key.',
    use: { action: 'Paste your wallet', href: '#/review', where: 'Review' },
    live: (f) => [...(f.label ? [[f.demo === false ? 'Wallet' : 'In the example', f.label] as [string, string]] : []), ...(f.swaps != null ? [['Trades it made', num(f.swaps)] as [string, string]] : [])],
    ex: [-8, 0, 4], lab: [-96, 22, 13.6], labDir: [-0.5, -1], rest: [-96, 25, 16.5],
    prims: walletForm(WAL[0], WAL[1], WAL[2], WAL[3], WAL[4]) },
  { n: 2, id: 'solana', kind: 'source', name: 'Solana', short: 'Solana', at: 'Solana',
    does: 'Where every trade is recorded, for anyone to read.',
    words: 'Every trade you make is written to Solana’s public record. Tare reads your wallet’s trades from there, and writes nothing back.',
    use: { action: 'See where the data comes from', href: '#/sources', where: 'Where the data comes from' },
    live: (f) => [...(f.txsRead != null ? [[f.demo === false ? 'Transactions read' : 'Transactions read for the example', num(f.txsRead)] as [string, string]] : []), ...(f.days ? [['Days covered', num(f.days)] as [string, string]] : [])],
    ex: [-6, 0, 4], lab: [-62, 23, SOLF.top], labDir: [-0.3, -1], rest: [-62, 23, SOLF.top + 2.4],
    prims: SOLF.prims },
  { n: 3, id: 'coingecko', kind: 'source', name: 'Market trades from CoinGecko', short: 'CoinGecko', at: 'CoinGecko',
    does: 'What everyone else got in the same pool, second by second.',
    words: 'For each of your trades, Tare needs the trades other people made in the same pool at the same moment. They come from CoinGecko. Data by CoinGecko API.',
    use: { action: 'See where the data comes from', href: '#/sources', where: 'Where the data comes from' },
    live: (f) => (f.shareA != null ? [['Trades checked, very sure', `${num(f.shareA * 100)}%`]] : []),
    ex: [0, 6, 4], lab: [-7, 84, CGF.top], labDir: [-0.3, -1], rest: [-7, 84, CGF.top + 2.4],
    prims: CGF.prims },
  { n: 4, id: 'compare', kind: 'working', name: 'Tare comparing', short: 'Tare comparing', at: 'Tare',
    does: 'Compares each trade with the market price. The gap is slippage.',
    words: 'Tare compares your price with the market price: what the token traded at in the same pool just before you. The gap is your slippage. Tare splits it into price impact (your trade’s own size moved the price) and delay (the price moved while your trade was waiting to land). When too few people traded then to split it, it says not sure which. Then it adds every fee: your trading app’s, the pool’s, Solana’s fees and tips, and the fees of transactions that did not go through.',
    use: { action: 'See how sure each cost is', href: '#/costs', where: 'What it cost' },
    live: (f) => [...(f.priced != null ? [['Trades checked', num(f.priced)] as [string, string]] : []), ...(f.leftOut != null ? [['Could not be checked, each with the reason', num(f.leftOut)] as [string, string]] : [])],
    ex: [0, 0, 8], lab: [-10, 27, 17.4], labDir: [0.2, -1], rest: [-10, 27, 19.6],
    prims: CMP.prims, dyn: (p) => machineDyn(CMP, p.spin, p.hand, p.active === 'compare').concat(splitDyn(p.split, p.trade)) },
  { n: 5, id: 'report', kind: 'get', name: 'Your review', short: 'Your review', at: 'your review',
    does: 'Where you made and lost money, and what trading cost.',
    words: 'What your buys made or lost once sold, and where it went. Then the trading cost: slippage (price impact, delay, not sure which) plus fees and tips. Share it as an image or a link.',
    use: { action: 'See the review', href: '#/review', where: 'Review' },
    live: (f) => [
      ...(f.reviewSol != null ? [[`${f.demo === false ? 'You' : 'The example'} ${f.reviewSol < 0 ? 'lost' : 'made'}, on buys since sold${f.reviewDates ? `, ${f.reviewDates}` : ''}`, sol(Math.abs(f.reviewSol))] as [string, string]] : []),
      ...(f.costSol != null ? [[`Trading cost, every trade${f.costDates ? `, ${f.costDates}` : ''}`, sol(f.costSol)] as [string, string]] : []),
    ],
    ex: [0, -3, 8], lab: [25, 22, 1.6 + REP.h], labDir: [0.1, -1], rest: [25, 21, 1.6 + REP.h + 2.4],
    prims: sheetForm(REP.x0, REP.x1, REP.y, REP.h), dyn: reviewDyn },
  { n: 6, id: 'plan', kind: 'get', name: 'Your next-trade plan', short: 'Next-trade plan', at: 'your next-trade plan',
    does: 'What your next trade would cost, and a cheaper size.',
    words: 'Pick a token and a size. Tare estimates the slippage and fees, and shows a size, or a split, that costs less. You make the trade yourself.',
    use: { action: 'Plan a trade', href: '#/planner', where: 'Plan a trade' },
    live: (f) => (f.trade && f.one != null && f.three != null
      ? [[`${tradeName(f.trade)} in one trade`, `about ${sol(f.one, 3)}`], ['In 3 smaller trades', `about ${sol(f.three, 3)}`]]
      : []),
    ex: [0, -3, 8], lab: [57, 8, 1.6 + PLN.h], labDir: [0.5, -1], rest: [57, 7, 1.6 + PLN.h + 2.4],
    prims: sheetForm(PLN.x0, PLN.x1, PLN.y, PLN.h),
    dyn: (p) => {
      const y = PLN.y - 0.35, z = 1.6 + PLN.h * 0.5, w = (PLN.x1 - PLN.x0 - 4.4) / 3;
      return [0, 1, 2].map((i) => box(PLN.x0 + 1.6 + i * (w + 0.6), y, z, PLN.x0 + 1.6 + i * (w + 0.6) + w, PLN.y, z + 2.2, p.planned ? 'iron' : 'steel', { fine: true, exv: [0, 0, 3] }));
    } },
  { n: 7, id: 'sign', kind: 'approve', name: 'You sign it, in your own wallet', short: 'You sign it', at: 'your own wallet',
    does: 'Only you can make a trade. Your key never leaves your wallet.',
    words: 'Tare cannot place trades. Take the plan to your own wallet or trading app, and sign it there.',
    use: { action: 'Plan a trade', href: '#/planner', where: 'Plan a trade' },
    live: () => [['Keys Tare holds', 'none']],
    ex: [-8, -6, 4], lab: [STP[0] - 4.5, STP[1], 2], labDir: [-1, 0.5], rest: [STP[0], STP[1], 13],
    prims: stampForm(STP[0], STP[1]), dyn: (p) => stampDyn(STP[0], STP[1], p.stamp, p.signed) },
];
export const PART_BY: Record<string, Part> = Object.fromEntries(PARTS.map((p) => [p.id, p]));

/* ---------- the journey: the build, then one trade's life ---------- */
/* the slim Guide: four build steps and six trade stops. A build step may place several parts, one after another. */
export type Step = {
  id: string; part: string; parts: string[]; short: string; name: string; phase: 'build' | 'life'; len: number; path?: string; others?: string;
  words: (f: Facts) => string; i: number; n: number; t0: number; t1: number;
};
type StepIn = Omit<Step, 'phase' | 'i' | 'n' | 't0' | 't1' | 'len' | 'words' | 'parts'> & { len?: number; parts?: string[]; words: string | ((f: Facts) => string) };
const BUILD_IN: StepIn[] = [
  { id: 'b-sources', part: 'wallet', parts: ['wallet', 'solana', 'coingecko'], short: 'Sources', name: 'Your wallet, Solana and CoinGecko', len: 1.8, words: 'You bring your wallet. Solana records every trade; CoinGecko shows what everyone else got.' },
  { id: 'b-compare', part: 'compare', short: 'Tare', name: 'Tare comparing', len: 0.8, words: 'Tare, comparing. Everything on the plate is Tare.' },
  { id: 'b-out', part: 'report', parts: ['report', 'plan'], short: 'You get', name: 'Your review and your next-trade plan', len: 1.3, words: 'Out come your review and the plan for your next trade.' },
  { id: 'b-sign', part: 'sign', short: 'Sign', name: 'Your signature, back with you', len: 1.0, words: 'The trade itself is yours to sign.' },
];
const LIFE_IN: StepIn[] = [
  { id: 'recorded', part: 'solana', short: 'Read', name: 'Paste your wallet; Tare reads its trades from Solana', len: 1.6, path: 'walletSol',
    words: (f) => (f.trade ? `One of them: a ${sideWord(f.trade.side)} of ${tradeName(f.trade)}.` : 'One of them: a trade your wallet made.') },
  { id: 'compared', part: 'compare', short: 'Compared', name: 'Compared with other trades in the same pool', len: 2.0, path: 'solTare', others: 'cgTare',
    words: 'From CoinGecko: the trades just before it set the market price.' },
  { id: 'split', part: 'compare', short: 'Slippage', name: 'Slippage, then fees and tips', len: 1.8,
    words: (f) => (f.trade
      ? `Price impact ${pct(f.trade.impact_bps)} + delay ${pct(f.trade.timing_bps)}, then fees and tips ${pct(f.trade.fees_bps)}.`
      : 'Price impact + delay, then fees and tips.') },
  { id: 'report', part: 'report', short: 'Review', name: 'Into your review', len: 1.2, path: 'tareReport', words: 'Where you made and lost money.' },
  { id: 'next', part: 'plan', short: 'Plan', name: 'It shapes your next trade', len: 1.3, path: 'reportPlan',
    // the same rule as Plan a trade: a split is offered only when it saves at least 1% of the cost
    words: (f) => (f.trade && f.one != null && f.three != null
      ? f.three <= f.one * 0.99
        ? `In 3 smaller ${sideWord(f.trade.side)}s: about ${sol(f.three, 3)} instead of ${sol(f.one, 3)}.`
        : `About ${sol(f.one, 3)}. Splitting would not make this cheaper.`
      : 'In smaller pieces, it can cost less.') },
  { id: 'sign', part: 'sign', short: 'You sign', name: 'You sign it in your own wallet', len: 2.2, path: 'planSign', words: 'Tare never holds your key.' },
];
const mk = (s: StepIn, phase: 'build' | 'life'): Step => ({ ...s, parts: s.parts ?? [s.part], phase, len: s.len ?? 0.8, words: typeof s.words === 'string' ? (() => s.words as string) : s.words, i: 0, n: 0, t0: 0, t1: 0 });
export const BUILD = BUILD_IN.map((s) => mk(s, 'build'));
export const LIFE_STEPS = LIFE_IN.map((s) => mk(s, 'life'));
export const STEPS = [...BUILD, ...LIFE_STEPS];
let tt = 0;
STEPS.forEach((s, i) => { s.i = i; s.n = i + 1; s.t0 = tt; tt += s.len; s.t1 = tt; });
export const TOTAL = tt;
export const BUILD_END = BUILD[BUILD.length - 1].t1;
const TRAVEL = 0.62, ITEM_Z = PZ + PH + 1.5;
function ez(x: number) { return x < 0 ? 0 : x > 1 ? 1 : x * x * (3 - 2 * x); }
const along = (pts: V2[], f: number): V2 => {
  let L2 = 0; const seg: number[] = [];
  for (let i = 1; i < pts.length; i++) { const l = Math.hypot(pts[i][0] - pts[i - 1][0], pts[i][1] - pts[i - 1][1]); seg.push(l); L2 += l; }
  let want = L2 * f;
  for (let i = 1; i < pts.length; i++) {
    if (want <= seg[i - 1]) { const k = want / seg[i - 1]; return [pts[i - 1][0] + (pts[i][0] - pts[i - 1][0]) * k, pts[i - 1][1] + (pts[i][1] - pts[i - 1][1]) * k]; }
    want -= seg[i - 1];
  }
  return pts[pts.length - 1];
};
const idx = (id: string) => STEPS.findIndex((x) => x.id === id);
export const stepAt = (t: number) => STEPS.find((x) => t < x.t1) ?? STEPS[STEPS.length - 1];
/** The end of a step: where a click or a step key lands (the last step ends at the very end). */
export const endOf = (s: Step) => (s.i === STEPS.length - 1 ? s.t1 : s.t1 - 0.001);

/** When a figure is not in yet, the parts still show, in even widths, with no not-sure-which part. */
export const FOUR_EVEN: Four = [1, 1, 0, 1];
/** pose(t): how far each part is built, where the trade is, which part works on it, how far the gear has turned. */
/** still: the form shown without motion (reduced motion): the stamp rests down on its seal rather than lifting again. */
export function pose(t: number, mix: { trade: Four; wallet: Four } = { trade: FOUR_EVEN, wallet: FOUR_EVEN }, still = false): Pose {
  const s = stepAt(t), k = Math.max(0, Math.min(1, (t - s.t0) / s.len));
  const built: Record<string, number> = {};
  BUILD.forEach((b) => {
    const seg = b.len / b.parts.length;
    b.parts.forEach((id, j) => { const s0 = b.t0 + j * seg; built[id] = t >= s0 + seg ? 1 : t <= s0 ? 0 : Math.min(1, (t - s0) / (seg * 0.85)); });
  });
  const past = (id: string) => s.i > idx(id) || (s.id === id && k >= TRAVEL);
  const lt = Math.max(0, t - BUILD_END);
  const out: Pose = {
    t, phase: s.phase, step: s.id, i: s.i, k, built, spin: lt * 1.9, hand: lt * 0.75, item: null, others: [], active: null,
    shown: past('report'), planned: past('next'), signed: past('sign') && (s.id !== 'sign' || k > 0.85),
    stamp: s.id !== 'sign' ? 0 : still ? (k >= TRAVEL ? 1 : 0) : ez((k - TRAVEL) / 0.22) - ez((k - 0.9) / 0.1), split: s.id === 'split' ? k : 0,
    trade: mix.trade, wallet: mix.wallet,
  };
  if (s.phase === 'build') return out;
  if (s.path && k < TRAVEL) { const q = along(PIPES[s.path], ez(k / TRAVEL)); out.item = [q[0], q[1], ITEM_Z]; }
  else { out.active = s.part; out.item = PART_BY[s.part].rest; }
  if (s.others) [0, 0.16, 0.32].forEach((d) => { const f = ez(k / 0.8) - d; if (f > 0 && f < 1) { const q = along(PIPES[s.others!], f); out.others.push([q[0], q[1], ITEM_Z]); } });
  return out;
}
export const itemPrim = (c: V3) => box(c[0] - 2, c[1] - 1.6, c[2] - 1.5, c[0] + 2, c[1] + 1.6, c[2] + 1.5, 'berry1', { life: true });
export const otherPrim = (c: V3) => box(c[0] - 1.4, c[1] - 1.2, c[2] - 1.1, c[0] + 1.4, c[1] + 1.2, c[2] + 1.1, 'iron', { life: true });

export type Layer = { id: string; name: string; sample: string; stages: string };
export const LAYERS: Layer[] = [
  { id: 'labels', name: 'Part names', sample: 'text', stages: 'model' },
  { id: 'flows', name: 'Paths', sample: 'wide', stages: 'model, drawing' }, { id: 'life', name: 'Your trade', sample: 'mark', stages: 'model' },
  { id: 'zones', name: 'Tare and outside', sample: 'dash', stages: 'model' }, { id: 'shadow', name: 'Shadows', sample: 'shadow', stages: 'model' },
  { id: 'sheet', name: 'Sheet and title block', sample: 'wide', stages: 'drawing' }, { id: 'hidden', name: 'Hidden lines', sample: 'dash', stages: 'drawing' },
  { id: 'centre', name: 'Centre lines', sample: 'chain', stages: 'drawing' }, { id: 'dims', name: 'Dimensions', sample: 'dim', stages: 'drawing' },
  { id: 'balloons', name: 'Part numbers', sample: 'balloon', stages: 'drawing' },
];

/* ---------- the rest, short ---------- */
export const NEVER = 'Tare only reads. Every trade is signed by you, in your own wallet.';
/* the words that open in place when they show in the Guide's sentences */
export const MARKED = ['market price', 'max slippage', 'slippage', 'price impact', 'delay', 'pool', 'fees and tips', 'could not be checked', 'how sure', 'priority fee', 'sample wallet', 'share link'];
/* the glossary lives in lib/copy/glossary.ts (shared with every page's help marks); the Guide reads it as before */
export const WORDS: Record<string, [string, string][]> = Object.fromEntries(GROUPS.map((g) => [g, termsIn(g).map((t) => [t.word, t.meaning] as [string, string])]));
export const DEF: Record<string, string> = Object.fromEntries(Object.values(WORDS).flat().map(([w, d]) => [w, d]));
