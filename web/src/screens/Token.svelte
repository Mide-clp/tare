<!--
  Trades (#/token): with no token in the address, all tokens traded (token/TokenList).
  With a token (#/token/{symbol or mint}), the page of that token (token/TokenDetail). The two look different.
-->
<script lang="ts">
  import { router } from '../lib/router.svelte';
  import TokenList from './token/TokenList.svelte';
  import TokenDetail from './token/TokenDetail.svelte';
  const arg = $derived(router.route.params[0] ?? '');
</script>

{#if arg}<TokenDetail />{:else}<TokenList />{/if}
