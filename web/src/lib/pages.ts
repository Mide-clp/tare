/**
 * Every page Tare has, in one list: the router, the sidebar, the phone tab bar, the More sheet, the command bar and
 * the document title all read it. To add a screen, add one entry (see web/README.md, "Adding a screen").
 *
 *   id        the route's first segment: #/<id>
 *   name      the page name (top bar, sidebar, title): plain words
 *   icon      an Icon name
 *   place     'main' (the five places), 'more' (under More), 'admin' (operator only), 'none' (routed, not in the
 *             sidebar list: Start and Account are reached from the wallet switcher, the account button and menus)
 *   tab       the phone tab bar's short word, for the four tabs before More
 *   href      where the nav links (default #/<id>); pages with a parameter link to their picker
 *   wallet    a wallet page: it shows one report (session.wallet), the period switch and the "Sample data" chip
 *   sample    shows the "Sample data" chip in replay (default: same as wallet, plus planner and sources)
 *   keys      the letter after G that jumps here (listed in the keys sheet)
 *   soon      not built yet: its screen is ComingSoon
 *   screen    the screen component, loaded when first opened
 *
 * Pages not built in the API yet stay out of this list (Check a token, Your limits, Your exits, Unexpected moves,
 * Ready for bigger trades?, Profit and loss, You against a simple rule). Add each here when its screen lands; the
 * Check tab moves to Check a token then.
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
  href?: string;
  wallet?: boolean;
  sample?: boolean;
  keys?: string;
  screen: () => Promise<{ default: Component }>;
};

export const PAGES: PageDef[] = [
  { id: 'costs', name: 'What it cost', icon: 'scale', place: 'main', tab: 'Cost', wallet: true, keys: 'c', screen: () => import('../screens/Costs.svelte') },
  { id: 'wallet', name: 'Your wallet', icon: 'wallet', place: 'main', tab: 'Wallet', wallet: true, keys: 'w', screen: () => import('../screens/Wallet.svelte') },
  { id: 'planner', name: 'Plan a trade', icon: 'ruler', place: 'main', tab: 'Plan', sample: true, keys: 'p', screen: () => import('../screens/Planner.svelte') },
  { id: 'guide', name: 'How it works', icon: 'drafting-compass', place: 'main', keys: 'h', screen: () => import('../screens/Guide.svelte') },
  { id: 'token', name: 'One token', icon: 'chart-line', place: 'more', wallet: true, keys: 'k', screen: () => import('../screens/Token.svelte') },
  { id: 'money', name: 'Profit and loss', icon: 'coins', place: 'more', soon: true, screen: () => import('../screens/ComingSoon.svelte') },
  { id: 'rule', name: 'You against a simple rule', icon: 'git-compare', place: 'more', soon: true, screen: () => import('../screens/ComingSoon.svelte') },
  { id: 'exits', name: 'Your exits', icon: 'list-ordered', place: 'more', soon: true, screen: () => import('../screens/ComingSoon.svelte') },
  { id: 'moves', name: 'Unexpected moves', icon: 'footprints', place: 'more', soon: true, screen: () => import('../screens/ComingSoon.svelte') },
  { id: 'safety', name: 'Check a token', icon: 'shield-check', place: 'more', soon: true, screen: () => import('../screens/ComingSoon.svelte') },
  { id: 'limits', name: 'Your limits', icon: 'sliders-horizontal', place: 'more', soon: true, screen: () => import('../screens/ComingSoon.svelte') },
  { id: 'ready', name: 'Ready for bigger trades?', icon: 'weight', place: 'more', soon: true, screen: () => import('../screens/ComingSoon.svelte') },
  { id: 'sources', name: 'Where the data comes from', icon: 'database', place: 'more', sample: true, keys: 'o', screen: () => import('../screens/Sources.svelte') },
  { id: 'start', name: 'Check a wallet', icon: 'shield-check', place: 'none', tab: 'Check', keys: 's', screen: () => import('../screens/Start.svelte') },
  { id: 'account', name: 'Account', icon: 'circle-user', place: 'none', keys: 'a', screen: () => import('../screens/Account.svelte') },
  { id: 'admin', name: 'Admin', icon: 'lock', place: 'admin', screen: () => import('../screens/Admin.svelte') },
];

export const pageById = (id: string) => PAGES.find((p) => p.id === id);
/** A page's link: its last address on this visit (its tab and pick come back), with the wallet and period in view. */
export const hrefOf = (p: PageDef) => router.withCarry(router.last[p.id] ?? p.href ?? `#/${p.id}`, true);
export const showsSample = (p: PageDef | undefined) => !!p && (p.sample ?? p.wallet ?? false);
