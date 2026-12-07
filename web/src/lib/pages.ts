/**
 * Every page Tare has, in one list: the router, the sidebar, the phone tab bar, the More sheet, the command bar and
 * the document title all read it. To add a screen, add one entry (see web/README.md, "Adding a screen").
 *
 *   id        the route's first segment: #/<id>
 *   name      the page name (top bar, sidebar, title): plain words
 *   icon      an Icon name
 *   place     'main' (the five places), 'more' (under More), 'none' (routed, not in the
 *             sidebar list: Start is reached from the wallet switcher; Account from the top bar's account button, and it
 *             lights no place)
 *   tab       the phone tab bar's short word, for the four tabs before More (Cost, Wallet, Plan, Token)
 *   tabIcon   the tab's icon, when not the page's own
 *   stand     a tab that stands in while a main tab's page is not built: Add (Check a wallet) holds the fourth tab
 *             until Check a token (safety) drops soon, then leaves the bar (tabPages)
 *   href      where the nav links (default #/<id>); pages with a parameter link to their picker
 *   wallet    a wallet page: it shows one report (session.wallet)
 *   keys      the letter after G that jumps here (listed in the keys sheet)
 *   soon      a page not built yet: it is in no list a person picks pages from (sidebar, tab bar, More sheet,
 *             search, keys sheet). Use navPages() for those lists. Every page is built today; none carries it.
 *   screen    the screen component, loaded when first opened
 *
 * The four places, rail and phone alike: Review, What it cost, Trades, Plan a trade. Then More, in three groups
 * (group): Your results (Profit and loss, Exits); Before you trade bigger
 * (Unexpected moves, Your limits, Ready for bigger trades?); About Tare (How it works, Where the data comes from).
 * On the phone the fifth tab is More.
 */
import { router } from './router.svelte';
import type { Component } from 'svelte';
import type { IconName } from './components/Icon.svelte';

export type PageDef = {
  id: string;
  name: string;
  icon: IconName;
  place: 'main' | 'more' | 'none';
  /** not built yet: the page shows Coming soon */
  soon?: boolean;
  tab?: string;
  tabIcon?: IconName;
  stand?: boolean;
  href?: string;
  wallet?: boolean;
  /** an old address that opens another page (App.svelte redirects it): never listed */
  moved?: boolean;
  keys?: string;
  /** shows the period switch (Day, Week, Month): only pages whose figures follow it */
  period?: boolean;
  /** a page outside the four: the place it lights in the rail and tabs */
  under?: string;
  /** a page under More: its group there (MORE_GROUPS) */
  group?: 'results' | 'bigger' | 'about';
  screen: () => Promise<{ default: Component }>;
};

