/**
 * Light (paper, the default) or dark (night). index.html sets data-theme before the first paint,
 * from ?theme= or the saved choice. toggle() cross-fades the colours over motion.theme (300 ms),
 * unless motion is reduced. It keeps the choice in local storage.
 */
const KEY = 'tare.theme';
export type Theme = 'paper' | 'night';

export const reducedMotion = () => typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches;

class ThemeState {
  current = $state<Theme>(typeof document !== 'undefined' && document.documentElement.dataset.theme === 'night' ? 'night' : 'paper');
  set(t: Theme) {
    const root = document.documentElement;
    if (!reducedMotion()) {
      root.classList.add('theme-fade');
      setTimeout(() => root.classList.remove('theme-fade'), 340);
    }
    root.dataset.theme = t;
    this.current = t;
    try { localStorage.setItem(KEY, t); } catch { /* not kept */ }
  }
  toggle() { this.set(this.current === 'night' ? 'paper' : 'night'); }
}

export const theme = new ThemeState();
