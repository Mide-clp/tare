<!--
  Credit: the source line beside a data set, in the words of the CoinGecko attribution guide (platform Attribution).
  One name for each source. Pools and trades (pool trades, candles, token pools) credit GeckoTerminal.
  Prices and coins credit CoinGecko. prices adds "Price data by CoinGecko" before the GeckoTerminal credit,
  for a data set that shows both. source="coingecko" alone credits prices only.
  solana adds the data read from Solana, so no other source gets credit for it.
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
