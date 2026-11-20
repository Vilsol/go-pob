<script lang="ts">
  import { untrack } from 'svelte';
  import type { result } from '$lib/types';
  import Timeline from '../timeline/Timeline.svelte';
  import WhereTimeWent from '../account/WhereTimeWent.svelte';
  import type { Explain } from '../account/account';
  import type { TimeScale, TimeWindow } from '../timeline/scale';
  import type { FightPick, Highlight, HoverSpan, Selection, Viewport, WindowRequest } from '../timeline/types';

  // the fight band's axis area: the zoom strip, the plot, the tracks and the rows of "where the time went" on one time
  // axis. Its two inspector blocks are rendered in the elements the inspector column gives it.
  type Props = {
    result: result.ResultPlain;
    fight: result.FightPlain;
    trace?: result.WindowPlain;
    baseline?: result.SummaryPlain;
    boundGhost?: result.WindowPlain;
    scale?: TimeScale;
    highlight?: Highlight;
    cursor?: number;
    dimmed?: boolean;
    viewport?: Viewport;
    brushed?: result.WindowPlain;
    brushedBaseline?: result.WindowPlain;
    lit?: string;
    holds?: readonly result.HoldPlain[];
    holding?: readonly string[];
    explain?: Explain;
    onwindow?: (q: WindowRequest) => void;
    onfight?: (pick: FightPick) => void;
    onbrush?: (w: TimeWindow | undefined) => void;
    onspanhover?: (s: HoverSpan | undefined) => void;
    onbarhover?: (cause: string | undefined, spans: readonly result.SpanPlain[]) => void;
    onzoom?: (cause: string, spans: readonly result.SpanPlain[]) => void;
    onhold?: (cause: string) => void;
    onstate?: (state: number) => void;
    readoutTarget?: HTMLElement;
    causeTarget?: HTMLElement;
  };
  let {
    result: r,
    fight,
    trace,
    baseline,
    boundGhost,
    scale,
    highlight,
    cursor = $bindable(),
    dimmed = false,
    viewport,
    brushed,
    brushedBaseline,
    lit,
    holds,
    holding,
    explain = $bindable('dead'),
    onwindow,
    onfight,
    onbrush,
    onspanhover,
    onbarhover,
    onzoom,
    onhold,
    onstate,
    readoutTarget,
    causeTarget
  }: Props = $props();

  // a selection belongs to the fight it was made on
  let selection = $state<Selection>();
  $effect(() => {
    void fight;
    untrack(() => {
      if (selection) {
        selection = undefined;
        onbrush?.(undefined);
      }
    });
  });
</script>

<div class="fight-panel" data-fight-panel>
  <Timeline
    result={r}
    {fight}
    {trace}
    {baseline}
    {boundGhost}
    {scale}
    {highlight}
    bind:cursor
    bind:selection
    {brushed}
    {dimmed}
    {viewport}
    {onwindow}
    {onfight}
    {onbrush}
    onhover={onspanhover}
    {onstate}
    {readoutTarget} />
  <WhereTimeWent
    result={r}
    {fight}
    brushed={selection ? brushed : undefined}
    {baseline}
    {brushedBaseline}
    {lit}
    {holds}
    {holding}
    bind:explain
    onhover={onbarhover}
    {onzoom}
    {onhold}
    {causeTarget} />
</div>

<style>
  .fight-panel {
    display: grid;
    gap: calc(var(--spacing) * 2);
    align-content: start;
    min-width: 0;
  }
</style>
