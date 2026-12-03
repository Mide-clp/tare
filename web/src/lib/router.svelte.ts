/**
 * Hash routes, as in the prototype: #/costs, #/token/MOSS, #/costs?swap=<sig>&tab=venue. The Go app serves
 * index.html for every path, and the route lives after the #, so a reload or a shared link always lands here.
 *   route.id      the first segment ("costs"); "" when there is no hash
 *   route.params  the segments after it (["MOSS"] for #/token/MOSS)
 *   route.query   the part after ? as URLSearchParams
 * go(hash) navigates; setQuery({ swap: sig, close: null }) rewrites the query without a new history entry.
 */
export type Route = { id: string; params: string[]; query: URLSearchParams; hash: string };

function parse(hash: string): Route {
  const raw = hash.replace(/^#\/?/, '');
  const [path, qs = ''] = raw.split('?');
  const parts = path.split('/').filter(Boolean).map((p) => { try { return decodeURIComponent(p); } catch { return p; } });
  return { id: parts[0] ?? '', params: parts.slice(1), query: new URLSearchParams(qs), hash: '#/' + raw };
}

class Router {
  route = $state<Route>(parse(typeof location === 'undefined' ? '' : location.hash));
  constructor() {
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
