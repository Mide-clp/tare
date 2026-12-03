<!--
  Coming soon: a page the design names that Tare does not build yet (its data is not in the API). It is in no list,
  so it opens only from a direct link. The page's name, one sentence in the product review's words (row 83, with this
  page's name), and the two things a user can do today.
-->
<script lang="ts">
  import { Button } from '@platform/ui/components';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import { router } from '../lib/router.svelte';
  import { pageById } from '../lib/pages';

  const page = $derived(pageById(router.route.id));
</script>

<Page>
  {#snippet lede()}<Lede kicker={[page?.name]} sentence="{page?.name ?? 'This page'} is not available yet. Today you can see what your trades cost and plan a cheaper trade." />{/snippet}
  <div class="cs">
    <Button variant="primary" glyph="arrow-right" href="#/costs">See what your trades cost</Button>
    <Button variant="neutral" href="#/planner">Plan a cheaper trade</Button>
  </div>
</Page>

<style>
  .cs { display: flex; flex-wrap: wrap; gap: 8px; }
</style>
