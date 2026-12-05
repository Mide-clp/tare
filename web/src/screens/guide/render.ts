/**
 * The Guide's drawing engine (ported from the prototype's js/screens/guide.js). One 3D model of convex primitives
 * (model.ts) is posed by t, projected by a small camera, sorted by a painter's order and painted as plain SVG with
 * three tones per material from one light at the top left. No 3D library. The drawing sheet (front view, plan, a small
 * isometric, parts list, title block) is the same model drawn as an engineer would.
 *
 * It writes SVG elements straight into the host svg: the picture is redrawn every frame while the journey plays,
 * which is cheaper outside Svelte's reactivity. render() returns the label anchors; placeLabels() sets them in HTML
 * over the drawing so they stay one size at any zoom.
 */
import * as G from './model';
import type { Pose, Prim, V3, V2, PartRef, Part } from './model';

const D = Math.PI / 180;
export const W = 420, H = 297;
const FR = { x0: 20, y0: 10, x1: 410, y1: 287 };
type R = { x0: number; y0: number; x1: number; y1: number };
const R_FRONT: R = { x0: 28, y0: 30, x1: 262, y1: 140 }, R_PLAN: R = { x0: 28, y0: 150, x1: 262, y1: 282 };
const R_ISO: R = { x0: 272, y0: 16, x1: 404, y1: 158 }, R_MAIN: R = { x0: 0, y0: 0, x1: W, y1: H };
export type ViewId = 'iso' | 'front' | 'top' | 'drawing';
export const VIEWS: Record<ViewId, { th: number; ph: number; name: string }> = {
  iso: { th: -35 * D, ph: 42 * D, name: '3D' }, front: { th: 0, ph: 0, name: 'Front' }, top: { th: 0, ph: 90 * D, name: 'Top' }, drawing: { th: 0, ph: 0, name: 'Drawing' },
};
export const isoTh = (hand: boolean) => (hand ? -38 : -35) * D;
export const clamp = (v: number, a: number, b: number) => Math.max(a, Math.min(b, v));
export const frac = (t: number, a: number, b: number) => clamp((t - a) / Math.max(1e-6, b - a), 0, 1);
const norm = (v: V3): V3 => { const l = Math.hypot(v[0], v[1], v[2]) || 1; return [v[0] / l, v[1] / l, v[2] / l]; };
const dot = (a: V3, b: V3) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2];
const add = (a: V3, b: V3): V3 => [a[0] + b[0], a[1] + b[1], a[2] + b[2]];
const sub = (a: V3, b: V3): V3 => [a[0] - b[0], a[1] - b[1], a[2] - b[2]];
const mul = (a: V3, k: number): V3 => [a[0] * k, a[1] * k, a[2] * k];
const cross = (a: V3, b: V3): V3 => [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]];
const LH = (() => { const l = Math.hypot(0.5, 0.6); return [-0.5 / l, -0.6 / l]; })(); // the light, seen from above: from the front left
/* pulled apart: how far the parts move out, and how far a part's own pieces move off it */
const SPREAD = 2.2, LIFT = 1.6;
const f1 = (n: number) => (Math.round(n * 100) / 100).toString();

const NS = 'http://www.w3.org/2000/svg';
type Attrs = Record<string, string | number | null | undefined>;
function s(tag: string, attrs: Attrs = {}, ...kids: (Node | string)[]): SVGElement {
  const e = document.createElementNS(NS, tag);
  for (const [k, v] of Object.entries(attrs)) if (v != null) e.setAttribute(k, String(v));
  for (const c of kids) e.append(c);
  return e;
}

/* ---------- geometry: a primitive to vertices, faces and edges ---------- */
type Face = { i: number[]; n: V3; smooth?: boolean };
type Edge = { a: number; b: number; f: number[]; smooth?: boolean };
type Solid = { V: V3[]; F: Face[]; E: Edge[] };
function solid(pr: Prim): Solid {
  const V: V3[] = [], F: Face[] = [];
  if (pr.box) {
    const [x0, y0, z0, x1, y1, z1] = pr.box;
    V.push([x0, y0, z0], [x1, y0, z0], [x1, y1, z0], [x0, y1, z0], [x0, y0, z1], [x1, y0, z1], [x1, y1, z1], [x0, y1, z1]);
    F.push({ i: [0, 1, 5, 4], n: [0, -1, 0] }, { i: [2, 3, 7, 6], n: [0, 1, 0] }, { i: [3, 0, 4, 7], n: [-1, 0, 0] }, { i: [1, 2, 6, 5], n: [1, 0, 0] }, { i: [4, 5, 6, 7], n: [0, 0, 1] }, { i: [3, 2, 1, 0], n: [0, 0, -1] });
  } else if (pr.cyl) {
    const { a, b, r, n } = pr.cyl, w = norm(sub(b, a)), u = norm(cross(Math.abs(w[2]) < 0.9 ? [0, 0, 1] : [1, 0, 0], w)), v = cross(w, u);
    for (let k = 0; k < 2; k++) for (let i = 0; i < n; i++) { const g = i / n * 2 * Math.PI; V.push(add(k ? b : a, add(mul(u, r * Math.cos(g)), mul(v, r * Math.sin(g))))); }
    for (let i = 0; i < n; i++) { const j = (i + 1) % n, m = (i + 0.5) / n * 2 * Math.PI; F.push({ i: [i, j, n + j, n + i], n: add(mul(u, Math.cos(m)), mul(v, Math.sin(m))), smooth: true }); }
    const top: number[] = [], bot: number[] = [];
    for (let i = 0; i < n; i++) { top.push(n + i); bot.push(n - 1 - i); }
    F.push({ i: top, n: w }, { i: bot, n: mul(w, -1) });
  } else if (pr.wedge) {
    const { xz, y0, y1 } = pr.wedge, m = xz.length, cx = xz.reduce((q, p) => q + p[0], 0) / m, cz = xz.reduce((q, p) => q + p[1], 0) / m;
    xz.forEach((q) => V.push([q[0], y0, q[1]])); xz.forEach((q) => V.push([q[0], y1, q[1]]));
    const fr: number[] = [], bk: number[] = [];
    for (let i = 0; i < m; i++) { fr.push(i); bk.push(2 * m - 1 - i); }
    F.push({ i: fr, n: [0, -1, 0] }, { i: bk, n: [0, 1, 0] });
    for (let i = 0; i < m; i++) {
      const j = (i + 1) % m, A = xz[i], B = xz[j];
      let nn = norm([B[1] - A[1], 0, -(B[0] - A[0])]);
      if (nn[0] * ((A[0] + B[0]) / 2 - cx) + nn[2] * ((A[1] + B[1]) / 2 - cz) < 0) nn = mul(nn, -1);
      F.push({ i: [i, j, m + j, m + i], n: nn });
    }
  }
  const map = new Map<string, Edge>();
  F.forEach((f, fi) => f.i.forEach((a, k) => {
    const b = f.i[(k + 1) % f.i.length], key = a < b ? a + '_' + b : b + '_' + a;
    if (!map.has(key)) map.set(key, { a, b, f: [] });
    map.get(key)!.f.push(fi);
  }));
  const E = [...map.values()];
  E.forEach((e) => { e.smooth = e.f.length === 2 && !!F[e.f[0]].smooth && !!F[e.f[1]].smooth; });
  return { V, F, E };
}

