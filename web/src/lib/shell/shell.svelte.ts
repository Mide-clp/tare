import { router } from '../router.svelte';
import { DEFAULT_PERIOD, periodOf, type Period } from '../period';
/**
 * Which of the shell's own dialogs is open. Any screen can open one: shell.signIn = true opens the sign-in dialog,
 * shell.search = true the command bar, shell.keys the keys sheet,
 * shell.terms the All terms glossary ('' at the top, or a glossary word or its key from lib/copy/glossary.ts to open at that word).
 */
class ShellState {
  signIn = $state(false);
  search = $state(false);
  keys = $state(false);
  more = $state(false);
  terms = $state<string | null>(null);
  /** Where focus goes when All terms closes, when not what had it on opening (a help tip's link, gone by then). */
  termsBack: HTMLElement | null = null;
  /** The period a signed-in person keeps with their account (set by the session once it knows them). */
  kept = $state<Period | null>(null);
  /** The wallet pages' period (7 days to 1 year), carried in the address as period=; with none there, the one kept
   *  with the account, else 1 month. Every wallet page reads it for its requests. */
  get period(): Period { return periodOf(router.carry.period) ?? this.kept ?? DEFAULT_PERIOD; }
  set period(v: Period) { router.setCarry('period', v); this.onperiod?.(v); }
  /** Called when the person picks a period (the session keeps it with the account). */
  onperiod: ((p: Period) => void) | null = null;
}
export const shell = new ShellState();
