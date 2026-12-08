/**
 * One toast at a time: a plain sentence after an action finishes, for 2.6 s, with a fade and an 8 px rise.
 * The platform has no toast, so Tare keeps this small one. Call toast('Signed out.') from anywhere.
 */
class ToastState {
  text = $state<string | null>(null);
  /** Changes on each toast, so the same words twice still announce. */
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
