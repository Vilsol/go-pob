<script lang="ts" module>
  // the panel or tab a board cell opens (section 7.3): the bars, the timeline at the lethal marker, the timeline of a
  // pack, the ranged list, the distribution, or a map index's table
  export type BoardLink = 'bars' | 'lethal' | 'timeline' | 'ranged' | 'distribution' | 'map';
</script>

<script lang="ts">
  import type { enemy } from '$lib/types';
  import type { Baseline, BoardRow, PreviewView, TtkView } from '../run/store';
  import { PHASE_LABELS } from '../run/store';
  import { QUICK_PICKS, type QuickPick } from '../run/encounters';
  import Button from '$lib/design/Button.svelte';
  import Checkbox from '$lib/design/Checkbox.svelte';
  import Select from '$lib/design/Select.svelte';
  import SortHeader from '$lib/design/SortHeader.svelte';
  import Popover from '$lib/design/Popover.svelte';
  import { Reorder, reorderState } from '$lib/design/reorder';
  import Spread from './Spread.svelte';
  import InfoDot from '../ui/InfoDot.svelte';
  import ChangeCell from './ChangeCell.svelte';
  import { deltaText, hitsText, percentText, rateText, ratioText, timeText, TTK_TITLE, TTL_TITLE } from './format';
  import { BOARD_FOLDED_KEY, browserStorage, readFlag, writeFlag, type ViewStorage } from './view_state';

  type Props = {
    rows: BoardRow[];
    selected?: string;
    configSetTitle: string;
    autoRun: boolean;
    // undefined: "no earlier run to compare"
    baseline?: Baseline;
    status?: TtkView['status'];
    // the build states with a settled result, for "Change against"
    choices?: TtkView['choices'];
    quickPicks?: QuickPick[];
    // "Preview on board": one ranked what-if's change on every encounter, a second change column
    preview?: PreviewView;
    storage?: () => ViewStorage | undefined;
    onselect: (key: string) => void;
    // a cell's link; the shell selects the row and opens the target
    onlink: (key: string, target: BoardLink) => void;
    // a drag or keyboard reorder of the saved list, which is also the run priority
    onmove: (from: number, to: number) => void;
    // a quick pick, or the unsaved row saved as it stands
    onadd: (encounter: enemy.Encounter) => void;
    // the standard map quick pick
    onaddmap?: () => void;
    onrun: (key: string) => void;
    onrunall: () => void;
    onautorun: (on: boolean) => void;
    // a baseline build state from choices; undefined goes back to the default
    onpickbaseline: (build: string | undefined) => void;
    onpin: () => void;
    onunpin: () => void;
  };
  let {
    rows,
    selected,
    configSetTitle,
    autoRun,
    baseline,
    status,
    choices = [],
    quickPicks = QUICK_PICKS,
    preview,
    storage = browserStorage,
    onselect,
    onlink,
    onmove,
    onadd,
    onaddmap,
    onrun,
    onrunall,
    onautorun,
    onpickbaseline,
    onpin,
    onunpin
  }: Props = $props();

  type ColId = 'name' | 'ttk' | 'ttl' | 'kps' | 'range' | 'hits' | 'oneShot' | 'spread' | 'vsFlat' | 'change' | 'preview';
  type Col = { id: ColId; label: string; title?: string; width: string; narrow: boolean; phone: boolean };

  const saved = $derived(rows.filter((r) => r.saved));
  const empty = $derived(saved.length === 0);
  const anyPack = $derived(rows.some((r) => r.summary.Kind === 'pack'));

  // under 1200 px the board drops spread, hits, one-shot and "vs flat", and folds the range under the time to kill
  const cols = $derived<Col[]>([
    { id: 'name', label: 'Encounter', width: 'minmax(11rem,2fr)', narrow: true, phone: true },
    { id: 'ttk', label: 'TTK', title: TTK_TITLE, width: 'minmax(4rem,auto)', narrow: true, phone: true },
    { id: 'ttl', label: 'TTL', title: TTL_TITLE, width: 'minmax(4rem,auto)', narrow: true, phone: true },
    ...(anyPack
      ? [
          {
            id: 'kps',
            label: 'Kills/s',
            title: 'Kills per second: enemies in the pack over its time to lethal',
            width: 'minmax(3.5rem,auto)',
            narrow: true,
            phone: false
          } as Col
        ]
      : []),
    {
      id: 'range',
      label: 'Range',
      title: 'Time to kill at the low and high ends of the ranged inputs',
      width: 'minmax(5.5rem,auto)',
      narrow: false,
      phone: false
    },
    { id: 'hits', label: 'Hits', title: 'Expected hits to kill', width: 'minmax(2.5rem,auto)', narrow: false, phone: false },
    { id: 'oneShot', label: '1-shot', title: 'Chance to kill with the first hit', width: 'minmax(3rem,auto)', narrow: false, phone: false },
    { id: 'spread', label: 'Spread', title: 'How the kill time varies between fights', width: 'minmax(5rem,auto)', narrow: false, phone: false },
    { id: 'vsFlat', label: 'vs flat', title: 'Time to kill over pool divided by the sidebar DPS', width: 'minmax(3.5rem,auto)', narrow: false, phone: false },
    {
      id: 'change',
      label: 'Change',
      title: baseline ? `Against ${baseline.label}` : 'No earlier run to compare',
      width: 'minmax(6.5rem,auto)',
      narrow: true,
      phone: true
    },
    ...(preview
      ? [
          {
            id: 'preview',
            label: preview.estimate ? 'Preview (est. in ranking)' : 'Preview',
            title: `Change if ${preview.label}${preview.estimate ? ". The ranking's figure for it is an estimate; this column runs it on every encounter" : ''}`,
            width: 'minmax(6.5rem,auto)',
            narrow: true,
            phone: false
          } as Col
        ]
      : [])
  ] satisfies Col[]);
  const template = $derived(cols.map((c) => c.width).join(' '));
  const narrowTemplate = $derived(
    cols
      .filter((c) => c.narrow)
      .map((c) => c.width)
      .join(' ')
  );

  const killed = (r: BoardRow) => r.current?.Outcome === 'killed';
  const vsFlat = (r: BoardRow) => (killed(r) && r.current && r.current.FlatSeconds > 0 ? r.current.DeadSeconds / r.current.FlatSeconds : undefined);
  const isMap = (r: BoardRow) => r.summary.Kind === 'map';
  const previewOf = (r: BoardRow) => (r.saved ? preview?.preview?.Rows?.find((p) => p.Encounter === r.encounter.Name) : undefined);
  const addPick = (pick: QuickPick) => (pick.waits ? undefined : pick.map ? onaddmap?.() : onadd(pick.encounter));

  // column sorts; undefined values sort last whichever the direction
  const SORTS: Partial<Record<ColId, (r: BoardRow) => number | string | undefined>> = {
    name: (r) => r.encounter.Name.toLowerCase(),
    ttk: (r) => (killed(r) ? r.current?.DeadSeconds : undefined),
    ttl: (r) => (killed(r) ? r.current?.LethalSeconds : undefined),
    kps: (r) => (r.current?.KillsPerSecond ? r.current.KillsPerSecond : undefined),
    range: (r) => (r.current?.RangedInputs ? r.current.RangeHighSeconds - r.current.RangeLowSeconds : undefined),
    hits: (r) => (killed(r) && !isMap(r) ? r.current?.ExpectedHits : undefined),
    oneShot: (r) => (r.current?.Exact ? r.current.OneShotFraction : undefined),
    spread: (r) => (r.current?.Spread === 'figure' || r.current?.Spread === 'histogram' ? r.current.StdDevSeconds : undefined),
    vsFlat,
    change: (r) => (r.change && 'seconds' in r.change ? r.change.seconds : r.change?.form === 'hits' ? r.change.hits : undefined),
    preview: (r) => previewOf(r)?.ChangeSeconds
  };
  let sort = $state<{ col: ColId; dir: 'asc' | 'desc' }>();
  const toggleSort = (col: ColId) => {
    if (sort?.col !== col) sort = { col, dir: col === 'name' ? 'asc' : 'desc' };
    else if (sort.dir === (col === 'name' ? 'asc' : 'desc')) sort = { col, dir: col === 'name' ? 'desc' : 'asc' };
    else sort = undefined;
  };
  const shown = $derived.by(() => {
    const s = sort;
    if (!s) return rows;
    const key = SORTS[s.col]!;
    const sign = s.dir === 'asc' ? 1 : -1;
    return [...rows].sort((a, b) => {
      const x = key(a);
      const y = key(b);
      if (x === undefined || y === undefined) return x === y ? 0 : x === undefined ? 1 : -1;
      return (x < y ? -1 : x > y ? 1 : 0) * sign;
    });
  });
  const reorderable = $derived(!sort && !empty && rows.length > 1 && rows.every((r) => r.saved));

  // fold: a strip of chips; it starts folded when the build has one encounter, and the viewer's choice is kept
  let foldChoice = $state(readFlag(storage, BOARD_FOLDED_KEY));
  const folded = $derived(foldChoice ?? saved.length === 1);
  const setFolded = (on: boolean) => {
    foldChoice = on;
    writeFlag(storage, BOARD_FOLDED_KEY, on);
  };

  let box = $state<HTMLElement>();
  const dragState = $state(reorderState());
  const drag = new Reorder(dragState, {
    box: () => box,
    name: (i) => rows[i]?.encounter.Name ?? '',
    onmove: (from, to) => onmove(rows[from].index, rows[to].index),
    onactivate: (i) => onselect(rows[i].key)
  });

  const counts = $derived.by(() => {
    const c = new Map<string, number>();
    for (const r of rows) c.set(r.state, (c.get(r.state) ?? 0) + 1);
    return [...c].map(([state, n]) => `${n} ${state === 'not-killed' ? 'not killed' : state === 'idle' ? 'not run' : state}`).join(' · ');
  });

  let popover = $state<{ key: string; anchor: HTMLElement }>();
  const popRow = $derived(popover && rows.find((r) => r.key === popover!.key));

  const rowEls = () => [...(box?.querySelectorAll<HTMLElement>(':scope > [data-row]') ?? [])];
  // keyboard: up and down move between rows, right and left between a row's links, Home and End to the ends
  const navigate = (e: KeyboardEvent) => {
    if (e.defaultPrevented || e.altKey) return;
    const target = e.target as HTMLElement;
    const row = target.closest<HTMLElement>('[data-row]');
    if (!row) return;
    const list = rowEls();
    const at = list.indexOf(row);
    const links = [...row.querySelectorAll<HTMLElement>('[data-link]')].filter((l) => l.offsetParent !== null || !l.closest('[hidden]'));
    const col = target === row ? -1 : links.indexOf(target);
    const focusRow = (i: number) => {
      const next = list[Math.max(0, Math.min(list.length - 1, i))];
      if (!next) return;
      const nextLinks = [...next.querySelectorAll<HTMLElement>('[data-link]')];
      (col >= 0 ? (nextLinks[col] ?? next) : next).focus();
    };
    if (e.key === 'ArrowDown') focusRow(at + 1);
    else if (e.key === 'ArrowUp') focusRow(at - 1);
    else if (e.key === 'Home') focusRow(0);
    else if (e.key === 'End') focusRow(list.length - 1);
    else if (e.key === 'ArrowRight') (links[col + 1] ?? links[col] ?? row).focus();
    else if (e.key === 'ArrowLeft') (col <= 0 ? row : links[col - 1]).focus();
    else if (e.key === 'Escape' && target !== row) row.focus();
    else return;
    e.preventDefault();
  };

  const rowProps = (r: BoardRow, i: number) => {
    if (!reorderable) return { tabindex: 0, onkeydown: navigate };
    const p = drag.row(i);
    return {
      ...p,
      onkeydown: (e: KeyboardEvent) => {
        p.onkeydown(e);
        navigate(e);
      }
    };
  };

  const stateText = (r: BoardRow) => {
    switch (r.state) {
      case 'running':
        return r.phase ? PHASE_LABELS[r.phase] : 'Running';
      case 'queued':
        return 'queued';
      case 'stale':
        return 'stale';
      case 'failed':
        return `failed: ${r.reason ?? r.result?.Status.Reason ?? ''}`;
      case 'not-killed':
        return `not killed in ${timeText(r.result?.Status.CapSeconds ?? 0)}`;
      case 'idle':
        return 'not run';
      default:
        return '';
    }
  };

  // the second line: kind, level, start state, monster mods and every setting that is not the default, so two rows
  // with different hidden settings never look comparable
  const noteOf = (r: BoardRow) =>
    [
      r.summary.Kind,
      `L${r.summary.AreaLevel}`,
      `${r.summary.Start} start`,
      `${r.summary.MonsterMods} ${r.summary.MonsterMods === 1 ? 'mod' : 'mods'}`,
      ...(r.summary.Settings ?? []),
      ...(r.saved ? [] : ['not saved'])
    ].join(' · ');

  const LINK_OF: Partial<Record<ColId, BoardLink>> = {
    ttk: 'bars',
    ttl: 'lethal',
    kps: 'timeline',
    range: 'ranged',
    hits: 'distribution',
    oneShot: 'distribution',
    spread: 'distribution',
    vsFlat: 'bars'
  };
  const linkOf = (r: BoardRow, col: ColId): BoardLink => (isMap(r) && col === 'ttk' ? 'map' : LINK_OF[col]!);
