<script lang="ts">
  import type { result } from '$lib/types';
  import Board from '../board/Board.svelte';
  import EncounterStrip from '../strip/EncounterStrip.svelte';
  import { DrawerControl, provideDrawer } from '../setup/drawer.svelte';
  import Headline from '../headline/Headline.svelte';
  import Setup from '../setup/Setup.svelte';
  import FightPanel from '../fight/FightPanel.svelte';
  import Inspector from '../inspector/Inspector.svelte';
  import { createTimeScale, type TimeWindow } from '../timeline/scale';
  import TtkTabs from '../tabs/TtkTabs.svelte';
  import type { TabId } from '../tabs/props';
  import { MODS, STOCK, fixtureRow, fixtureSets } from '../board/fixtures';
  import Frame from './Frame.svelte';
  import StripBand from './StripBand.svelte';
  import HeadlineBand from './HeadlineBand.svelte';
  import FightBand from './FightBand.svelte';
  import DetailBand from './DetailBand.svelte';

  // the frame with the page's real panels (the strip, the headline, the fight panel and its inspector, the tabs) on
  // recorded results, for stories that change what the bands hold
  type Kind = 'boss' | 'two-hit' | 'pack' | 'not-killed' | 'stale' | 'running' | 'queued' | 'unsaved';
  let { results }: { results: Record<'boss' | 'two-hit' | 'pack' | 'not-killed', result.ResultPlain> } = $props();

  const KINDS: Kind[] = ['boss', 'two-hit', 'pack', 'not-killed', 'stale', 'running', 'queued', 'unsaved'];
  const rowOf = (k: Kind) =>
    k === 'stale'
      ? fixtureRow('boss', { key: 'stale', state: 'stale' })
      : k === 'running'
        ? fixtureRow('boss', { key: 'running', state: 'running', dimmed: true })
        : k === 'queued'
          ? fixtureRow('boss', { key: 'queued', state: 'queued', dimmed: true })
          : k === 'unsaved'
            ? fixtureRow('boss', { key: 'unsaved', saved: false })
            : fixtureRow(k, { key: k, improvedBy: 0.5 });
  const rows = KINDS.map((k, index) => ({ ...rowOf(k), index }));

  let kind = $state<Kind>('boss');
  let tab = $state<TabId>('ledger');
  let readoutAt = $state<HTMLElement>();
  let causeAt = $state<HTMLElement>();
  const row = $derived(rows.find((r) => r.key === kind)!);
  const r = $derived(results[kind === 'boss' || kind === 'two-hit' || kind === 'pack' || kind === 'not-killed' ? kind : 'boss']);
  const fight = $derived(r.Median ?? r.Averaged);
  const nothing = () => {};
  const scale = createTimeScale();
  let brushed = $state<result.WindowPlain>();
  // a selection is answered with the fight's own overview cut to the window, as the worker would answer it
  const onbrush = (w: TimeWindow | undefined) => {
    brushed = w && fight ? ({ ...fight.Overview, StartSeconds: w.start, EndSeconds: w.end, Account: undefined } as result.WindowPlain) : undefined;
  };
  const drawer = new DrawerControl();
  provideDrawer(drawer);
</script>

{#snippet compare()}
  <Board
    {rows}
    selected={kind}
    configSetTitle="Default"
    autoRun
    onselect={(k: string) => (kind = k as Kind)}
    onlink={nothing}
    onmove={nothing}
    onadd={nothing}
    onrun={nothing} />
{/snippet}

<!-- scrolls as the app's main column does -->
<div class="flex h-screen flex-col gap-2 overflow-auto p-4" data-harness-scroll>
  <div class="flex flex-none flex-wrap gap-1">
    {#each KINDS as k (k)}<button type="button" class="chip" aria-pressed={k === kind} onclick={() => (kind = k)} data-pick-kind={k}>{k}</button>{/each}
  </div>
  <Frame data-ttk-page data-kind={kind}>
    <StripBand>
      <EncounterStrip
        {rows}
        selected={kind}
        configSet={1}
        configSetTitle="Default"
        sets={fixtureSets}
        autoRun
        baseline={{ build: 'b0', label: '2 edits ago', pinned: false }}
        error="The worker stopped while running Tier 16 map boss"
        onselect={(k: string) => (kind = k as Kind)}
        onedit={(k: string) => ((kind = k as Kind), (drawer.open = true))}
        onrun={nothing}
        onrunall={nothing}
        onautorun={nothing}
        onpickbaseline={nothing}
        onpin={nothing}
        onunpin={nothing}
        onadd={nothing}
        onrename={nothing}
        ondelete={nothing}
        onmove={nothing}
        oncopyto={nothing}
        oncopyfrom={nothing} />
    </StripBand>
    <HeadlineBand flash={kind}><Headline {row} /></HeadlineBand>
    <FightBand flash={kind}>
      {#snippet axis()}
        {#if fight}
          <div data-panel="timeline">
            <FightPanel result={r} {fight} {scale} dimmed={row.dimmed} {brushed} {onbrush} readoutTarget={readoutAt} causeTarget={causeAt} />
          </div>
        {/if}
      {/snippet}
      {#snippet inspector()}
        <Setup
          {row}
          stock={STOCK}
          mods={MODS}
          sets={fixtureSets}
          configSet={1}
          configSetTitle="Default"
          docked
          onedit={nothing}
          oncopy={nothing}
          onskills={nothing} />
        <Inspector bind:readoutAt bind:causeAt />
      {/snippet}
    </FightBand>
    <DetailBand>
      <div data-panel="tabs">
        <TtkTabs
          result={r}
          {fight}
          {brushed}
          bind:tab
          {compare}
          compareCount={rows.length}
          onseed={nothing}
          onranged={nothing}
          onconfig={nothing}
          onrank={nothing}
          onstoprank={nothing}
          onpreview={nothing} />
      </div>
    </DetailBand>
  </Frame>
</div>
