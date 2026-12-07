<!--
  Trades (#/token): with no token in the address, every token traded (token/TokenList); with one
  (#/token/{symbol or mint}), that token's page (token/TokenDetail). The two never look alike.
-->
<script lang="ts">
  import { router } from '../lib/router.svelte';
  import TokenList from './token/TokenList.svelte';
  import TokenDetail from './token/TokenDetail.svelte';
  const arg = $derived(router.route.params[0] ?? '');
</script>

{#if arg}<TokenDetail />{:else}<TokenList />{/if}
