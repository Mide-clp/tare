<!--
  The phone's More sheet (HANDOFF section 3, review finding 3): only what the tab bar does not hold. The other pages,
  then the wallet switch and Check another wallet (review 2, N4), Account and Light or dark. A bottom sheet on Bits Dialog (radius 20 at the top, a grab
  handle), up in 240 ms, at once under reduced motion. It is sized to show everything; on a short screen the list
  scrolls and fades out at the cut, so the cut reads as more. Escape or a tap outside closes it; focus returns to More.
-->
<script lang="ts">
  import { Dialog } from 'bits-ui';
  import Icon from '../components/Icon.svelte';
  import WalletSwitch from './WalletSwitch.svelte';
  import { navPages, tabPages, hrefOf } from '../pages';
  import { shell } from './shell.svelte';
  import { session } from '../session.svelte';
  import { theme } from '../theme.svelte';
  import { router } from '../router.svelte';

  const tabbed = tabPages();
  const listed = $derived(navPages().filter((p) => !tabbed.includes(p) && (p.place === 'main' || p.place === 'more' || (p.place === 'admin' && session.isAdmin))));
  const close = () => (shell.more = false);

  // The fade at the cut: on while there is more below the fold of the list.
  let list = $state<HTMLElement | null>(null);
  let below = $state(false);
  const measure = () => { if (list) below = list.scrollTop + list.clientHeight < list.scrollHeight - 2; };
  $effect(() => {
    if (!list) return;
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(list);
    return () => ro.disconnect();
  });
</script>

<Dialog.Root bind:open={shell.more}>
  <Dialog.Portal>
    <Dialog.Overlay class="sheet-scrim" />
    <Dialog.Content class="more-sheet" aria-describedby={undefined}>
      <span class="grab" aria-hidden="true"></span>
      <Dialog.Title class="more-t">More</Dialog.Title>
      <div class="list" class:below bind:this={list} onscroll={measure}>
        {#each listed as p (p.id)}
          <a class="row" href={hrefOf(p)} aria-current={router.route.id === p.id ? 'page' : undefined} onclick={close}><Icon name={p.icon} size={16} /><span>{p.name}</span></a>
        {/each}
        <div class="sep"></div>
        <p class="lab" id="more-wallet">Wallet</p>
        <div class="wallet" role="group" aria-labelledby="more-wallet"><WalletSwitch compact /></div>
        <a class="row" href="#/start" aria-current={router.route.id === 'start' ? 'page' : undefined} onclick={close}><Icon name="plus" size={16} /><span>Check another wallet</span></a>
        <div class="sep"></div>
        <a class="row" href="#/account" aria-current={router.route.id === 'account' ? 'page' : undefined} onclick={close}><Icon name="circle-user" size={16} /><span>Account</span></a>
        <button class="row" type="button" onclick={() => { close(); theme.toggle(); }}><Icon name={theme.current === 'night' ? 'sun' : 'moon'} size={16} /><span>Light or dark</span></button>
      </div>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<style>
  :global(.sheet-scrim) { position: fixed; inset: 0; z-index: var(--z-dialog); background: var(--scrim); animation: dim-in var(--motion-enter) var(--ease-enter) both; }
  :global(.more-sheet) { position: fixed; left: 0; right: 0; bottom: 0; z-index: var(--z-dialog); max-height: 85dvh; display: flex; flex-direction: column; padding: 8px 12px calc(16px + env(safe-area-inset-bottom)); background: var(--bg-float); border-radius: var(--radius-xl) var(--radius-xl) 0 0; box-shadow: var(--shadow-dialog); outline: none; }
  @media (prefers-reduced-motion: no-preference) { :global(.more-sheet) { animation: tare-sheet-up var(--motion-sheet) var(--ease-studio) both; } }
  @keyframes -global-tare-sheet-up { from { transform: translateY(100%); } to { transform: none; } }
  .grab { display: block; flex: none; width: 36px; height: 4px; border-radius: 2px; background: var(--border); margin: 0 auto 8px; }
  :global(.more-t) { flex: none; font: 600 var(--text-h2)/var(--text-h2-lh) var(--font-sans); padding: 4px 10px 8px; margin: 0; }
  .list { min-height: 0; overflow-y: auto; overscroll-behavior: contain; }
  .list.below { -webkit-mask-image: linear-gradient(to bottom, #000 calc(100% - 40px), transparent); mask-image: linear-gradient(to bottom, #000 calc(100% - 40px), transparent); }
  .row { display: flex; align-items: center; gap: 10px; width: 100%; min-height: 44px; padding: 10px; border-radius: var(--radius-sm); color: var(--fg); text-decoration: none; text-align: left; background: none; cursor: pointer; line-height: var(--text-body-lh); }
  .row:hover, .row[aria-current="page"] { background: var(--bg-hover); }
  .row[aria-current="page"] :global(.ic) { color: var(--tare); }
  .row :global(.ic) { color: var(--fg-muted); }
  .sep { height: 1px; background: var(--border-subtle); margin: 6px 4px; }
  .lab { margin: 6px 10px 6px; font-size: var(--text-caption); line-height: var(--text-caption-lh); color: var(--fg-muted); }
  .wallet { padding: 0 2px 4px; }
</style>
