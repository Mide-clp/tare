<!--
  Share this report. A Wide / Square switch with the size in words.
  The card, drawn by the server and scaled to the dialog width. What the image shows, and the rule of the link.
  Then Copy link and Download image (primary).
  - The image: GET /api/wallets/{id}/card.png?size=wide|square. address=show adds the short address.
    code=<share code> is set after a link is made, so the foot prints it.
    The server refuses a card (409, with its own plain words) during a read, when trades are still to check,
    or under 0.001 SOL. The dialog shows those words.
  - The link: POST /api/wallets/{id}/share {show_address} answers {code, url, card_url, expires_at, can_take_back}.
    A visitor can also make one. It stops after 30 days. Only a signed-in user can take it back on Account.
    /r/<code> opens the report read only. It is also the link preview (its og:image is the wide card).
  Props: walletId, open (bindable), canShowAddress (the person follows this report, so the image may show the
  short address).
-->
<script lang="ts">
  import { Dialog } from 'bits-ui';
  import { Button } from '@platform/ui/components';
  import Icon from './Icon.svelte';
  import { ApiError, api, seg, withShare } from '../api';
  import { afterSeconds, atWords } from '../when';
  import { session } from '../session.svelte';
  import { toast } from '../toast.svelte';

  type Size = 'wide' | 'square';
  type Made = { code: string; url: string; card_url: string; expires_at: string | null; can_take_back: boolean; show_address: boolean };

  let { walletId, open = $bindable(false), canShowAddress = false, range = '' }: {
    /** The dates of the period as a query (from=&to=), so the card shows the same dates as the page */
    range?: string;
    walletId: string; open?: boolean; canShowAddress?: boolean;
  } = $props();

  let size = $state<Size>('wide');
  let link = $state<Made | null>(null);
  let src = $state<string | null>(null);
  let blob = $state<Blob | null>(null);
  let refused = $state<string | null>(null);
  let loading = $state(false);
  let making = $state(false);

  const SIZES: { id: Size; label: string; words: string; w: number; h: number }[] = [
    { id: 'wide', label: 'Wide', words: '1200 × 630, for posts and link previews', w: 1200, h: 630 },
    { id: 'square', label: 'Square', words: '1080 × 1080, for chats and stories', w: 1080, h: 1080 },
  ];
  const sz = $derived(SIZES.find((s) => s.id === size)!);
  // The card never shows the address.
  const addressOn = false;
  // A link made with another address choice does not match the image.
  const linkFits = $derived(!!link && link.show_address === addressOn);

  // A new report or a reopened dialog starts from the beginning.
  $effect(() => { void walletId; if (!open) { link = null; refused = null; } });

  // Fetch the image, so a refusal shows the server message and Download saves the same picture.
  $effect(() => {
    if (!open) return;
    const q = new URLSearchParams({ size });
    if (addressOn) q.set('address', 'show');
    if (link && linkFits) q.set('code', link.code);
    for (const [k, v] of new URLSearchParams(range)) if (k === 'from' || k === 'to') q.set(k, v);
    const path = withShare(`/api/wallets/${seg(walletId)}/card.png?${q}`);
    const ctl = new AbortController();
    let url: string | null = null;
    loading = true;
    fetch(path, { credentials: 'same-origin', signal: ctl.signal })
      .then(async (res) => {
        if (!res.ok) {
          const d = (await res.json().catch(() => ({}))) as { error?: string };
          refused = d.error ?? 'The image could not be made. Try again.';
          blob = null; src = null;
          return;
        }
        const b = await res.blob();
        url = URL.createObjectURL(b);
        refused = null; blob = b; src = url;
      })
      .catch((e: Error) => { if (e.name !== 'AbortError') { refused = 'Tare did not answer. Check your connection, then try again.'; src = null; blob = null; } })
      .finally(() => { if (!ctl.signal.aborted) loading = false; });
    return () => { ctl.abort(); if (url) URL.revokeObjectURL(url); };
  });

  async function makeLink(): Promise<Made> {
    if (link && linkFits) return link;
    making = true;
    try {
      link = await api.post<Made>(`/api/wallets/${seg(walletId)}/share`, { show_address: addressOn });
      return link;
    } finally { making = false; }
  }

  async function copyLink() {
    try {
      const l = await makeLink();
      let copied = false;
      try { await navigator.clipboard.writeText(l.url); copied = true; } catch { /* the browser does not allow clipboard access here */ }
      const rule = !l.expires_at ? '' : l.can_take_back ? 'The link stops working after 30 days. You can turn it off sooner on Account.' : 'It stops working after 30 days.';
      toast((copied ? `Link copied. ${rule}` : `Copy this link: ${l.url}. ${rule}`).trim());
    } catch (e) {
      toast(e instanceof ApiError && e.status === 429 && e.retryAfter ? `You can make another share link ${atWords(afterSeconds(e.retryAfter))}.`
        : e instanceof ApiError ? e.message : 'The link could not be made. Try again.');
    }
  }

  function download() {
    if (!blob) return;
    const a = document.createElement('a');
    const url = URL.createObjectURL(blob);
    a.href = url;
    a.download = `tare-report-${size}.png`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
    toast(`${a.download} downloaded.`);
  }

  const shows = 'this wallet’s dates';
  // What the link opens, said truthfully for both cases.
  const linkRule = $derived(`Anyone with the link can open this report: its trades, their costs and the dates. Never the wallet’s address. ${session.signedIn
      ? 'The link stops working after 30 days; you can turn it off sooner on Account.'
      : 'The link stops working after 30 days; sign in to turn it off sooner.'}`);
