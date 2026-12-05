<!--
  Account for a new user: signed in, nothing saved yet. One field to save the first
  wallet.
-->
<script lang="ts">
  import { Button } from '@platform/ui/components';
  import { signOutNow } from '../../lib/shell/signout';
  import Page from '../../lib/components/Page.svelte';
  import Lede from '../../lib/components/Lede.svelte';
  import Icon from '../../lib/components/Icon.svelte';
  import { session } from '../../lib/session.svelte';
  import { short } from '../../lib/format';
  import type { Wallet } from '../../lib/api';
  import AddWallet from './AddWallet.svelte';

  let { onsaved }: { onsaved?: (w: Wallet) => void } = $props();
</script>

<Page>
  {#snippet lede()}<Lede kicker={['Account', `Signed in as ${short(session.me?.address)}`]} sentence="Welcome. Save a wallet and Tare keeps track of what its trades cost." />{/snippet}
  <div class="solo">
    <section class="card acct-card" aria-labelledby="fu-t">
      <h2 id="fu-t">Save your first wallet</h2>
      <AddWallet large {onsaved} />
    </section>
    <p class="foot"><a class="lnk" href="#/account?tab=data">What Tare keeps about you <Icon name="arrow-right" size={14} /></a>
      <Button variant="neutral" onclick={() => void signOutNow()}>Sign out</Button></p>
  </div>
</Page>

<style>
  .solo { max-width: 860px; display: flex; flex-direction: column; gap: var(--space-section); }
  .acct-card { padding: var(--space-card); display: flex; flex-direction: column; gap: 16px; }
  .acct-card h2 { margin: 0; font: 600 var(--text-h1)/var(--text-h1-lh) var(--font-sans); letter-spacing: -0.01em; }
  .foot { margin: 0; display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
</style>
