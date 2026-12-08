/**
 * Each help bubble opens in the top layer of the browser, above and outside all content on the page.
 *
 * The platform InfoTip draws its bubble as `position: fixed` from the box of the mark, after the mark in the DOM.
 * Fixed is relative to the screen only when no ancestor has a transform, a filter or `contain`.
 * The rise animation on the cost pages leaves `transform` on its rows. The bottom sheet on the phone has both.
 * Thus, in a panel, a sheet or a dialog, the bubble moves by the panel offset, and can go off screen.
 * An overflowing panel or a higher stacking context can also clip or cover it.
 *
 * As a manual popover, the bubble is in the top layer. Its fixed position is relative to the screen,
 * no overflow clips it, and no z-index covers it. It stays where Svelte put it in the DOM.
 * Thus the focus, Escape, outside-click and placement logic of InfoTip still work.
 * Apps never edit platform/ (PLATFORM-CHANGES.md), so this wraps it here.
 * It is one observer for the document. HelpMark, HelpTerm and StateChip start it.
 */

const BUBBLE = '[data-infotip-bubble]';
let started = false;

function lift(el: Element) {
  if (!(el instanceof HTMLElement) || typeof el.showPopover !== 'function') return;
  if (!el.hasAttribute('popover')) el.setAttribute('popover', 'manual');
  if (el.isConnected && !el.matches(':popover-open')) {
    try { el.showPopover(); } catch { /* already open, or not in the document */ }
  }
}

/** Starts the observer once. It is safe to call from each help mark. */
export function liftTips() {
  if (started || typeof document === 'undefined' || typeof MutationObserver === 'undefined') return;
  if (typeof HTMLElement.prototype.showPopover !== 'function') return; // older browsers keep the platform placement
  started = true;
  document.querySelectorAll(BUBBLE).forEach(lift);
  new MutationObserver((records) => {
    for (const r of records) for (const n of r.addedNodes) {
      if (!(n instanceof Element)) continue;
      if (n.matches(BUBBLE)) lift(n);
      else n.querySelectorAll(BUBBLE).forEach(lift);
    }
  }).observe(document.documentElement, { childList: true, subtree: true });
}