</script>

<Dialog.Root bind:open>
  <Dialog.Portal>
    <Dialog.Overlay class="tare-scrim" />
    <Dialog.Content class="tare-dialog share-dialog" aria-describedby="share-shows">
      <Dialog.Title class="d-title">Share this result</Dialog.Title>

      <div class="share-seg">
        <div class="seg" role="group" aria-label="Image size">
          {#each SIZES as s (s.id)}
            <button type="button" aria-pressed={size === s.id} onclick={() => (size = s.id)}>{s.label}</button>
          {/each}
        </div>
        <span class="muted">{sz.words}</span>
      </div>

      <div class="fit" style:aspect-ratio="{sz.w} / {sz.h}" aria-busy={loading}>
        {#if refused}
          <p class="refused" role="alert">{refused}</p>
        {:else if src}
          <img {src} alt="The share card for this result, as it will be posted" width={sz.w} height={sz.h} class:dim={loading} />
        {:else}
          <span class="ring" role="img" aria-label="Drawing the image"></span>
        {/if}
      </div>

      <p class="d-note" id="share-shows">The image shows {shows}: what it made or lost, its slippage, fees and tips, and where it went. Never its address.</p>
      {#if !session.shared}<p class="d-note">{linkRule}</p>{/if}

      <div class="d-buttons">
        {#if !session.shared}
          <Button variant="neutral" pending={making} pendingLabel="Making the link" onclick={copyLink}>Copy link</Button>
        {/if}
        <Button variant="primary" unavailable={blob ? undefined : refused ?? 'The image is still being drawn.'} onclick={download}><span class="dl"><Icon name="download" size={16} />Download image</span></Button>
      </div>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<style>
  .share-seg { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; font-size: var(--text-small); margin: 4px 0 12px; }
  .muted { color: var(--fg-muted); }
  /* the arrow sits beside its words, never above them */
  .dl { display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; }
  .fit { position: relative; width: 100%; display: grid; place-items: center; overflow: hidden; border-radius: var(--radius-md);
    box-shadow: 0 0 0 1px var(--border-subtle); background: var(--bg-sunk); margin: 0 0 12px; }
  .fit img { display: block; width: 100%; height: 100%; object-fit: contain; }
  .fit img.dim { opacity: 0.6; }
  .refused { margin: 0; padding: 16px; color: var(--fg-muted); font-size: var(--text-small); line-height: var(--text-small-lh); text-align: center; }
  .ring { width: 16px; height: 16px; border-radius: 50%; border: 2px solid var(--border); border-top-color: var(--fg-muted); animation: spin 0.8s linear infinite; }
  @keyframes spin { to { transform: rotate(360deg); } }
  @media (prefers-reduced-motion: reduce) { .ring { animation: none; } }
</style>
