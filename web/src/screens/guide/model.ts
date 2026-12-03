/**
 * The Guide's model: Tare as a user meets it, and every word of the Guide (docs/GUIDE.md; ported from the prototype's
 * js/guide-model.js). This is design content: the seven parts, their forms, the journey and the glossary. Every figure
 * the Guide prints comes in as Facts, read from the API by Guide.svelte; when a figure is not in yet, the words go
 * without it, never with a typed number.
 *
 * Seven parts, named from the user's side. Each kind has one form, used every time: what you bring is a wallet with
 * your name tag; an outside source is a block with its emblem, standing off the Tare plate; Tare working is a machine
 * whose gear turns; what you get is a sheet standing in a tray; where records are kept is a stack whose layers show.
 * Paths carry the trade, with chevrons pointing the way it goes.
 * The journey is one number, t: first the build (the parts placed one at a time), then the life of one trade.
 * x runs with the trade (left to right), y is depth (0 at the front), z is up. Units are arbitrary.
 */
import { num, pct as pctBps, sol, sure } from '../../lib/format';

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
  trade?: Trade | null;
  /** The estimate for the trade's size in one trade and in three (POST /api/plan/estimate). */
  one?: number | null; three?: number | null;
  /** Saved wallets, when signed in (GET /api/me reports). */
  saved?: number | null;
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

