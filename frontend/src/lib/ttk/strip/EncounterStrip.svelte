<script lang="ts">
  import type { api, enemy } from '$lib/types';
  import type { Baseline, BoardRow, TtkView } from '../run/store';
  import { QUICK_PICKS, type QuickPick } from '../run/encounters';
  import Button from '$lib/design/Button.svelte';
  import Popover from '$lib/design/Popover.svelte';
  import Select from '$lib/design/Select.svelte';
  import InfoDot from '../ui/InfoDot.svelte';
  import CopyBlock from '../setup/CopyBlock.svelte';
  import EncounterCard from './EncounterCard.svelte';
  import { copyName } from './card';

  // the encounter strip: the saved encounters as cards (and the Config page's enemy while nothing is saved), the quick
  // picks, always there, and the page's settings pinned at the right end
  type Props = {
    rows: BoardRow[];
    selected?: string;
    configSet: number;
    configSetTitle: string;
    sets?: api.ConfigSetEncountersPlain[];
    autoRun: boolean;
    baseline?: Baseline;
    choices?: TtkView['choices'];
    quickPicks?: QuickPick[];
    error?: string;
    onselect: (key: string) => void;
    // the pencil: select the card and open the setup drawer
    onedit: (key: string) => void;
    onrun: (key: string) => void;
    onrunall: () => void;
    onautorun: (on: boolean) => void;
    onpickbaseline: (build: string | undefined) => void;
    onpin: () => void;
    onunpin: () => void;
    // a quick pick, a duplicate, or the unsaved row saved as it stands
    onadd: (encounter: enemy.Encounter) => void;
    onaddmap?: () => void;
    onrename: (index: number, encounter: enemy.Encounter) => void;
    ondelete: (index: number) => void;
    // indexes in the saved list, which is also the run order
    onmove: (from: number, to: number) => void;
    oncopyto: (configSet: number, names: string[]) => void;
    oncopyfrom: (configSet: number, names: string[]) => void;
  };
  let {
    rows,
    selected,
    configSet,
    configSetTitle,
    sets = [],
    autoRun,
    baseline,
    choices = [],
    quickPicks = QUICK_PICKS,
    error,
    onselect,
    onedit,
    onrun,
    onrunall,
    onautorun,
    onpickbaseline,
    onpin,
    onunpin,
    onadd,
    onaddmap,
    onrename,
    ondelete,
    onmove,
    oncopyto,
    oncopyfrom
  }: Props = $props();

  const saved = $derived(rows.filter((r) => r.saved));
  const others = $derived(sets.filter((s) => s.ID !== configSet));
  const copyable = $derived(others.some((s) => (s.Names?.length ?? 0) > 0));
  const SHORT: Record<string, string> = { 'Tier 16 map boss': 'Map boss', 'Tier 16 rare': 'Rare', 'Tier 16 pack': 'Pack', 'Standard map': 'Map' };
  const waiting = $derived(quickPicks.filter((p) => p.waits).map((p) => p.label));
  const addPick = (pick: QuickPick) => (pick.waits ? undefined : pick.map ? onaddmap?.() : onadd(pick.encounter));
  const ABOUT =
    'How long this build takes to kill an enemy: TTK, time to kill, until it is dead, and TTL, time to lethal, until enough damage is committed that it will die. Until you add an encounter the page shows the Config page’s enemy; nothing is saved to the build.';

  let copyAt = $state<HTMLElement>();
  let copying = $state(false);
  let changeAt = $state<HTMLElement>();
  let changing = $state(false);

  // where the cards give way to the picks: which sides hold more cards than are shown, and the selected card kept in view
  let cardsEl = $state<HTMLElement>();
  let more = $state<{ left: boolean; right: boolean }>({ left: false, right: false });
  const edges = () => {
    const c = cardsEl;
    if (c) more = { left: c.scrollLeft > 1, right: c.scrollLeft + c.clientWidth < c.scrollWidth - 1 };
  };
  // the selected card is brought into view when it is picked and whenever the strip changes width
  const keep = () => {
    const c = cardsEl;
    const card = c?.querySelector<HTMLElement>('[aria-current="true"]');
    if (c && card) {
      const from = card.getBoundingClientRect().left - c.getBoundingClientRect().left + c.scrollLeft;
      const to = from + card.offsetWidth;
      if (from < c.scrollLeft) c.scrollLeft = from;
      else if (to > c.scrollLeft + c.clientWidth) c.scrollLeft = to - c.clientWidth;
    }
    edges();
  };
  $effect(() => {
    const c = cardsEl;
    if (!c || typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(keep);
    ro.observe(c);
    return () => ro.disconnect();
  });
  $effect(() => {
    void selected;
    keep();
  });
</script>

<div
  class="cards"
  role="list"
  aria-label="Encounters"
  bind:this={cardsEl}
  onscroll={edges}
  data-cards
  data-more-left={more.left || undefined}
  data-more-right={more.right || undefined}>
  {#each rows as r (r.key)}
    {@const order = r.saved && saved.length > 1 ? saved.indexOf(r) : undefined}
    <div role="listitem" class="contents">
      <EncounterCard
        row={r}
        selected={r.key === selected}
        sets={others}
        {order}
        count={saved.length}
        onselect={() => onselect(r.key)}
        onedit={() => onedit(r.key)}
        onrun={() => onrun(r.key)}
        onsave={() => onadd(r.encounter)}
        onrename={(name: string) => onrename(r.index, { ...r.encounter, Name: name })}
        onduplicate={() =>
          onadd({
            ...r.encounter,
            Name: copyName(
              r.encounter.Name,
              saved.map((x) => x.encounter.Name)
            )
          })}
        oncopyto={(set: number) => oncopyto(set, [r.encounter.Name])}
        ondelete={() => ondelete(r.index)}
        onmove={(from: number, to: number) => onmove(saved[from].index, saved[to].index)} />
    </div>
  {/each}
</div>
<span class="enc-sep" aria-hidden="true"></span>
<div class="picks" role="group" aria-label="Add an encounter" data-quick-picks data-empty={saved.length ? undefined : ABOUT}>
  {#if !saved.length}<InfoDot text={ABOUT} label="About this page" />{/if}
  {#each quickPicks as pick (pick.label)}
    <button
      type="button"
      class="pick"
      disabled={!!pick.waits}
      title={pick.waits ?? (SHORT[pick.label] ? pick.label : undefined)}
      onclick={() => addPick(pick)}
      data-quick-pick={pick.label}
      data-waits={pick.waits}>{SHORT[pick.label] ?? pick.label}</button>
  {/each}
  <button
    type="button"
    class="pick"
    disabled={!copyable}
    title={copyable ? undefined : 'No other config set has encounters'}
    aria-haspopup="dialog"
    aria-expanded={copying}
    bind:this={copyAt}
    onclick={() => (copying = !copying)}
    data-copy-from-set>Copy from set</button>
  {#if waiting.length}<span class="contents" data-quick-pick-waits={waiting.join(', ')}
      ><InfoDot text="{waiting.join(', ')} wait for game data go-pob does not have yet." label="Quick picks that wait for game data" /></span
    >{/if}
</div>
<div class="enc-tools" data-strip-tools>
  {#if error}<span class="set-chip is-worse" role="alert" title={error} data-ttk-error>{error}</span>{/if}
  <span class="set-chip" title="The encounters are saved in this config set" data-config-set-chip>Config set <b>{configSetTitle}</b></span>
  <!-- with no earlier run there is nothing to change against, so no chip -->
  {#if baseline || choices.length}<button
      type="button"
      class="set-chip"
      aria-haspopup="dialog"
      aria-expanded={changing}
      bind:this={changeAt}
      onclick={() => (changing = !changing)}
      data-baseline-chip={baseline?.build ?? ''}
      data-pinned={baseline?.pinned}>Change vs <b class={[!baseline && 'is-muted']}>{baseline?.label ?? 'pick'}</b></button
    >{/if}
  <button type="button" class="set-chip" aria-pressed={autoRun} onclick={() => onautorun(!autoRun)} data-auto-run={autoRun}
    >Auto-run <b>{autoRun ? 'on' : 'off'}</b></button>
  <Button size="xs" onclick={onrunall} data-run-all>Run all</Button>
</div>

<Popover open={copying} anchor={copyAt} role="dialog" label="Copy from config set" onclose={() => (copying = false)} class="w-72 p-3">
  <CopyBlock
    {sets}
    {configSet}
    {configSetTitle}
    oncopy={(set: number, names: string[]) => {
      oncopyfrom(set, names);
      copying = false;
    }} />
</Popover>

<Popover open={changing} anchor={changeAt} role="dialog" label="Change against" onclose={() => (changing = false)} class="flex w-72 flex-col gap-2 p-3 text-12">
  <Select
    size="xs"
    aria-label="Change against"
    value={baseline?.pinned ? baseline.build : ''}
    disabled={!baseline && choices.length === 0}
    onchange={(e: Event) => {
      const v = (e.currentTarget as HTMLSelectElement).value;
      onpickbaseline(v || undefined);
    }}
    data-baseline-pick>
    <option value="">{baseline ? baseline.label : 'no earlier run'}</option>
    {#each choices.filter((c) => c.build !== baseline?.build) as c (c.build)}<option value={c.build}>{c.label}</option>{/each}
  </Select>
  {#if baseline}
    {#if baseline.pinned}<Button size="2xs" class="self-start" onclick={onunpin} data-unpin>Unpin</Button>{:else}<Button
        size="2xs"
        class="self-start"
        onclick={onpin}
        data-pin>Pin</Button
      >{/if}
  {/if}
</Popover>

<style>
  .cards {
    display: flex;
    flex: none;
    align-items: stretch;
    gap: calc(var(--spacing) * 2);
  }
  .enc-sep {
    flex: 0 0 1px;
    margin-inline: calc(var(--spacing) * 2);
    background: var(--color-line);
  }
  .picks {
    display: flex;
    flex: 0 0 auto;
    flex-wrap: wrap;
    align-content: center;
    align-items: center;
    gap: 4px calc(var(--spacing) * 1);
    max-width: min(400px, 100%);
  }
  .pick {
    padding: 3px 8px;
    border: 1px dashed var(--color-line-strong);
    border-radius: var(--radius-soft);
    background: none;
    color: var(--color-text-soft);
    font: inherit;
    font-size: var(--text-12);
    white-space: nowrap;
    cursor: pointer;
  }
  .pick::before {
    content: '+ ';
    color: var(--color-ttk);
    font-weight: 600;
  }
  .pick:hover:enabled {
    border-color: var(--color-text-soft);
    color: var(--color-text);
  }
  .pick:disabled {
    opacity: 0.5;
    cursor: default;
  }
  /* never more than two rows, so they fit the strip whatever they say */
  .enc-tools {
    display: grid;
    flex: 0 0 auto;
    grid-auto-flow: column;
    grid-template-rows: repeat(2, auto);
    align-content: center;
    align-items: center;
    justify-items: end;
    gap: 4px calc(var(--spacing) * 3);
    margin-left: auto;
    padding-left: calc(var(--spacing) * 4);
  }
  /* while the strip has a fixed height the picks and the settings keep their place and the cards give way, moved by the
     wheel when they do not fit */
  @media (width >= 68.75rem) {
    .cards {
      flex: 0 1 auto;
      min-width: 0;
      overflow-x: hidden;
    }
    .cards[data-more-right] {
      mask-image: linear-gradient(to right, #000 calc(100% - 2rem), transparent);
    }
    .cards[data-more-left] {
      mask-image: linear-gradient(to left, #000 calc(100% - 2rem), transparent);
    }
    .cards[data-more-left][data-more-right] {
      mask-image: linear-gradient(to right, transparent, #000 2rem, #000 calc(100% - 2rem), transparent);
    }
  }
  /* pinned to the right end while the strip has a fixed height; narrower, hidden */
  @media (width < 68.75rem) {
    .enc-tools {
      display: none;
    }
  }
  @media (width >= 68.75rem) {
    .enc-tools {
      position: sticky;
      right: 0;
      z-index: 2;
      background: var(--color-ground);
      box-shadow: -16px 0 12px var(--color-ground);
    }
  }
  /* not the app's .chip, which is taller than a strip row */
  .set-chip {
    max-width: 11rem;
    overflow: hidden;
    padding: 4px 8px;
    border: 1px solid var(--color-line);
    border-radius: 999px;
    background: none;
    color: var(--color-text-soft);
    font: inherit;
    font-size: var(--text-11);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  button.set-chip {
    cursor: pointer;
  }
  button.set-chip:hover {
    border-color: var(--color-text-soft);
  }
  .set-chip b {
    color: var(--color-text);
  }
  .set-chip .is-muted {
    color: var(--color-text-3);
  }
  .set-chip.is-worse {
    border-color: var(--color-worse);
    color: var(--color-worse);
  }
</style>
