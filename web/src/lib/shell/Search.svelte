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

  const groups = $derived.by<CommandGroup[]>(() => {
    const pages: CommandItem[] = navPages().filter((p) => p.place !== 'admin' || session.isAdmin).map((p) => ({
      value: `page:${p.id}`, trail: [p.name], keywords: ['page'], kbd: p.keys ? `g ${p.keys}` : undefined, run: () => router.go(hrefOf(p)),
    }));
    const wallets: CommandItem[] = session.wallets.map((w) => ({
      value: `wallet:${w.id}`, trail: ['Wallets', w.label || short(w.address)], keywords: [w.address, w.demo ? 'sample' : 'yours'],
      run: () => { session.useWallet(w.id); if (!pageOf()?.wallet) router.go('#/costs'); },
    }));
    const actions: CommandItem[] = [
      { value: 'act:theme', trail: ['Light or dark'], keywords: ['theme', 'dark', 'light', 'night'], kbd: 't', run: () => theme.toggle() },
      { value: 'act:check', trail: ['Check another wallet'], keywords: ['add', 'paste', 'address'], run: () => router.go('#/review') },
      session.signedIn
        ? { value: 'act:account', trail: ['Your account'], keywords: ['sign out', 'data'], run: () => router.go('#/account') }
        : { value: 'act:signin', trail: ['Sign in'], keywords: ['wallet', 'account'], run: () => { shell.signIn = true; } },
      { value: 'act:keys', trail: ['Keys'], keywords: ['shortcuts', 'keyboard'], kbd: '?', run: () => { shell.keys = true; } },
    ];
    return [
      { id: 'pages', heading: 'Pages', items: pages },
      ...(wallets.length ? [{ id: 'wallets', heading: 'Wallets', items: wallets }] : []),
      ...commands.sets,
      { id: 'actions', heading: 'Actions', items: actions },
    ];
  });
  const pageOf = () => PAGES.find((p) => p.id === router.route.id);
</script>

<CommandBar bind:open={shell.search} label="Find a page or a wallet" placeholder="A page, a wallet or an action" {groups} />
