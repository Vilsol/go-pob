<script lang="ts">
  import type { Snippet } from 'svelte';
  import { slotFlash } from '../ui/tip';

  // band 3: the fight on one time axis (plot, tracks and bars) beside a fixed-width inspector column. The band is as tall
  // as its content and the page scrolls; the inspector stays in view, never taller than the scrolling area. Whatever the
  // inspector holds that is positioned absolutely (the setup drawer) covers its visible part.
  type Props = { axis: Snippet; inspector: Snippet; label?: string; flash?: unknown };
  let { axis, inspector, label = 'The fight', flash }: Props = $props();

  // the height of the area the page scrolls in, which the inspector may not exceed
  let band = $state<HTMLElement>();
  let seen = $state<number>();
  $effect(() => {
    const el = band;
    if (!el) return;
    let scroller: HTMLElement | null = el.parentElement;
    while (scroller && !/(auto|scroll)/.test(getComputedStyle(scroller).overflowY)) scroller = scroller.parentElement;
    const area = scroller ?? document.documentElement;
    // a sticky box stops at the scrolling area's padding
    const measure = () => {
      const s = getComputedStyle(area);
      seen = area.clientHeight - parseFloat(s.paddingTop) - parseFloat(s.paddingBottom);
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(area);
    return () => ro.disconnect();
  });
</script>

<section
  class="band band-card fight-band"
  aria-label={label}
  data-frame-band="fight"
  bind:this={band}
  style:--h-seen={seen ? `${seen}px` : undefined}
  use:slotFlash={flash}>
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
    padding: calc(var(--spacing) * 3);
  }
  .inspector {
    min-width: 0;
    border-top: 1px solid var(--color-line);
  }
  .inspector-scroll {
    position: relative;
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
      min-height: var(--h-fight-min);
    }
    /* the axis area alone sets the band's height; the column fills it */
    .inspector {
      contain: size;
      border-top: 0;
      border-left: 1px solid var(--color-line);
    }
    /* sticky inside the column: it rides along while the page scrolls past the band */
    .inspector-scroll {
      position: sticky;
      top: 0;
      /* the height less the padding, which adds back to it */
      height: calc(min(100%, var(--h-seen, 100dvh)) - 2 * 3 * var(--spacing));
      overflow: auto;
    }
  }
</style>
