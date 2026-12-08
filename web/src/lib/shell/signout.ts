/** Signs out, shows a toast, and reloads the user (Sign out on Account). */
import { signOut } from '../api';
import { session } from '../session.svelte';
import { toast } from '../toast.svelte';
import { router } from '../router.svelte';

export async function signOutNow(): Promise<void> {
  try { await signOut(); toast('Signed out.'); } catch (e) { toast((e as Error).message); return; }
  await session.refresh();
  router.go('#/review');
}
