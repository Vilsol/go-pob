<script lang="ts">
  import type { result } from '$lib/types';
  import { seconds } from './format';

  type Props = { map: result.MapIndexPlain; selected?: string; onselect?: (line: result.MapLinePlain) => void };
  let { map, selected, onselect }: Props = $props();

  const KINDS: Record<string, string> = { pack: 'Pack', rare: 'Rare', boss: 'Boss', travel: 'Travel' };
  const GRID = 'map-grid';
  const WIDE = 'max-phone:hidden';
</script>

<div role="table" aria-label={map.Label} class="text-13" data-map-index={map.TotalSeconds}>
  <div role="row" class={['data-row data-head gap-2.5 px-3 tracking-caps', GRID]}>
    <span role="columnheader" class={WIDE}>KIND</span><span role="columnheader">LINE</span>
    <span role="columnheader" class={['text-right', WIDE]}>COUNT</span><span role="columnheader" class={['text-right', WIDE]}>EACH</span>
    <span role="columnheader" class={['text-right', WIDE]}>TRAVEL</span><span role="columnheader" class="text-right">TOTAL</span>
  </div>
  {#each map.Lines ?? [] as line, i (i)}
    <div
      role="row"
      class={['data-row gap-2.5 px-3 py-1.25', GRID]}
      data-map-line={line.Kind}
      data-encounter={line.Encounter || undefined}
      data-count={line.Count}
      data-each={line.EachSeconds}
      data-travel={line.TravelSeconds}
      data-total={line.TotalSeconds}
      data-selected={(line.Encounter && selected === line.Encounter) || undefined}>
      <span role="cell" class={['text-12 text-text-2', WIDE]}>{KINDS[line.Kind] ?? line.Kind}</span>
      <span role="cell" class="min-w-0 truncate">
        {#if line.Encounter && onselect}
          <button type="button" class="cell-link tone-text" onclick={() => onselect(line)}>{line.Label}</button>
        {:else}{line.Label}{/if}
      </span>
      <span role="cell" class={['text-right font-mono', WIDE]}>{line.Count}</span>
      <span role="cell" class={['text-right font-mono', WIDE]}>{line.EachSeconds ? seconds(line.EachSeconds) : '-'}</span>
      <span role="cell" class={['text-right font-mono', WIDE]}>{line.TravelSeconds ? seconds(line.TravelSeconds) : '-'}</span>
      <span role="cell" class="text-right font-mono">{seconds(line.TotalSeconds)}</span>
    </div>
  {/each}
  <div role="row" class={['data-row gap-2.5 border-b-0 bg-bar px-3 py-2 font-semibold', GRID]} data-map-total={map.TotalSeconds}>
    <span role="cell" class={WIDE}></span><span role="cell">Total, an index and not a prediction</span>
    <span role="cell" class={WIDE}></span><span role="cell" class={WIDE}></span><span role="cell" class={WIDE}></span>
    <span role="cell" class="text-right font-mono">{seconds(map.TotalSeconds)}</span>
  </div>
</div>

<style>
  .map-grid {
    grid-template-columns: 4rem minmax(0, 1fr) 3.5rem 5rem 5rem 5.5rem;
  }
  .map-grid[data-selected] {
    background: var(--color-row-selected);
  }
  @media (width < 40rem) {
    .map-grid {
      grid-template-columns: minmax(0, 1fr) auto;
    }
  }
</style>
