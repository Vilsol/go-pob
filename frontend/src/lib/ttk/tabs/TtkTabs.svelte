<script lang="ts">
  import type { TabId, TtkTabsProps } from './props';
  import Tabs from '$lib/design/Tabs.svelte';
  import LedgerTab from './LedgerTab.svelte';
  import DistributionTab from './DistributionTab.svelte';
  import AssumedTab from './AssumedTab.svelte';
  import RankingTab from './RankingTab.svelte';
  import { FOLD_KEYS, readStored, TAB_KEY, writeStored } from '../account/stored';
  import { panelId, tabId } from '$lib/design/tab_ids';

  const IDS: TabId[] = ['ledger', 'distribution', 'assumed', 'ranking'];
  const stored = readStored(TAB_KEY) as TabId | undefined;

  let {
    result: r,
    fight,
    brushed,
    ranking,
    rankingRunning = false,
    previewing,
    rankingQueued = 0,
    tab = $bindable(stored && IDS.includes(stored) ? stored : 'ledger'),
    onseed,
    onranged,
    onconfig,
    onrank,
    onstoprank,
    onpreview,
    onsimulate
  }: TtkTabsProps = $props();

  const uid = $props.id();
  let folded = $state(readStored(FOLD_KEYS.tabs) === '1');
  const shown = $derived(fight ?? r.Median ?? r.Averaged);
  const ranged = $derived(r.Ranged?.Inputs?.length ?? 0);
  const tabs = $derived([
    { id: 'ledger', label: 'Ledger' },
    { id: 'distribution', label: 'Distribution' },
    { id: 'assumed', label: 'Assumed and ranged', count: ranged ? String(ranged) : undefined },
    { id: 'ranking', label: 'Ranking' }
  ]);

  const pick = (id: string) => writeStored(TAB_KEY, id);
  const fold = () => {
    folded = !folded;
    writeStored(FOLD_KEYS.tabs, folded ? '1' : undefined);
  };
</script>

<section class="panel flex min-w-0 flex-col" aria-label="Ledger, distribution, assumed and ranged, ranking" data-ttk-tabs={tab}>
  <div class="flex items-center gap-2 border-b border-line pl-3">
    <button
      type="button"
      class="cursor-pointer border-0 bg-transparent p-0 font-sans text-text-3"
      aria-expanded={!folded}
      aria-controls={panelId(uid)}
      onclick={fold}
      data-fold>{folded ? '▸' : '▾'}<span class="sr-only">{folded ? 'Show' : 'Fold'} the tabs</span></button>
    <Tabs {tabs} bind:selected={tab} label="Result tabs" class="min-w-0 flex-1 overflow-x-auto" onchange={pick} id={uid} />
  </div>
  <div id={panelId(uid)} hidden={folded} class="p-3" role="tabpanel" aria-labelledby={tabId(uid, tab)}>
    {#if tab === 'ledger'}
      <LedgerTab result={r} fight={shown} {brushed} />
    {:else if tab === 'distribution'}
      <DistributionTab result={r} {onseed} />
    {:else if tab === 'assumed'}
      <AssumedTab result={r} {onranged} {onconfig} />
    {:else}
      <RankingTab result={r} {ranking} running={rankingRunning} {previewing} queued={rankingQueued} {onrank} onstop={onstoprank} {onpreview} {onsimulate} />
    {/if}
  </div>
</section>
