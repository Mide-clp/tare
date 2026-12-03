<!--
  Coming soon: the page a design names that Tare does not build yet (its data is not in the API). The page's name,
  one plain line, and the way back. It never shows sample figures.
-->
<script lang="ts">
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import { router } from '../lib/router.svelte';
  import { pageById, hrefOf } from '../lib/pages';

  const page = $derived(pageById(router.route.id));
  const costs = $derived(pageById('costs'));
</script>

<Page>
  {#snippet lede()}<Lede kicker={[page?.name]} sentence="Coming soon." meta="This page is not built yet. What it cost and Your wallet show this report today." />{/snippet}
  <p>{#if costs}<a class="lnk" href={hrefOf(costs)}>See what it cost</a>{/if}</p>
</Page>
