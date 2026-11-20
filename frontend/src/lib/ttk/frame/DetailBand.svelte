<script lang="ts">
  import type { Snippet } from 'svelte';

  // band 4: the detail tabs; the tab list stays put and the tab's body scrolls inside the band
  type Props = { children: Snippet };
  let { children }: Props = $props();
</script>

<section class="band band-card detail-band" aria-label="Detail" data-frame-band="detail">{@render children()}</section>

<style>
  .detail-band {
    overflow: auto;
    padding: 0 calc(var(--spacing) * 4) calc(var(--spacing) * 2);
  }
  .detail-band :global([role='tablist']) {
    position: sticky;
    top: 0;
    z-index: var(--z-index-raised);
    background: var(--color-tile);
  }
</style>