/* ---------- camera and painter's order ---------- */
type Cam = { P: (v: V3) => V2; c: V3 };
function camera(th: number, ph: number): Cam {
  const ct = Math.cos(th), st = Math.sin(th), cp = Math.cos(ph), sp = Math.sin(ph);
  return { P: (v) => { const xr = v[0] * ct - v[1] * st, yr = v[0] * st + v[1] * ct; return [xr, -v[2] * cp - yr * sp]; }, c: [-cp * st, -cp * ct, sp] };
}
type Item = { part: Part | PartRef; pr: Prim; bp: number; V: V3[]; N: V3[]; F: Face[]; E: Edge[]; marks: { n: V3; cls: string; pts: V3[][] }[] | null };
type Placed = { it: Item; P: V2[]; bb: [number, number, number, number]; d: number; vis: boolean[]; next: Placed[]; deg: number };
/* > 0 when b is in front of a, < 0 when a is in front of b, 0 when no face plane separates them */
function ahead(a: Item, b: Item, c: V3): number {
  for (let k = 0; k < 2; k++) {
    const A = k ? b : a, B = k ? a : b;
    for (let fi = 0; fi < A.F.length; fi++) {
      const n = A.N[fi], dc = dot(n, c);
      if (Math.abs(dc) < 1e-4) continue;
      const p0 = A.V[A.F[fi].i[0]];
      let out = true;
      for (let i = 0; i < B.V.length; i++) if (dot(n, sub(B.V[i], p0)) < -0.02) { out = false; break; }
      if (out) return (dc > 0 ? 1 : -1) * (k ? -1 : 1);
    }
  }
  return 0;
}
function order(items: Item[], cam: Cam): Placed[] {
  const W2: Placed[] = items.map((it) => {
    const P = it.V.map(cam.P);
    let x0 = 1e9, y0 = 1e9, x1 = -1e9, y1 = -1e9, d = 0;
    P.forEach((q) => { x0 = Math.min(x0, q[0]); x1 = Math.max(x1, q[0]); y0 = Math.min(y0, q[1]); y1 = Math.max(y1, q[1]); });
    it.V.forEach((v) => { d += dot(v, cam.c); });
    return { it, P, bb: [x0, y0, x1, y1], d: d / it.V.length, vis: it.N.map((n) => dot(n, cam.c) > 1e-4), next: [], deg: 0 };
  });
  for (let i = 0; i < W2.length; i++) for (let j = i + 1; j < W2.length; j++) {
    const A = W2[i], B = W2[j];
    if (A.bb[2] < B.bb[0] - 0.01 || B.bb[2] < A.bb[0] - 0.01 || A.bb[3] < B.bb[1] - 0.01 || B.bb[3] < A.bb[1] - 0.01) continue;
    const r = ahead(A.it, B.it, cam.c);
    if (r > 0) { A.next.push(B); B.deg++; } else if (r < 0) { B.next.push(A); A.deg++; }
  }
  const out: Placed[] = [], left = new Set(W2);
  while (left.size) {
    let pick: Placed | null = null;
    for (const w of left) if (w.deg === 0 && (!pick || w.d < pick.d)) pick = w;
    if (!pick) for (const w of left) if (!pick || w.d < pick.d) pick = w; // a cycle: the farthest goes first
    left.delete(pick!); out.push(pick!); pick!.next.forEach((w) => { w.deg--; });
  }
  return out;
}
function bounds(ws: Placed[]): R {
  let x0 = 1e9, y0 = 1e9, x1 = -1e9, y1 = -1e9;
  ws.forEach((w) => { x0 = Math.min(x0, w.bb[0]); y0 = Math.min(y0, w.bb[1]); x1 = Math.max(x1, w.bb[2]); y1 = Math.max(y1, w.bb[3]); });
  return { x0, y0, x1, y1 };
}
type Fit = { k: number; ox: number; oy: number; M: (q: V2) => V2 };
function fitInto(b: R, Rr: R, pad: number, k0?: number): Fit {
  const k = k0 || Math.min((Rr.x1 - Rr.x0 - 2 * pad) / (b.x1 - b.x0), (Rr.y1 - Rr.y0 - 2 * pad) / (b.y1 - b.y0));
  const ox = Rr.x0 + (Rr.x1 - Rr.x0 - (b.x1 - b.x0) * k) / 2 - b.x0 * k, oy = Rr.y0 + (Rr.y1 - Rr.y0 - (b.y1 - b.y0) * k) / 2 - b.y0 * k;
  return { k, ox, oy, M: (q) => [ox + q[0] * k, oy + q[1] * k] };
}

