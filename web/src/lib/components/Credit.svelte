<!--
  Credit: the source line beside a data set. Tare's market data all comes from CoinGecko's on-chain endpoints (pools,
  pool trades, candles, token prices), so the credit is GeckoTerminal's, in the words CoinGecko's attribution guide
  gives. solana adds what was read from Solana itself, so nothing read there is credited to anyone else.
  Props: source ('geckoterminal' by default), words, logo, variant, solana (a short line, e.g. "Trades from Solana").
-->
<script lang="ts">
  import { Attribution, type AttributionSource, type AttributionWords } from '@platform/ui/components';

  let { source = 'geckoterminal', words, logo = false, variant = 'compact', solana = '' }: {
    source?: AttributionSource; words?: AttributionWords; logo?: boolean; variant?: 'compact' | 'full'; solana?: string;
  } = $props();
</script>

{#if solana}<span class="credit-sol">{solana}.</span>{' '}{/if}<Attribution {source} {words} {logo} {variant} app="tare" />

<style>
  .credit-sol { color: var(--fg-muted); }
</style>
