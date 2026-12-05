/**
 * The person's own places, one list for every way in: the rail's You group (desk), the More sheet's You group
 * (phone), the top bar's account menu and Find a page. Each has its own address; Account is the overview.
 */
import type { IconName } from '../components/Icon.svelte';

export type YouSection = 'overview' | 'wallets' | 'shares' | 'data';
export type YouItem = { key: YouSection; name: string; href: string; icon: IconName; keywords: string[] };

export const YOU: YouItem[] = [
  { key: 'overview', name: 'Account', href: '#/account', icon: 'circle-user', keywords: ['you', 'sign in', 'sign out', 'profile'] },
  { key: 'wallets', name: 'Your wallets', href: '#/account/wallets', icon: 'wallet', keywords: ['saved', 'reports', 'add a wallet'] },
  { key: 'shares', name: 'Shared links', href: '#/account/shares', icon: 'link', keywords: ['share', 'links', 'turn off'] },
  { key: 'data', name: 'Your data', href: '#/account/data', icon: 'database', keywords: ['download', 'copy', 'delete', 'privacy'] },
];

/** The section an Account address names: #/account/<section>, or the old ?tab=. */
export function sectionOf(params: string[], query: URLSearchParams): YouSection {
  const s = params[0] ?? query.get('tab') ?? '';
  return s === 'wallets' || s === 'shares' || s === 'data' ? s : 'overview';
}

/** The You place open now, or null when the page is not Account. */
export function youOpen(route: { id: string; params: string[]; query: URLSearchParams }): YouSection | null {
  return route.id === 'account' ? sectionOf(route.params, route.query) : null;
}

/** The address of a You place. */
export const youHref = (k: YouSection) => YOU.find((y) => y.key === k)!.href;
