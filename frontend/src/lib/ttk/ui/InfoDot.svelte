<script lang="ts">
  import type { Snippet } from 'svelte';
  import { tipBelow } from './tip';

  // an explanation behind a dot: the tooltip shows at once on hover and on keyboard focus, and floats in the top layer so
  // no scrolling or overflow-hidden band clips it
  type Props = {
    // the explanation; children replace it when the tooltip needs more than one sentence
    text?: string;
    // the dot's accessible name
    label?: string;
    children?: Snippet;
  };
  let { text, label = 'More information', children }: Props = $props();

  const uid = $props.id();
  let dot = $state<HTMLButtonElement>();
  let open = $state(false);
</script>

<button
  type="button"
  class="info-btn info-dot"
  aria-label={label}
  aria-describedby={open ? `${uid}-tip` : undefined}
  bind:this={dot}
  onmouseenter={() => (open = true)}
  onmouseleave={() => (open = false)}
  onfocus={() => (open = true)}
  onblur={() => (open = false)}
  data-info-dot={text}>i</button
>{#if open}<div
    role="tooltip"
    id="{uid}-tip"
    class="tooltip info-tip pointer-events-none fixed top-(--y) left-(--x) z-float rounded-md px-2.5 py-1.5 text-12 shadow-tip"
    use:tipBelow={dot}
    data-info-tip>
    {#if children}{@render children()}{:else}{text}{/if}
  </div>{/if}

<style>
  .info-dot {
    display: inline-grid;
    flex: none;
    place-items: center;
    width: 1rem;
    height: 1rem;
    border-color: var(--color-line-strong);
    color: var(--color-text-3);
    line-height: 1;
    vertical-align: -0.125rem;
  }
  .info-dot:hover,
  .info-dot:focus-visible {
    border-color: var(--color-text-soft);
    color: var(--color-text);
  }
  .info-tip {
    max-width: 18.75rem;
    font-weight: 400;
    letter-spacing: 0;
    text-transform: none;
    text-align: left;
    white-space: normal;
  }
</style>
