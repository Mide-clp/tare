<!--
  Credit: the source line beside a data set, in the words CoinGecko's attribution guide gives (the platform's
  Attribution). One name per source: pools and trades (pool trades, candles, each token's pools) are GeckoTerminal's,
  prices and coins are CoinGecko's. prices adds "Price data by CoinGecko" before the GeckoTerminal credit, for a data
  set that shows both; source="coingecko" alone credits prices only. solana adds what was read from Solana itself, so
  nothing read there is credited to anyone else.
  Props: source ('geckoterminal' by default), words, logo, variant, prices, solana (a short line, e.g. "Trades from Solana").
-->
<script lang="ts">
  import { Attribution, type AttributionSource, type AttributionWords } from '@platform/ui/components';

  let { source = 'geckoterminal', words, logo = false, variant = 'compact', prices = false, solana = '' }: {
    source?: AttributionSource; words?: AttributionWords; logo?: boolean; variant?: 'compact' | 'full'; prices?: boolean; solana?: string;
  } = $props();
</script>

{#if solana}<span class="credit-sol">{solana}.</span>{' '}{/if}{#if prices && source !== 'coingecko'}<Attribution source="coingecko" words="price" {logo} {variant} app="tare" /><span class="credit-sep" aria-hidden="true">·</span>{/if}<Attribution {source} {words} {logo} {variant} app="tare" />

<style>
  .credit-sol { color: var(--fg-muted); }
  .credit-sep { color: var(--fg-muted); margin: 0 0.4em; }
</style>
