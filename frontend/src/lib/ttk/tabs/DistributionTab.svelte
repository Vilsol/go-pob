<script lang="ts">
  import InfoDot from '../ui/InfoDot.svelte';
  import type { result } from '$lib/types';
  import { TTK_TITLE } from '../run/headline';
  import { hits, percent, seconds } from '../account/format';

  type Props = { result: result.ResultPlain; onseed?: (seed: number, bin: result.BinPlain) => void };
  let { result: r, onseed }: Props = $props();

  const s = $derived(r.Sampled);
  const bins = $derived(s?.Bins ?? []);
  const lo = $derived(bins[0]?.StartSeconds ?? 0);
  const hi = $derived(bins.at(-1)?.EndSeconds ?? 1);
  const most = $derived(Math.max(1, ...bins.map((b) => b.Runs)));
  const at = (t: number) => Math.max(0, Math.min(100, ((t - lo) / (hi - lo || 1)) * 100));
  const P = $derived(
    s
      ? [
          { id: 'p5', label: '5th', value: s.Percentiles.P5Seconds },
          { id: 'p25', label: '25th', value: s.Percentiles.P25Seconds },
          { id: 'p50', label: 'median', value: s.Percentiles.P50Seconds },
          { id: 'p75', label: '75th', value: s.Percentiles.P75Seconds },
          { id: 'p95', label: '95th', value: s.Percentiles.P95Seconds }
        ]
      : []
  );
  const exact = $derived(
    r.Pack
      ? (r.Pack.Kinds ?? []).filter((k) => k.Hits.Exact).map((k) => ({ label: `${k.Label} × ${k.Count}`, hits: k.Hits }))
      : r.Hits?.Exact
        ? [{ label: '', hits: r.Hits }]
        : []
  );
</script>

