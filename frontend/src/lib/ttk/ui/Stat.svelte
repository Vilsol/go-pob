<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLAttributes } from 'svelte/elements';
  import InfoDot from './InfoDot.svelte';
  import Sourced from './Sourced.svelte';

  // one figure of a headline: a muted label with an optional info dot, a big bold number with its unit, and one short
  // sub-line; the number may carry its source
  type Props = Omit<HTMLAttributes<HTMLDivElement>, 'children'> & {
    label: string;
    // the number as text, or a snippet for anything richer
    value: string | Snippet;
    unit?: string;
    sub?: string | Snippet;
    info?: string;
    tone?: 'ttk' | 'ttl' | 'better' | 'worse';
    // the number's source, with what a click on it does
    source?: string;
    go?: string;
    onsource?: () => void;
  };
  let { label, value, unit, sub, info, tone, source, go, onsource, class: extra, ...rest }: Props = $props();
</script>

<div class={['stat', extra]} {...rest}>
  <span class="stat-head"
    ><span class="stat-label">{label}</span>{#if info}<InfoDot text={info} label="About {label}" />{/if}</span>
  <Sourced {source} {go} onclick={onsource} class={['stat-value', tone && `value-${tone}`]}
    >{#if typeof value === 'string'}{value}{:else}{@render value()}{/if}{#if unit}&nbsp;<span class="stat-unit">{unit}</span>{/if}</Sourced>
  {#if sub}<span class="stat-sub"
      >{#if typeof sub === 'string'}{sub}{:else}{@render sub()}{/if}</span
    >{/if}
</div>

<style>
  .stat {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 2px;
    align-content: center;
    min-width: 0;
  }
  .stat-head {
    display: flex;
    align-items: center;
    gap: calc(var(--spacing) * 1);
    min-width: 0;
    height: 1rem;
  }
  .stat-label {
    overflow: hidden;
    color: var(--color-text-3);
    font-size: var(--text-11);
    letter-spacing: var(--tracking-caps);
    text-overflow: ellipsis;
    text-transform: uppercase;
    white-space: nowrap;
  }
  .stat :global(.stat-value) {
    justify-self: start;
    font-family: var(--font-mono);
    font-size: var(--text-28);
    font-variant-numeric: tabular-nums;
    font-weight: 600;
    line-height: 1;
    white-space: nowrap;
  }
  .stat :global(.stat-value.value-ttk) {
    color: var(--color-ttk);
  }
  .stat :global(.stat-value.value-ttl) {
    color: var(--color-ttl);
  }
  .stat :global(.stat-value.value-better) {
    color: var(--color-better);
  }
  .stat :global(.stat-value.value-worse) {
    color: var(--color-worse);
  }
  .stat-unit {
    color: var(--color-text-3);
    font-weight: 400;
  }
  .stat-sub {
    overflow: hidden;
    color: var(--color-text-3);
    font-size: var(--text-11);
    line-height: 14px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  @media (width < 68.75rem) {
    .stat :global(.stat-value) {
      font-size: var(--text-22);
    }
  }
</style>
