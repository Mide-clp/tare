<!--
  Account: the You places (you.ts), each with its own address: Account #/account, Your wallets #/account/wallets,
  Shared links #/account/shares, Your data #/account/data. The legacy ?tab= also opens the same place.
    visitor            not signed in: each place says what it is, what this browser holds now, and Sign in (account/Visitor)
    shared             not signed in and holding a share link (?share= in the address): the report is read only
    new                signed in with no saved wallet, on Your wallets: one example row and one field (account/FirstUse)
    signed in          four tabs in that order; a table and the detail panel
  Keys: 1 2 3 4 the tabs, N add a wallet, J and K the table rows, Enter opens a wallet, Escape clears the pick.
  Reads GET /api/me, GET /api/wallets (session), and GET /api/wallets/{id}/costs for each ready wallet.
  Writes through the panel (label, privacy, refresh, share, remove), POST /api/wallets and DELETE /api/me.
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
  import { PERIODS, periodLabel, periodOf } from '../lib/period';
  import { setMyPeriod } from '../lib/api';
  import { dateLong, num, pct, plural, short } from '../lib/format';
  import { costsOf, nameOf, standing, statusLook, windowWords, working, type Costs } from './start/reports';
  import Visitor from './account/Visitor.svelte';
  import FirstUse from './account/FirstUse.svelte';
  import AddWallet from './account/AddWallet.svelte';
  import WalletPanel from './account/WalletPanel.svelte';
  import DeleteData from './account/DeleteData.svelte';
  import { signOutNow } from '../lib/shell/signout';
  import { copy, shares, type ShareLink } from './account/shares.svelte';
  import { YOU, sectionOf, youHref, type YouSection } from '../lib/shell/you';
  import { theme } from '../lib/theme.svelte';

  const phone = new MediaQuery('(width < 1024px)', false);
  type Tab = YouSection;
  const TABS: { id: Tab; label: string }[] = YOU.map((y) => ({ id: y.key, label: y.name }));

  const shared = session.shared;
  const tab = $derived<Tab>(sectionOf(router.route.params, router.route.query));
  const mine = $derived(session.wallets.filter((w) => w.yours));
  const me = $derived(session.me);

  let pickId = $state<string | null>(null);
  let pickLink = $state<string | null>(null);
  let pickKept = $state<string | null>(null);
  let pickSet = $state<string | null>(null);
  let sheet = $state(false);
  let deleting = $state(false);
  let turningOff = $state<ShareLink | null>(null);
  let addField = $state<HTMLInputElement | null>(null);
  let costs = $state<Record<string, Costs | null>>({});

  const picked = $derived(mine.find((w) => w.id === pickId) ?? null);
  const link = $derived(shares.made.find((l) => l.token === pickLink) ?? null);

  function setTab(t: Tab) {
    if (t === tab) return;
    pickId = null; pickLink = null; pickKept = null; pickSet = null; sheet = false;
    router.go(youHref(t));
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

  // The cost of each ready wallet. The list does not include it.
  $effect(() => {
    let live = true;
    for (const w of mine) {
      if (w.status !== 'ready') continue;
      costsOf(w).then((c) => { if (live) costs[w.id] = c; }).catch(() => { if (live) costs[w.id] = null; });
    }
    return () => { live = false; };
  });
  // While a report is in progress, ask again every 4 s.
  $effect(() => {
    if (!session.signedIn || !mine.some(working)) return;
    const t = setInterval(() => void session.refresh(), 4000);
    return () => clearInterval(t);
  });

  // ---- the lede, for each tab ------------------------------------------------------------------------------------
  // kept: the wallets this account saved. The other wallets in the list were only checked.
  const keptW = $derived(mine.filter((w) => w.saved));
  const lookedN = $derived(mine.length - keptW.length);
  const privateN = $derived(keptW.filter((w) => w.private).length);
  const openLinks = $derived(shares.made.filter((l) => !l.off && !l.ended).length);
  // all links this account made, on any device. Read them again each time the tab opens.
  $effect(() => { if (tab === 'shares' && session.signedIn) void shares.load().catch(() => undefined); });
  const sentence = $derived(tab === 'overview' ? `You are signed in as ${short(me?.address)}. Your account keeps your wallets, limits and plans for any browser you sign in on.`
    : tab === 'data' ? 'Your data is yours. Take a copy, or delete all of it, at any time.'
    : tab === 'shares' ? (openLinks ? `${plural(openLinks, 'shared link')} ${openLinks === 1 ? 'is' : 'are'} working. Each opens one wallet, read only, for 30 days or until you turn it off.` : 'A shared link opens one wallet\'s report, read only, for 30 days or until you turn it off.')
    : `${keptW.length ? `You keep ${plural(keptW.length, 'wallet')} here. ${privateN === 0 ? (keptW.length === 1 ? 'It is public.' : 'All are public.') : privateN === keptW.length ? (keptW.length === 1 ? 'It is private.' : 'All are private.') : `${num(privateN)} ${privateN === 1 ? 'is' : 'are'} private.`}` : 'You have not saved a wallet to your account yet.'}${lookedN ? ` You checked ${lookedN === 1 ? '1 wallet' : `${num(lookedN)} wallets`} without saving ${lookedN === 1 ? 'it' : 'them'}: click one to save it.` : ''}`);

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
    { key: 'madeAt', label: 'Made', width: '130px' },
    { key: 'opens', label: 'Opened', width: '100px' },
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
    ];
    return rows;
  });
  type Setting = { id: string; name: string; now: string; words: string };
  const settings = $derived.by<Setting[]>(() => [
    { id: 'address', name: 'Signed in with', now: short(me?.address), words: 'The wallet you proved is yours by signing a message. Tare never asks for its key.' },
    { id: 'addresses', name: 'Wallets you signed in with', now: plural(me?.addresses.length ?? 0, 'address', 'addresses'), words: 'Each one you sign in with joins this account.' },
    { id: 'theme', name: 'Light or dark', now: theme.current === 'night' ? 'Dark' : 'Light', words: 'How Tare looks in this browser.' },
    { id: 'period', name: 'Period when a page opens', now: periodLabel(periodOf(me?.period) ?? '1m'), words: 'The dates every wallet page opens on. You can change them on any page.' },
    { id: 'limits', name: 'Limits on your trades', now: 'On Your limits', words: 'Plan a trade weighs every size against them.' },
  ]);
  const setPick = $derived(settings.find((x) => x.id === pickSet) ?? null);
  const setCols: TableColumn<Setting>[] = [
    { key: 'name', label: 'Setting' },
    { key: 'now', label: 'Now', align: 'right', width: '180px' },
  ];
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
    if (e.key >= '1' && e.key <= '4') { setTab(TABS[Number(e.key) - 1].id); e.preventDefault(); }
    else if (e.key.toLowerCase() === 'n' && !e.repeat) { addWallet(); e.preventDefault(); }
    else if (e.key === 'Escape' && (pickId || pickLink || pickKept || pickSet)) { pickId = null; pickLink = null; pickKept = null; pickSet = null; sheet = false; }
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
  <Visitor {shared} section={tab} />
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
      <span class="head-acts">
        {#if tab === 'wallets'}<Button variant="primary" glyph="plus" onclick={addWallet} title="Add a wallet (N)">Add a wallet</Button>{/if}
        {#if tab === 'data' && phone.current}<Button variant="primary" onclick={() => { pickKept = null; sheet = true; }}>Copy or delete</Button>{/if}
        <Button variant="neutral" onclick={() => void signOutNow()}>Sign out</Button>
      </span>
    </div>

    <div id="acct-body" role="tabpanel" aria-labelledby="acct-tab-{tab}">
      {#if tab === 'overview'}
        <Table title="Account" label="Kept with your account" columns={setCols} rows={settings} rowKey={(x) => x.id}
          onselect={(x) => { pickSet = x.id; sheet = true; }}>
          {#snippet cell(c, x)}
            {#if c.key === 'name'}<b class="nm">{x.name}</b>{:else if x.id === 'address'}<span class="mono">{x.now}</span>{:else}{x.now}{/if}
          {/snippet}
          {#snippet foot()}Click a setting to see what it does.{/snippet}
        </Table>
      {:else if tab === 'wallets'}
        <Table title="Your wallets" label="Your wallets" columns={walletCols} rows={mine} rowKey={(w) => w.id} hideOnPhone={['address', 'trades', 'status']}
          onselect={(w) => { pickId = w.id; sheet = true; }} onopen={openWallet} empty="No wallets yet. Add one with the button above, or check one on Review.">
          {#snippet cell(c, w)}
            {#if c.key === 'name'}<b class="nm" class:mono={!w.label}>{nameOf(w)}</b>
            {:else if c.key === 'address'}{short(w.address)}
            {:else if c.key === 'who'}{#if !w.saved}<span title="Checked, not saved to your account"><StateChip tone="muted" icon="minus">Not saved</StateChip></span>{:else}{@const s = standing(w)}<span title={s.title}><StateChip tone={s.tone} icon={s.icon}>{s.word}</StateChip></span>{/if}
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
          {#snippet foot()}Click a wallet to save, rename or share it. Open goes to its report. A wallet you checked without saving is removed 30 days after it was last opened.{/snippet}
        </Table>
      {:else if tab === 'shares'}
        <Table title="Shared links" label="Shared links you made" columns={linkCols} rows={shares.made as LinkRow[]} rowKey={(l) => l.token}
          onselect={(l) => { pickLink = l.token; sheet = true; }} empty={shares.loaded ? 'You have made no links. Pick a wallet on the right to make one, or use Share this result on Review.' : 'Loading your links.'}>
          {#snippet cell(c, l)}
            {#if c.key === 'name'}<b class="nm">{l.name}</b>
            {:else if c.key === 'madeAt'}{new Date(l.madeAt).toDateString() === new Date().toDateString() ? `Today ${hhmm(l.madeAt)}` : dateLong(l.madeAt)}
            {:else if c.key === 'opens'}{l.opens === 1 ? 'once' : `${num(l.opens)} times`}
            {:else if c.key === 'off'}{#if l.off}<StateChip tone="muted" icon="minus">Off</StateChip>{:else if l.ended}<StateChip tone="muted" icon="minus">Ended</StateChip>{:else}<StateChip tone="ok" icon="check">Working</StateChip>{/if}
            {/if}
          {/snippet}
          {#snippet foot()}A link stops working 30 days after it was made, or when you turn it off.{/snippet}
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
      <DetailPanel kind={tab === 'overview' ? (setPick ? 'Setting' : 'Account') : tab === 'wallets' ? (picked ? 'This wallet' : 'Add a wallet') : tab === 'shares' ? 'Shared links' : 'Your data'} bind:open={sheet}
        onclose={() => { pickId = null; pickLink = null; pickKept = null; pickSet = null; }}>
        {#if tab === 'overview'}
          {#if setPick}
            <h2 class="slip-t">{setPick.name}</h2>
            <p class="note slip-sub">{setPick.words}</p>
            <dl class="rows picked"><div class="rows-r"><dt>Now</dt><dd class:mono={setPick.id === 'address'}>{setPick.now}</dd></div></dl>
            {#if setPick.id === 'theme'}<div class="acts"><Button variant="neutral" glyph={theme.current === 'night' ? 'sun' : 'moon'} onclick={() => theme.toggle()}>{theme.current === 'night' ? 'Use light' : 'Use dark'}</Button></div>
            {:else if setPick.id === 'period'}
              <div class="seg period" role="group" aria-label="Period when a page opens">
                {#each PERIODS as p (p.id)}<button type="button" aria-pressed={(periodOf(me?.period) ?? '1m') === p.id} onclick={() => void setMyPeriod(p.id).then((m) => session.setMe(m)).catch(() => toast('Tare could not save that. Try again.'))}>{p.label}</button>{/each}
              </div>
            {:else if setPick.id === 'limits'}<div class="acts"><Button variant="neutral" glyph="arrow-right" onclick={() => router.go('#/limits')}>Your limits</Button></div>{/if}
          {:else}
            <h2 class="slip-t">Kept with your account</h2>
            <p class="note slip-sub">Your wallets, limits and plans follow you to any browser you sign in on.</p>
            <p class="note">Pick a setting to see what it does. Limits on your trades are on Your limits.</p>
            <div class="acts"><Button variant="neutral" glyph="arrow-right" onclick={() => router.go('#/limits')}>Your limits</Button></div>
          {/if}
        {:else if tab === 'wallets'}
          {#if picked}
            <WalletPanel w={picked} costs={costs[picked.id]} onremoved={() => { pickId = null; sheet = false; }} />
          {:else}
            <h2 class="slip-t">{mine.length ? 'Save another wallet' : 'Save your first wallet'}</h2>
            <p class="note slip-sub">Tare reads its trades and works out what each one cost.</p>
            <AddWallet bind:field={addField} onsaved={(w) => { pickId = w.id; toast('Saved. Tare is reading it now.'); }} />
            <div class="acts"><Button variant="neutral" onclick={() => router.go('#/guide')}>How it works</Button></div>
          {/if}
        {:else if tab === 'shares'}
          {#if link}
            <h2 class="slip-t">Link to {link.name}</h2>
            <p class="note slip-sub">Read only. It opens {link.name} and nothing else of yours. Opened {link.opens === 1 ? 'once' : `${num(link.opens)} times`}.</p>
            {#if link.off || link.ended}
              <p class="note"><StateChip tone="muted" icon="minus">{link.off ? 'Off' : 'Ended'}</StateChip> Anyone opening it now sees that the report is not there.</p>
            {:else}
              {#if link.url}
                {@const url = link.url}
                <div class="link-row">
                  <input class="mono link-in" readonly value={url} aria-label="Share link" onfocus={(e) => (e.currentTarget as HTMLInputElement).select()} />
                  <Button variant="neutral" glyph="copy" onclick={async () => toast((await copy(url)) ? 'Link copied.' : 'Select the link and copy it.')}>Copy</Button>
                </div>
              {:else}
                <p class="note">Tare shows a link's address only when it is made, so it cannot be copied again here. It still works{link.endsAt ? ` until ${dateLong(link.endsAt)}` : ''}. Turn it off and make a new one if you need the address.</p>
              {/if}
              <div class="acts"><Button variant="destructive" glyph="x" onclick={() => (turningOff = link)}>Turn this link off</Button></div>
            {/if}
          {:else}
            <h2 class="slip-t">{openLinks ? `${plural(openLinks, 'link')} working` : 'Make a link'}</h2>
            <p class="note slip-sub">A link opens one wallet's pages, read only, for 30 days or until you turn it off. Its address is shown once, when it is made.</p>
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
  .head-acts { display: inline-flex; gap: 8px; flex-wrap: wrap; }
  .head { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; margin-bottom: calc(12px - var(--space-section)); }
  .seg { height: auto; }
  .seg button { height: 30px; padding: 0 12px; white-space: nowrap; }
  .nm { font-weight: 500; }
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
    .seg { max-width: 100%; overflow-x: auto; scrollbar-width: none; }
    .acts :global(.btn-wrap) { flex: 1 1 auto; }
    .acts :global(.btn) { width: 100%; }
  }
</style>