/* ---------- line helpers in sheet units ---------- */
function prefix(pts: V2[], f: number, closed?: boolean): string {
  if (f <= 0 || pts.length < 2) return '';
  const P = closed ? pts.concat([pts[0]]) : pts;
  let L = 0; const seg: number[] = [];
  for (let i = 1; i < P.length; i++) { const l = Math.hypot(P[i][0] - P[i - 1][0], P[i][1] - P[i - 1][1]); seg.push(l); L += l; }
  let want = L * Math.min(1, f), d = 'M' + f1(P[0][0]) + ' ' + f1(P[0][1]);
  for (let i = 1; i < P.length && want > 0; i++) {
    const l = seg[i - 1];
    if (l <= want) { d += 'L' + f1(P[i][0]) + ' ' + f1(P[i][1]); want -= l; }
    else { const k = want / l; d += 'L' + f1(P[i - 1][0] + (P[i][0] - P[i - 1][0]) * k) + ' ' + f1(P[i - 1][1] + (P[i][1] - P[i - 1][1]) * k); want = 0; }
  }
  return f >= 1 && closed ? d + 'Z' : d;
}
const line = (g: Element, pts: V2[], f: number, cls: string, closed?: boolean) => { const d = prefix(pts, f, closed); if (d) g.appendChild(s('path', { d, class: cls })); };
const txt = (g: Element, x: number, y: number, str: string, cls?: string, anchor?: string) => { const e = s('text', { x: f1(x), y: f1(y), class: cls || 'g-t', 'text-anchor': anchor || 'start' }, str); g.appendChild(e); return e; };
const poly = (pts: V2[]) => 'M' + pts.map((q) => f1(q[0]) + ' ' + f1(q[1])).join('L') + 'Z';
function arrowHead(g: Element, a: V2, b: V2, sz?: number) {
  const ang = Math.atan2(b[1] - a[1], b[0] - a[0]), l = sz || 2.2;
  g.appendChild(s('path', { class: 'g-ah', d: `M${f1(b[0])} ${f1(b[1])}L${f1(b[0] - l * Math.cos(ang - 0.35))} ${f1(b[1] - l * Math.sin(ang - 0.35))}L${f1(b[0] - l * Math.cos(ang + 0.35))} ${f1(b[1] - l * Math.sin(ang + 0.35))}Z` }));
}
function hull(pts: V2[]): V2[] {
  const P = pts.slice().sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  if (P.length < 3) return P;
  const cr = (o: V2, a: V2, b: V2) => (a[0] - o[0]) * (b[1] - o[1]) - (a[1] - o[1]) * (b[0] - o[0]), lo: V2[] = [], up: V2[] = [];
  P.forEach((p) => { while (lo.length >= 2 && cr(lo[lo.length - 2], lo[lo.length - 1], p) <= 0) lo.pop(); lo.push(p); });
  for (let i = P.length - 1; i >= 0; i--) { const p = P[i]; while (up.length >= 2 && cr(up[up.length - 2], up[up.length - 1], p) <= 0) up.pop(); up.push(p); }
  return lo.slice(0, -1).concat(up.slice(0, -1));
}
/* ---------- materials: three tones from one light at the top left ---------- */
function tone(mat: string, n: V3, f: number | null): string {
  let c: string;
  if (n[2] > 0.55) c = `var(--m-${mat}-1)`;
  else if (n[2] < -0.55) c = `var(--m-${mat}-3)`;
  else {
    const hl = Math.hypot(n[0], n[1]) || 1, sh = (n[0] * LH[0] + n[1] * LH[1]) / hl, p = Math.round(clamp((sh + 0.75) / 1.5, 0, 1) * 20) * 5;
    c = p >= 100 ? `var(--m-${mat}-2)` : p <= 0 ? `var(--m-${mat}-3)` : `color-mix(in oklch, var(--m-${mat}-2) ${p}%, var(--m-${mat}-3))`;
  }
  return f != null && f < 1 ? `color-mix(in oklch, ${c} ${Math.round(f * 100)}%, var(--bg-card))` : c;
}

