<!--
  The one "no wallet yet" state for all wallet pages. The shell shows it when no wallet is picked:
  none pasted or saved, and none named in the address. During a read, the page keeps its own loading state.
  It has no period switch, spinner, zero, chart or table. It has the heading, one card that tells what this page
  shows, and Check a wallet.
-->
<script lang="ts">
  import { Button } from '@platform/ui/components';
  import Page from './Page.svelte';
  import Lede from './Lede.svelte';
  import Icon from './Icon.svelte';
  import { router } from '../router.svelte';

  let { page }: { page: string } = $props();
  const WHAT: Record<string, string> = {
    costs: 'what its trades cost',
    token: 'its trades, token by token',
    money: 'what it made',
    rule: 'how its selling did against the rule',
    exits: 'how its sales went against its exit plans',
    moves: 'anything in it that was not a trade',
    limits: 'how its trades sat against your limits',
    ready: 'whether it is ready for bigger trades',
  };
  const what = $derived(WHAT[page] ?? 'what its trades cost');
</script>

<Page>
  {#snippet lede()}<Lede sentence="No wallet is picked yet." />{/snippet}
  <section class="card nw">
    <span class="nw-g" aria-hidden="true"><Icon name="wallet" size={20} /></span>
    <p class="nw-t">Check a wallet on Review to see {what}. Your first trades show in under a minute.</p>
    <div><Button variant="primary" onclick={() => router.go('#/review')}>Check a wallet</Button></div>
  </section>
</Page>

<style>
  .nw { max-width: 640px; padding: var(--space-card); display: flex; flex-direction: column; gap: 12px; }
  .nw-g { width: 40px; height: 40px; border-radius: var(--radius-md); background: var(--bg-sunk); display: inline-flex; align-items: center; justify-content: center; color: var(--fg); }
  .nw-t { margin: 0; max-width: 60ch; }
</style>
