/**
 * Hash routes, as in the prototype: #/costs, #/token/MOSS, #/costs?swap=<sig>&tab=venue. The Go app serves
 * index.html for every path, and the route lives after the #, so a reload or a shared link always lands here.
 *   route.id      the first segment ("costs"); "" when there is no hash
 *   route.params  the segments after it (["MOSS"] for #/token/MOSS)
 *   route.query   the part after ? as URLSearchParams
 * go(hash) navigates; setQuery({ swap: sig, close: null }) rewrites the query without a new history entry.
 *
 * Share links: the API hands out /r/<report>?share=<token> (core/internal/api/wallets.go); the Go app serves
 * index.html for that path like any other. Opened that way the page keeps the path and its query (so a reload still
 * works), shows that report's What it cost (#/costs) unless the hash names another page, and api.ts adds the token
 * to every call about that report. router.share holds it; session.shared says the person is looking through one.
 * #/r/<report>?share=<token> (a link pasted without its path) is moved to the path form.
 */
import { setShare, type ShareLink } from './api';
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
    history.replaceState(null, '', `/r/${encodeURIComponent(h.params[0])}?share=${encodeURIComponent(t)}#/costs`);
    return { wallet: h.params[0], token: t };
  }
  return null;
}

class Router {
  /** The share link this page was opened through; null for everyone else. */
  readonly share: ShareLink | null = readShare();
  route = $state<Route>(parse(typeof location === 'undefined' ? '' : location.hash));
  constructor() {
    setShare(this.share);
    if (this.share && !this.route.id) this.replace('#/costs');
    if (typeof window !== 'undefined') window.addEventListener('hashchange', () => { this.route = parse(location.hash); });
  }
  go(hash: string) { if (location.hash !== hash) location.hash = hash; }
  /** Replaces the hash in place (no new history entry), e.g. to set a default route. */
  replace(hash: string) { history.replaceState(null, '', location.pathname + location.search + hash); this.route = parse(hash); }
  setQuery(patch: Record<string, string | number | null | undefined>) {
    const q = new URLSearchParams(this.route.query);
    for (const [k, v] of Object.entries(patch)) { if (v == null || v === '') q.delete(k); else q.set(k, String(v)); }
    const path = '#/' + [this.route.id, ...this.route.params.map(encodeURIComponent)].join('/');
    const s = q.toString();
    this.replace(path + (s ? '?' + s : ''));
  }
}

export const router = new Router();