function sheetFrame(g: Element) {
  line(g, [[0, 0], [W, 0], [W, H], [0, H]], 1, 'g-narrow', true);
  line(g, [[FR.x0, FR.y0], [FR.x1, FR.y0], [FR.x1, FR.y1], [FR.x0, FR.y1]], 1, 'g-wide', true);
  const cols = 8, rows = 6, cw = (FR.x1 - FR.x0) / cols, rh = (FR.y1 - FR.y0) / rows;
  for (let i = 0; i <= cols; i++) {
    const x = FR.x0 + i * cw;
    line(g, [[x, FR.y0], [x, FR.y0 - 4]], 1, 'g-narrow'); line(g, [[x, FR.y1], [x, FR.y1 + 4]], 1, 'g-narrow');
    if (i < cols) { txt(g, x + cw / 2, FR.y0 - 2.4, String(i + 1), 'g-zone', 'middle'); txt(g, x + cw / 2, FR.y1 + 7.2, String(i + 1), 'g-zone', 'middle'); }
  }
  for (let j = 0; j <= rows; j++) {
    const y = FR.y0 + j * rh;
    line(g, [[FR.x0, y], [FR.x0 - 6, y]], 1, 'g-narrow'); line(g, [[FR.x1, y], [FR.x1 + 6, y]], 1, 'g-narrow');
    if (j < rows) { txt(g, FR.x0 - 5.5, y + rh / 2 + 1.4, 'ABCDEF'[j], 'g-zone', 'middle'); txt(g, FR.x1 + 5, y + rh / 2 + 1.4, 'ABCDEF'[j], 'g-zone', 'middle'); }
  }
  ([[W / 2, 0, W / 2, FR.y0 + 5], [W / 2, H, W / 2, FR.y1 - 5], [0, H / 2, FR.x0 + 5, H / 2], [W, H / 2, FR.x1 - 5, H / 2]] as number[][]).forEach((m) => line(g, [[m[0], m[1]], [m[2], m[3]]], 1, 'g-wide'));
}
function titleBlock(g: Element, date: string) {
  const x0 = 272, y0 = 250, x1 = FR.x1, y1 = FR.y1;
  line(g, [[x0, y0], [x1, y0], [x1, y1], [x0, y1]], 1, 'g-wide', true);
  [[x0, 262, x1, 262], [x0, 274, x1, 274], [318, 262, 318, 287], [364, 262, 364, 287]].forEach((l) => line(g, [[l[0], l[1]], [l[2], l[3]]], 1, 'g-narrow'));
  const cell = (x: number, y: number, label: string, val: string, cls?: string) => { txt(g, x + 1.6, y + 3.6, label, 'g-tb-l'); txt(g, x + 1.6, y + 9.4, val, cls || 'g-tb-v'); };
  cell(x0, y0, 'Title', 'Tare, as you use it', 'g-tb-title');
  cell(x0, 262, 'Drawing', 'How Tare works'); cell(318, 262, 'Sheet', '1 of 1, A3'); cell(364, 262, 'Date', date);
  cell(x0, 274, 'Scale', 'Not to scale'); cell(318, 274, 'Parts', String(G.PARTS.length)); cell(364, 274, 'Projection', 'First angle');
  txt(g, x1 - 1.6, y0 + 3.6, 'Data by CoinGecko API', 'g-tb-l', 'end');
}
function partsList(g: Element) {
  const x0 = 272, x1 = FR.x1, rh = 6.2, yb = 250, cols = [x0, x0 + 9, x0 + 62], n = G.PARTS.length, ytop = yb - rh * (n + 1);
  line(g, [[x0, yb], [x0, ytop], [x1, ytop], [x1, yb]], 1, 'g-wide');
  for (let i = 1; i <= n; i++) line(g, [[x0, yb - rh * i], [x1, yb - rh * i]], 1, i === 1 ? 'g-wide' : 'g-narrow');
  cols.slice(1).forEach((x) => line(g, [[x, ytop], [x, yb]], 1, 'g-narrow'));
  const hy = yb - 2;
  txt(g, x0 + 1.6, hy, 'Item', 'g-tb-l'); txt(g, cols[1] + 1.6, hy, 'Part', 'g-tb-l'); txt(g, cols[2] + 1.6, hy, 'Kind', 'g-tb-l');
  G.PARTS.forEach((p, i) => { const y = yb - rh * (i + 1) - 2; txt(g, x0 + 4.5, y, String(p.n), 'g-tb-s', 'middle'); txt(g, cols[1] + 1.6, y, p.name, 'g-tb-s'); txt(g, cols[2] + 1.6, y, G.KIND[p.kind], 'g-tb-s'); });
}
const centreMark = (g: Element, c: V2, r: number) => { line(g, [[c[0] - r, c[1]], [c[0] + r, c[1]]], 1, 'g-centre'); line(g, [[c[0], c[1] - r], [c[0], c[1] + r]], 1, 'g-centre'); };
function dimLine(g: Element, A: V2, B: V2, off: number, label: string) {
  const dx = B[0] - A[0], dy = B[1] - A[1], L = Math.hypot(dx, dy) || 1, nx = -dy / L * off, ny = dx / L * off, gap = Math.sign(off) * 1.2;
  const A2: V2 = [A[0] + nx, A[1] + ny], B2: V2 = [B[0] + nx, B[1] + ny], gx = -dy / L * gap, gy = dx / L * gap, ox = -dy / L * 1.6 * Math.sign(off), oy = dx / L * 1.6 * Math.sign(off);
  line(g, [[A[0] + gx, A[1] + gy], [A2[0] + ox, A2[1] + oy]], 1, 'g-narrow'); line(g, [[B[0] + gx, B[1] + gy], [B2[0] + ox, B2[1] + oy]], 1, 'g-narrow'); line(g, [A2, B2], 1, 'g-narrow');
  arrowHead(g, B2, A2, 1.8); arrowHead(g, A2, B2, 1.8);
  const m: V2 = [(A2[0] + B2[0]) / 2, (A2[1] + B2[1]) / 2]; txt(g, m[0], m[1] - 1.2, label, 'g-dim', 'middle');
}

