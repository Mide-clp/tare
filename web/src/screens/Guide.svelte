<!--
  How it works (#/guide), HANDOFF sections 1, 4, 6 and 7 and "Changes since approval"; prototype js/screens/guide.js,
  js/guide-model.js and css/guide.css; words in docs/GUIDE.md; frames FR30 to FR34.
  Tare as a user meets it: seven parts named from the user's side, placed one at a time on an empty sheet, then one
  real trade from the report in view travels through them. The drawing is plain SVG (guide/render.ts) of the model in
  guide/model.ts, posed by t, the place in the journey. Play, scrub, step and reduced motion all move t.
  The slim Guide (HANDOFF, 5 Dec): the trade ends signed in your own wallet, at the stamp beside it.
  Under the drawing, one line: "Tare only reads. Every trade is signed by you, in your own wallet.", the CoinGecko
  attribution, and All terms (the glossary dialog).
  Reads GET /api/guide/live?wallet= (swaps, swaps_priced, swaps_left_out, share_grade_a, txs_read, window, label),
  GET /api/wallets/{id}/swaps?status=priced (the trade traced through), GET /api/wallets/{id}/costs (totals: cost_sol
  and its four parts), GET /api/wallets/{id}/trips (totals.result_sol, what the buys since sold made, as on Review)
  and, only once the next-trade plan shows, POST /api/plan/estimate for that trade in one piece and in three.
  Params: ?t=, ?part=<id or number>, ?explode=1, ?view=front|top|drawing, ?off=<layers>, ?motion=reduced.
  Keys: Space play; arrows step (Shift pans); Home, End; 1 2 3 views; D drawing; J K parts; E pull apart; L layers;
  + - 0 zoom and fit; Esc closes.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { Button, CoinGeckoAttribution } from '@platform/ui/components';
  import { ui } from '@platform/ui/context';
  import Expand from '@lucide/svelte/icons/expand';
  import Shrink from '@lucide/svelte/icons/shrink';
  import Layers from '@lucide/svelte/icons/layers';
  import EyeOff from '@lucide/svelte/icons/eye-off';
  import Page from '../lib/components/Page.svelte';
  import Icon from '../lib/components/Icon.svelte';
  import { api, ApiError, seg, type Rows } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { router } from '../lib/router.svelte';
  import { shell } from '../lib/shell/shell.svelte';
  import { reducedMotion } from '../lib/theme.svelte';
  import { dayMonth, num } from '../lib/format';
  import * as G from './guide/model';
  import { pct, sureWord, type Facts, type Four, type Trade } from './guide/model';
  import { getTrips } from './wallet/data';
  import {
    VIEWS, DRAWING_BOX, W, clamp, frac, isoTh, modelBounds, placeLabels, render, renderDetail, tween,
    type Label, type St, type VB, type ViewId,
  } from './guide/render';
  import Say from './guide/Say.svelte';
  import './guide/guide.css';

  const hand = new MediaQuery('(width < 1024px)', false);
  const q0 = router.route.query;
  // #/guide?term=<glossary key> (a help tip's link opened in a new tab) opens All terms at that word.
  if (q0.has('term')) queueMicrotask(() => (shell.terms = q0.get('term') ?? ''));
  const reduced = q0.get('motion') === 'reduced' || (q0.get('motion') !== 'full' && reducedMotion());

  // ---- live figures --------------------------------------------------------------------------------------------------
  type GuideLive = {
    wallet: string; label: string | null; swaps: number; swaps_priced: number; swaps_left_out: number; share_grade_a: number | null;
    txs_read: number; window_from: string | null; window_to: string | null; data_label: string | null; stopped: boolean; practice_mode: boolean;
  };
  type SwapRow = Trade & { status: string; impact_timing_joined: boolean };
  type Costs = { totals: { cost_sol: number; swaps: number; impact_sol: number; timing_sol: number; impact_timing_joined_sol: number } | null; range?: { from: string; to: string } };
  type Estimate = { enough?: boolean; cost_sol?: number; split?: { cost_sol: number } };

  let live = $state<GuideLive | null>(null);
  let liveErr = $state<string | null>(null);
  let trade = $state<Trade | null>(null);
  let costSol = $state<number | null>(null);
  let walletParts = $state<Four | null>(null);
  let reviewSol = $state<number | null>(null);
  // the dates each figure covers: the review reaches further back than the cost (180 days against the report's 30)
  let reviewDates = $state(''), costDates = $state('');
  let est = $state<{ one: number; three: number } | null>(null);
  let estTried = '';
  let n = $state(0); // bumps on Try again

  /** The sample's date, said as sample data: "Sample data, recorded on 3 December 2026." (PRODUCT-VOICE section 6). */
  const dataLine = $derived.by(() => {
    const l = live?.data_label;
    if (!l) return null;
    return /^Recorded on /.test(l) ? `Sample data, recorded on ${l.slice('Recorded on '.length)}.` : `${l}.`;
  });
  const walletId = $derived(session.loaded ? (session.wallet?.id ?? 'demo') : null);
  $effect(() => {
    void n;
    const id = walletId;
    if (!id) return;
    const ctl = new AbortController(), o = { signal: ctl.signal };
    liveErr = null;
    untrack(() => { if (live && live.wallet !== id) { live = null; trade = null; costSol = null; walletParts = null; reviewSol = null; est = null; } });
    api.get<GuideLive>(`/api/guide/live?wallet=${seg(id)}`, o)
      .then((l) => { live = l; })
      .catch((e) => { if ((e as Error).name !== 'AbortError') liveErr = e instanceof ApiError ? e.message : 'Tare did not answer. Try again.'; });
    api.get<Rows<SwapRow>>(`/api/wallets/${seg(id)}/swaps?status=priced&limit=500`, o)
      .then((r) => { trade = pickTrade(r.rows); }).catch(() => {});
    api.get<Costs>(`/api/wallets/${seg(id)}/costs`, o)
      .then((c) => {
        const x = c.totals;
        costSol = x?.cost_sol ?? null;
        costDates = c.range ? `${dayMonth(c.range.from)} to ${dayMonth(c.range.to)}` : '';
        // fees and tips: the rest of the trading cost once the slippage parts are taken out, as What it cost counts them
        walletParts = x ? [x.impact_sol, x.timing_sol, x.impact_timing_joined_sol, Math.max(0, x.cost_sol - x.impact_sol - x.timing_sol - x.impact_timing_joined_sol)].map((v) => Math.max(0, v || 0)) as Four : null;
      }).catch(() => {});
    getTrips(id, '', ctl.signal)
      .then((r) => { reviewSol = r.totals.closed > 0 ? r.totals.result_sol : null; reviewDates = `${dayMonth(r.range.from)} to ${dayMonth(r.range.to)}`; }).catch(() => {});
    return () => ctl.abort();
  });
  /** The trade traced through: one whose three parts are all costs, very sure if any is, a sell if any is, the largest. */
  function pickTrade(rows: SwapRow[]): Trade | null {
    const ok = rows.filter((r) => r.status === 'priced' && r.cost_bps > 0 && !r.impact_timing_joined);
    const clean = ok.filter((r) => r.impact_bps > 0 && r.timing_bps > 0 && r.fees_bps > 0);
    const pool = clean.length ? clean : ok;
    const score = (r: SwapRow) => (r.grade === 'A' ? 4 : r.grade === 'B' ? 2 : 0) + (r.side === 'sell' ? 1 : 0);
    return [...pool].sort((a, b) => score(b) - score(a) || b.size_sol - a.size_sol)[0] ?? null;
  }
  const facts = $derived<Facts>({
    demo: session.wallet ? session.wallet.demo : true,
    label: live?.label ?? null, swaps: live?.swaps, priced: live?.swaps_priced, leftOut: live?.swaps_left_out, shareA: live?.share_grade_a,
    txsRead: live?.txs_read,
    days: live?.window_from && live?.window_to ? Math.max(1, Math.round((+new Date(live.window_to) - +new Date(live.window_from)) / 864e5)) : null,
    costSol, reviewSol, reviewDates, costDates, trade, one: est?.one ?? null, three: est?.three ?? null,
  });
  const split = $derived<[number, number, number]>(trade ? [Math.max(0, trade.impact_bps), Math.max(0, trade.timing_bps), Math.max(0, trade.fees_bps)] : [1, 1, 1]);
  // the parts the model shows: the trade's own (no not-sure-which part: the trade traced through is one Tare could split)
  // and the wallet's, for the review's face
  const mix = $derived<{ trade: Four; wallet: Four }>({
    trade: trade ? [split[0], split[1], 0, split[2]] : G.FOUR_EVEN,
    wallet: walletParts && walletParts.some((v) => v > 0) ? walletParts : G.FOUR_EVEN,
  });
  const costLabel = $derived(trade ? `trading cost ${pct(trade.cost_bps)}` : null);

  // ---- the journey and the view --------------------------------------------------------------------------------------
  const VIEW_IDS: ViewId[] = ['iso', 'front', 'top', 'drawing'];
  const viewTh = (v: ViewId) => (v === 'iso' ? isoTh(hand.current) : VIEWS[v].th);
  const view0: ViewId = VIEW_IDS.includes(q0.get('view') as ViewId) ? (q0.get('view') as ViewId) : 'iso';
  let view = $state<ViewId>(view0);
  let th = $state(viewTh(view0)), ph = $state(VIEWS[view0].ph);
  const t0 = Number(q0.get('t'));
  let t = $state(q0.get('t') != null && Number.isFinite(t0) ? clamp(t0, 0, G.TOTAL) : G.TOTAL);
  let explode = $state(q0.get('explode') ? 1 : 0);
  let off = $state<string[]>((q0.get('off') ?? '').split(',').filter((x) => G.LAYERS.some((l) => l.id === x)));
  const partQ = q0.get('part');
  const partN = partQ ? (Number(partQ) || G.PART_BY[partQ]?.n || 0) : 0;
  let sel = $state<number | null>(partN >= 1 && partN <= G.PARTS.length ? partN : null);
  let playing = $state(false);
  let partsOpen = $state(false), layersOpen = $state(false);
  let termOpen = $state<string | null>(null);

  const step = $derived(G.stepAt(t));
  const stepWords = (s: G.Step) => (s.phase === 'build' ? `The build, ${s.i + 1} of ${G.BUILD.length}` : `One trade, ${s.i - G.BUILD.length + 1} of ${G.LIFE_STEPS.length}`);
  const picked = $derived(sel ? G.PARTS[sel - 1] : null);
  const date = (() => { const d = new Date(); return `${d.getDate()} ${['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'][d.getMonth()]} ${d.getFullYear()}`; })();

  // a meaning left open closes when the panel shows something else
  $effect(() => { void step; void sel; untrack(() => { termOpen = null; }); });

  // the estimate for the next-trade plan, only once it shows; kept for this tab so the Guide asks once
  $effect(() => {
    const tr = trade, id = walletId;
    if (!tr || !id || !(step.id === 'next' || sel === G.PART_BY.plan.n)) return;
    const key = `tare.guide.est.${id}.${tr.signature}`;
    if (estTried === key) return;
    estTried = key;
    try { const kept = sessionStorage.getItem(key); if (kept) { est = JSON.parse(kept); return; } } catch { /* no storage */ }
    api.post<Estimate>('/api/plan/estimate', { mint: tr.mint, side: tr.side, size_sol: tr.size_sol })
      .then((r) => {
        if (!r.enough || r.cost_sol == null || !r.split) return;
        est = { one: r.cost_sol, three: r.split.cost_sol };
        try { sessionStorage.setItem(key, JSON.stringify(est)); } catch { /* no storage */ }
      }).catch(() => { /* the words go without the figure */ });
  });

  // ---- painting ------------------------------------------------------------------------------------------------------
  let sheetEl = $state<HTMLDivElement>();
  let svgEl = $state<SVGSVGElement>();
  let overEl = $state<HTMLDivElement>();
  let detailEl = $state<SVGSVGElement>();
  let vb: VB | null = null;
  let labels: Label[] = [];
  let fitCache: { key: string; b: { x0: number; y0: number; x1: number; y1: number } } | null = null;
  let cancelView: (() => void) | null = null, cancelEx: (() => void) | null = null, cancelVB: (() => void) | null = null;

  const stNow = (): St => ({ t, view, th, ph, explode, off: new Set(off), sel, mix, still: reduced, date, costLabel });
  function sheetBox() { const r = sheetEl?.getBoundingClientRect(); return { w: Math.max(10, r?.width ?? 10), h: Math.max(10, r?.height ?? 10) }; }
  function aspect(b: VB): VB {
    const box = sheetBox(), ar = box.w / box.h;
    if (b.w / b.h > ar) { const nh = b.w / ar; return { x: b.x, y: b.y - (nh - b.h) / 2, w: b.w, h: nh }; }
    const nw = b.h * ar; return { x: b.x - (nw - b.w) / 2, y: b.y, w: nw, h: b.h };
  }
  function fitBox(): VB {
    if (view === 'drawing') return aspect(hand.current ? DRAWING_BOX.front : DRAWING_BOX.all);
    const key = view + (hand.current ? ':hand' : '');
    if (!fitCache || fitCache.key !== key) fitCache = { key, b: modelBounds(stNow(), viewTh(view), VIEWS[view].ph) };
    const b = fitCache.b, padX = (b.x1 - b.x0) * (hand.current ? 0.01 : 0.05), padY = (b.y1 - b.y0) * (hand.current ? 0.06 : 0.12);
    return aspect({ x: b.x0 - padX, y: b.y0 - padY, w: b.x1 - b.x0 + 2 * padX, h: b.y1 - b.y0 + 2 * padY });
  }
  function applyVB() {
    if (!svgEl || !overEl || !vb) return;
    const b = sheetBox();
    svgEl.setAttribute('width', String(b.w)); svgEl.setAttribute('height', String(b.h));
    svgEl.setAttribute('viewBox', `${vb.x} ${vb.y} ${vb.w} ${vb.h}`);
    placeLabels(overEl, labels, vb, b, sel);
  }
  // every change of the pose, the view or the layers redraws the model
  $effect(() => {
    const st = stNow();
    void hand.current;
    if (!svgEl) return;
    untrack(() => {
      if (!vb) vb = fitBox();
      labels = render(svgEl!, st, { compact: hand.current }).labels;
      applyVB();
    });
  });
  // a part's close look, redrawn when the part or the step changes
  $effect(() => {
    const p = sel, s = step;
    void s; void mix;
    if (!p || !detailEl) return;
    untrack(() => renderDetail(detailEl!, stNow(), p, hand.current));
  });
  $effect(() => {
    if (!sheetEl) return;
    const ro = new ResizeObserver(() => { fitCache = null; vb = fitBox(); applyVB(); });
    ro.observe(sheetEl);
    return () => ro.disconnect();
  });
  $effect(() => () => { playing = false; cancelAnimationFrame(raf); cancelView?.(); cancelEx?.(); cancelVB?.(); });

  // ---- moving t ------------------------------------------------------------------------------------------------------
  let raf = 0, last = 0;
  const save = () => router.setQuery({ t: t >= G.TOTAL ? null : t.toFixed(2) });
  function seek(v: number, keep = false) { t = clamp(v, 0, G.TOTAL); if (keep) save(); }
  function stepBy(d: number) {
    pause();
    const s = G.stepAt(t);
    if (d > 0) seek(t < G.endOf(s) - 1e-3 ? G.endOf(s) : G.endOf(G.STEPS[s.i + 1] ?? s), true);
    else seek(t > s.t0 + 0.05 && s.i > 0 ? G.endOf(G.STEPS[s.i - 1]) : G.endOf(G.STEPS[Math.max(0, s.i - 1)]), true);
  }
  function tick(now: number) {
    if (!playing) return;
    const dt = last ? Math.min(0.05, (now - last) / 1000) : 0;
    last = now; t = Math.min(G.TOTAL, t + dt);
    if (t >= G.TOTAL) { pause(); router.setQuery({ t: null }); return; }
    raf = requestAnimationFrame(tick);
  }
  function play() {
    if (reduced) { stepBy(1); return; }
    if (view === 'drawing') setView('iso');
    if (explode > 0.5) toggleExplode();
    if (t >= G.TOTAL - 1e-3) t = 0;
    playing = true; last = 0; raf = requestAnimationFrame(tick);
  }
  function pause() { if (!playing) return; playing = false; cancelAnimationFrame(raf); save(); }
  const togglePlay = () => (playing ? pause() : play());

  // ---- the camera ----------------------------------------------------------------------------------------------------
  function tweenVB(to: VB, ms = 300) {
    cancelVB?.();
    if (!vb || reduced) { vb = to; applyVB(); return; }
    cancelVB = tween([vb.x, vb.y, vb.w, vb.h], [to.x, to.y, to.w, to.h], ms, reduced, (v) => { vb = { x: v[0], y: v[1], w: v[2], h: v[3] }; applyVB(); });
  }
  function setView(id: ViewId) {
    if (id === view) return;
    const from = view;
    view = id; fitCache = null; cancelView?.();
    router.setQuery({ view: id === 'iso' ? null : id });
    const a = [th, ph], b = [viewTh(id), VIEWS[id].ph];
    if (id === 'drawing' || from === 'drawing' || reduced) { th = b[0]; ph = b[1]; vb = fitBox(); return; }
    cancelView = tween(a, b, 600, reduced, (v) => { th = v[0]; ph = v[1]; });
    tweenVB(fitBox(), 600);
  }
  function toggleExplode() {
    if (view === 'drawing') return;
    const v = explode > 0.5 ? 0 : 1;
    cancelEx?.(); router.setQuery({ explode: v ? 1 : null });
    cancelEx = tween([explode], [v], 600, reduced, (x) => { explode = x[0]; });
  }
  function zoom(f: number, at?: [number, number]) {
    if (!vb) return;
    const c = at ?? [vb.x + vb.w / 2, vb.y + vb.h / 2], w = clamp(vb.w / f, 30, W * 1.6);
    tweenVB({ x: c[0] - (c[0] - vb.x) * (w / vb.w), y: c[1] - (c[1] - vb.y) * (w / vb.w), w, h: vb.h * (w / vb.w) });
  }
  function fit() { fitCache = null; tweenVB(fitBox()); }
  function pan(dx: number, dy: number) { if (!vb) return; tweenVB({ ...vb, x: vb.x + dx * vb.w * 0.12, y: vb.y + dy * vb.h * 0.12 }, 160); }

  // ---- parts and layers ----------------------------------------------------------------------------------------------
  let panelEl = $state<HTMLElement>();
  function select(p: number | null, focus = false) {
    sel = p || null;
    router.setQuery({ part: sel ? G.PARTS[sel - 1].id : null });
    if (focus && sel && hand.current) requestAnimationFrame(() => panelEl?.querySelector<HTMLElement>('.gd-dh button')?.focus());
  }
  function toggleLayer(id: string) {
    off = off.includes(id) ? off.filter((x) => x !== id) : [...off, id];
    router.setQuery({ off: off.join(',') || null });
  }
  let sideEl = $state<HTMLElement>();
  function toggleLayers(v?: boolean) {
    layersOpen = v ?? !layersOpen;
    if (layersOpen) requestAnimationFrame(() => sideEl?.querySelector<HTMLElement>('.gd-ly-b')?.focus());
  }
  let partsBtn = $state<HTMLElement>();
  function openParts(v: boolean, focusLayers = false) {
    partsOpen = v;
    if (v) requestAnimationFrame(() => sideEl?.querySelector<HTMLElement>(focusLayers ? '.gd-ly-b' : '.gd-pt')?.focus());
    else partsBtn?.focus();
  }

  // ---- pointer: wheel zooms about the cursor, drag pans, a click on a part picks it ----------------------------------
  function onwheel(e: WheelEvent) {
    if (!vb || !svgEl) return;
    e.preventDefault();
    const r = svgEl.getBoundingClientRect(), sc = vb.w / r.width, at = [vb.x + (e.clientX - r.left) * sc, vb.y + (e.clientY - r.top) * sc];
    const f = Math.exp(-e.deltaY * 0.0015), w = clamp(vb.w / f, 30, W * 1.6);
    vb = { x: at[0] - (at[0] - vb.x) * (w / vb.w), y: at[1] - (at[1] - vb.y) * (w / vb.w), w, h: vb.h * (w / vb.w) };
    applyVB();
  }
  $effect(() => {
    if (!sheetEl) return;
    const el = sheetEl;
    el.addEventListener('wheel', onwheel, { passive: false });
    return () => el.removeEventListener('wheel', onwheel);
  });
  function ondown(e: PointerEvent) {
    if (!vb || !svgEl || !sheetEl) return;
    const hit = (e.target as Element).closest?.('[data-part]');
    const r = svgEl.getBoundingClientRect(), sc = vb.w / r.width, x0 = e.clientX, y0 = e.clientY, v0 = { ...vb };
    let moved = false;
    const el = sheetEl;
    const mv = (ev: PointerEvent) => {
      const dx = ev.clientX - x0, dy = ev.clientY - y0;
      if (Math.abs(dx) + Math.abs(dy) > 4) moved = true;
      if (moved) { vb = { x: v0.x - dx * sc, y: v0.y - dy * sc, w: v0.w, h: v0.h }; applyVB(); }
    };
    el.setPointerCapture(e.pointerId);
    el.addEventListener('pointermove', mv);
    el.addEventListener('pointerup', () => {
      el.removeEventListener('pointermove', mv);
      if (moved) return;
      if (hit) { const p = Number(hit.getAttribute('data-part')); select(p === sel ? null : p, true); }
      else if (sel) select(null);
    }, { once: true });
  }

  // ---- the scrubber --------------------------------------------------------------------------------------------------
  let trackEl = $state<HTMLDivElement>();
  function onbar(e: PointerEvent) {
    const bar = e.currentTarget as HTMLElement;
    bar.setPointerCapture(e.pointerId); pause();
    const mv = (ev: PointerEvent) => {
      const r = trackEl!.getBoundingClientRect();
      let v = clamp((ev.clientX - r.left) / r.width, 0, 1) * G.TOTAL;
      if (reduced) v = G.endOf(G.stepAt(v));
      seek(v);
    };
    mv(e);
    bar.addEventListener('pointermove', mv);
    bar.addEventListener('pointerup', () => { bar.removeEventListener('pointermove', mv); save(); }, { once: true });
  }

  // ---- keys ----------------------------------------------------------------------------------------------------------
  let gAt = 0;
  function onkey(e: KeyboardEvent) {
    if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey || ui.blocking > 0 || shell.terms != null) return;
    if (shell.signIn || shell.more || shell.search || shell.keys) return;
    const tg = e.target as HTMLElement | null;
    if (tg && (tg.tagName === 'INPUT' || tg.tagName === 'TEXTAREA' || tg.tagName === 'SELECT' || tg.isContentEditable)) return;
    const k = e.key.length === 1 ? e.key.toLowerCase() : e.key;
    if (performance.now() - gAt < 1200) { gAt = 0; return; }
    if (k === 'g') { gAt = performance.now(); return; }
    const onControl = !!tg && (tg.tagName === 'BUTTON' || tg.tagName === 'A' || tg.tagName === 'SUMMARY');
    const N = G.PARTS.length;
    const act: Record<string, () => void> = {
      ' ': () => togglePlay(),
      ArrowRight: () => (e.shiftKey ? pan(1, 0) : stepBy(1)), ArrowLeft: () => (e.shiftKey ? pan(-1, 0) : stepBy(-1)),
      ArrowUp: () => { if (e.shiftKey) pan(0, -1); }, ArrowDown: () => { if (e.shiftKey) pan(0, 1); },
      Home: () => { pause(); seek(0, true); }, End: () => { pause(); seek(G.TOTAL, true); },
      '1': () => setView('front'), '2': () => setView('top'), '3': () => setView('iso'),
      d: () => setView(view === 'drawing' ? 'iso' : 'drawing'), '4': () => setView('drawing'),
      j: () => select(sel ? (sel % N) + 1 : 1), k: () => select(sel ? ((sel + N - 2) % N) + 1 : N),
      e: () => toggleExplode(), l: () => (hand.current ? openParts(true, true) : toggleLayers()),
      '+': () => zoom(1.4), '=': () => zoom(1.4), '-': () => zoom(1 / 1.4), '0': () => fit(),
      Escape: () => {
        if (layersOpen) toggleLayers(false); else if (partsOpen) openParts(false); else if (termOpen) termOpen = null;
        else if (sel) select(null); else fit();
      },
    };
    if (k === ' ' && onControl) return;
    if ((k === 'ArrowUp' || k === 'ArrowDown') && !e.shiftKey) return;
    const f = act[k];
    if (!f) return;
    e.preventDefault();
    f();
  }

  const toolIcon = (on: boolean) => (on ? Shrink : Expand);
  const ExIcon = $derived(toolIcon(explode > 0.5));
