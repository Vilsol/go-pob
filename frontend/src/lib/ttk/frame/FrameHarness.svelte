<script lang="ts">
  import type { result } from '$lib/types';
  import Board from '../board/Board.svelte';
  import Headline from '../headline/Headline.svelte';
  import Setup from '../setup/Setup.svelte';
  import Timeline from '../timeline/Timeline.svelte';
  import WhereTimeWent from '../account/WhereTimeWent.svelte';
  import TtkTabs from '../tabs/TtkTabs.svelte';
  import type { TabId } from '../tabs/props';
  import { MODS, STOCK, fixtureRow, fixtureSets } from '../board/fixtures';
  import Frame from './Frame.svelte';
  import StripBand from './StripBand.svelte';
  import HeadlineBand from './HeadlineBand.svelte';
  import FightBand from './FightBand.svelte';
  import DetailBand from './DetailBand.svelte';

  // the frame with the page's real panels on recorded results, for stories that change what the bands hold
  type Kind = 'boss' | 'two-hit' | 'pack' | 'not-killed' | 'stale' | 'running';
  let { results }: { results: Record<'boss' | 'two-hit' | 'pack' | 'not-killed', result.ResultPlain> } = $props();

  const KINDS: Kind[] = ['boss', 'two-hit', 'pack', 'not-killed', 'stale', 'running'];
  const rowOf = (k: Kind) =>
    k === 'stale'
      ? fixtureRow('boss', { key: 'stale', state: 'stale' })
      : k === 'running'
        ? fixtureRow('boss', { key: 'running', state: 'running', dimmed: true })
        : fixtureRow(k, { key: k, improvedBy: 0.5 });
  const rows = KINDS.map((k, index) => ({ ...rowOf(k), index }));

  let kind = $state<Kind>('boss');
  let tab = $state<TabId>('ledger');
  let readoutAt = $state<HTMLElement>();
  let causeAt = $state<HTMLElement>();
  const row = $derived(rows.find((r) => r.key === kind)!);
  const r = $derived(results[kind === 'stale' || kind === 'running' ? 'boss' : kind]);
  const fight = $derived(r.Median ?? r.Averaged);
  const nothing = () => {};
</script>

<div class="flex h-screen flex-col p-4">
  <Frame data-ttk-page data-kind={kind}>
    <StripBand>
      <div class="flex flex-none flex-col gap-1">
        {#each KINDS as k (k)}<button type="button" class="chip" aria-pressed={k === kind} onclick={() => (kind = k)} data-pick-kind={k}>{k}</button>{/each}
      </div>
      <div class="min-w-0 flex-1">
        <Board
          {rows}
          selected={kind}
          configSetTitle="Default"
          autoRun
          onselect={(k: string) => (kind = k as Kind)}
          onlink={nothing}
          onmove={nothing}
          onadd={nothing}
          onrun={nothing}
          onrunall={nothing}
          onautorun={nothing}
          onpickbaseline={nothing}
          onpin={nothing}
          onunpin={nothing} />
      </div>
    </StripBand>
    <HeadlineBand flash={kind}><Headline {row} /></HeadlineBand>
    <FightBand flash={kind}>
      {#snippet axis()}
        <div data-panel="timeline">
          <Timeline result={r} {fight} dimmed={row.dimmed} readoutTarget={readoutAt} />
        </div>
        <div data-panel="account"><WhereTimeWent result={r} {fight} causeTarget={causeAt} /></div>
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
        <div class="contents" bind:this={readoutAt}></div>
        <div class="contents" bind:this={causeAt}></div>
      {/snippet}
    </FightBand>
    <DetailBand>
      <div data-panel="tabs">
        <TtkTabs result={r} {fight} bind:tab onseed={nothing} onranged={nothing} onconfig={nothing} onrank={nothing} onstoprank={nothing} onpreview={nothing} />
      </div>
    </DetailBand>
  </Frame>
</div>
