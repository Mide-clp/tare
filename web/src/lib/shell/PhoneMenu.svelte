<!--
  The phone's menu button in the top bar, beside the account button (Sign in, or the signed-in wallet, which
  opens Account). It holds Check another wallet, Light or Dark, and Admin for the operator.
-->
<script lang="ts">
  import { Menu, type MenuEntry } from '@platform/ui/components';
  import Icon from '../components/Icon.svelte';
  import { session } from '../session.svelte';
  import { theme } from '../theme.svelte';
  const items = $derived<MenuEntry[]>([
    { key: 'another', title: 'Check another wallet', href: '#/review' },
    { key: 'theme', title: theme.current === 'night' ? 'Light' : 'Dark', onselect: () => theme.toggle() },
    ...(session.isAdmin ? [{ key: 'admin', title: 'Admin', href: '#/admin' } as MenuEntry] : []),
  ]);
</script>

<Menu label="Menu" {items} align="end">
  {#snippet trigger({ props })}
    <button {...props} type="button" class="pm"><Icon name="menu" size={16} /><span class="pm-w">Menu</span></button>
  {/snippet}
</Menu>

<style>
  .pm { display: inline-flex; align-items: center; gap: 6px; min-height: 44px; padding: 0 10px; border-radius: var(--radius-md); background: none; color: var(--fg); font: 500 var(--text-small)/1 var(--font-sans); cursor: pointer; }
  .pm:hover, .pm[data-state="open"] { background: var(--bg-hover); }
</style>