</script>

<svelte:window onkeydown={onkey} />

{#snippet sample(kind: string)}
  <svg class="gd-smp" width="28" height="10" viewBox="0 0 28 10" aria-hidden="true">
    {#if kind === 'wide'}<line x1="1" x2="27" y1="5.5" y2="5.5" class="gs-wide" />
    {:else if kind === 'dash'}<line x1="1" x2="27" y1="5.5" y2="5.5" class="gs-dash" />
    {:else if kind === 'chain'}<line x1="1" x2="27" y1="5.5" y2="5.5" class="gs-chain" />
    {:else if kind === 'dim'}<line x1="1" x2="27" y1="5.5" y2="5.5" class="gs-narrow" /><path d="M1 5.5L5 3.5V7.5ZM27 5.5L23 3.5V7.5Z" class="gs-fill" />
    {:else if kind === 'balloon'}<circle cx="14" cy="5" r="4" class="gs-narrow" />
    {:else if kind === 'mark'}<rect x="10" y="2" width="8" height="6" rx="1" class="gs-parcel" />
    {:else if kind === 'shadow'}<ellipse cx="14" cy="6" rx="11" ry="3" class="gs-shadow" />
    {:else}<text x="14" y="8.5" text-anchor="middle" class="gs-text">Aa</text>{/if}
  </svg>
{/snippet}

{#snippet rows(list: [string, string][])}
  <dl class="gd-rows">{#each list as [k, v] (k)}<div><dt>{k}</dt><dd class="gd-num">{v}</dd></div>{/each}</dl>
{/snippet}

<Page wide>
  {#snippet lede()}
    <header class="gd-head">
      <h1>How Tare works</h1>
      <p>See the parts of Tare, then follow one trade through them.</p>
    </header>
  {/snippet}

  <section class="gd" class:is-layers={layersOpen} class:is-parts={partsOpen} class:is-sheet={!!sel} aria-label="How Tare works, part by part">
    <div class="gd-tool">
      <div class="seg gd-view-seg" role="group" aria-label="View">
        {#each [['iso', 'Model', '3'], ['front', 'Front', '1'], ['top', 'Top', '2'], ['drawing', 'Drawing', 'D']] as [id, l, key] (id)}
          <button type="button" aria-pressed={view === id} title="{VIEWS[id as ViewId].name} ({key})" onclick={() => setView(id as ViewId)}>{l}</button>
        {/each}
      </div>
      <button type="button" class="gd-btn gd-ex" class:is-on={explode > 0.5} aria-pressed={explode > 0.5} disabled={view === 'drawing'}
        title="Pull the parts apart, or put them back (E)" aria-label={explode > 0.5 ? 'Put back' : 'Pull apart'} onclick={toggleExplode}>
        <ExIcon size={16} strokeWidth={1.75} class="ic" aria-hidden="true" /><span>{explode > 0.5 ? 'Put back' : 'Pull apart'}</span>
      </button>
      <button type="button" class="gd-btn gd-layers-btn" class:is-on={layersOpen} aria-expanded={layersOpen} title="Layers (L)" onclick={() => toggleLayers()}>
        <Layers size={16} strokeWidth={1.75} class="ic" aria-hidden="true" /><span>Layers</span>
      </button>
      <span class="gd-grow"></span>
      <div class="gd-zoom">
        <button type="button" class="tool" aria-label="Zoom out" title="Zoom out (-)" onclick={() => zoom(1 / 1.4)}><Icon name="zoom-out" /></button>
        <button type="button" class="tool" aria-label="Zoom in" title="Zoom in (+)" onclick={() => zoom(1.4)}><Icon name="zoom-in" /></button>
        <button type="button" class="tool" aria-label="Fit to the view" title="Fit (0)" onclick={fit}><Icon name="maximize-2" /></button>
      </div>
      <button type="button" class="gd-btn gd-parts-btn" bind:this={partsBtn} aria-expanded={partsOpen} onclick={() => openParts(true)}>
        <Icon name="list-ordered" /><span>Parts</span>
      </button>
    </div>

    <nav class="gd-side" bind:this={sideEl} aria-label="Parts and layers">
      <div class="gd-side-h gd-side-parts">
        <h2>Parts</h2>
        <button type="button" class="tool tool-sm gd-sheet-x" aria-label="Close" onclick={() => openParts(false)}><Icon name="x" size={14} /></button>
      </div>
      <ol class="gd-side-parts">
        {#each G.PARTS as p (p.id)}
          <li><button type="button" class="gd-pt" class:is-on={sel === p.n} aria-pressed={sel === p.n} title="See what it does for you (J, K)"
            onclick={() => { select(sel === p.n ? null : p.n); partsOpen = false; }}>
            <span class="gd-bal">{p.n}</span><span class="gd-pt-t"><span class="gd-pt-n">{p.name}</span><span class="gd-pt-d">{p.does}</span></span>
          </button></li>
        {/each}
      </ol>
      <div class="gd-side-h gd-side-h2">
        <h2>Layers</h2><span class="gd-muted">{G.LAYERS.length - off.length} of {G.LAYERS.length}</span>
        <button type="button" class="tool tool-sm gd-pop-x" aria-label="Close layers" onclick={() => toggleLayers(false)}><Icon name="x" size={14} /></button>
      </div>
      <ul>
        {#each G.LAYERS as L (L.id)}
          {@const here = L.stages.includes(view === 'drawing' ? 'drawing' : 'model')}
          <li><button type="button" class="gd-ly-b" class:is-off={off.includes(L.id)} class:is-elsewhere={!here} aria-pressed={!off.includes(L.id)}
            title={here ? 'Show or hide' : `Shown in the ${L.stages}`} onclick={() => toggleLayer(L.id)}>
            {#if off.includes(L.id)}<EyeOff size={14} strokeWidth={1.75} class="ic" aria-hidden="true" />{:else}<Icon name="eye" size={14} />{/if}
            <span>{L.name}</span>{@render sample(L.sample)}
          </button></li>
        {/each}
      </ul>
    </nav>

    <div class="gd-mid">
      <div class="gd-sheet" bind:this={sheetEl} data-view={view} role="img" onpointerdown={ondown}
        aria-label="A model of Tare as you use it. Your wallet, Solana, market trades from CoinGecko, Tare comparing, your review, your next-trade plan, and the stamp where you sign it in your own wallet. Paths join them and carry your trade">
        <svg class="gd-svg" bind:this={svgEl} preserveAspectRatio="xMidYMid meet"></svg>
        <div class="gd-over" bind:this={overEl} aria-hidden="true"></div>
        <div class="gd-cap"><b>Tare, as you use it</b><span>{VIEWS[view].name} view</span></div>
        {#if liveErr}<div class="gd-wait" role="status">{liveErr}</div>{/if}
      </div>
    </div>

    <aside class="gd-panel" bind:this={panelEl} aria-label="Detail">
      {#if picked}
        {@const p = picked}
        <div class="gd-dh">
          <span class="gd-bal is-big">{p.n}</span>
          <div class="gd-dh-t"><span class="gd-kind">{G.KIND[p.kind]}</span><h2>{p.name}</h2><p>{p.does}</p></div>
          <button type="button" class="tool tool-sm" aria-label="Close" title="Close (Esc)" onclick={() => select(null)}><Icon name="x" size={14} /></button>
        </div>
        <figure class="gd-dv">
          <div class="gd-dv-c"><svg class="gd-dv-svg" bind:this={detailEl} viewBox="0 0 100 100" aria-hidden="true"></svg></div>
          <figcaption><b>Close look</b><span class="gd-muted">{G.KIND[p.kind]}</span></figcaption>
        </figure>
        <section class="gd-sec"><h3>What it means for you</h3><Say text={p.words} id="part-{p.id}" class="gd-words" bind:open={termOpen} /></section>
        <section class="gd-sec">
          <h3>How to use it</h3>
          <p class="gd-small">You meet it on <b>{p.use.where}</b>.</p>
          <div class="gd-actions"><Button variant="primary" glyph="arrow-right" href={p.use.href}>{p.use.action}</Button></div>
        </section>
        {@const figs = p.live(facts)}
        {#if figs.length}
          <section class="gd-sec">
            <h3>{facts.demo === false ? 'In your report, now' : 'In the example, now'}</h3>{@render rows(figs)}
            {#if dataLine}<p class="gd-hint gd-label">{dataLine}</p>{/if}
          </section>
        {/if}
        {#if p.id === 'coingecko'}<p class="gd-hint"><CoinGeckoAttribution variant="compact" /></p>{/if}
      {:else}
        <div class="gd-stage-c">
          <span class="gd-muted">{stepWords(step)}</span>
          <h2>{step.name}</h2>
          <Say text={step.words(facts)} id="step-{step.id}" bind:open={termOpen} />
        </div>
        {#if step.phase === 'life'}
          <section class="gd-sec">
            {#if trade}
              {@const tot = split[0] + split[1] + split[2] || 1}
              <h3>One trade: {trade.side} {num(trade.size_sol, trade.size_sol < 10 ? 2 : 1)} SOL of {trade.symbol ?? 'a token'}</h3>
              <div class="gd-split" role="img" aria-label="Trading cost: price impact {pct(trade.impact_bps)}, delay {pct(trade.timing_bps)}, fees and tips {pct(trade.fees_bps)}">
                <span class="gd-split-impact" style:flex={split[0] / tot}></span><span class="gd-split-timing" style:flex={split[1] / tot}></span><span class="gd-split-fees" style:flex={split[2] / tot}></span>
              </div>
              <dl class="gd-rows">
                <div><dt><i class="gd-sw gd-split-impact"></i>Price impact</dt><dd class="gd-num">{pct(trade.impact_bps)}</dd></div>
                <div><dt><i class="gd-sw gd-split-timing"></i>Delay</dt><dd class="gd-num">{pct(trade.timing_bps)}</dd></div>
                <div><dt><i class="gd-sw gd-split-fees"></i>Fees and tips</dt><dd class="gd-num">{pct(trade.fees_bps)}</dd></div>
                <div><dt>Trading cost, {sureWord(trade.grade)}</dt><dd><b class="gd-num gd-tare">{pct(trade.cost_bps)}</b></dd></div>
              </dl>
              {#if dataLine}<p class="gd-hint gd-label">{dataLine}</p>{/if}
            {:else}
              <h3>One trade</h3>
            {/if}
            <ol class="gd-states">
              {#each G.LIFE_STEPS as x (x.id)}
                <li class:is-on={x === step} class:is-later={x.i > step.i}>
                  <button type="button" aria-current={x === step ? 'step' : undefined} onclick={() => { pause(); seek(G.endOf(x), true); }}>
                    <span class="gd-st-n">{x.i - G.BUILD.length + 1}</span><span><b>{x.name}</b></span>
                  </button>
                </li>
              {/each}
            </ol>
          </section>
        {/if}
        <section class="gd-sec">
          <h3>The parts</h3>
          <ol class="gd-mini">
            {#each G.PARTS as x (x.id)}
              <li><button type="button" title="See what it does for you (J, K)" onclick={() => select(x.n, true)}>
                <span class="gd-bal">{x.n}</span><span>{x.name}</span><span class="gd-muted">{G.KIND[x.kind]}</span>
              </button></li>
            {/each}
          </ol>
        </section>
        <p class="gd-hint">Pick a part to see what it does for you, and where you meet it.</p>
      {/if}
    </aside>

    <div class="gd-time" class:is-off={view === 'drawing'}>
      <div class="gd-tl-ctl">
        <button type="button" class="tool" aria-label="Previous step" title="Previous step (Left arrow)" onclick={() => stepBy(-1)}><Icon name="chevron-left" /></button>
        <button type="button" class="tool gd-play" aria-label={playing ? 'Pause' : 'Play'} title="Play or pause (Space)" onclick={togglePlay}><Icon name={playing ? 'pause' : 'play'} /></button>
        <button type="button" class="tool" aria-label="Next step" title="Next step (Right arrow)" onclick={() => stepBy(1)}><Icon name="chevron-right" /></button>
      </div>
      <div class="gd-tl">
        <div class="gd-tl-phases" aria-hidden="true"><span style:flex={G.BUILD_END}>The build</span><span style:flex={G.TOTAL - G.BUILD_END}>One trade</span></div>
        <div class="gd-tl-names">
          {#each G.STEPS as g (g.id)}
            <button type="button" class="gd-tl-name" class:is-on={g === step} style:flex={g.len} style:margin-left={g.i === G.BUILD.length ? '6px' : null}
              title="{g.name}: {g.words(facts)}" aria-label={g.name} onclick={() => { pause(); seek(G.endOf(g), true); }}>
              {g.short}
            </button>
          {/each}
        </div>
        <div class="gd-tl-bar" role="slider" tabindex="0" aria-label="The build, then one trade, step by step" aria-valuemin={0} aria-valuemax={Number(G.TOTAL.toFixed(2))}
          aria-valuenow={Number(t.toFixed(2))} aria-valuetext="{stepWords(step)}, {step.name}" onpointerdown={onbar}>
          <div class="gd-tl-track" bind:this={trackEl}>
            {#each G.STEPS as g (g.id)}
              <span class="gd-tl-seg" class:is-phase={g.i === G.BUILD.length} class:is-on={g === step} style:flex={g.len}><span class="gd-tl-fill" style:width="{frac(t, g.t0, g.t1) * 100}%"></span></span>
            {/each}
          </div>
          <div class="gd-tl-thumb" style:left="{(t / G.TOTAL) * 100}%"></div>
        </div>
      </div>
      <div class="gd-tl-read" aria-live="polite"><span class="gd-muted">{stepWords(step)}</span><b>{step.name}</b></div>
    </div>
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="gd-scrim" onclick={() => { if (partsOpen) openParts(false); if (sel) select(null); }}></div>
  </section>

  <p class="gd-foot">
    <span class="gd-shield"><Icon name="shield-check" /></span><span>{G.NEVER}</span>
    <span class="gd-sep" aria-hidden="true">·</span><CoinGeckoAttribution variant="compact" />
    <span class="gd-sep" aria-hidden="true">·</span><button type="button" class="gd-all" onclick={() => (shell.terms = '')}>All terms</button>
  </p>
</Page>

