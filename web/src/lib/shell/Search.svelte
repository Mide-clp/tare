<!--
  Search (/ or the sidebar's field): the platform CommandBar with Tare's groups. Pages from the page config, the
  wallets the user can open, a few actions, and whatever the open screen adds (commands.svelte.ts: its tokens, its
  trades).
-->
<script lang="ts">
  import { CommandBar, type CommandGroup, type CommandItem } from '@platform/ui/shell';
  import { shell } from './shell.svelte';
  import { commands } from '../commands.svelte';
  import { PAGES, navPages, hrefOf } from '../pages';
  import { router } from '../router.svelte';
  import { session } from '../session.svelte';
  import { theme } from '../theme.svelte';
  import { short } from '../format';
  import { addressKind } from '../api';
  import { YOU } from './you';
  import { signOutNow } from './signout';

  const groups = $derived.by<CommandGroup[]>(() => {
    const pages: CommandItem[] = navPages().filter((p) => (p.place !== 'admin' || session.isAdmin) && p.id !== 'account').map((p) => ({
      value: `page:${p.id}`, trail: [p.name], keywords: ['page'], kbd: p.keys ? `g ${p.keys}` : undefined, run: () => router.go(hrefOf(p)),
    }));
    // the You places, each by its own name, signed in or not
    const you: CommandItem[] = YOU.map((y) => ({ value: `you:${y.key}`, trail: ['You', y.name], keywords: ['account', ...y.keywords], run: () => router.go(y.href) }));
    const wallets: CommandItem[] = session.wallets.map((w) => ({
      value: `wallet:${w.id}`, trail: ['Wallets', w.label || short(w.address)], keywords: [w.address, w.yours ? 'yours' : ''],
      run: () => { session.useWallet(w.id); if (!pageOf()?.wallet) router.go('#/costs'); },
    }));
    const actions: CommandItem[] = [
      { value: 'act:theme', trail: ['Light or dark'], keywords: ['theme', 'dark', 'light', 'night'], kbd: 't', run: () => theme.toggle() },
      { value: 'act:check', trail: ['Check another wallet'], keywords: ['add', 'paste', 'address'], run: () => router.go('#/review') },
      session.signedIn
        ? { value: 'act:signout', trail: ['Sign out'], keywords: ['account', 'leave'], run: () => void signOutNow() }
        : { value: 'act:signin', trail: ['Sign in'], keywords: ['wallet', 'account'], run: () => { shell.signIn = true; } },
      { value: 'act:keys', trail: ['Keys'], keywords: ['shortcuts', 'keyboard'], kbd: '?', run: () => { shell.keys = true; } },
    ];
    return [
      { id: 'pages', heading: 'Pages', items: pages },
      { id: 'you', heading: 'You', items: you },
      ...(wallets.length ? [{ id: 'wallets', heading: 'Wallets', items: wallets }] : []),
      ...commands.sets,
      { id: 'actions', heading: 'Actions', items: actions },
    ];
  });
  const pageOf = () => PAGES.find((p) => p.id === router.route.id);
  /** A pasted Solana address is no page: offer what can be done with it (a token to check or plan, a wallet to check). */
  async function byAddress(q: string): Promise<CommandItem[]> {
    const a = q.trim();
    if (!/^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(a)) return [];
    if (session.wallets.some((w) => w.address === a)) return [];
    const name = short(a), kind = await addressKind(a);
    const token: CommandItem[] = [
      { value: `addr:token:${a}`, trail: ['Check this token', name], keywords: [a], run: () => router.go(`#/safety/${encodeURIComponent(a)}`) },
      { value: `addr:plan:${a}`, trail: ['Plan a trade of this token', name], keywords: [a], run: () => router.go(`#/planner?token=${encodeURIComponent(a)}`) },
    ];
    const wallet: CommandItem[] = [{ value: `addr:wallet:${a}`, trail: ['Check this wallet', name], keywords: [a], run: () => router.go(`#/review?paste=${encodeURIComponent(a)}`) }];
    return kind === 'token' ? token : kind === 'wallet' ? wallet : [...token, ...wallet];
  }
</script>

<CommandBar bind:open={shell.search} label="Find a page or a wallet" placeholder="A page, a wallet, a token address or an action" {groups} search={byAddress} searchingLabel="Looking" />