</script>

{#snippet cellLink(r: BoardRow, col: ColId, text: string, attrs: Record<string, unknown> = {})}
  <button type="button" class="cell-link text-(--color-text)" tabindex="-1" data-link={linkOf(r, col)} onclick={() => onlink(r.key, linkOf(r, col))} {...attrs}
    >{text}</button>
{/snippet}

<section class="flex min-w-0 flex-col gap-2" aria-label="Encounters" data-board data-folded={folded}>
  <header class="flex flex-wrap items-center gap-x-3 gap-y-1.5 text-13">
    <h2 class="text-14 font-semibold">Encounters <span class="font-normal text-text-2">· config set {configSetTitle}</span></h2>
    <Button size="2xs" variant="ghost" aria-expanded={!folded} onclick={() => setFolded(!folded)} data-fold>{folded ? 'Show board' : 'Fold'}</Button>
    {#if !folded}
      <Checkbox checked={autoRun} onchange={(e: Event) => onautorun((e.currentTarget as HTMLInputElement).checked)} data-auto-run
        >Auto-run while this page is open</Checkbox>
      {#if !autoRun}<Button size="2xs" onclick={onrunall} data-run-all>Run all</Button>{/if}
      <span class="ml-auto flex max-w-full min-w-0 flex-wrap items-center gap-1.5">
        <span class="text-text-2">Change against</span>
        <Select
          size="xs"
          class="max-w-full min-w-0"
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
          {#if baseline.pinned}<Button size="2xs" onclick={onunpin} data-unpin>Unpin</Button>{:else}<Button size="2xs" onclick={onpin} data-pin>Pin</Button
            >{/if}
        {/if}
      </span>
    {/if}
  </header>

  {#if baseline && status}
    <p class="text-13" data-status data-faster={status.faster} data-inside={status.inside} data-slower={status.slower}>{status.sentence}</p>
  {:else if !empty}
    <p class="text-13 text-text-2" data-status="none">No earlier run to compare.</p>
  {/if}

  {#if folded}
    <ul class="m-0 flex list-none flex-wrap gap-1.5 p-0" aria-label="Encounters, folded" data-strip>
      {#each rows as r (r.key)}
        {@const s = r.current}
        <li>
          <button
            type="button"
            class={[
              'flex items-center gap-1.5 rounded-md border border-line px-2 py-1 text-12',
              r.key === selected && 'border-accent',
              r.dimmed && 'text-text-2'
            ]}
            aria-pressed={r.key === selected}
            data-chip={r.key}
            data-state={r.state}
            data-ttk={s && s.Outcome === 'killed' ? s.DeadSeconds : undefined}
            onclick={() => onselect(r.key)}>
            <span class="font-semibold">{r.encounter.Name || 'Config enemy'}</span>
            {#if s && s.Outcome === 'killed'}<span class="font-mono">{timeText(s.DeadSeconds)}</span>{:else if r.state === 'not-killed'}<span
                >{stateText(r)}</span
              >{/if}
            <ChangeCell change={r.change} current={r.current} baseline={r.baseline} />
            {#if r.state === 'stale'}<span class="text-text-3" data-stale-mark title="Numbers from an earlier build state; a run is due">stale</span>{/if}
          </button>
        </li>
      {/each}
    </ul>
  {:else}
    <div class="board-scroll min-h-0 overflow-auto" data-board-scroll>
      <div
        role="table"
        aria-label="Encounters of config set {configSetTitle}"
        aria-describedby={reorderable ? drag.hint : undefined}
        aria-rowcount={rows.length + 1}
        class="board-grid phone-grid grid min-w-0 gap-x-3 text-13"
        data-phone="cards"
        style:--board-cols={template}
        style:--board-cols-narrow={narrowTemplate}
        bind:this={box}>
        <div
          role="row"
          class="sticky top-0 z-raised col-span-full grid grid-cols-subgrid border-b border-line bg-surface-1 py-1 text-11 text-text-3"
          data-phone-head>
          {#each cols as c (c.id)}
            <SortHeader
              label={c.label}
              title={c.title}
              active={sort?.col === c.id}
              dir={sort?.dir}
              align={c.id === 'name' ? 'start' : 'end'}
              class={[!c.narrow && 'max-narrow:hidden']}
              buttonClass="hover:text-text"
              data-head={c.id}
              onsort={() => toggleSort(c.id)} />
          {/each}
        </div>
        {#each shown as r, i (r.key)}
          {@const s = r.current}
          {@const ok = s?.Outcome === 'killed'}
          <div
            {...rowProps(r, i)}
            role="row"
            aria-current={r.key === selected ? 'true' : undefined}
            aria-label={r.encounter.Name || 'Config enemy'}
            class={[
              'col-span-full grid grid-cols-subgrid items-start border-b border-surface-2 py-1.5 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent',
              r.key === selected && 'board-selected',
              !r.saved && 'border-dashed'
            ]}
            data-row={r.key}
            data-index={r.index}
            data-saved={r.saved}
            data-state={r.state}
            data-kind={r.summary.Kind}
            data-selected={r.key === selected}
            data-dimmed={r.dimmed}
            data-outcome={s?.Outcome}>
            <div role="cell" class="flex min-w-0 flex-col gap-0.5" data-col="name">
              <span class="flex min-w-0 items-center gap-1.5">
                {#if reorderable}<button type="button" class="drag-handle shrink-0" tabindex="-1" aria-hidden="true" data-reorder-press>⋮⋮</button>{/if}
                <button type="button" class="cell-link truncate text-13" tabindex="-1" data-select onclick={() => onselect(r.key)}
                  >{r.encounter.Name || 'Config enemy'}</button>
                {#if r.state !== 'fresh'}
                  <span
                    class={['flex shrink-0 items-center gap-1 text-11', r.state === 'failed' ? 'text-error' : 'text-text-2']}
                    data-row-state={r.state}
                    data-phase={r.phase}>
                    {#if r.state === 'running'}
                      {@const p = r.progress}
                      {@const total = p && p.Phase === 'sampled' && p.SamplesTotal > 0 ? p.SamplesTotal : undefined}
                      <span
                        role="progressbar"
                        aria-label="Running {r.encounter.Name}"
                        aria-valuemin={0}
                        aria-valuemax={total}
                        aria-valuenow={total ? p?.SamplesDone : undefined}
                        aria-valuetext={total ? `${p?.SamplesDone} of ${total} fights` : `${p?.StatesVisited ?? 0} states`}
                        class="relative inline-block h-1.5 w-14 overflow-hidden rounded-full bg-surface-3"
                        data-progress-done={total ? p?.SamplesDone : undefined}
                        data-progress-total={total}
                        data-states={p?.StatesVisited}
                        ><span
                          class={['absolute inset-y-0 left-0 rounded-full bg-accent', !total && 'w-1/3 animate-pulse']}
                          style:width={total ? `${((p?.SamplesDone ?? 0) / total) * 100}%` : undefined}></span
                        ></span>
                    {/if}
                    <span>{stateText(r)}</span>
                    {#if !autoRun && (r.state === 'stale' || r.state === 'idle' || r.state === 'failed')}<Button
                        size="2xs"
                        onclick={() => onrun(r.key)}
                        data-run>Run</Button
                      >{/if}
                  </span>
                {/if}
                {#if !r.saved}<Button size="2xs" variant="dashed" onclick={() => onadd(r.encounter)} data-save-row>Save</Button>{/if}
              </span>
              <span class="note-sm truncate" data-note>{noteOf(r)}</span>
            </div>

            <div
              role="cell"
              class={['flex flex-col items-end font-mono', r.dimmed && 'text-text-3']}
              data-col="ttk"
              data-label="TTK"
              data-ttk={ok ? s?.DeadSeconds : undefined}>
              {#if ok && s}
                {@render cellLink(r, 'ttk', timeText(s.DeadSeconds))}
                {#if s.RangedInputs > 0}<span class="folded-range text-11 text-text-2" data-folded-range
                    >{timeText(s.RangeLowSeconds)} – {timeText(s.RangeHighSeconds)}</span
                  >{/if}
              {:else if r.state === 'not-killed'}
                {@render cellLink(r, 'ttk', `> ${timeText(r.result?.Status.CapSeconds ?? 0)}`, { title: stateText(r) })}
              {:else}<span class="text-text-3">-</span>{/if}
            </div>

            <div
              role="cell"
              class={['text-right font-mono', r.dimmed && 'text-text-3']}
              data-col="ttl"
              data-label="TTL"
              data-ttl={ok ? s?.LethalSeconds : undefined}
              data-quiet={ok && s && s.LethalSeconds === s.DeadSeconds ? 'equal' : undefined}>
              {#if ok && s}
                {@render cellLink(r, 'ttl', s.LethalSeconds === s.DeadSeconds ? '=' : timeText(s.LethalSeconds), {
                  title: s.LethalSeconds === s.DeadSeconds ? 'Lethal at the moment of death' : undefined
                })}
              {:else}<span class="text-text-3">-</span>{/if}
            </div>

            {#if anyPack}
              <div role="cell" class="text-right font-mono" data-col="kps" data-phone-hide data-kps={s?.KillsPerSecond || undefined}>
                {#if ok && s && s.KillsPerSecond > 0}{@render cellLink(r, 'kps', rateText(s.KillsPerSecond))}{:else}<span class="text-text-3">-</span>{/if}
              </div>
            {/if}

            <div
              role="cell"
              class={['flex flex-col items-end font-mono max-narrow:hidden', r.dimmed && 'text-text-3']}
              data-col="range"
              data-phone-hide
              data-inputs={s?.RangedInputs}
              data-range-low={ok && s?.RangedInputs ? s.RangeLowSeconds : undefined}
              data-range-high={ok && s?.RangedInputs ? s.RangeHighSeconds : undefined}>
              {#if ok && s && s.RangedInputs > 0}
                {@render cellLink(r, 'range', `${timeText(s.RangeLowSeconds)} – ${timeText(s.RangeHighSeconds)}`)}
                <span class="note-sm">{s.RangedInputs} {s.RangedInputs === 1 ? 'input' : 'inputs'}</span>
              {:else}<span class="text-text-3">-</span>{/if}
            </div>

            <div
              role="cell"
              class={['text-right font-mono max-narrow:hidden', r.dimmed && 'text-text-3']}
              data-col="hits"
              data-phone-hide
              data-hits={ok && !isMap(r) ? s?.ExpectedHits : undefined}>
              {#if ok && s && !isMap(r)}{@render cellLink(r, 'hits', hitsText(s.ExpectedHits), {
                  title: `${s.ExpectedHits.toFixed(2)} expected hits`
                })}{:else}<span class="text-text-3">-</span>{/if}
            </div>

            <div
              role="cell"
              class={['text-right font-mono max-narrow:hidden', r.dimmed && 'text-text-3']}
              data-col="oneShot"
              data-phone-hide
              data-one-shot={ok && s?.Exact ? s.OneShotFraction : undefined}>
              {#if ok && s?.Exact}{@render cellLink(r, 'oneShot', percentText(s.OneShotFraction))}{:else}<span
                  class="text-text-3"
                  title={ok ? 'The exact hit distribution was not computed for this kill' : undefined}>-</span
                >{/if}
            </div>

            <div role="cell" class="flex justify-end max-narrow:hidden" data-col="spread" data-phone-hide>
              {#if ok && s && !isMap(r)}
                <button
                  type="button"
                  class="cell-link"
                  tabindex="-1"
                  data-link="distribution"
                  aria-label="Spread of {r.encounter.Name}"
                  onclick={() => onlink(r.key, 'distribution')}><Spread summary={s} /></button>
              {:else}<span class="text-text-3">-</span>{/if}
            </div>

            <div
              role="cell"
              class={['text-right font-mono max-narrow:hidden', r.dimmed && 'text-text-3']}
              data-col="vsFlat"
              data-phone-hide
              data-vs-flat={vsFlat(r)}>
              {#if vsFlat(r) !== undefined}{@render cellLink(r, 'vsFlat', ratioText(vsFlat(r)!), {
                  title: `Pool over the sidebar DPS says ${timeText(s!.FlatSeconds)}`
                })}{:else}<span class="text-text-3">-</span>{/if}
            </div>

            <div role="cell" class="flex justify-end text-right" data-col="change">
              {#if r.change && !r.dimmed}
                <button
                  type="button"
                  class="cell-link"
                  tabindex="-1"
                  data-link="change"
                  aria-haspopup="dialog"
                  aria-expanded={popover?.key === r.key}
                  aria-label="Change of {r.encounter.Name}"
                  onclick={(e: MouseEvent) => (popover = popover?.key === r.key ? undefined : { key: r.key, anchor: e.currentTarget as HTMLElement })}
                  ><ChangeCell change={r.change} current={r.current} baseline={r.baseline} /></button>
              {:else}
                <ChangeCell />
              {/if}
            </div>

            {#if preview}
              {@const p = previewOf(r)}
              <div
                role="cell"
                class={['text-right font-mono', p && p.ChangeSeconds < 0 && 'text-better', p && p.ChangeSeconds > 0 && 'text-worse']}
                data-col="preview"
                data-phone-hide
                data-preview-change={p?.ChangeSeconds}
                data-preview-estimate={preview.estimate ? 'true' : 'false'}
                title={p ? `${timeText(p.BaseDeadSeconds)} now, ${timeText(p.DeadSeconds)} if ${preview.label}` : undefined}>
                {#if p}{deltaText(p.ChangeSeconds)}{:else if preview.running}<span class="text-text-3">…</span>{:else}<span class="text-text-3">-</span>{/if}
              </div>
            {/if}
          </div>
        {/each}
      </div>
    </div>
    {#if reorderable}
      <div aria-live="assertive" class="sr-only">{dragState.message}</div>
      <span id={drag.hint} class="sr-only">{drag.hintText}; Enter selects; arrows move between rows and cells</span>
    {/if}
    {#if counts}<p class="note-sm" data-counts>{counts}</p>{/if}
  {/if}

  {#if empty}
    {@const about = `How long this build takes to kill an enemy: TTK, time to kill, until it is dead, and TTL, time to lethal, until enough damage is committed that it will die. The row above is the Config page's enemy; nothing is saved to the build until you add an encounter.`}
    {@const waiting = quickPicks.filter((p) => p.waits).map((p) => p.label)}
    <div class="flex flex-wrap items-center gap-1.5 text-13" data-empty={about} data-quick-picks>
      <span class="text-text-2">Quick picks</span><InfoDot text={about} label="About this page" />
      {#each quickPicks as pick (pick.label)}
        <Button size="xs" disabled={!!pick.waits} title={pick.waits} onclick={() => addPick(pick)} data-quick-pick={pick.label} data-waits={pick.waits}
          >{pick.label}</Button>
      {/each}
      {#if waiting.length}<span class="contents" data-quick-pick-waits={waiting.join(', ')}
          ><InfoDot text="{waiting.join(', ')} wait for game data go-pob does not have yet." label="Quick picks that wait for game data" /></span
        >{/if}
    </div>
  {:else if !folded}
    <div class="flex items-center gap-1.5 text-12">
      <Select
        size="xs"
        aria-label="Add encounter"
        value=""
        onchange={(e: Event) => {
          const el = e.currentTarget as HTMLSelectElement;
          const pick = quickPicks.find((p) => p.label === el.value && !p.waits);
          el.value = '';
          if (pick) addPick(pick);
        }}
        data-add>
        <option value="">+ Add encounter</option>
        {#each quickPicks as pick (pick.label)}<option value={pick.label} disabled={!!pick.waits} title={pick.waits}
            >{pick.label}{pick.waits ? ' (waits for game data)' : ''}</option
          >{/each}
      </Select>
    </div>
  {/if}
</section>

<Popover
  open={!!popover && !!popRow}
  anchor={popover?.anchor}
  role="dialog"
  label="Change against the baseline"
  onclose={() => (popover = undefined)}
  class="w-72 p-3 text-12">
  {#if popRow}
    <div class="flex flex-col gap-1.5" data-change-popover={popRow.key}>
      <span class="font-semibold">{popRow.encounter.Name}</span>
      <dl class="change-values m-0 grid gap-x-3 gap-y-0.5">
        {#if popRow.change?.form === 'hits'}
          <dt class="text-text-2">Baseline</dt>
          <dd class="m-0 font-mono" data-baseline-value={popRow.baseline?.ExpectedHits}>{popRow.baseline?.ExpectedHits.toFixed(2)} hits</dd>
          <dt class="text-text-2">Now</dt>
          <dd class="m-0 font-mono" data-current-value={popRow.current?.ExpectedHits}>{popRow.current?.ExpectedHits.toFixed(2)} hits</dd>
        {:else}
          <dt class="text-text-2">Baseline</dt>
          <dd class="m-0 font-mono" data-baseline-value={popRow.baseline?.DeadSeconds}>{popRow.baseline ? timeText(popRow.baseline.DeadSeconds) : '-'}</dd>
          <dt class="text-text-2">Now</dt>
          <dd class="m-0 font-mono" data-current-value={popRow.current?.DeadSeconds}>{popRow.current ? timeText(popRow.current.DeadSeconds) : '-'}</dd>
          {#if popRow.change && 'seconds' in popRow.change}<dt class="text-text-2">Change</dt>
            <dd class="m-0 font-mono">{deltaText(popRow.change.seconds)}</dd>{/if}
        {/if}
      </dl>
      <span class="text-text-2" data-baseline-steps>Baseline: {baseline?.label ?? 'none'}</span>
    </div>
  {/if}
</Popover>

<style>
  /* the column tracks follow the visible columns: all of them, the five kept under 1200 px, one on a phone */
  .board-grid {
    grid-template-columns: var(--board-cols);
  }
  @media (width < 75rem) {
    .board-grid {
      grid-template-columns: var(--board-cols-narrow);
    }
  }
  @media (width < 40rem) {
    .board-grid {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  /* natural height up to about 40% of the page, then it scrolls under its sticky head */
  .board-scroll {
    max-height: 40vh;
  }
  /* the range folds under the time to kill once its own column is dropped */
  .folded-range {
    display: none;
  }
  @media (width < 75rem) {
    .folded-range {
      display: inline;
    }
  }
  .change-values {
    grid-template-columns: auto minmax(0, 1fr);
  }
  .board-selected {
    box-shadow: inset 3px 0 0 var(--color-accent);
  }
</style>
