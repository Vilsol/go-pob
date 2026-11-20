<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLAttributes } from 'svelte/elements';
  import { slotFlash } from './tip';

  // a slot whose content was replaced flashes a thin outline once when `key` changes; never under reduced motion
  type Props = HTMLAttributes<HTMLDivElement> & { key: unknown; children: Snippet };
  let { key, children, class: extra, ...rest }: Props = $props();
</script>

<div class={['slot-flash', extra]} use:slotFlash={key} {...rest}>{@render children()}</div>

<style>
  .slot-flash:global([data-flash='on']) {
    animation: slot-flash 0.5s ease-out;
  }
  @keyframes slot-flash {
    from {
      box-shadow: inset 0 0 0 1px var(--color-ttk);
    }
    to {
      box-shadow: inset 0 0 0 1px transparent;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .slot-flash:global([data-flash='on']) {
      animation: none;
    }
  }
</style>
