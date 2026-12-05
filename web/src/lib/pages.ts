/**
 * Every page Tare has, in one list: the router, the sidebar, the phone tab bar, the More sheet, the command bar and
 * the document title all read it. To add a screen, add one entry (see web/README.md, "Adding a screen").
 *
 *   id        the route's first segment: #/<id>
 *   name      the page name (top bar, sidebar, title): plain words
 *   icon      an Icon name
 *   place     'main' (the five places), 'more' (under More), 'admin' (operator only), 'none' (routed, not in the
 *             sidebar list: Start and Account are reached from the wallet switcher, the account button and menus)
 *   tab       the phone tab bar's short word, for the four tabs before More (Cost, Wallet, Plan, Token)
 *   tabIcon   the tab's icon, when not the page's own
 *   stand     a tab that stands in while a main tab's page is not built: Add (Check a wallet) holds the fourth tab
 *             until Check a token (safety) drops soon, then leaves the bar (tabPages)
 *   href      where the nav links (default #/<id>); pages with a parameter link to their picker
 *   wallet    a wallet page: it shows one report (session.wallet), the period switch and the "Sample data" chip
 *   sample    shows the "Sample data" chip in replay (default: same as wallet, plus planner and sources)
 *   keys      the letter after G that jumps here (listed in the keys sheet)
 *   soon      not built yet: its screen is ComingSoon, reached only by a direct link; it is in no list a person
 *             picks pages from (sidebar, tab bar, More sheet, search, keys sheet). Use navPages() for those lists.
 *   screen    the screen component, loaded when first opened
 *
 * Pages not built yet carry soon: true (their address opens ComingSoon) and are left out of every list. When a
 * screen lands, drop soon and point screen at it. The five places, in order: What it cost, Your wallet, Plan a trade,
 * Check a token, then More, with How it works at its top. Until Check a token drops soon the sidebar shows three and
 * the phone's fourth tab is Add.
 */
import { router } from './router.svelte';
import type { Component } from 'svelte';
import type { IconName } from './components/Icon.svelte';

export type PageDef = {
  id: string;
  name: string;
  icon: IconName;
  place: 'main' | 'more' | 'admin' | 'none';
  /** not built yet: the page shows Coming soon */
  soon?: boolean;
  tab?: string;
  tabIcon?: IconName;
  stand?: boolean;
  href?: string;
  wallet?: boolean;
  /** an old address that opens another page (App.svelte redirects it): never listed */
  moved?: boolean;
  sample?: boolean;
  keys?: string;
  /** a page outside the five: the place it lights in the rail and tabs */
  under?: string;
  screen: () => Promise<{ default: Component }>;
};

export const PAGES: PageDef[] = [
  // The five places (PLAN-v3 T7; HANDOFF redraw item 7), rail and phone tabs alike, in this order.
  { id: 'review', name: 'Review', icon: 'lightbulb', place: 'main', tab: 'Review', wallet: true, keys: 'r', screen: () => import('../screens/Review.svelte') },
  { id: 'costs', name: 'What it cost', icon: 'scale', place: 'main', tab: 'Cost', wallet: true, keys: 'c', screen: () => import('../screens/Costs.svelte') },
  { id: 'token', name: 'Trades', icon: 'chart-line', place: 'main', tab: 'Trades', wallet: true, keys: 'k', screen: () => import('../screens/Token.svelte') },
  { id: 'planner', name: 'Plan a trade', icon: 'ruler', place: 'main', tab: 'Plan', sample: true, keys: 'p', screen: () => import('../screens/Planner.svelte') },
  { id: 'guide', name: 'How it works', icon: 'drafting-compass', place: 'main', tab: 'How it works', keys: 'h', screen: () => import('../screens/Guide.svelte') },
  // Outside the five: each lights the place it belongs to (under), while aria-current stays on the exact page.
  // Your wallet became Review (PLAN-v3 3b): #/wallet opens Review (App.svelte), so one page says what the wallet made or lost.
  { id: 'wallet', name: 'Review', icon: 'lightbulb', place: 'none', under: 'review', wallet: true, moved: true, screen: () => import('../screens/Review.svelte') },
  { id: 'safety', name: 'Check a token', icon: 'shield-check', place: 'none', under: 'planner', sample: true, keys: 't', screen: () => import('../screens/Safety.svelte') },
  { id: 'sources', name: 'Where the data comes from', icon: 'database', place: 'none', under: 'guide', sample: true, keys: 'o', screen: () => import('../screens/Sources.svelte') },
  { id: 'account', name: 'Account', icon: 'circle-user', place: 'none', under: 'guide', keys: 'a', screen: () => import('../screens/Account.svelte') },
  // Cut from the navigation; kept so old links resolve.
  { id: 'money', name: 'Profit and loss', icon: 'coins', place: 'none', under: 'review', soon: true, screen: () => import('../screens/ComingSoon.svelte') },
  { id: 'rule', name: 'You against a simple rule', icon: 'git-compare', place: 'none', under: 'review', soon: true, screen: () => import('../screens/ComingSoon.svelte') },
  { id: 'exits', name: 'Your exits', icon: 'list-ordered', place: 'none', soon: true, screen: () => import('../screens/ComingSoon.svelte') },
  { id: 'moves', name: 'Unexpected moves', icon: 'footprints', place: 'none', soon: true, screen: () => import('../screens/ComingSoon.svelte') },
  { id: 'limits', name: 'Your limits', icon: 'sliders-horizontal', place: 'none', soon: true, screen: () => import('../screens/ComingSoon.svelte') },
  { id: 'ready', name: 'Ready for bigger trades?', icon: 'weight', place: 'none', soon: true, screen: () => import('../screens/ComingSoon.svelte') },
  // The old Check a wallet: #/review opens Review (App.svelte), keeping its ?report.
  { id: 'start', name: 'Review', icon: 'plus', place: 'none', under: 'review', moved: true, screen: () => import('../screens/Review.svelte') },
  { id: 'admin', name: 'Admin', icon: 'lock', place: 'admin', screen: () => import('../screens/Admin.svelte') },
];

export const pageById = (id: string) => PAGES.find((p) => p.id === id);
/** The pages a person can pick from a list: built ones only (a page not ready is in no list; review finding 5). */
export const navPages = () => PAGES.filter((p) => !p.soon && !p.moved);
/** The phone's four tabs before More: the built pages with a tab word, a stand-in only while one is missing. */
export function tabPages(): PageDef[] {
  return navPages().filter((p) => p.place === 'main' && p.tab);
}
/** The place a page lights: itself for one of the five, else the place it belongs to. */
export const placeOf = (id: string) => { const p = pageById(id); return p?.place === 'main' ? p.id : p?.under ?? id; };
/** A page's link: its last address on this visit (its tab and pick come back), with the wallet and period in view. */
export const hrefOf = (p: PageDef) => router.withCarry(router.last[p.id] ?? p.href ?? `#/${p.id}`, true);
export const showsSample = (p: PageDef | undefined) => !!p && (p.sample ?? p.wallet ?? false);
