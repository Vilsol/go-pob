<script lang="ts">
  import type { Snippet } from 'svelte';

  // band 1: the saved encounters, the quick picks and the page's settings in one row; no scroll bar, the wheel moves it
  // (or, where the picks and settings keep their place, its cards) sideways when it overflows. Its content fits its
  // height.
  type Props = { children: Snippet };
  let { children }: Props = $props();

  let el = $state<HTMLElement>();
  $effect(() => {
    const strip = el;
    if (!strip) return;
    const wheel = (e: WheelEvent) => {
      const sideways = (box: Element | null) => !!box && box.scrollWidth > box.clientWidth;
      const cards = strip.querySelector('[data-cards]');
      const target = sideways(strip) ? strip : sideways(cards) ? cards! : undefined;
      if (!target || Math.abs(e.deltaY) <= Math.abs(e.deltaX)) return;
      target.scrollLeft += e.deltaY;
      e.preventDefault();
    };
    strip.addEventListener('wheel', wheel, { passive: false });
    return () => strip.removeEventListener('wheel', wheel);
  });
</script>

<section class="band strip-band" aria-label="Encounter strip" data-frame-band="strip" bind:this={el}>{@render children()}</section>

<style>
  .strip-band {
    display: flex;
    align-items: stretch;
    gap: calc(var(--spacing) * 2);
    overflow-x: auto;
    scrollbar-width: none;
  }
  @media (width >= 68.75rem) {
    .strip-band {
      overflow: hidden;
    }
  }
</style>