/* where records are kept: a stacked cylinder, one visible layer per record, a cap on top */
function store(cx: number, cy: number, r: number, layers: string[], lh: number): Prim[] {
  const out = [zc(cx, cy, 0, 1.4, r + 0.9, 'iron', { n: 24 })];
  layers.forEach((tip, i) => {
    const z0 = 1.4 + i * (lh + 0.6);
    out.push(zc(cx, cy, z0, z0 + lh, r, 'card', { n: 24, tip, exv: [0, 0, i * 3.2] }));
    out.push(zc(cx, cy, z0 + lh, z0 + lh + 0.6, r - 0.7, 'steel', { n: 24, fine: true, exv: [0, 0, i * 3.2 + 1.6] }));
  });
  const zt = 1.4 + layers.length * (lh + 0.6);
  out.push(zc(cx, cy, zt, zt + 1.4, r, 'card', { n: 24, exv: [0, 0, layers.length * 3.2] }));
  return out;
}
/* Tare working: a machine on a plinth, a dial on its face, a gear beside it, a lamp on top */
type Machine = { prims: Prim[]; dial: V2; gear: V2; dr: number; y0: number; top: number; x0: number; x1: number; y1: number };
function machine(x0: number, y0: number, x1: number, y1: number, h: number): Machine {
  const dial: V2 = [x0 + 0.3 * (x1 - x0), 0.56 * h], gear: V2 = [x1 - 0.24 * (x1 - x0), 0.5 * h], dr = Math.min(4.2, 0.24 * (x1 - x0));
  const prims = [
    box(x0 - 1, y0 - 1, 0, x1 + 1, y1 + 1, 1.6, 'iron'),
    box(x0, y0, 1.6, x1, y1, h, 'card'),
    box(x0 + 1, y0 + 1, h, x1 - 1, y1 - 1, h + 1.2, 'steel', { exv: [0, 0, 3] }),
    cyl([dial[0], y0, dial[1]], [dial[0], y0 - 0.5, dial[1]], dr + 0.7, 'steel', { n: 24, exv: [0, -5, 0] }),
    cyl([dial[0], y0 - 0.5, dial[1]], [dial[0], y0 - 0.8, dial[1]], dr, 'card', { n: 24, exv: [0, -5, 0], marks: [{ n: [0, -1, 0], cls: 'mk', pts: onFront(y0 - 0.8, ring(dial[0], dial[1], dr - 0.9, dr - 0.3, 0, 330, 30)) }] }),
  ];
  return { prims, dial, gear, dr, y0, top: h + 1.2, x0, x1, y1 };
}
function machineDyn(m: Machine, ang: number, hand: number, lit: boolean): Prim[] {
  const g = m.gear, gr = 0.62 * m.dr, out = [cyl([g[0], m.y0, g[1]], [g[0], m.y0 - 1, g[1]], gr, 'steel', { n: 16, exv: [0, -5, 0] })];
  for (let i = 0; i < 8; i++) {
    const a = ang + i * Math.PI / 4, c = Math.cos(a), s = Math.sin(a), w = 0.55, r0 = gr - 0.4, r1 = gr + 1.1;
    const P = (rr: number, ww: number): V2 => [g[0] + rr * s + ww * c, g[1] + rr * c - ww * s];
    out.push(wedge([P(r0, -w), P(r1, -w * 0.7), P(r1, w * 0.7), P(r0, w)], m.y0 - 1, m.y0, 'steel', { exv: [0, -5, 0], fine: true }));
  }
  out.push(cyl([g[0], m.y0 - 1, g[1]], [g[0], m.y0 - 1.5, g[1]], 0.7, 'iron', { n: 10, exv: [0, -5, 0], fine: true }));
  const d = m.dial, hl = m.dr - 1;
  out.push(cyl([d[0], m.y0 - 0.8, d[1]], [d[0], m.y0 - 1.1, d[1]], 0.5, 'rubber', { n: 10, exv: [0, -5, 0], fine: true, marks: [{ n: [0, -1, 0], cls: 'mk-dark', pts: [[[d[0], m.y0 - 1.1, d[1]], [d[0] + hl * Math.sin(hand), m.y0 - 1.1, d[1] + hl * Math.cos(hand)]]] }] }));
  out.push(zc(m.x1 - 3, m.y0 + 3, m.top, m.top + 1.3, 1.1, lit ? 'ok' : 'steel', { n: 12, exv: [0, 0, 3] }));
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
/* what you bring: a wallet standing up, cards showing at the top, a clasp, and a name tag with your mark */
function walletForm(x0: number, y0: number, x1: number, y1: number, hh: number): Prim[] {
  const tag = [x0 + 2, y0 - 0.9, hh * 0.6, x0 + 9.5, y0 - 0.6, hh * 0.86];
  return [
    box(x0 + 1.6, y0 + 1.6, hh - 1, x1 - 4.5, y0 + 3.4, hh + 2.6, 'card', { exv: [0, 0, 3] }),
    box(x0 + 4.4, y0 + 3.6, hh - 1, x1 - 1.6, y0 + 5.2, hh + 1.6, 'steel', { exv: [0, 0, 2.2] }),
    box(x0, y0, 0, x1, y1, hh, 'iron'),
    box(x0 - 0.2, y0 - 0.6, hh * 0.42, x1 + 0.2, y0, hh + 0.2, 'rubber', { exv: [0, -2.5, 0] }),
    cyl([x1 - 3.2, y0 - 0.6, hh * 0.5], [x1 - 3.2, y0 - 1.3, hh * 0.5], 1.1, 'steel', { n: 14, fine: true, exv: [0, -2.5, 0] }),
    box(tag[0], tag[1], tag[2], tag[3], tag[4], tag[5], 'card', { fine: true, exv: [0, -2.5, 0], marks: [
      { n: [0, -1, 0], cls: 'mk-dark', pts: [[[tag[0] + 1, tag[1], tag[5] - 1.1], [tag[3] - 1.6, tag[1], tag[5] - 1.1]]] },
      { n: [0, -1, 0], cls: 'mk-lite', pts: [[[tag[0] + 1, tag[1], tag[2] + 1.1], [tag[3] - 2.8, tag[1], tag[2] + 1.1]]] }] }),
  ];
}
/* an outside source: a block on its own plinth, a band on top, its emblem on the front */
function sourceForm(x0: number, y0: number, x1: number, y1: number, hh: number, emblem: V3[][]): Prim[] {
  return [box(x0 - 1, y0 - 1, 0, x1 + 1, y1 + 1, 1.6, 'iron'),
    box(x0, y0, 1.6, x1, y1, hh, 'card', { marks: [{ n: [0, -1, 0], cls: 'mk-dark', pts: emblem }] }),
    box(x0 - 0.6, y0 - 0.6, hh, x1 + 0.6, y1 + 0.6, hh + 2.6, 'iron', { exv: [0, 0, 3] })];
}
const solanaEmblem = (x0: number, y: number, x1: number, hh: number): V3[][] => [0.66, 0.52, 0.38].map((f, i) => {
  const z = f * hh, d = (i - 1) * 1.6, a = x0 + 3.5 + d, b = x1 - 3.5 + d;
  return [[a, y, z - 1.2], [b, y, z - 1.2], [b - 1.2, y, z + 1.2], [a - 1.2, y, z + 1.2], [a, y, z - 1.2]] as V3[];
});
const candleEmblem = (x0: number, y: number, x1: number, hh: number): V3[][] => {
  const out: V3[][] = [], n = 4, w = (x1 - x0 - 6) / n, lv = [[0.36, 0.5, 0.3, 0.56], [0.44, 0.58, 0.38, 0.64], [0.42, 0.52, 0.36, 0.6], [0.5, 0.68, 0.46, 0.74]];
  for (let i = 0; i < n; i++) {
    const c = x0 + 3 + w * (i + 0.5), q = lv[i];
    out.push([[c, y, q[2] * hh], [c, y, q[3] * hh]]);
    out.push([[c - 1, y, q[0] * hh], [c + 1, y, q[0] * hh], [c + 1, y, q[1] * hh], [c - 1, y, q[1] * hh], [c - 1, y, q[0] * hh]]);
  }
  return out;
};
/* what you get: a sheet standing in a tray, its corner folded, a title line and text lines on its face */
function sheetForm(x0: number, x1: number, y: number, hh: number): Prim[] {
  const top = 1.6 + hh;
  return [box(x0 - 1.5, y - 2, 0, x1 + 1.5, y + 3, 1.6, 'iron'),
    box(x0, y, 1.6, x1, y + 0.6, top, 'card', { exv: [0, 0, 3], marks: [
      { n: [0, -1, 0], cls: 'mk-dark', pts: [[[x0 + 1.6, y, top - 2.6], [x0 + 0.55 * (x1 - x0), y, top - 2.6]]] },
      { n: [0, -1, 0], cls: 'mk-lite', pts: [0.34, 0.24].map((f) => [[x0 + 1.6, y, 1.6 + f * hh], [x1 - 1.6, y, 1.6 + f * hh]] as V3[]) }] }),
    wedge([[x1 - 3.2, top], [x1, top - 3.2], [x1 - 3.2, top - 3.2]], y - 0.2, y, 'steel', { fine: true, exv: [0, 0, 3] })];
}

/* ---------- where things stand ---------- */
const WAL = [-104, 20, -88, 30, 11], SOL = [-70, 14, -54, 32], CGB = [-16, 76, 2, 92];
const CMP = machine(-24, 12, 4, 34, 16);
const REP = { x0: 18, x1: 32, y: 22, h: 18 }, PLN = { x0: 50, x1: 64, y: 8, h: 15 }, SAVED = { x: 62, y: 44, r: 8 };
/* the stack's layers are its form (one layer per saved wallet), not a count */
const SAVED_LAYERS = ['A saved wallet: one layer each', 'Private until you share a link', 'Kept while you use it'];
const SAVED_TOP = 1.4 + SAVED_LAYERS.length * (3.2 + 0.6) + 1.4;

/* the paths, in the order the trade uses them; each is drawn when the later of its two parts is placed */
export const PIPES: Record<string, V2[]> = {
  walletSol: [[-88, 25], [-70, 25]],
  solTare: [[-54, 23], [-24, 23]],
  cgTare: [[-7, 76], [-7, 34]],
  tareReport: [[4, 23], [16.5, 23]],
  reportPlan: [[33.5, 21.5], [40, 21.5], [40, 8.5], [48.5, 8.5]],
  reportSaved: [[33.5, 24], [44, 24], [44, 44], [54, 44]],
};
const PIPE_BY: Record<string, string> = { walletSol: 'solana', solTare: 'compare', cgTare: 'compare', tareReport: 'report', reportPlan: 'plan', reportSaved: 'saved' };
export type PartRef = { n: number; id: string; ex: V3 };
export const FLOW: PartRef = { n: 0, id: 'flow', ex: [0, 0, 0] }, ZONE: PartRef = { n: 0, id: 'zone', ex: [0, 0, 0] };
export const FLOWS = Object.keys(PIPES).map((k) => ({ id: k, by: PIPE_BY[k], prims: pipe(PIPES[k]) }));
export type Zone = { id: string; by: string; name: string; plate?: number[]; dashed?: number[]; prims?: Prim[]; lab?: V3; dir?: V2; quiet?: boolean };
export const ZONES: Zone[] = [
  { id: 'tare', by: 'compare', name: 'Tare', plate: [-30, -4, 76, 58], prims: [box(-30, -4, -1.4, 76, 58, 0, 'steel')], lab: [-30, -4, 0], dir: [-0.2, 1] },
  { id: 'solana', by: 'solana', name: 'Outside', dashed: [-76, 8, -48, 38], quiet: true },
  { id: 'coingecko', by: 'coingecko', name: 'Outside', dashed: [-22, 70, 8, 98], quiet: true },
  { id: 'you', by: 'wallet', name: 'You', dashed: [-110, 12, -82, 38], lab: [-110, 12, 0], dir: [-0.2, 1] },
];
export const FLOOR = { cx: -16, cy: 40, rx: 84, ry: 44, x0: -114, x1: 80 };
export const DIMS: [number, number, string][] = [[-110, -82, 'You'], [-76, -48, 'Outside'], [-30, 76, 'Tare']];
export const READOUT: V3 = [REP.x0 + 3, REP.y - 0.3, 1.6 + REP.h * 0.55];
/* marks on the model where a promise applies: one or two words, no sentence */
export const NOTES = [{ id: 'reads', by: 'compare', at: [-39, 23, PZ + PH] as V3, dir: [0.15, 1] as V2, text: 'Reads only' }];

/* ---------- words for figures ---------- */
/** Percent of the trade, 2 decimals; a part under 0.01% says so rather than print 0.00%. */
export const pct = (bps: number) => (bps > 0 && bps < 1 ? 'under 0.01%' : pctBps(bps));
export const sureWord = (g: string | null | undefined) => (g ? sure(g).toLowerCase() : '');
const sideWord = (s: string) => (s === 'sell' ? 'sell' : 'buy');
const tradeName = (t: Trade) => `${num(t.size_sol, t.size_sol < 10 ? 2 : 1)} SOL of ${t.symbol ?? 'a token'}`;

/* ---------- the parts ---------- */
export const KIND: Record<string, string> = { bring: 'What you bring', source: 'Outside source', working: 'Tare working', get: 'What you get', store: 'Where records are kept' };
export type Pose = {
  t: number; phase: 'build' | 'life'; step: string; i: number; k: number; built: Record<string, number>; spin: number; hand: number;
  item: V3 | null; others: V3[]; active: string | null; shown: boolean; planned: boolean; split: [number, number, number];
};
export type Part = {
  n: number; id: string; kind: string; name: string; short: string; at: string; does: string; words: string;
  use: { action: string; href: string; where: string };
  live: (f: Facts) => [string, string][];
  ex: V3; lab: V3; labDir: V2; rest: V3; prims: Prim[]; dyn?: (p: Pose) => Prim[];
};
export const PARTS: Part[] = [
  { n: 1, id: 'wallet', kind: 'bring', name: 'Your wallet', short: 'Your wallet', at: 'your wallet',
    does: 'Where your trades start. Tare needs only its address.',
    words: 'Paste your wallet’s address and Tare reads the trades it made. Tare never asks for your key and never moves anything.',
    use: { action: 'Paste your wallet', href: '#/start', where: 'Check a wallet' },
    live: (f) => [...(f.label ? [[f.demo === false ? 'Wallet' : 'In the example', f.label] as [string, string]] : []), ...(f.swaps != null ? [['Trades it made', num(f.swaps)] as [string, string]] : [])],
    ex: [-8, 0, 4], lab: [-96, 22, 14], labDir: [-0.5, -1], rest: [-96, 25, 16.5],
    prims: walletForm(WAL[0], WAL[1], WAL[2], WAL[3], WAL[4]) },
  { n: 2, id: 'solana', kind: 'source', name: 'Solana', short: 'Solana', at: 'Solana',
    does: 'Where every trade is recorded, for anyone to read.',
    words: 'Every trade you make is written to Solana’s public record. Tare reads your wallet’s trades from there, and writes nothing back.',
    use: { action: 'See where the data comes from', href: '#/sources', where: 'Where the data comes from' },
    live: (f) => [...(f.txsRead != null ? [[f.demo === false ? 'Transactions read' : 'Transactions read for the example', num(f.txsRead)] as [string, string]] : []), ...(f.days ? [['Days covered', num(f.days)] as [string, string]] : [])],
    ex: [-6, 0, 4], lab: [-62, 23, 22.6], labDir: [-0.3, -1], rest: [-62, 23, 25],
    prims: sourceForm(SOL[0], SOL[1], SOL[2], SOL[3], 20, solanaEmblem(SOL[0], SOL[1], SOL[2], 20)) },
  { n: 3, id: 'coingecko', kind: 'source', name: 'Market trades from CoinGecko', short: 'CoinGecko', at: 'CoinGecko',
    does: 'What everyone else got in the same pool, second by second.',
    words: 'For each of your trades, Tare needs the trades other people made in the same pool at the same moment. They come from CoinGecko. Data by CoinGecko API.',
    use: { action: 'See where the data comes from', href: '#/sources', where: 'Where the data comes from' },
    live: (f) => (f.shareA != null ? [['Trades priced very sure', `${num(f.shareA * 100)}%`]] : []),
    ex: [0, 6, 4], lab: [-7, 84, 22.6], labDir: [-0.3, -1], rest: [-7, 84, 25],
    prims: sourceForm(CGB[0], CGB[1], CGB[2], CGB[3], 20, candleEmblem(CGB[0], CGB[1], CGB[2], 20)) },
  { n: 4, id: 'compare', kind: 'working', name: 'Tare comparing', short: 'Tare comparing', at: 'Tare',
    does: 'Sets your price beside the fair price, and splits the gap.',
    words: 'Tare puts your price beside the price other people got just before you. The gap is your cost. It splits the gap three ways: your size moving the price, the price moving while you waited, and fees and tips.',
    use: { action: 'How sure are these numbers?', href: '#/costs', where: 'What it cost' },
    live: (f) => [...(f.priced != null ? [['Trades compared', num(f.priced)] as [string, string]] : []), ...(f.leftOut != null ? [['Left out, each with the reason', num(f.leftOut)] as [string, string]] : [])],
    ex: [0, 0, 8], lab: [-10, 23, 17.2], labDir: [0.2, -1], rest: [-10, 23, 20],
    prims: CMP.prims, dyn: (p) => machineDyn(CMP, p.spin, p.hand, p.active === 'compare') },
  { n: 5, id: 'report', kind: 'get', name: 'Your cost report', short: 'Your cost report', at: 'your cost report',
    does: 'What every trade cost you, and why.',
    words: 'Every trade with its cost in SOL and as a percent of the trade, split three ways, with how sure each number is.',
    use: { action: 'See what it cost', href: '#/costs', where: 'What it cost' },
    live: (f) => [
      ...(f.costSol != null && f.swaps != null ? [[f.demo === false ? 'All your trades' : 'In the example', `${sol(f.costSol)} in costs, ${num(f.swaps)} trades`] as [string, string]] : []),
      ...(f.trade ? [['One trade', `${pct(f.trade.cost_bps)}, ${sureWord(f.trade.grade)}`] as [string, string]] : []),
    ],
    ex: [0, -3, 8], lab: [25, 22, 1.6 + REP.h], labDir: [0.1, -1], rest: [25, 21, 1.6 + REP.h + 2.4],
    prims: sheetForm(REP.x0, REP.x1, REP.y, REP.h),
    dyn: (p) => {
      const sp = p.split, tot = sp[0] + sp[1] + sp[2] || 1, W2 = REP.x1 - REP.x0 - 3.2, y = REP.y - 0.35, z = 1.6 + REP.h * 0.5;
      let x = REP.x0 + 1.6;
      return (['berry1', 'berry2', 'berry3'] as const).map((mat, i) => {
        const w = W2 * sp[i] / tot, b = box(x, y, z, x + Math.max(0.3, w - (i < 2 ? 0.4 : 0)), REP.y, z + 2.2, p.shown ? mat : 'steel', { fine: true, exv: [0, 0, 3] });
        x += w; return b;
      });
    } },
  { n: 6, id: 'saved', kind: 'store', name: 'Your saved reports', short: 'Saved reports', at: 'your saved reports',
    does: 'Keeps each wallet’s report, so you can come back to it.',
    words: 'Sign in and Tare keeps a report for each wallet you save. Each layer is one wallet. A report stays private unless you share a link.',
    use: { action: 'Save this wallet', href: '#/account', where: 'Account' },
    live: (f) => [['Who can see a saved report', 'You, and whoever you give a link'], ...(f.saved != null ? [['Wallets you keep', num(f.saved)] as [string, string]] : [])],
    ex: [0, 0, 4], lab: [SAVED.x, SAVED.y, SAVED_TOP], labDir: [0.4, -1], rest: [SAVED.x, SAVED.y, SAVED_TOP + 2.4],
    prims: store(SAVED.x, SAVED.y, SAVED.r, SAVED_LAYERS, 3.2) },
  { n: 7, id: 'plan', kind: 'get', name: 'Your next-trade plan', short: 'Next-trade plan', at: 'your next-trade plan',
    does: 'What your next trade would cost, before you make it.',
    words: 'Pick a token and a size. Tare estimates the cost from what trades like it cost, and shows a size, or a split, that costs less.',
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
];
export const PART_BY: Record<string, Part> = Object.fromEntries(PARTS.map((p) => [p.id, p]));

/* ---------- the journey: the build, then one trade's life ---------- */
export type Step = {
  id: string; part: string; short: string; name: string; phase: 'build' | 'life'; len: number; path?: string; others?: string;
  words: (f: Facts) => string; i: number; n: number; t0: number; t1: number;
};
type StepIn = Omit<Step, 'phase' | 'i' | 'n' | 't0' | 't1' | 'len' | 'words'> & { len?: number; words: string | ((f: Facts) => string) };
const BUILD_IN: StepIn[] = [
  { id: 'b-wallet', part: 'wallet', short: 'Wallet', name: 'Your wallet', words: 'You bring your wallet. Its address is all Tare needs.' },
  { id: 'b-solana', part: 'solana', short: 'Solana', name: 'Solana', words: 'Solana, where every trade is recorded.' },
  { id: 'b-coingecko', part: 'coingecko', short: 'CoinGecko', name: 'Market trades from CoinGecko', words: 'Market trades from CoinGecko: what everyone else got.' },
  { id: 'b-compare', part: 'compare', short: 'Tare', name: 'Tare comparing', words: 'Tare, comparing. Everything on the plate is Tare.' },
  { id: 'b-report', part: 'report', short: 'Report', name: 'Your cost report', words: 'Your cost report comes out of it.' },
  { id: 'b-saved', part: 'saved', short: 'Saved', name: 'Your saved reports', words: 'Your saved reports keep it, if you sign in.' },
  { id: 'b-plan', part: 'plan', short: 'Plan', name: 'Your next-trade plan', words: 'Your next-trade plan learns from it.' },
];
const LIFE_IN: StepIn[] = [
  { id: 'trade', part: 'wallet', short: 'Trade', name: 'You make a trade', len: 1.1,
    words: (f) => (f.trade ? `You ${sideWord(f.trade.side)} ${tradeName(f.trade)} from your wallet.` : 'You make a trade from your wallet.') },
  { id: 'recorded', part: 'solana', short: 'Recorded', name: 'Recorded on Solana', len: 1.4, path: 'walletSol', words: 'The trade is written to Solana’s public record.' },
  { id: 'found', part: 'compare', short: 'Found', name: 'Tare finds it', len: 1.2, path: 'solTare', words: 'Tare finds it from your address alone.' },
  { id: 'compared', part: 'compare', short: 'Compared', name: 'Compared', len: 1.7, others: 'cgTare', words: 'Tare sets it beside other people’s trades in the same pool, in the same second.' },
  { id: 'split', part: 'compare', short: 'Split', name: 'Split three ways', len: 1.2,
    words: (f) => (f.trade
      ? `Your size moved the price ${pct(f.trade.impact_bps)}, timing ${pct(f.trade.timing_bps)}, fees and tips ${pct(f.trade.fees_bps)}.`
      : 'The gap is split three ways: your size moving the price, timing, and fees and tips.') },
  { id: 'report', part: 'report', short: 'Report', name: 'In your cost report', len: 1.2, path: 'tareReport',
    words: (f) => (f.trade ? `It lands in your cost report: ${pct(f.trade.cost_bps)}, ${sureWord(f.trade.grade)}.` : 'It lands in your cost report, with how sure the number is.') },
  { id: 'next', part: 'plan', short: 'Next trade', name: 'Your next trade', len: 1.3, path: 'reportPlan',
    words: (f) => (f.trade && f.three != null
      ? `It helps size your next trade: the same ${sideWord(f.trade.side)} in 3 pieces would cost about ${sol(f.three, 3)}.`
      : 'It helps size your next trade, in one piece or in smaller ones.') },
];
const mk = (s: StepIn, phase: 'build' | 'life'): Step => ({ ...s, phase, len: s.len ?? 0.8, words: typeof s.words === 'string' ? (() => s.words as string) : s.words, i: 0, n: 0, t0: 0, t1: 0 });
export const BUILD = BUILD_IN.map((s) => mk(s, 'build'));
export const LIFE_STEPS = LIFE_IN.map((s) => mk(s, 'life'));
export const STEPS = [...BUILD, ...LIFE_STEPS];
let tt = 0;
STEPS.forEach((s, i) => { s.i = i; s.n = i + 1; s.t0 = tt; tt += s.len; s.t1 = tt; });
export const TOTAL = tt;
export const BUILD_END = BUILD[BUILD.length - 1].t1;
const TRAVEL = 0.62, ITEM_Z = PZ + PH + 1.5;
const ez = (x: number) => (x < 0 ? 0 : x > 1 ? 1 : x * x * (3 - 2 * x));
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

/** pose(t): how far each part is built, where the trade is, which part works on it, how far the gear has turned. */
export function pose(t: number, split: [number, number, number] = [1, 1, 1]): Pose {
  const s = stepAt(t), k = Math.max(0, Math.min(1, (t - s.t0) / s.len));
  const built: Record<string, number> = {};
  BUILD.forEach((b) => { built[b.part] = t >= b.t1 ? 1 : t <= b.t0 ? 0 : Math.min(1, (t - b.t0) / (b.len * 0.85)); });
  const past = (id: string) => s.i > idx(id) || (s.id === id && k >= TRAVEL);
  const lt = Math.max(0, t - BUILD_END);
  const out: Pose = { t, phase: s.phase, step: s.id, i: s.i, k, built, spin: lt * 1.9, hand: lt * 0.75, item: null, others: [], active: null, shown: past('report'), planned: past('next'), split };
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
export const NEVER = 'Tare only reads. It never holds your key or trades for you.';
/* the words that open in place when they show in the Guide's sentences */
export const MARKED = ['fair price', 'pool', 'timing', 'fees and tips', 'left out', 'how sure', 'slippage', 'priority fee', 'sample wallet', 'share link'];
export const WORDS: Record<string, [string, string][]> = {
  'Cost words': [
    ['cost', 'How much worse your price was than the fair price, as a percent of the trade and in SOL.'],
    ['fair price', 'The price other people got in the same pool just before your trade, from CoinGecko.'],
    ['your size moving the price', 'How far your own trade pushed the pool’s price. A bigger trade in a smaller pool moves it more.'],
    ['timing', 'How far the price moved between the fair price and the moment your trade landed.'],
    ['fees and tips', 'The pool’s fee, Solana’s fee, any priority fee and any tip. Read exactly from your trade.'],
    ['how sure', 'Very sure: other trades landed within seconds of yours. Fairly sure: within a minute. Rough: from the minute’s average price.'],
    ['left out', 'A trade Tare could not price. It is listed with the reason and is in no total.'],
  ],
  'Market words': [
    ['trade', 'One swap of one token for another, in one transaction.'], ['pool', 'One market where two tokens trade against each other.'],
    ['exchange', 'The program that ran your trade, such as Raydium, Orca or pump.fun.'], ['slippage', 'The worst price you agree to accept when you send a trade.'],
    ['priority fee', 'An extra fee you pay Solana to have a trade included sooner.'], ['tip', 'A payment to a block builder for faster inclusion.'],
  ],
  'Your record': [
    ['closed trade', 'A buy you have since sold.'], ['profit and loss', 'What you made or lost, after costs.'],
    ['simple rule', '"Sell everything 2 hours after each buy." A yardstick for your own selling.'], ['exit plan', 'Your own list of steps for selling a token. Tare never acts on it.'],
    ['limit', 'A number you set: largest size, share of a pool, daily loss or price impact.'], ['practice mode', 'Plan a trade estimates and never sends. On from the start.'],
  ],
  'Your account': [
    ['address', 'A wallet’s public name on Solana. Anyone can read what it did. It is not a key.'],
    ['sign in', 'Proving a wallet is yours by signing a message in it. It is not a trade and costs nothing.'],
    ['share link', 'A read-only link to one wallet’s report. It expires, and you can take it back.'],
    ['sample wallet', 'A made-up wallet with a month of trades, so you can try Tare without your own.'],
  ],
};
export const DEF: Record<string, string> = Object.fromEntries(Object.values(WORDS).flat().map(([w, d]) => [w, d]));
