import { router } from '../router.svelte';
import { DEFAULT_PERIOD, periodOf, type Period } from '../period';
/**
 * Which dialog of the shell is open. Any screen can open one.
 * shell.signIn = true opens the sign-in dialog. shell.search = true opens the command bar. shell.keys opens the keys sheet.
 * shell.terms opens the All terms glossary: '' at the top, or at a glossary word or its key (lib/copy/glossary.ts).
 */
class ShellState {
  signIn = $state(false);
  search = $state(false);
  keys = $state(false);
  more = $state(false);
  terms = $state<string | null>(null);
  /** Where focus goes when All terms closes, if the element that opened it is gone (for example, a help tip link). */
  termsBack: HTMLElement | null = null;
  /** The period kept with the account of a signed-in person. The session sets it after sign-in. */
  kept = $state<Period | null>(null);
  /** The period of the wallet pages (7 days to 1 year). The address carries it as period=.
   *  Without it, the period kept with the account applies, else 1 month. All wallet pages use it in requests. */
  get period(): Period { return periodOf(router.carry.period) ?? this.kept ?? DEFAULT_PERIOD; }
  set period(v: Period) { router.setCarry('period', v); this.onperiod?.(v); }
  /** Called when the person picks a period. The session keeps it with the account. */
  onperiod: ((p: Period) => void) | null = null;
}
export const shell = new ShellState();
