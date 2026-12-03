/**
 * One toast at a time (HANDOFF section 6): a plain sentence after an action finishes, 2.6 s, fade and an 8 px rise.
 * The platform has no toast yet, so Tare keeps this small one. toast('Signed out.') from anywhere.
 */
class ToastState {
  text = $state<string | null>(null);
  /** Changes on every toast, so the same words twice still announce. */
  n = $state(0);
  private t: ReturnType<typeof setTimeout> | undefined;
  show(text: string, ms = 2600) {
    this.text = text;
    this.n += 1;
    clearTimeout(this.t);
    this.t = setTimeout(() => { this.text = null; }, ms);
  }
}
export const toastState = new ToastState();
export const toast = (text: string) => toastState.show(text);
