<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLAttributes } from 'svelte/elements';

  // the page's four bands, top to bottom: the encounter strip, the headline, the fight and the detail tabs. From 1100 px
  // wide each band has a fixed height and scrolls inside itself, so nothing moves when a band's content changes; the
  // fight band takes the height the others leave. Narrower, the bands stack at their content's height.
  type Props = HTMLAttributes<HTMLElement> & { children: Snippet };
  let { children, class: extra, ...rest }: Props = $props();
</script>

<section class={['ttk-frame', extra]} {...rest}>{@render children()}</section>

<style>
  .ttk-frame {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: calc(var(--spacing) * 3);
    min-width: 0;
    font-size: var(--text-13);
  }
  /* the bands share one card style and a thin one-shot outline when their content is replaced */
  .ttk-frame :global(.band) {
    min-width: 0;
    min-height: 0;
  }
  .ttk-frame :global(.band-card) {
    border: 1px solid var(--color-line);
    border-radius: var(--radius-soft);
    background: var(--color-tile);
  }
  .ttk-frame :global(.band[data-flash='on']) {
    animation: band-flash 0.5s ease-out;
  }
  @keyframes band-flash {
    from {
      box-shadow: inset 0 0 0 1px var(--color-ttk);
    }
    to {
      box-shadow: inset 0 0 0 1px transparent;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .ttk-frame :global(.band[data-flash='on']) {
      animation: none;
    }
  }
  /* the frame takes the page's height, never its content's, so the fight band's share is fixed too */
  @media (width >= 68.75rem) {
    .ttk-frame {
      flex: 1 0 0;
      min-height: calc(var(--h-strip) + var(--h-headline) + var(--h-fight-min) + var(--h-detail) + 3 * var(--spacing) * 3);
      grid-template-rows: var(--h-strip) var(--h-headline) minmax(0, 1fr) var(--h-detail);
    }
  }
</style>
