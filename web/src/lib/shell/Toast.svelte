<!-- The one toast: ink at the bottom centre of the page, above the phone tab bar, with a fade and an 8 px rise. -->
<script lang="ts">
  import { toastState } from '../toast.svelte';
</script>

<div class="toast" class:on={!!toastState.text} role="status" aria-live="polite">{toastState.text ?? ''}</div>

<style>
  .toast { position: fixed; left: 50%; bottom: 32px; transform: translateX(-50%) translateY(8px); max-width: calc(100vw - 32px); background: var(--primary); color: var(--on-primary); border-radius: var(--radius-md); box-shadow: var(--shadow-pop); padding: 10px 16px; font-size: var(--text-small); line-height: var(--text-small-lh); z-index: var(--z-toast); opacity: 0; pointer-events: none; transition: opacity 150ms linear, transform 200ms var(--ease-studio); }
  .toast.on { opacity: 1; transform: translateX(-50%); }
  @media (width < 1024px) { .toast { bottom: calc(var(--layout-tabbar) + 16px + env(safe-area-inset-bottom)); } }
  @media (prefers-reduced-motion: reduce) { .toast { transition: opacity 150ms linear; transform: translateX(-50%); } }
</style>
