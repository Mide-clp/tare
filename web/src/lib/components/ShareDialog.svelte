<!--
  Share this report (HANDOFF section 4, ShareDialog; product review 4, C3, C5, C8). A Wide / Square switch with the
  size in words, the card drawn by the server and scaled to the dialog's width, what the image shows, the link's
  rule, then Copy link and Download image (primary).
  - The image: GET /api/wallets/{id}/card.png?size=wide|square (address=show for the short address, code=<share
    code> once a link is made, so the foot prints it). The server refuses a card (409, its own plain words) while
    the report is being read, when trades are not checked yet, or under 0.001 SOL; the dialog shows those words.
  - The link: POST /api/wallets/{id}/share {show_address} answers {code, url, card_url, expires_at, can_take_back}.
    A visitor can make one too (C5); it stops working after 30 days, and only a signed-in user can take it back on
    Account. /r/<code> opens the report read only and is the link preview (its og:image is the wide card).
  Props: walletId, open (bindable), demo (the sample wallet: no address choice), canShowAddress (the person follows
  this report, so the short address may go on the image).
-->
<script lang="ts">
  import { Dialog } from 'bits-ui';
  import { Button, Checkbox } from '@platform/ui/components';
  import Icon from './Icon.svelte';
  import { ApiError, api, seg, withShare } from '../api';
  import { session } from '../session.svelte';
  import { toast } from '../toast.svelte';

  type Size = 'wide' | 'square';
  type Made = { code: string; url: string; card_url: string; expires_at: string | null; can_take_back: boolean; show_address: boolean };

  let { walletId, open = $bindable(false), demo = false, canShowAddress = false }: {
    walletId: string; open?: boolean; demo?: boolean; canShowAddress?: boolean;
  } = $props();

  let size = $state<Size>('wide');
  let showAddress = $state(false);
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
  const addressOn = $derived(showAddress && canShowAddress && !demo);
  // A link made with another address choice no longer matches the image.
  const linkFits = $derived(!!link && link.show_address === addressOn);

  // A new report or a reopened dialog starts again.
  $effect(() => { void walletId; if (!open) { link = null; showAddress = false; refused = null; } });

  // The image, fetched so a refusal shows the server's own words and Download saves the same picture.
  $effect(() => {
    if (!open) return;
    const q = new URLSearchParams({ size });
    if (addressOn) q.set('address', 'show');
    if (link && linkFits) q.set('code', link.code);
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
      try { await navigator.clipboard.writeText(l.url); copied = true; } catch { /* not allowed here */ }
      const rule = !l.expires_at ? '' : l.can_take_back ? 'The link stops working after 30 days. You can turn it off sooner on Account.' : 'It stops working after 30 days.';
      toast((copied ? `Link copied. ${rule}` : `Copy this link: ${l.url}. ${rule}`).trim());
    } catch (e) {
      toast(e instanceof ApiError ? e.message : 'The link could not be made. Try again.');
    }
  }

  function download() {
    if (!blob) return;
    const a = document.createElement('a');
    const url = URL.createObjectURL(blob);
    a.href = url;
    a.download = `tare-${demo ? 'sample' : 'report'}-${size}.png`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
    toast(`${a.download} downloaded.`);
  }

  const shows = $derived(demo ? 'the sample wallet, ' : addressOn ? 'the wallet’s short address, ' : '');
  // What the link opens, said truthfully either way (review 5, D2 and wording 6).
  const linkRule = $derived(demo
    ? 'Anyone with the link can open the sample wallet’s report. The link does not end.'
    : `Anyone with the link can open this report: its trades, their costs and the dates. The wallet’s address is hidden unless you tick the box. ${session.signedIn
      ? 'The link stops working after 30 days; you can turn it off sooner on Account.'
      : 'The link stops working after 30 days; sign in to turn it off sooner.'}`);
</script>

<Dialog.Root bind:open>
  <Dialog.Portal>
    <Dialog.Overlay class="tare-scrim" />
    <Dialog.Content class="tare-dialog share-dialog" aria-describedby="share-shows">
      <Dialog.Title class="d-title">Share this report</Dialog.Title>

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
          <img {src} alt="The share card for this report, as it will be posted" width={sz.w} height={sz.h} class:dim={loading} />
        {:else}
          <span class="ring" role="img" aria-label="Drawing the image"></span>
        {/if}
      </div>

      {#if canShowAddress && !demo}
        <Checkbox bind:checked={showAddress} label="Show this wallet’s short address on the image" />
      {/if}
      <p class="d-note" id="share-shows">The image shows {shows}the dates and what the trades cost. Nothing else.</p>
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
  /* the arrow sits beside its words, never above them (review 5, D6) */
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