/* ---------- the scene: every primitive, posed and pulled apart ---------- */
const SOLIDS = new WeakMap<Prim, Solid>();
function scene(pose: Pose, ex: number, o: { flows?: boolean; zones?: boolean; life?: boolean } = {}): Item[] {
  const items: Item[] = [], B = pose.built || {}, bpOf = (id: string) => (B[id] == null ? 1 : B[id]);
  const put = (part: Part | PartRef, pr: Prim, off: V3, bp?: number) => {
    let g = SOLIDS.get(pr);
    if (!g) { g = solid(pr); SOLIDS.set(pr, g); }
    const o2 = pr.exv ? add(off, mul(pr.exv, ex * LIFT)) : off, X = (v: V3) => add(v, o2);
    items.push({ part, pr, bp: bp == null ? 1 : bp, V: g.V.map(X), N: g.F.map((f) => f.n), F: g.F, E: g.E, marks: pr.marks ? pr.marks.map((mk) => ({ n: mk.n, cls: mk.cls, pts: mk.pts.map((ln) => ln.map(X)) })) : null });
  };
  if (o.zones !== false) G.ZONES.forEach((z) => { const bp = bpOf(z.by); if (bp > 0) (z.prims || []).forEach((pr) => put(G.ZONE, pr, [0, 0, 0], bp)); });
  G.PARTS.forEach((p) => { const bp = bpOf(p.id); if (bp <= 0) return; const off = mul(p.ex, ex * SPREAD); p.prims.forEach((pr) => put(p, pr, off, bp)); if (p.dyn) p.dyn(pose).forEach((pr) => put(p, pr, off, bp)); });
  if (o.flows && ex < 0.05) G.FLOWS.forEach((f) => { const bp = bpOf(f.by); if (bp > 0) f.prims.forEach((pr) => put(G.FLOW, pr, [0, 0, 0], bp)); });
  if (o.life && ex < 0.05 && pose.phase === 'life') { if (pose.item) put(G.FLOW, G.itemPrim(pose.item), [0, 0, 0]); pose.others.forEach((c) => put(G.FLOW, G.otherPrim(c), [0, 0, 0])); }
  return items;
}

/* ---------- one view: the ordered items in one style (drawing: lines on paper; render: lit materials) ---------- */
function drawItems(g: Element, ws: Placed[], M: (q: V2) => V2, sty: 'drawing' | 'render', o: { cam: Cam; hidden?: boolean; sel?: number | null }) {
  const hidden: V2[][] = [];
  ws.forEach((w) => {
    const it = w.it, p = it.part, Q = w.P.map(M), dim = o.sel && p.n !== o.sel && p.id !== 'zone';
    const bp = it.bp == null ? 1 : it.bp, fill = sty === 'render' ? frac(bp, 0.45, 1) : 1, drawn = frac(bp, 0, 0.55);
    const gi = s('g', { 'data-part': p.n || null, class: dim ? 'is-dim' : null });
    g.appendChild(gi);
    if (it.pr.tip && sty === 'render') gi.appendChild(s('title', {}, it.pr.tip));
    it.F.forEach((f, fi) => {
      if (!w.vis[fi] || fill <= 0) return;
      const d = poly(f.i.map((i) => Q[i]));
      if (sty === 'drawing') gi.appendChild(s('path', { d, class: 'g-paper' }));
      else gi.appendChild(s('path', { d, class: 'g-face', style: 'fill:' + tone(it.pr.mat, it.N[fi], fill < 1 ? fill : null) }));
    });
    it.E.forEach((e) => {
      const nv = (w.vis[e.f[0]] ? 1 : 0) + (e.f.length > 1 && w.vis[e.f[1]] ? 1 : 0);
      if (nv === 0) { if (o.hidden && !e.smooth && !it.pr.fine && !it.pr.pipe) hidden.push([Q[e.a], Q[e.b]]); return; }
      if (e.smooth && nv === 2) return;
      const pth = prefix([Q[e.a], Q[e.b]], fill > 0 ? 1 : drawn);
      if (!pth) return;
      if (fill <= 0) { gi.appendChild(s('path', { d: pth, class: 'g-guide' })); return; }
      gi.appendChild(s('path', { d: pth, class: sty === 'render' ? 'g-re' : (it.pr.fine || it.pr.pipe ? 'g-narrow' : 'g-wide'), style: sty === 'render' ? `stroke:var(--m-${it.pr.mat}-e)` + (fill < 1 ? `;opacity:${f1(fill)}` : '') : null }));
    });
    if (it.marks && fill > 0.6) it.marks.forEach((mk) => { if (dot(mk.n, o.cam.c) <= 1e-4) return; mk.pts.forEach((ln) => line(gi, ln.map((v) => M(o.cam.P(v))), 1, 'g-' + mk.cls)); });
  });
  if (o.hidden) { const gh = s('g', { class: 'g-hidden-l' }); g.appendChild(gh); hidden.forEach((hh) => line(gh, [hh[0], hh[1]], 1, 'g-hidden')); }
}

/** What render() needs to know. */
export type St = { t: number; view: ViewId; th: number; ph: number; explode: number; off: Set<string>; sel: number | null; mix: { trade: G.Four; wallet: G.Four }; still: boolean; date: string; costLabel: string | null };
export type Label = { at: V2; dir: V2; len?: number; text: string; kind: 'readout' | 'state' | 'render' | 'note' | 'zone'; n: number; active?: boolean };
export type Out = { labels: Label[]; bounds?: R };

