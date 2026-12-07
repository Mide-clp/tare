/**
 * Every help bubble opens in the browser's top layer, above and outside everything on the page.
 *
 * The platform InfoTip draws its bubble as `position: fixed` from the mark's box, right after the mark in the DOM.
 * Fixed is only relative to the screen while no ancestor has a transform, a filter or `contain`: the cost pages'
 * rise animation leaves `transform` on its rows, and the phone's bottom sheet has both, so inside a panel, a sheet or
 * a dialog the bubble was placed off by the panel's offset (off screen on desk, behind or outside the sheet on the
 * phone) and the mark seemed to open nothing. An overflowing panel or a higher stacking context clipped or covered it
 * too.
 *
 * Shown as a manual popover, the bubble is in the top layer: its fixed position is the screen's again, no overflow
 * clips it and no z-index covers it. It stays where Svelte put it in the DOM, so the InfoTip's own focus, Escape,
 * outside-click and placement logic work as before. Apps never edit platform/ (PLATFORM-CHANGES.md), so this wraps
 * around it here: one observer for the document, started by HelpMark, HelpTerm and StateChip.
 */

const BUBBLE = '[data-infotip-bubble]';
let started = false;

function lift(el: Element) {
  if (!(el instanceof HTMLElement) || typeof el.showPopover !== 'function') return;
  if (!el.hasAttribute('popover')) el.setAttribute('popover', 'manual');
  if (el.isConnected && !el.matches(':popover-open')) {
    try { el.showPopover(); } catch { /* already open or not in the document: nothing to do */ }
  }
}

/** Starts the observer once; safe to call from every help mark. */
export function liftTips() {
  if (started || typeof document === 'undefined' || typeof MutationObserver === 'undefined') return;
  if (typeof HTMLElement.prototype.showPopover !== 'function') return; // older browsers keep the platform's placement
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
