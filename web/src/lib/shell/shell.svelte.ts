/**
 * Which of the shell's own dialogs is open. Any screen can open one: shell.signIn = true opens the sign-in dialog,
 * shell.search = true the command bar, shell.stop / shell.resume the signing switch dialogs, shell.keys the keys sheet.
 */
class ShellState {
  signIn = $state(false);
  search = $state(false);
  keys = $state(false);
  more = $state(false);
  stop = $state(false);
  resume = $state(false);
  /** The wallet pages' period (Day, Week, Month). Screens read it to narrow their requests. */
  period = $state<'day' | 'week' | 'month'>('month');
}
export const shell = new ShellState();
