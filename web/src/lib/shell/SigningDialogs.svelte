<!--
  Stop signing and Resume (HANDOFF section 3), on the platform ConfirmDialog: Stop opens at 0 ms with no motion (its
  key "stop" makes it instant), the safe choice focused. POST /api/me/stop and POST /api/me/resume {confirm: true};
  both answer with /api/me. Only this user's account is affected.
-->
<script lang="ts">
  import { ConfirmDialog } from '@platform/ui/components';
  import { shell } from './shell.svelte';
  import { session } from '../session.svelte';
  import { resumeSigning, stopSigning } from '../api';
  import { toast } from '../toast.svelte';
</script>

<ConfirmDialog bind:open={shell.stop} key="stop" kind="Your account only" title="Stop signing?"
  body="Tare will not build or send any trade for you until you resume. Reading and prices carry on."
  rows={[{ label: 'Practice mode', value: session.status?.practice ? 'On' : 'Off' }]}
  backOut="Keep signing on" confirm="Stop signing" variant="destructive-solid" pendingLabel="Stopping"
  onconfirm={async () => { session.setMe(await stopSigning()); toast('Signing is stopped.'); }} />

<ConfirmDialog bind:open={shell.resume} key="resume" kind="Your account only" title="Resume your signing?"
  body="Trades can be built again from Plan a trade, inside your limits. Practice mode stays as it is."
  backOut="Stay stopped" confirm="Resume" variant="primary" pendingLabel="Resuming"
  onconfirm={async () => { session.setMe(await resumeSigning()); toast('Signing is back on.'); }} />