{#snippet ladder(label: string, h: result.HitsToKillPlain)}
  {@const top = Math.max(...(h.Outcomes ?? []).map((o) => o.ProbabilityFraction), 1e-12)}
  <div class="overflow-x-auto">
    <table class="w-full text-13" aria-label={label ? `Hits to kill ${label}` : 'Hits to kill'} data-hits-table={label || 'fight'}>
      <caption class="pb-1 text-left font-semibold">
        {label ? `${label}: ` : ''}hits to kill, expected {hits(h.ExpectedHits)}, one-shot {percent(h.OneShotFraction)}
      </caption>
      <thead>
        <tr class="text-11 tracking-caps text-text-3">
          <th scope="col" class="px-2 py-1 text-left font-normal">HITS</th>
          <th scope="col" class="px-2 py-1 text-right font-normal"><abbr title={TTK_TITLE} class="no-underline">TTK</abbr></th>
          <th scope="col" class="px-2 py-1 text-right font-normal">CHANCE</th>
          <th scope="col" class="px-2 py-1 font-normal" style:width="25%"><span class="sr-only">Bar</span></th>
          <th scope="col" class="px-2 py-1 text-left font-normal">WHEN</th>
        </tr>
      </thead>
      <tbody>
        {#each h.Outcomes ?? [] as o (o.Hits)}
          <tr class="border-t border-surface-2" data-outcome={o.Hits} data-seconds={o.Seconds} data-probability={o.ProbabilityFraction}>
            <th scope="row" class="px-2 py-1 text-left font-mono font-normal">{hits(o.Hits)}</th>
            <td class="px-2 py-1 text-right font-mono">{seconds(o.Seconds)}</td>
            <td class="px-2 py-1 text-right font-mono">{percent(o.ProbabilityFraction)}</td>
            <td class="px-2 py-1" aria-hidden="true"><span class="chance" style:width="{(o.ProbabilityFraction / top) * 100}%"></span></td>
            <td class="px-2 py-1 text-12 text-text-2">{o.Condition}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/snippet}

<div class="flex flex-col gap-4" data-distribution-tab>
  {#each exact as e (e.label)}{@render ladder(e.label, e.hits)}{/each}
  {#if s && s.KilledRuns > 0}
    <p data-sampled-mean={s.MeanSeconds} data-sampling-error={s.SamplingErrorSeconds} data-expected={r.Averaged?.DeadSeconds}>
      Sampled mean <span class="font-mono">{seconds(s.MeanSeconds)}</span> ± <span class="font-mono">{seconds(s.SamplingErrorSeconds)}</span> over {s.Runs}
      fights{s.KilledRuns < s.Runs ? ` (${s.KilledRuns} killed)` : ''}; the averaged fight's
      <abbr title={TTK_TITLE} class="no-underline">TTK</abbr>
      <span class="font-mono">{seconds(r.Averaged?.DeadSeconds ?? 0)}</span>.
    </p>
    <dl class="m-0 flex flex-wrap gap-x-4 gap-y-1 text-12">
      {#each P as p (p.id)}
        <div class="flex gap-1.5" data-percentile={p.id} data-seconds={p.value}>
          <dt class="text-text-3">{p.label}</dt>
          <dd class="m-0 font-mono">{seconds(p.value)}</dd>
        </div>
      {/each}
    </dl>
    {#if bins.length}
      <div class="flex flex-col gap-1">
        <div class="histogram" role="group" aria-label="Kill times of the sampled fights" data-histogram>
          {#each bins as b, i (i)}
            <button
              type="button"
              class="bin hover:bg-row-hover"
              title="{seconds(b.StartSeconds)} to {seconds(b.EndSeconds)}: {b.Runs} fights"
              aria-label="{seconds(b.StartSeconds)} to {seconds(b.EndSeconds)}: {b.Runs} fights; show one on the timeline"
              data-bin={i}
              data-start={b.StartSeconds}
              data-end={b.EndSeconds}
              data-runs={b.Runs}
              data-seed={b.Seed}
              disabled={!b.Runs || !onseed}
              onclick={() => onseed?.(b.Seed, b)}><span class="bin-fill" style:height="{(b.Runs / most) * 100}%"></span></button>
          {/each}
          {#each P as p (p.id)}
            <span class={['mark', p.id === 'p50' && 'median']} style:left="{at(p.value)}%" aria-hidden="true" data-percentile-mark={p.id} data-seconds={p.value}
            ></span>
          {/each}
        </div>
        <div class="flex items-center justify-between gap-2 font-mono text-11 text-text-3">
          <span>{seconds(lo)}</span><InfoDot text="Click a bar to show one fight from it on the timeline." label="About the bars" /><span>{seconds(hi)}</span>
        </div>
      </div>
    {/if}
  {:else if s}
    <p class="m-0" data-no-kills><span class="font-mono">0</span> of <span class="font-mono">{s.Runs}</span> sampled fights killed within the cap</p>
  {:else if !exact.length}
    <span class="text-text-3" title={r.Map ? 'A map index has no single fight: select one of its lines.' : undefined} data-distribution-empty>–</span>
  {/if}
</div>

<style>
  table {
    border-collapse: collapse;
  }
  th,
  td {
    vertical-align: top;
  }
  .histogram {
    position: relative;
    display: flex;
    height: 7rem;
    align-items: flex-end;
    gap: 1px;
    border-bottom: 1px solid var(--color-line-strong);
  }
  .bin {
    display: flex;
    height: 100%;
    min-width: 0;
    flex: 1 1 0;
    cursor: pointer;
    align-items: flex-end;
    border: 0;
    background: transparent;
    padding: 0;
  }
  .bin:focus-visible {
    outline: 2px solid var(--color-accent);
  }
  .bin-fill {
    display: block;
    width: 100%;
    border-radius: var(--radius-hair) var(--radius-hair) 0 0;
    background: var(--color-text-3);
  }
  .mark {
    pointer-events: none;
    position: absolute;
    top: 0;
    bottom: 0;
    width: 1px;
    background: var(--color-line-bright);
  }
  .mark.median {
    background: var(--color-accent);
  }
  .chance {
    display: block;
    height: 0.5rem;
    border-radius: var(--radius-hair);
    background: var(--color-text-3);
  }
</style>
