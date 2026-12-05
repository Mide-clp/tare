<!--
  Plan a trade's two line tabs (HANDOFF redraw item 7): "Plan the trade" and "Check the token", at the top of both
  pages, carrying the token across. Check a token lives inside Plan a trade; it is not a place of its own.
  Props: here ('plan' or 'check'), mint (the token in view, if any).
-->
<script lang="ts">
  let { here, mint = null }: { here: 'plan' | 'check'; mint?: string | null } = $props();
  const planHref = $derived(mint ? `#/planner?token=${encodeURIComponent(mint)}` : '#/planner');
  const checkHref = $derived(mint ? `#/safety/${encodeURIComponent(mint)}` : '#/safety');
</script>

<nav class="ptabs" aria-label="Plan a trade">
  <a href={planHref} aria-current={here === 'plan' ? 'page' : undefined}>Plan the trade</a>
  <a href={checkHref} aria-current={here === 'check' ? 'page' : undefined}>Check the token</a>
</nav>

<style>
  .ptabs { display: flex; gap: 24px; border-bottom: 1px solid var(--border-subtle); margin: 0 0 16px; }
  .ptabs a { padding: 10px 0; color: var(--fg-muted); text-decoration: none; font-weight: 500; border-bottom: 2px solid transparent; margin-bottom: -1px; }
  .ptabs a[aria-current='page'] { color: var(--fg); border-bottom-color: var(--fg); }
  .ptabs a:hover { color: var(--fg); }
  @media (width < 1024px) { .ptabs a { min-height: 44px; display: inline-flex; align-items: center; } }
</style>
