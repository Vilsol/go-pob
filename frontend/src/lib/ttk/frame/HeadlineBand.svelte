<script lang="ts">
  import type { Snippet } from 'svelte';
  import { slotFlash } from '../ui/tip';

  // band 2: the selected encounter's figures in one card; `flash` changes when another encounter's figures replace them
  type Props = { children: Snippet; label?: string; flash?: unknown };
  let { children, label = 'Figures', flash }: Props = $props();
</script>

<section class="band band-card headline-band" aria-label={label} data-frame-band="headline" use:slotFlash={flash}>{@render children()}</section>

<style>
  .headline-band {
    overflow: hidden;
  }
</style>