/* ---------- the drawing sheet: front view, plan, isometric, parts list, title block ---------- */
function drawSheet(root: Element, st: St, on: (id: string) => boolean) {
  const items = scene(G.pose(G.TOTAL, st.mix, st.still), 0, { flows: on('flows'), zones: false }), gS = s('g', { class: 'g-sheet' });
  root.appendChild(gS);
  if (on('sheet')) { sheetFrame(gS); titleBlock(gS, st.date); partsList(gS); }
  const cF = camera(0, 0), cP = camera(0, 90 * D), wF = order(items, cF), wP = order(items, cP), bF = bounds(wF), bP = bounds(wP);
  const k = Math.min((R_FRONT.x1 - R_FRONT.x0 - 16) / (bF.x1 - bF.x0), (R_FRONT.y1 - R_FRONT.y0 - 44) / (bF.y1 - bF.y0), (R_PLAN.x1 - R_PLAN.x0 - 16) / (bP.x1 - bP.x0), (R_PLAN.y1 - R_PLAN.y0 - 22) / (bP.y1 - bP.y0));
  const mF = fitInto(bF, { ...R_FRONT, y0: R_FRONT.y0 + 14, y1: R_FRONT.y1 - 16 }, 0, k), mP = fitInto(bP, R_PLAN, 0, k);
  mP.M = (q) => [mF.ox + q[0] * k, mP.oy + q[1] * k];
  const SF = (v: V3) => mF.M(cF.P(v)), SP = (v: V3) => mP.M(cP.P(v));
  const gF = s('g'); root.appendChild(gF); drawItems(gF, wF, mF.M, 'drawing', { cam: cF, hidden: on('hidden'), sel: st.sel });
  const gP = s('g'); root.appendChild(gP); drawItems(gP, wP, mP.M, 'drawing', { cam: cP, sel: st.sel });
  const gN = s('g'); root.appendChild(gN);
  line(gN, [SF([G.FLOOR.x0, 0, 0]), SF([G.FLOOR.x1, 0, 0])], 1, 'g-wide');
  txt(gN, R_FRONT.x0, R_FRONT.y0 - 2, 'Front view', 'g-view'); txt(gN, R_PLAN.x0, R_PLAN.y0 + 2, 'Plan', 'g-view');
  /* the Tare boundary and the outside zones, on the plan */
  G.ZONES.forEach((z) => {
    const r = (z.plate || z.dashed)!, pts = ([[r[0], r[1], 0], [r[2], r[1], 0], [r[2], r[3], 0], [r[0], r[3], 0]] as V3[]).map(SP);
    line(gN, pts, 1, z.plate ? 'g-narrow' : 'g-zone-l', true); txt(gN, pts[3][0] + 1, pts[3][1] + 3.6, z.name, 'g-lab');
  });
  if (on('centre')) G.PARTS.filter((p) => p.prims[1]?.cyl).forEach((p) => { const c = p.prims[1].cyl!.a; line(gN, [SF([c[0], c[1], -2]), SF([c[0], c[1], 32])], 1, 'g-centre'); centreMark(gN, SP([c[0], c[1], 0]), 9); });
  if (on('dims')) G.DIMS.forEach((d) => dimLine(gN, SF([d[0], 0, 0]), SF([d[1], 0, 0]), 9, d[2]));
  /* a small isometric for reference */
  const cI = camera(VIEWS.iso.th, VIEWS.iso.ph), wI = order(items, cI), mI = fitInto(bounds(wI), R_ISO, 6);
  drawItems(gN, wI, mI.M, 'drawing', { cam: cI, sel: st.sel }); txt(gN, R_ISO.x0, R_ISO.y1, '3D, for reference', 'g-view');
  /* balloons in one row above the front view, leaders down to a dot on each part */
  if (on('balloons')) {
    const yb = R_FRONT.y0 + 6, r = 3.4, ps = G.PARTS.map((p) => ({ p, a: SF(p.lab), c: [0, 0] as V2 })).sort((u, v) => u.a[0] - v.a[0]);
    let lastX = -1e9;
    ps.forEach((q) => { q.c = [Math.max(q.a[0], lastX + 2 * r + 1.2), yb]; lastX = q.c[0]; });
    ps.forEach(({ p, a, c }) => {
      const lit = !st.sel || st.sel === p.n;
      line(gN, [[c[0], c[1] + r], a], 1, 'g-narrow' + (lit ? '' : ' is-dim'));
      gN.appendChild(s('circle', { cx: f1(a[0]), cy: f1(a[1]), r: 0.7, class: 'g-dot' }));
      gN.appendChild(s('circle', { cx: f1(c[0]), cy: f1(c[1]), r, class: 'g-balloon' + (st.sel === p.n ? ' is-on' : '') + (lit ? '' : ' is-dim'), 'data-part': p.n }));
      txt(gN, c[0], c[1] + 1.2, String(p.n), 'g-balloon-t' + (st.sel === p.n ? ' is-on' : ''), 'middle');
    });
  }
}

