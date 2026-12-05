<!--
  Account (#/account; HANDOFF section 5): the user's own controls. Three forms by who is asking:
    visitor            not signed in: what signing in adds, what this browser keeps (account/Visitor)
    shared             not signed in and holding a share link (?share= in the address): the report is read only
    new                signed in with no saved wallet: one example row and one field (account/FirstUse)
    signed in          tabs Your wallets, Share links (tab=shares), Your data (tab=data); a table and the detail panel
  Keys: 1 2 3 the tabs, N add a wallet, J and K the rows (the table's), Enter opens a wallet, Escape clears the pick.
  Reads GET /api/me, GET /api/wallets (session), GET /api/wallets/{id}/costs for each ready wallet; writes through
  the panel (label, privacy, refresh, share, remove), POST /api/wallets and DELETE /api/me.
-->
<script lang="ts">
  import { Button, ConfirmDialog } from '@platform/ui/components';
  import { MediaQuery } from 'svelte/reactivity';
  import { ui } from '@platform/ui/context';
  import type { TableColumn } from '../lib/components/Table.svelte';
  import Page from '../lib/components/Page.svelte';
  import Lede from '../lib/components/Lede.svelte';
  import Table from '../lib/components/Table.svelte';
  import DetailPanel from '../lib/components/DetailPanel.svelte';
  import StateChip from '../lib/components/StateChip.svelte';
  import Icon from '../lib/components/Icon.svelte';
  import Disclosure from '../lib/components/Disclosure.svelte';
  import { seg, type Wallet } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { shell } from '../lib/shell/shell.svelte';
  import { router } from '../lib/router.svelte';
  import { toast } from '../lib/toast.svelte';
  import { num, pct, plural, short } from '../lib/format';
  import { costsOf, nameOf, standing, statusLook, windowWords, working, type Costs } from './start/reports';
  import Visitor from './account/Visitor.svelte';
  import FirstUse from './account/FirstUse.svelte';
  import AddWallet from './account/AddWallet.svelte';
  import WalletPanel from './account/WalletPanel.svelte';
  import DeleteData from './account/DeleteData.svelte';
  import { copy, shares, type ShareLink } from './account/shares.svelte';

  const phone = new MediaQuery('(width < 1024px)', false);
  type Tab = 'wallets' | 'shares' | 'data';
  const TABS: { id: Tab; label: string }[] = [{ id: 'wallets', label: 'Your wallets' }, { id: 'shares', label: 'Share links' }, { id: 'data', label: 'Your data' }];

  const shared = session.shared;
  const tab = $derived<Tab>((['shares', 'data'] as const).find((t) => t === router.route.query.get('tab')) ?? 'wallets');
  const mine = $derived(session.wallets.filter((w) => w.yours));
  const me = $derived(session.me);

  let pickId = $state<string | null>(null);
  let pickLink = $state<string | null>(null);
  let pickKept = $state<string | null>(null);
  let sheet = $state(false);
  let deleting = $state(false);
  let turningOff = $state<ShareLink | null>(null);
  let addField = $state<HTMLInputElement | null>(null);
  let costs = $state<Record<string, Costs | null>>({});

  const picked = $derived(mine.find((w) => w.id === pickId) ?? null);
  const link = $derived(shares.made.find((l) => l.token === pickLink) ?? null);

  function setTab(t: Tab) {
    if (t === tab) return;
    pickId = null; pickLink = null; pickKept = null; sheet = false;
    router.setQuery({ tab: t === 'wallets' ? null : t });
  }
  function addWallet() {
    setTab('wallets');
    pickId = null;
    sheet = true;
    setTimeout(() => addField?.focus(), 0);
  }
  function openWallet(w: Wallet) {
    if (w.status !== 'ready') return;
    session.useWallet(w.id);
    router.go('#/costs');
  }

  // Each ready wallet's cost (the list carries none yet).
  $effect(() => {
    let live = true;
    for (const w of mine) {
      if (w.status !== 'ready') continue;
      costsOf(w).then((c) => { if (live) costs[w.id] = c; }).catch(() => { if (live) costs[w.id] = null; });
    }
    return () => { live = false; };
  });
  // While a report is being made, ask again every 4 s.
  $effect(() => {
    if (!session.signedIn || !mine.some(working)) return;
    const t = setInterval(() => void session.refresh(), 4000);
    return () => clearInterval(t);
  });

  // ---- the lede, per tab -----------------------------------------------------------------------------------------
  const privateN = $derived(mine.filter((w) => w.private).length);
  const openLinks = $derived(shares.made.filter((l) => !l.off).length);
  const sentence = $derived(tab === 'data' ? 'Your data is yours. Take a copy, or delete all of it, at any time.'
    : tab === 'shares' ? 'A share link opens one wallet\'s report, read only, until you turn it off.'
    : `You keep ${plural(mine.length, 'wallet')} here. ${privateN === 0 ? (mine.length === 1 ? 'It is public.' : 'All are public.') : privateN === mine.length ? (mine.length === 1 ? 'It is private.' : 'All are private.') : `${num(privateN)} ${privateN === 1 ? 'is' : 'are'} private.`}`);

  // ---- tables ----------------------------------------------------------------------------------------------------
  const walletCols: TableColumn<Wallet>[] = [
    { key: 'name', label: 'Name', sortable: true, sortValue: (w) => nameOf(w).toLowerCase() },
    { key: 'address', label: 'Address', mono: true, width: '120px' },
    { key: 'who', label: 'Who can see it', width: '130px' },
    { key: 'trades', label: 'Trades', align: 'right', figure: true, width: '72px', sortable: true, sortValue: (w) => w.swaps_found },
    { key: 'cost', label: 'Cost', align: 'right', figure: true, width: '80px', sortable: true, sortValue: (w) => costs[w.id]?.totals.cost_bps ?? -1 },
    { key: 'status', label: 'Report', width: '150px' },
    { key: 'open', label: '', width: '64px' },
  ];
  type LinkRow = ShareLink & Record<string, unknown>;
  const linkCols: TableColumn<LinkRow>[] = [
    { key: 'name', label: 'Wallet' },
    { key: 'token', label: 'Link', mono: true, width: '120px' },
    { key: 'madeAt', label: 'Made', width: '110px' },
    { key: 'off', label: 'Now', width: '110px' },
  ];
  type Kept = { id: string; what: string; now: string; how: string };
  const kept = $derived.by<Kept[]>(() => {
    if (!me) return [];
    const hour = me.allowances.find((a) => a.kind === 'report_hour'), day = me.allowances.find((a) => a.kind === 'report_day');
    const trades = mine.reduce((a, w) => a + w.swaps_found, 0);
    const rows: Kept[] = [
      { id: 'wallets', what: 'The wallets you keep, and the names you gave them', now: plural(me.reports, 'wallet'), how: 'Until you remove them' },
      { id: 'trades', what: 'Each wallet\'s transactions, trades and prices', now: plural(trades, 'trade'), how: 'Until you remove the wallet' },
      { id: 'addresses', what: 'The wallet addresses you signed in with', now: plural(me.addresses.length, 'address', 'addresses'), how: 'Until you delete your data' },
      { id: 'practice', what: 'Practice mode', now: me.practice ? 'On' : 'Off', how: 'Until you delete your data' },
    ];
    // On sample data only no wallet can be added, so the counts of wallets added are left out (product review 15).
    const sampleOnly = session.status?.mode === 'replay' && !session.status.can_add_wallet;
    if (hour && !sampleOnly) rows.push({ id: 'hour', what: 'Wallets you added this hour', now: `${num(hour.used)} of ${num(hour.limit)}`, how: `Counted for ${windowWords(hour.window_s)}` });
    if (day && !sampleOnly) rows.push({ id: 'day', what: 'Wallets you added today', now: `${num(day.used)} of ${num(day.limit)}`, how: `Counted for ${windowWords(day.window_s)}` });
    rows.push({ id: 'calls', what: 'Prices Tare looked up for your wallets today', now: num(me.calls_today), how: 'Counted by day' });
    return rows;
  });
  const keptPick = $derived(kept.find((k) => k.id === pickKept) ?? null);
  const keptCols: TableColumn<Kept>[] = [
    { key: 'what', label: 'What Tare keeps' },
    { key: 'now', label: 'Now', align: 'right', width: '120px' },
    { key: 'how', label: 'For how long', width: '200px' },
  ];
  const hhmm = (iso: string) => new Date(iso).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' });

  // ---- keys --------------------------------------------------------------------------------------------------------
  function onkey(e: KeyboardEvent) {
    if (!session.signedIn || e.metaKey || e.ctrlKey || e.altKey || ui.blocking > 0 || shell.signIn || shell.search || deleting) return;
    const t = e.target as HTMLElement | null;
    if (t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.isContentEditable)) return;
    if (e.key === '1' || e.key === '2' || e.key === '3') { setTab(TABS[Number(e.key) - 1].id); e.preventDefault(); }
    else if (e.key.toLowerCase() === 'n' && !e.repeat) { addWallet(); e.preventDefault(); }
    else if (e.key === 'Escape' && (pickId || pickLink || pickKept)) { pickId = null; pickLink = null; pickKept = null; sheet = false; }
  }
  function tabKey(e: KeyboardEvent) {
    const i = TABS.findIndex((x) => x.id === tab);
    const j = e.key === 'ArrowRight' ? Math.min(TABS.length - 1, i + 1) : e.key === 'ArrowLeft' ? Math.max(0, i - 1) : -1;
    if (j < 0 || j === i) return;
    e.preventDefault();
    setTab(TABS[j].id);
    queueMicrotask(() => (document.getElementById(`acct-tab-${TABS[j].id}`) as HTMLElement | null)?.focus());
  }
</script>

<svelte:window onkeydown={onkey} />

{#if !session.loaded}
  <Page>{#snippet lede()}<Lede kicker={['Account']} sentence="Reading your account." />{/snippet}</Page>
{:else if !session.signedIn}
  <Visitor {shared} />
{:else if !mine.length && tab === 'wallets'}
  <FirstUse onsaved={(w) => { pickId = w.id; }} />
{:else}
  <Page>
    {#snippet lede()}<Lede kicker={['Account', `Signed in as ${short(me?.address)}`]} {sentence} />{/snippet}

    <div class="head">
      <div class="seg" role="tablist" aria-label="Account" tabindex="-1" onkeydown={tabKey}>
        {#each TABS as t (t.id)}
          <button type="button" role="tab" id="acct-tab-{t.id}" aria-selected={t.id === tab} aria-controls="acct-body" tabindex={t.id === tab ? 0 : -1}
            title="{t.label} ({TABS.indexOf(t) + 1})" onclick={() => setTab(t.id)}>{t.label}</button>
        {/each}
      </div>
      {#if tab === 'wallets'}<Button variant="primary" glyph="plus" onclick={addWallet} title="Add a wallet (N)">Add a wallet</Button>{/if}
    </div>

    <div id="acct-body" role="tabpanel" aria-labelledby="acct-tab-{tab}">
      {#if tab === 'wallets'}
        <Table title="Your wallets" label="Your wallets" columns={walletCols} rows={mine} rowKey={(w) => w.id} hideOnPhone={['address', 'trades', 'status']}
          onselect={(w) => { pickId = w.id; sheet = true; }} onopen={openWallet} empty="No saved wallets yet. Add one with the button above.">
          {#snippet cell(c, w)}
            {#if c.key === 'name'}<b class="nm" class:mono={!w.label}>{nameOf(w)}</b>
            {:else if c.key === 'address'}{short(w.address)}
            {:else if c.key === 'who'}{@const s = standing(w)}<span title={s.title}><StateChip tone={s.tone} icon={s.icon}>{s.word}</StateChip></span>
            {:else if c.key === 'trades'}{num(w.swaps_found)}
            {:else if c.key === 'cost'}
              {#if w.status !== 'ready'}<span class="muted">{phone.current ? statusLook(w).word : 'Not yet'}</span>
              {:else if costs[w.id] === undefined}<span class="ring" role="img" aria-label="Loading"></span>
              {:else if costs[w.id]?.totals.cost_bps != null}<span class="is-tare">{pct(costs[w.id]!.totals.cost_bps)}</span>
              {:else}<span class="muted">None checked yet</span>{/if}
            {:else if c.key === 'status'}{@const l = statusLook(w)}<StateChip tone={l.tone} icon={l.icon}>{l.word}</StateChip>
            {:else if c.key === 'open'}{#if w.status === 'ready'}<a class="open" href="#/costs" onclick={(e) => { e.preventDefault(); e.stopPropagation(); openWallet(w); }}>Open</a>{/if}
            {/if}
          {/snippet}
          {#snippet foot()}Click a wallet to rename it or share it. Open goes to its report.{/snippet}
        </Table>
      {:else if tab === 'shares'}
        <Table title="Share links" label="Share links made on this visit" columns={linkCols} rows={shares.made as LinkRow[]} rowKey={(l) => l.token}
          onselect={(l) => { pickLink = l.token; sheet = true; }} empty="You have made no links on this visit. Pick a wallet on the right to make one. Copy it then: Tare shows a link only once.">
          {#snippet cell(c, l)}
            {#if c.key === 'name'}<b class="nm">{l.name}</b>
            {:else if c.key === 'token'}{l.token.slice(0, 4)}…{l.token.slice(-4)}
            {:else if c.key === 'madeAt'}Today {hhmm(l.madeAt)}
            {:else if c.key === 'off'}{#if l.off}<StateChip tone="muted" icon="minus">Off</StateChip>{:else}<StateChip tone="ok" icon="check">Working</StateChip>{/if}
            {/if}
          {/snippet}
          {#snippet foot()}Links made before this visit keep working.{/snippet}
        </Table>
      {:else}
        <Table title="What Tare keeps about you" label="What Tare keeps about you" columns={keptCols} rows={kept} rowKey={(k) => k.id} hideOnPhone={['how']}
          onselect={(k) => { pickKept = k.id; sheet = true; }}>
          {#snippet cell(c, k)}
            {#if c.key === 'how'}<span class="muted">{k.how}</span>{:else}{k[c.key as keyof Kept]}{/if}
          {/snippet}
          {#snippet foot()}Only you see this, unless you make a wallet public or share a link.{/snippet}
        </Table>
      {/if}
    </div>

    {#snippet aside()}
      <DetailPanel kind={tab === 'wallets' ? (picked ? 'This wallet' : 'Add a wallet') : tab === 'shares' ? 'Share links' : 'Your data'} bind:open={sheet}
        onclose={() => { pickId = null; pickLink = null; pickKept = null; }}>
        {#if tab === 'wallets'}
          {#if picked}
            <WalletPanel w={picked} costs={costs[picked.id]} onremoved={() => { pickId = null; sheet = false; }} />
          {:else}
            <h2 class="slip-t">{mine.length ? 'Save another wallet' : 'Save your first wallet'}</h2>
            <p class="note slip-sub">Tare reads its trades and works out what each one cost.</p>
            <AddWallet bind:field={addField} onsaved={(w) => { pickId = w.id; toast('Saved. Tare is reading it now.'); }} />
            <Disclosure summary="Or look around first">
              <div class="acts">
                <Button variant="neutral" onclick={() => { const d = session.wallets.find((w) => w.demo); if (d) { session.useWallet(d.id); router.go('#/costs'); } }}>See the sample wallet</Button>
                <Button variant="neutral" onclick={() => router.go('#/guide')}>How it works</Button>
              </div>
            </Disclosure>
          {/if}
        {:else if tab === 'shares'}
          {#if link}
            <p class="mono slip-k">{link.token.slice(0, 4)}…{link.token.slice(-4)}</p>
            <h2 class="slip-t">Link to {link.name}</h2>
            <p class="note slip-sub">Read only. It opens {link.name} and nothing else of yours.</p>
            {#if link.off}
              <p class="note"><StateChip tone="muted" icon="minus">Off</StateChip> Anyone opening it now sees that the report is not there.</p>
            {:else}
              <div class="link-row">
                <input class="mono link-in" readonly value={link.url} aria-label="Share link" onfocus={(e) => (e.currentTarget as HTMLInputElement).select()} />
                <Button variant="neutral" glyph="copy" onclick={async () => toast((await copy(link.url)) ? 'Link copied.' : 'Select the link and copy it.')}>Copy</Button>
              </div>
              <div class="acts"><Button variant="destructive" glyph="x" onclick={() => (turningOff = link)}>Turn this link off</Button></div>
            {/if}
          {:else}
            <h2 class="slip-t">{openLinks ? `${plural(openLinks, 'link')} working` : 'Make a link'}</h2>
            <p class="note slip-sub">A link opens one wallet's pages, read only, until you turn it off. It is shown once, when it is made.</p>
            {#if mine.length}
              <ul class="mk">
                {#each mine as w (w.id)}
                  <li><span class:mono={!w.label}>{nameOf(w)}</span>
                    <Button variant="neutral" size="sm" onclick={async () => { try { const l = await shares.make(w, nameOf(w)); pickLink = l.token; } catch (e) { toast((e as Error).message); } }}>Make a link</Button></li>
                {/each}
              </ul>
            {:else}
              <p class="note">Save a wallet first, then share it from here.</p>
            {/if}
          {/if}
        {:else}
          {#if keptPick}
            <dl class="rows picked"><div class="rows-r"><dt>{keptPick.what}</dt><dd>{keptPick.now}</dd></div></dl>
            <p class="note">{keptPick.how}.</p>
          {/if}
          <h2 class="slip-t">Your data: copy it or delete it</h2>
          <p class="note slip-sub">Only you see it, unless you make a wallet public or share a link.</p>
          <h3 class="bh-t">Take a copy</h3>
          {#if mine.length}
            <p class="note">Each wallet's transactions and costs, as spreadsheet files.</p>
            <ul class="dl">
              {#each mine as w (w.id)}
                <li><span class:mono={!w.label}>{nameOf(w)}</span>
                  <span class="dl-a"><a class="lnk" href={`/api/wallets/${seg(w.id)}/export.csv`} download>Transactions</a><a class="lnk" href={`/api/wallets/${seg(w.id)}/costs.csv`} download>Costs</a></span></li>
              {/each}
            </ul>
          {:else}
            <p class="note">You keep no wallets yet, so there is nothing to copy.</p>
          {/if}
          <h3 class="bh-t">Delete it</h3>
          <p class="note">Removes everything Tare keeps for you and signs you out. Your wallets and money are not touched.</p>
          <div class="acts"><Button variant="destructive" glyph="x" onclick={() => (deleting = true)}>Delete my data</Button></div>
        {/if}
      </DetailPanel>
    {/snippet}
  </Page>
{/if}

<DeleteData bind:open={deleting} />
<ConfirmDialog open={!!turningOff} key="turn-off-link" kind="Your account only" title="Turn this link off?"
  body="Anyone opening it will find nothing there. It cannot be turned back on, but you can make a new one."
  backOut="Keep it working" confirm="Turn it off" pendingLabel="Turning off"
  onconfirm={async () => { if (turningOff) { await shares.turnOff(turningOff); toast('The link is off.'); } turningOff = null; }} />

<style>
  .head { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; margin-bottom: calc(12px - var(--space-section)); }
  .seg { height: auto; }
  .seg button { height: 30px; padding: 0 12px; }
  .nm { font-weight: 500; }
  .slip-k { margin: 0 0 2px; font-size: var(--text-small); color: var(--fg-muted); }
  .slip-t { margin: 0; font: 600 var(--text-h1)/var(--text-h1-lh) var(--font-sans); }
  .slip-sub { margin: 4px 0 14px; padding-bottom: 12px; border-bottom: 1px solid var(--border-subtle); }
  .bh-t { display: block; margin: 16px 0 4px; }
  .acts { display: flex; flex-wrap: wrap; gap: 8px; margin: 12px 0; }
  .link-row { display: flex; gap: 8px; }
  .link-in { flex: 1; min-width: 0; height: var(--control-md); border: 1px solid var(--border); border-radius: var(--radius-control); padding: 0 10px; background: var(--bg-card); color: var(--fg); }
  .mk, .dl { margin: 0; padding: 0; list-style: none; }
  .mk li, .dl li { display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 44px; border-bottom: 1px solid var(--border-subtle); }
  .mk li > span, .dl li > span:first-child { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 500; }
  .dl-a { display: inline-flex; gap: 14px; flex: none; }
  .picked { margin-bottom: 0; }
  @media (width < 1024px) {
    .head { margin-bottom: 12px; }
    .acts :global(.btn-wrap) { flex: 1 1 auto; }
    .acts :global(.btn) { width: 100%; }
  }
</style>
