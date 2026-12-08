<!--
  Say: one sentence of the Guide panel, with its known terms dotted (MARKED in model.ts).
  A click on a term opens its meaning in place, under the sentence. A second click closes it.
  Only one meaning in the panel is open at a time. The parent keeps the open key and binds it here.
  Terms are buttons, so Enter and Space also work.
  Props: text, id (unique in the panel), open (bindable: "<id>|<term>" or null), class.
-->
<script lang="ts">
  import { DEF, MARKED } from './model';

  let { text, id, open = $bindable(null), class: cls = '' }: { text: string; id: string; open?: string | null; class?: string } = $props();

  const RE = new RegExp('\\b(' + MARKED.map((t) => t.replace(/ /g, '\\s')).join('|') + ')\\b', 'i');
  type Bit = { text: string; term?: string };
  const bits = $derived.by(() => {
    const out: Bit[] = [], seen = new Set<string>();
    let rest = text;
    while (rest) {
      const m = rest.match(RE);
      if (!m || m.index == null) { out.push({ text: rest }); break; }
      const key = m[1].toLowerCase();
      if (m.index) out.push({ text: rest.slice(0, m.index) });
      if (seen.has(key)) out.push({ text: m[1] });
      else { seen.add(key); out.push({ text: m[1], term: key }); }
      rest = rest.slice(m.index + m[1].length);
    }
    return out;
  });
  const mine = $derived(open?.startsWith(id + '|') ? open.slice(id.length + 1) : null);
  const defId = $derived(`gd-def-${id}`);
  const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
</script>

<p class={cls}>{#each bits as b, i (i)}{#if b.term}<button type="button" class="gd-term" aria-expanded={mine === b.term} aria-controls={mine === b.term ? defId : undefined} title="What this means"
  onclick={() => (open = mine === b.term ? null : `${id}|${b.term}`)}>{b.text}</button>{:else}{b.text}{/if}{/each}</p>
{#if mine}<p class="gd-def" id={defId} role="note"><b>{cap(mine)}.</b> {DEF[mine]}</p>{/if}
