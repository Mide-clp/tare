/**
 * Hash routes: #/costs, #/token/MOSS, #/costs?swap=<sig>&tab=venue. The Go app serves index.html for every path.
 * The route is after the #, so a reload or a shared link always lands here.
 *   route.id      the first segment ("costs"); "" when there is no hash
 *   route.params  the segments after it (["MOSS"] for #/token/MOSS)
 *   route.query   the part after ? as URLSearchParams
 * go(hash) navigates; setQuery({ swap: sig, close: null }) rewrites the query without a new history entry.
 *
 * Share links: the API gives out /r/<report>?share=<token> (core/internal/api/wallets.go).
 * The Go app serves index.html for that path, as for any other.
 * The page keeps the path and its query, so a reload still works.
 * It shows the Review of that report (#/review), unless the hash names another page.
 * The shared card comes from Review. api.ts adds the token to each call about that report.
 * router.share holds the link. session.shared is true when the person looks through one.
 * #/r/<report>?share=<token> (a link pasted without its path) moves to the path form.
 *
 * Carried across pages: the report in view (wallet=) and the period (period=) are in the address of each page.
 * Thus a link, a reload, Back and Forward keep them. A link without them (a plain href="#/x") gets the current values.
 * router.last keeps the last address of each page, so the menu opens a page again with its tab and pick.
 * hrefOf in pages.ts reads it.
 */
import { setShare, type ShareLink } from './api';
/** The values that the address of each page carries. */
export const CARRY = ['wallet', 'period'] as const;
export type Route = { id: string; params: string[]; query: URLSearchParams; hash: string };

function parse(hash: string): Route {
  const raw = hash.replace(/^#\/?/, '');
  const [path, qs = ''] = raw.split('?');
  const parts = path.split('/').filter(Boolean).map((p) => { try { return decodeURIComponent(p); } catch { return p; } });
  return { id: parts[0] ?? '', params: parts.slice(1), query: new URLSearchParams(qs), hash: '#/' + raw };
}

/** The share link in the address, if any: the path form, or the hash form moved to it. */
function readShare(): ShareLink | null {
  if (typeof location === 'undefined') return null;
  const m = /^\/r\/([^/]+)\/?$/.exec(location.pathname);
  const token = new URLSearchParams(location.search).get('share');
  if (m && token) { try { return { wallet: decodeURIComponent(m[1]), token }; } catch { return { wallet: m[1], token }; } }
  const h = parse(location.hash);
  const t = h.query.get('share');
  if (h.id === 'r' && h.params[0] && t) {
    history.replaceState(null, '', `/r/${encodeURIComponent(h.params[0])}?share=${encodeURIComponent(t)}#/review`);
    return { wallet: h.params[0], token: t };
  }
  return null;
}

/** The page of one token (#/token/<symbol or mint>) always shows its full history, so it carries no period. */
export const fullHistory = (r: Route) => r.id === 'token' && !!r.params[0];
const carried = (r: Route, k: string) => !(k === 'period' && fullHistory(r));

class Router {
  /** The share link that opened this page; null for all other visits. */
  readonly share: ShareLink | null = readShare();
  route = $state<Route>(parse(typeof location === 'undefined' ? '' : location.hash));
  /** The carried values (wallet, period) as last seen in an address. */
  carry = $state<Record<string, string>>({});
  /** The last address of each page, by page id. */
  last = $state<Record<string, string>>({});
  constructor() {
    setShare(this.share);
    if (this.share && !this.route.id) this.replace('#/review');
    this.settle();
    if (typeof window !== 'undefined') window.addEventListener('hashchange', () => { this.route = parse(location.hash); this.settle(); });
  }
  /** Reads the carried values from the address, adds missing ones in place, and keeps the address of the page. */
  private settle() {
    if (typeof location === 'undefined') return;
    const r = this.route;
    const next = { ...this.carry };
    let missing = false;
    for (const k of CARRY) {
      const v = r.query.get(k);
      if (!carried(r, k)) { if (v) missing = true; continue; }
      if (v) next[k] = v;
      else if (next[k]) missing = true;
    }
    this.carry = next;
    if (missing && r.id) {
      const q = new URLSearchParams(r.query);
      for (const k of CARRY) {
        if (!carried(r, k)) q.delete(k);
        else if (!q.get(k) && next[k]) q.set(k, next[k]);
      }
      const h = '#/' + [r.id, ...r.params.map(encodeURIComponent)].join('/') + '?' + q.toString();
      history.replaceState(history.state, '', location.pathname + location.search + h);
      this.route = parse(h);
    }
    if (this.route.id) this.last = { ...this.last, [this.route.id]: this.route.hash };
  }
  /** Adds missing carried values to a hash. With force, it sets them to the current values. */
  withCarry(hash: string, force = false): string {
    const r = parse(hash);
    const q = new URLSearchParams(r.query);
    let changed = false;
    for (const k of CARRY) {
      if (!carried(r, k)) { if (q.has(k)) { q.delete(k); changed = true; } continue; }
      if (this.carry[k] && (force ? q.get(k) !== this.carry[k] : !q.get(k))) { q.set(k, this.carry[k]); changed = true; }
      // forced (the last address of a page): remove a carried value that is now unset, so a stale wallet= never returns
      else if (force && !this.carry[k] && q.has(k)) { q.delete(k); changed = true; }
    }
    if (!changed) return hash;
    const s = q.toString();
    return '#/' + [r.id, ...r.params.map(encodeURIComponent)].join('/') + (s ? '?' + s : '');
  }
  go(hash: string) { const h = this.withCarry(hash); if (location.hash !== h) location.hash = h; }
  /** Replaces the hash in place (no new history entry), e.g. to set a default route. */
  replace(hash: string) {
    const h = this.withCarry(hash);
    history.replaceState(history.state, '', location.pathname + location.search + h);
    this.route = parse(h);
    if (this.route.id) this.last = { ...this.last, [this.route.id]: this.route.hash };
  }
  /** Sets a carried value (wallet or period) in the address of the page in view and every page after it. */
  setCarry(k: (typeof CARRY)[number], v: string | null) {
    const next = { ...this.carry };
    if (v) next[k] = v; else delete next[k];
    this.carry = next;
    if (this.route.id) this.setQuery({ [k]: v });
  }
  setQuery(patch: Record<string, string | number | null | undefined>) {
    const q = new URLSearchParams(this.route.query);
    for (const [k, v] of Object.entries(patch)) { if (v == null || v === '') q.delete(k); else q.set(k, String(v)); }
    const path = '#/' + [this.route.id, ...this.route.params.map(encodeURIComponent)].join('/');
    const s = q.toString();
    this.replace(path + (s ? '?' + s : ''));
  }
}

export const router = new Router();