/* ---------- the model at one state ---------- */
export type RenderOpts = { view?: ViewId; th?: number; ph?: number; detail?: boolean; fitB?: R; region?: R; pad?: number; compact?: boolean };
/** Draws the model (or the sheet) for st into svg. Returns the label anchors in sheet units, and the model's bounds. */
export function render(svg: SVGElement, st: St, o: RenderOpts = {}): Out {
  svg.replaceChildren();
  const on = (id: string) => !st.off.has(id), view = o.view || st.view;
  svg.appendChild(s('defs', {},
    s('filter', { id: 'gd-soft', x: '-20%', y: '-40%', width: '140%', height: '180%' }, s('feGaussianBlur', { stdDeviation: 2.4 })),
    s('filter', { id: 'gd-contact', x: '-20%', y: '-40%', width: '140%', height: '180%' }, s('feGaussianBlur', { stdDeviation: 0.9 }))));
  const root = s('g'); svg.appendChild(root);
  const out: Out = { labels: [] };
  if (view === 'drawing' && !o.detail) { drawSheet(root, st, on); return out; }

  const pose = G.pose(st.t, st.mix, st.still), ex = st.explode;
  const items = scene(pose, ex, { flows: on('flows'), life: on('life') });
  const cam = camera(o.th ?? st.th, o.ph ?? st.ph), ws = order(items, cam);
  const m = fitInto(o.fitB || bounds(ws), o.region || R_MAIN, o.pad ?? 30), S = (v: V3) => m.M(cam.P(v));
  const bb = bounds(ws);
  out.bounds = { x0: m.ox + bb.x0 * m.k, y0: m.oy + bb.y0 * m.k, x1: m.ox + bb.x1 * m.k, y1: m.oy + bb.y1 * m.k };

  /* the floor: soft contact shadows, and the dashed outside zones */
  const gFloor = s('g'); root.appendChild(gFloor);
  if (on('shadow')) {
    const gs = s('g', { class: 'g-shadow' }); gFloor.appendChild(gs);
    const fb = pose.built.compare ?? 1, F = G.FLOOR, ell: V2[] = [];
    for (let i = 0; i < 48; i++) { const a = i / 48 * Math.PI * 2; ell.push(S([F.cx + F.rx * Math.cos(a), F.cy + F.ry * Math.sin(a), 0])); }
    if (fb > 0) gs.appendChild(s('g', { style: fb < 1 ? 'opacity:' + f1(fb) : null }, s('path', { d: poly(ell), class: 'g-shadow-wide', filter: 'url(#gd-soft)' })));
    const gc = s('g', { filter: 'url(#gd-contact)' }); gs.appendChild(gc);
    items.forEach((it) => {
      if (it.part.id === 'zone' || it.pr.life || it.bp < 0.8) return;
      if (Math.min(...it.V.map((v) => v[2])) > 1.5) return;
      const fp = hull(it.V.map((v) => [v[0] + 1.2, v[1] + 1.6] as V2));
      gc.appendChild(s('path', { d: poly(fp.map((q) => S([q[0], q[1], 0]))), class: 'g-shadow-contact' }));
    });
  }
  if (on('zones') && !o.detail) G.ZONES.forEach((z) => {
    if (!z.dashed || !(pose.built[z.by] > 0.3)) return;
    const r = z.dashed;
    gFloor.appendChild(s('path', { d: poly(([[r[0], r[1], 0], [r[2], r[1], 0], [r[2], r[3], 0], [r[0], r[3], 0]] as V3[]).map(S)), class: 'g-zone-d' }));
  });

  const gM = s('g', { class: 'g-model is-render' }); root.appendChild(gM);
  drawItems(gM, ws.filter((w) => !w.it.pr.life), m.M, 'render', { cam, sel: st.sel });
  /* the trade, and the pool trades it is priced against, drawn last so they show even behind a part */
  const gL = s('g', { class: 'g-life' }); root.appendChild(gL);
  drawItems(gL, ws.filter((w) => w.it.pr.life), m.M, 'render', { cam });
  if (o.detail) return out;

  /* pulled apart: dashed trails from where each part sits */
  if (ex > 0.02) { const g = s('g'); root.appendChild(g); G.PARTS.forEach((p) => line(g, [S(p.lab), S(add(p.lab, mul(p.ex, ex * SPREAD)))], 1, 'g-phantom')); }

  /* labels, set in HTML by the overlay: one short name per part, the zones, the trade's state. When the trade has reached
     the review, the review's own label carries its cost; when the trade rests on a part, that part's label is lit. */
  const isBuilt = (id: string) => pose.built[id] == null || pose.built[id] >= 0.5;
  const life = on('life') && pose.phase === 'life', resting = life && ex < 0.05 ? pose.active : null;
  if (on('zones')) G.ZONES.forEach((z) => { if (z.quiet || (o.compact && z.id !== 'tare') || !isBuilt(z.by) || !z.lab) return; out.labels.push({ at: S(z.lab), dir: z.dir!, len: 8, text: z.name, kind: 'zone', n: 0 }); });
  if (on('labels')) G.PARTS.forEach((p) => {
    if (!isBuilt(p.id)) return;
    const cost = p.id === 'report' && life && pose.shown && !!st.costLabel;
    out.labels.push({ at: S(add(p.lab, mul(p.ex, ex * SPREAD))), dir: p.labDir, text: cost ? `${p.short}: ${st.costLabel}` : p.short, kind: cost ? 'readout' : 'render', n: p.n, active: resting === p.id });
  });
  if (on('labels') && ex < 0.05) G.NOTES.forEach((nt) => { if (isBuilt(nt.by)) out.labels.push({ at: S(nt.at), dir: nt.dir, len: 30, text: nt.text, kind: 'note', n: 0 }); });
  /* the trade's note travels with it; once it rests on a part, that part's label is lit instead */
  if (life && ex < 0.05 && pose.item && (!resting || !on('labels'))) {
    const sp = G.stepAt(st.t), p = G.PART_BY[sp.part];
    out.labels.push({ at: S(pose.item), dir: [0.8, -1], len: 44, text: sp.short, kind: 'state', n: p.n });
  }
  return out;
}

/** A part's close look: the model around one part, fitted into a 100 by 100 circle. */
export function renderDetail(svg: SVGElement, st: St, n: number, hand: boolean) {
  const th = isoTh(hand), ph = VIEWS.iso.ph, items = scene(G.pose(st.t, st.mix, st.still), 0, { flows: true, life: true }), cam = camera(th, ph), ws = order(items, cam);
  const mine = ws.filter((w) => w.it.part.n === n), b = bounds(mine), c = [(b.x0 + b.x1) / 2, (b.y0 + b.y1) / 2], r = Math.max(b.x1 - b.x0, b.y1 - b.y0) * 0.62 + 2;
  render(svg, { ...st, sel: null, explode: 0 }, { detail: true, view: 'iso', th, ph, fitB: { x0: c[0] - r, y0: c[1] - r, x1: c[0] + r, y1: c[1] + r }, region: { x0: 0, y0: 0, x1: 100, y1: 100 }, pad: 0 });
  svg.setAttribute('viewBox', '0 0 100 100');
}

/* ---------- labels: each tries its own direction first, then turns and reaches further, until it touches no other
   label and stays inside the card ---------- */
