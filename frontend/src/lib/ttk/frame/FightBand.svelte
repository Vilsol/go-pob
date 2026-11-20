<script lang="ts">
  import type { Snippet } from 'svelte';
  import { slotFlash } from '../ui/tip';

  // band 3: the fight on one time axis (plot, tracks and bars, scrolling inside the band) beside a fixed-width inspector
  // column; whatever the inspector holds that is positioned absolutely (the setup drawer) covers the whole column
  type Props = { axis: Snippet; inspector: Snippet; label?: string; flash?: unknown };
  let { axis, inspector, label = 'The fight', flash }: Props = $props();
</script>

<section class="band band-card fight-band" aria-label={label} data-frame-band="fight" use:slotFlash={flash}>
  <div class="axis-area" data-axis-area>{@render axis()}</div>
  <aside class="inspector" aria-label="Inspector" data-inspector>
    <!-- a scrolling column is reachable by keyboard even when nothing in it is -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div class="inspector-scroll" tabindex="0" data-inspector-scroll>{@render inspector()}</div>
  </aside>
</section>

<style>
  .fight-band {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
  }
  .axis-area {
    display: flex;
    flex-direction: column;
    gap: calc(var(--spacing) * 2);
    min-width: 0;
    min-height: 0;
    padding: calc(var(--spacing) * 3);
  }
  .inspector {
    position: relative;
    min-width: 0;
    min-height: 0;
    border-top: 1px solid var(--color-line);
  }
  .inspector-scroll {
    display: flex;
    flex-direction: column;
    gap: calc(var(--spacing) * 3);
    padding: calc(var(--spacing) * 3);
  }
  /* the panels re-housed here drop their own card, the band is the card; their padding stays, so the bars still line up
     with the plot */
  .axis-area :global([data-panel] > .timeline),
  .axis-area :global([data-panel] > .panel) {
    border: 0;
    border-radius: 0;
    background: none;
  }
  /* the readout and the hit table fill the column */
  .inspector :global(.readout.panel),
  .inspector :global(.hits.panel) {
    width: auto;
    align-self: stretch;
  }
  /* a long track name is cut short, so its value stays in the column */
  .inspector :global(.readout dt) {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  @media (width >= 68.75rem) {
    .fight-band {
      grid-template-columns: minmax(0, 1fr) var(--w-inspector);
      overflow: hidden;
    }
    .axis-area {
      overflow: auto;
    }
    .inspector {
      border-top: 0;
      border-left: 1px solid var(--color-line);
    }
    .inspector-scroll {
      height: 100%;
      overflow: auto;
    }
  }
</style>