export const PAGES: PageDef[] = [
  // The four places, rail and phone tabs alike, in this order.
  { id: 'review', name: 'Review', icon: 'lightbulb', place: 'main', tab: 'Review', wallet: true, period: true, keys: 'r', screen: () => import('../screens/Review.svelte') },
  { id: 'costs', name: 'What it cost', icon: 'scale', place: 'main', tab: 'Cost', wallet: true, keys: 'c', period: true, screen: () => import('../screens/Costs.svelte') },
  { id: 'token', name: 'Trades', icon: 'chart-line', place: 'main', tab: 'Trades', wallet: true, keys: 'k', period: true, screen: () => import('../screens/Token.svelte') },
  { id: 'planner', name: 'Plan a trade', icon: 'ruler', place: 'main', tab: 'Plan', keys: 'p', screen: () => import('../screens/Planner.svelte') },
  // Outside the four: each lights the place it belongs to (under), while aria-current stays on the exact page.
  // Your wallet became Review: #/wallet opens Review (App.svelte), so one page says what the wallet made or lost.
  { id: 'wallet', name: 'Review', icon: 'lightbulb', place: 'none', under: 'review', wallet: true, period: true, moved: true, screen: () => import('../screens/Review.svelte') },
  { id: 'safety', name: 'Check a token', icon: 'shield-check', place: 'none', under: 'planner', keys: 't', screen: () => import('../screens/Safety.svelte') },
  { id: 'account', name: 'Account', icon: 'circle-user', place: 'none', keys: 'a', screen: () => import('../screens/Account.svelte') },
  // More: a disclosure under the four on the rail, the fifth tab on the
  // phone. In groups, in this order; a page in More lights its own row and opens the disclosure.
  { id: 'money', name: 'Profit and loss', icon: 'chart-line', place: 'more', group: 'results', wallet: true, period: true, keys: 'm', screen: () => import('../screens/Money.svelte') },
  // Exits: which exit would have suited the wallet, then, optional, a plan for its next sells
  { id: 'exits', name: 'Exits', icon: 'flag', place: 'more', group: 'results', wallet: true, period: true, keys: 'x', screen: () => import('../screens/Exits.svelte') },
  { id: 'moves', name: 'Unexpected moves', icon: 'trending-down', place: 'more', group: 'bigger', wallet: true, keys: 'v', period: true, screen: () => import('../screens/Moves.svelte') },
  { id: 'limits', name: 'Your limits', icon: 'sliders-horizontal', place: 'more', group: 'bigger', wallet: true, keys: 'l', period: true, screen: () => import('../screens/Limits.svelte') },
  { id: 'ready', name: 'Ready for bigger trades?', icon: 'circle-check', place: 'more', group: 'bigger', wallet: true, period: true, keys: 'b', screen: () => import('../screens/Ready.svelte') },
  { id: 'guide', name: 'How it works', icon: 'drafting-compass', place: 'more', group: 'about', keys: 'h', screen: () => import('../screens/Guide.svelte') },
  { id: 'sources', name: 'Where the data comes from', icon: 'database', place: 'more', group: 'about', keys: 'd', screen: () => import('../screens/Sources.svelte') },
  // What exit would have suited you became the top of Exits: #/rule opens Exits (App.svelte), keeping its ?exit.
  { id: 'rule', name: 'Exits', icon: 'flag', place: 'none', under: 'exits', wallet: true, period: true, moved: true, screen: () => import('../screens/Exits.svelte') },
  // The old Check a wallet: #/review opens Review (App.svelte), keeping its ?report.
  { id: 'start', name: 'Review', icon: 'plus', place: 'none', under: 'review', moved: true, screen: () => import('../screens/Review.svelte') },
];

export const pageById = (id: string) => PAGES.find((p) => p.id === id);
/** The pages a person can pick from a list: built ones only (a page not ready is in no list). */
export const navPages = () => PAGES.filter((p) => !p.soon && !p.moved);
/** The phone's four tabs before More: the four places. */
export function tabPages(): PageDef[] {
  return navPages().filter((p) => p.place === 'main' && p.tab);
}
/** More's groups, in order, rail and phone alike. */
export const MORE_GROUPS = [
  { id: 'results', name: 'Your results' },
  { id: 'bigger', name: 'Before you trade bigger' },
  { id: 'about', name: 'About Tare' },
] as const;
/** The More pages by group, in order. */
export const moreGroups = () => MORE_GROUPS.map((g) => ({ ...g, pages: navPages().filter((p) => p.place === 'more' && p.group === g.id) })).filter((g) => g.pages.length);
/** The phone's More sheet: the More pages. */
export const sheetPages = (): PageDef[] => navPages().filter((p) => p.place === 'more');
/** The place a page lights: itself for one of the five, else the place it belongs to. */
export const placeOf = (id: string) => { const p = pageById(id); return p?.place === 'main' ? p.id : p?.under ?? id; };
/** A page's link: its last address on this visit (its tab and pick come back), with the wallet and period in view. */
export const hrefOf = (p: PageDef) => router.withCarry(router.last[p.id] ?? p.href ?? `#/${p.id}`, true);
