<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import { tipBelow } from './tip';

  // a value with a known source: dotted underline, where it comes from on hover or focus, and a click that goes where it
  // can be changed; with no source it is the bare value
  type Props = {
    // where the value comes from: game tables, the boss sheet, a Config option, a re-run
    source?: string;
    // what a click does, said after the source ("Opens the Assumed tab")
    go?: string;
    onclick?: () => void;
    class?: ClassValue;
    children: Snippet;
  };
  let { source, go, onclick, class: extra, children }: Props = $props();

  const uid = $props.id();
  let el = $state<HTMLElement>();
  let open = $state(false);
  const show = () => (open = true);
  const hide = () => (open = false);
</script>

{#if !source}<span class={extra} data-sourced="none">{@render children()}</span>{:else if onclick}<button
    type="button"
    class={['sourced', 'clickable', extra]}
    aria-describedby={open ? `${uid}-tip` : undefined}
    bind:this={el}
    onclick={() => {
      hide();
      onclick();
    }}
    onmouseenter={show}
    onmouseleave={hide}
    onfocus={show}
    onblur={hide}
    data-sourced={source}>{@render children()}</button
  >{:else}<!-- svelte-ignore a11y_no_noninteractive_tabindex --><span
    role="note"
    tabindex="0"
    class={['sourced', extra]}
    aria-describedby={open ? `${uid}-tip` : undefined}
    bind:this={el}
    onmouseenter={show}
    onmouseleave={hide}
    onfocus={show}
    onblur={hide}
    data-sourced={source}>{@render children()}</span
  >{/if}{#if source && open}<div
    role="tooltip"
    id="{uid}-tip"
    class="tooltip source-tip pointer-events-none fixed top-(--y) left-(--x) z-float rounded-md px-2.5 py-1.5 text-12 shadow-tip"
    use:tipBelow={el}
    data-source-tip>
    {source}{#if go && onclick}<b class="text-ttk" data-go>&nbsp;{go}.</b>{/if}
  </div>{/if}

<style>
  .sourced {
    text-decoration: underline dotted var(--color-text-3);
    text-decoration-thickness: 1px;
    text-underline-offset: 4px;
    cursor: help;
  }
  button.sourced {
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    letter-spacing: inherit;
  }
  .clickable {
    cursor: pointer;
  }
  .source-tip {
    max-width: 18.75rem;
    white-space: normal;
  }
</style>