export type VB = { x: number; y: number; w: number; h: number };
export function placeLabels(overlay: HTMLElement, labels: Label[], vb: VB, box: { w: number; h: number }, sel: number | null) {
  overlay.replaceChildren();
  const ppu = box.w / vb.w, placed: R[] = [], M = 8, small = box.w < 600, top = small ? 30 : 36, pins: V2[] = [];
  const hit = (r: R) => placed.some((q) => r.x0 < q.x1 + 6 && q.x0 < r.x1 + 6 && r.y0 < q.y1 + 4 && q.y0 < r.y1 + 4) || pins.some((p) => p[0] > r.x0 - 3 && p[0] < r.x1 + 3 && p[1] > r.y0 - 3 && p[1] < r.y1 + 3);
  const prio = { readout: 0, state: 1, render: 2, note: 3, zone: 4 };
  const list = labels.map((L) => ({ ...L, ax: (L.at[0] - vb.x) * ppu, ay: (L.at[1] - vb.y) * ppu })).sort((a, b) => prio[a.kind] - prio[b.kind]);
  list.forEach((L) => { if (L.kind !== 'zone') pins.push([L.ax, L.ay]); });
  const el = (cls: string, text?: string) => { const e = document.createElement('span'); e.className = cls; if (text) e.textContent = text; return e; };
  list.forEach((L) => {
    const ax = L.ax, ay = L.ay, dim = !!(sel && L.n && L.n !== sel), bare = L.kind === 'zone';
    const lab = el('gd-lab is-' + L.kind + (dim ? ' is-dim' : '') + (L.active ? ' is-active' : ''), L.text);
    overlay.appendChild(lab);
    const lw = lab.offsetWidth, lh = lab.offsetHeight, base = (L.len || 34) * (small ? 0.6 : 1), a0 = Math.atan2(L.dir[1], L.dir[0]);
    const rectAt = (ang: number, len: number) => {
      const dx = Math.cos(ang), dy = Math.sin(ang), bx = ax + dx * len, by = ay + dy * len, side = dx < -0.38 ? 'l' : dx > 0.38 ? 'r' : dy < 0 ? 't' : 'b';
      let x0 = side === 'l' ? bx - lw : side === 'r' ? bx : bx - lw / 2, y0 = side === 't' ? by - lh : side === 'b' ? by : by - lh / 2;
      const sx = Math.max(M - x0, 0) - Math.max(x0 + lw - (box.w - M), 0), sy = Math.max(top - y0, 0) - Math.max(y0 + lh - (box.h - M), 0);
      x0 += sx; y0 += sy;
      return { x0, y0, x1: x0 + lw, y1: y0 + lh };
    };
    let best: R | null = null;
    const turns = [0, 0.5, -0.5, 1, -1, 1.6, -1.6, 2.4, -2.4, Math.PI];
    outer: for (let k = 0; k < 6; k++) for (const tn of turns) { const r = rectAt(a0 + tn, base + k * 16); if (!hit(r)) { best = r; break outer; } }
    if (!best) best = rectAt(a0, base);
    placed.push(best);
    lab.style.left = best.x0 + 'px'; lab.style.top = best.y0 + 'px';
    if (!bare) {
      const ex2 = clamp(ax, best.x0, best.x1), ey2 = clamp(ay, best.y0, best.y1), len = Math.hypot(ex2 - ax, ey2 - ay);
      if (len > 3) {
        const ld = el('gd-lead' + (dim ? ' is-dim' : ''));
        Object.assign(ld.style, { left: ax + 'px', top: ay + 'px', width: len + 'px', transform: `rotate(${Math.atan2(ey2 - ay, ex2 - ax)}rad)` });
        overlay.insertBefore(ld, overlay.firstChild);
      }
      const pin = el('gd-pin' + (dim ? ' is-dim' : ''));
      Object.assign(pin.style, { left: ax + 'px', top: ay + 'px' });
      overlay.appendChild(pin);
    }
  });
}

/** The model's bounds at a view, as large as it gets when pulled apart, for fitting the view box. */
export function modelBounds(st: St, th: number, ph: number): R {
  const tmp = document.createElementNS(NS, 'svg') as SVGElement;
  const r0 = render(tmp, { ...st, explode: 0, t: G.TOTAL }, { th, ph }).bounds!, r1 = render(tmp, { ...st, explode: 1, t: G.TOTAL }, { th, ph }).bounds!;
  return { x0: Math.min(r0.x0, r1.x0), y0: Math.min(r0.y0, r1.y0), x1: Math.max(r0.x1, r1.x1), y1: Math.max(r0.y1, r1.y1) };
}
export const DRAWING_BOX = { all: { x: -6, y: -6, w: W + 12, h: H + 12 }, front: { x: R_FRONT.x0 - 4, y: R_FRONT.y0 - 8, w: R_FRONT.x1 - R_FRONT.x0 + 8, h: R_FRONT.y1 - R_FRONT.y0 + 12 } };

/* ---------- a tween: from, to, ms, studio easing; returns cancel ---------- */
const studio = (t: number) => 1 - Math.pow(1 - t, 4);
export function tween(from: number[], to: number[], ms: number, reduced: boolean, cb: (v: number[]) => void): () => void {
  if (reduced || ms <= 0) { cb(to); return () => {}; }
  let t0 = 0, raf = 0, dead = false;
  const step = (now: number) => {
    if (dead) return;
    if (!t0) t0 = now;
    const t = Math.min(1, (now - t0) / ms), e = studio(t);
    cb(from.map((f, i) => f + (to[i] - f) * e));
    if (t < 1) raf = requestAnimationFrame(step);
  };
  raf = requestAnimationFrame(step);
  return () => { dead = true; cancelAnimationFrame(raf); };
}
