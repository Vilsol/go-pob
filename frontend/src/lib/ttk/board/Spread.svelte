<script lang="ts">
  import type { result } from '$lib/types';
  import { percentText, timeText } from './format';

  // the board's inline spread in the form the result chose: hit-count bars from the exact distribution, a small
  // histogram of the sampled kill times, or a plain figure when thousands of hits make the histogram a spike
  type Props = { summary: result.SummaryPlain };
  let { summary }: Props = $props();

  const outcomes = $derived(summary.Outcomes ?? []);
  const bins = $derived(summary.Bins ?? []);
  const most = $derived(Math.max(1, ...bins.map((b) => b.Runs)));
</script>

{#if summary.Spread === 'hits' && outcomes.length}
  <span
    class="inline-flex h-5 items-end gap-1"
    data-spread="hits"
    role="img"
    aria-label={outcomes.map((o) => `${o.Hits} hits ${percentText(o.ProbabilityFraction)}`).join(', ')}>
    {#each outcomes as o (o.Hits)}
      <span class="inline-flex items-end gap-px" data-spread-bar data-hits={o.Hits} data-probability={o.ProbabilityFraction}
        ><span class="font-mono text-10 leading-none text-text-3">{o.Hits}</span><span
          class="spread-bar w-1.5"
          style:height="{Math.max(1, Math.round(o.ProbabilityFraction * 20))}px"></span
        ></span>
    {/each}
  </span>
{:else if summary.Spread === 'histogram' && bins.length}
  <span
    class="inline-flex h-5 items-end gap-px"
    data-spread="histogram"
    role="img"
    aria-label="Sampled kill times from {timeText(bins[0].StartSeconds)} to {timeText(bins[bins.length - 1].EndSeconds)}">
    {#each bins as b (b.StartSeconds)}
      <span
        class="spread-bar spread-bin"
        style:height="{Math.max(1, Math.round((b.Runs / most) * 20))}px"
        data-spread-bar
        data-start={b.StartSeconds}
        data-end={b.EndSeconds}
        data-runs={b.Runs}></span>
    {/each}
  </span>
{:else if summary.Spread === 'figure'}
  <span class="font-mono" data-spread="figure" data-std-dev={summary.StdDevSeconds}>±{timeText(summary.StdDevSeconds)}</span>
{:else}
  <span class="text-text-3" data-spread="none">-</span>
{/if}

<style>
  .spread-bar {
    display: inline-block;
    border-radius: 2px 2px 0 0;
    background: var(--color-text-2);
  }
  .spread-bin {
    width: 0.25rem;
  }
</style>
