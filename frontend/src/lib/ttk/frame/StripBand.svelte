<script lang="ts">
  import type { Snippet } from 'svelte';

  // band 1: the saved encounters, the quick picks and the page's settings in one row; no horizontal scroll bar, the wheel
  // moves it sideways when it overflows. Content taller than the band scrolls down with a scroll bar.
  type Props = { children: Snippet };
  let { children }: Props = $props();

  let el = $state<HTMLElement>();
  $effect(() => {
    const strip = el;
    if (!strip) return;
    const wheel = (e: WheelEvent) => {
      const sideways = strip.scrollWidth > strip.clientWidth && strip.scrollHeight <= strip.clientHeight;
      if (!sideways || Math.abs(e.deltaY) <= Math.abs(e.deltaX)) return;
      strip.scrollLeft += e.deltaY;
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
      overflow-x: hidden;
      overflow-y: auto;
      scrollbar-width: thin;
    }
  }
</style>
