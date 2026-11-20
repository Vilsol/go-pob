<script lang="ts">
  import type { result } from '$lib/types';
  import FightBand from '../frame/FightBand.svelte';
  import Inspector from '../inspector/Inspector.svelte';
  import { createTimeScale, type TimeWindow } from '../timeline/scale';
  import type { Highlight } from '../timeline/types';
  import FightPanel from './FightPanel.svelte';

  // the fight band as the page mounts it, on a recorded result, for stories: the selection is answered with the fight's
  // own overview cut to the window, as the worker would answer it
  type Props = { result: result.ResultPlain; fight?: result.FightPlain; baseline?: result.SummaryPlain };
  let { result: r, fight: given, baseline }: Props = $props();

  const fight = $derived(given ?? r.Median ?? r.Averaged!);
  const scale = createTimeScale();
  let readoutAt = $state<HTMLElement>();
  let causeAt = $state<HTMLElement>();
  let brushed = $state<result.WindowPlain>();
  let highlight = $state<Highlight>();
  let cursor = $state<number>();
  let stateShown = $state<number>();

  const onbrush = (w: TimeWindow | undefined) => {
    brushed = w ? ({ ...fight.Overview, StartSeconds: w.start, EndSeconds: w.end, Account: undefined } as result.WindowPlain) : undefined;
  };
</script>

<div class="flex h-screen flex-col p-4">
  <div class="grid min-h-0 flex-1 grid-rows-[minmax(0,1fr)]">
    <FightBand flash={fight.Kind}>
      {#snippet axis()}
        <FightPanel
          result={r}
          {fight}
          {baseline}
          {scale}
          {highlight}
          bind:cursor
          {brushed}
          {onbrush}
          onbarhover={(_c: string | undefined, spans: readonly result.SpanPlain[]) => (highlight = spans.length ? { spans } : undefined)}
          onzoom={(_c: string, spans: readonly result.SpanPlain[]) =>
            scale.set({ start: Math.min(...spans.map((s) => s.StartSeconds)), end: Math.max(...spans.map((s) => s.EndSeconds)) })}
          onstate={(i: number) => (stateShown = i)}
          readoutTarget={readoutAt}
          causeTarget={causeAt} />
      {/snippet}
      {#snippet inspector()}
        <Inspector
          bind:readoutAt
          bind:causeAt
          visited={stateShown === undefined ? undefined : r.States?.[stateShown]}
          {stateShown}
          states={r.States?.length}
          onclose={() => (stateShown = undefined)} />
      {/snippet}
    </FightBand>
  </div>
</div>
