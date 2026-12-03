<!-- A screen not built yet: only the page's name. The screen builders replace each file in screens/ that uses it. -->
<script lang="ts">
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  let { name }: { name: string } = $props();
</script>

<Page>
  {#snippet lede()}<Lede sentence={name} />{/snippet}
</Page>
