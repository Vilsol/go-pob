<script lang="ts">
  import { TAB_IDS, type TabId, type TtkTabsProps } from './props';
  import Tabs from '$lib/design/Tabs.svelte';
  import LedgerTab from './LedgerTab.svelte';
  import DistributionTab from './DistributionTab.svelte';
  import AssumedTab from './AssumedTab.svelte';
  import SimulatedTab from './SimulatedTab.svelte';
  import RankingTab from './RankingTab.svelte';
  import MapIndexTable from '../account/MapIndexTable.svelte';
  import { readStored, TAB_KEY, writeStored } from '../account/stored';
  import { panelId, tabId } from '$lib/design/tab_ids';

  const stored = readStored(TAB_KEY) as TabId | undefined;

  let {
    result: r,
    fight,
    brushed,
    ranking,
    rankingRunning = false,
    previewing,
    rankingQueued = 0,
    tab = $bindable(stored && TAB_IDS.includes(stored) ? stored : 'ledger'),
    compare,
    compareCount = 0,
    map,
    mapLine,
    onselectline,
    onseed,
    onranged,
    onconfig,
    onrank,
    onstoprank,
    onpreview,
    onsimulate
  }: TtkTabsProps = $props();

  const uid = $props.id();
  const shown = $derived(r ? (fight ?? r.Median ?? r.Averaged) : undefined);
  const assumed = $derived((r?.Ranged?.Inputs?.length ?? 0) + (r?.Assumed?.length ?? 0));
  const simulated = $derived(r?.Owned?.length ?? 0);
  const count = (n: number) => (n ? String(n) : undefined);
  const tabs = $derived([
    { id: 'ledger', label: 'Ledger' },
    { id: 'distribution', label: 'Distribution' },
    { id: 'assumed', label: 'Assumed', count: count(assumed) },
    { id: 'simulated', label: 'Simulated', count: count(simulated) },
    { id: 'ranking', label: 'Ranking' },
    { id: 'compare', label: 'Compare', count: count(compareCount) },
    ...(map ? [{ id: 'map', label: 'Map' }] : [])
  ]);
  // a Map tab left open on an encounter that is not a map index shows the Ledger
  const open = $derived<TabId>(tab === 'map' && !map ? 'ledger' : tab);

  const pick = (id: string) => writeStored(TAB_KEY, id);
</script>

<section class="ttk-tabs" aria-label="Detail tabs" data-ttk-tabs={open}>
  <Tabs {tabs} selected={open} label="Result tabs" class="tab-list" onchange={(id: string) => ((tab = id as TabId), pick(id))} id={uid} />
  <div id={panelId(uid)} class="tab-body" role="tabpanel" aria-labelledby={tabId(uid, open)} data-tab-body={open}>
    {#if open === 'compare'}
      {@render compare?.()}
    {:else if open === 'map' && map}
      <MapIndexTable {map} selected={mapLine} onselect={onselectline} />
    {:else if !r}
      <span class="text-text-3" data-tab-empty>–</span>
    {:else if open === 'ledger'}
      <LedgerTab result={r} fight={shown} {brushed} />
    {:else if open === 'distribution'}
      <DistributionTab result={r} {onseed} />
    {:else if open === 'assumed'}
      <AssumedTab result={r} {onranged} {onconfig} />
    {:else if open === 'simulated'}
      <SimulatedTab result={r} {onconfig} />
    {:else}
      <RankingTab result={r} {ranking} running={rankingRunning} {previewing} queued={rankingQueued} {onrank} onstop={onstoprank} {onpreview} {onsimulate} />
    {/if}
  </div>
</section>

<style>
  .ttk-tabs {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .ttk-tabs :global(.tab-list) {
    position: sticky;
    top: 0;
    z-index: var(--z-index-raised);
    gap: calc(var(--spacing) * 4);
    overflow-x: auto;
    border-bottom: 1px solid var(--color-line);
    background: var(--color-tile);
    scrollbar-width: none;
  }
  .tab-body {
    min-width: 0;
    padding: calc(var(--spacing) * 2) 0;
  }
</style>
