<script lang="ts">
  import type { result } from '$lib/types';
  import Button from '$lib/design/Button.svelte';
  import InfoDot from '../ui/InfoDot.svelte';
  import { tone } from '$lib/design/tone';
  import { TTK_TITLE } from '../run/headline';
  import { percent, seconds, signedHits, signedSeconds } from '../account/format';

  type Props = {
    result: result.ResultPlain;
    ranking?: result.RankingPlain;
    running?: boolean;
    previewing?: string;
    // rows waiting for a timeline run
    queued?: number;
    onrank?: () => void;
    onstop?: () => void;
    onpreview?: (whatIf: string) => void;
    // run estimated rows on the timeline: the ones named by id, or every one
    onsimulate?: (ids: string[] | 'all') => void;
  };
  let { result: r, ranking, running = false, previewing, queued = 0, onrank, onstop, onpreview, onsimulate }: Props = $props();

  const rowLabel = (cause: string) => r.Averaged?.Dead.Rows?.find((x) => x.Cause === cause)?.Label ?? cause;
  const breakpoint = (b: result.BreakpointPlain) => {
    if (b.MoreDamageFraction > 0) return `${percent(b.MoreDamageFraction)} more damage ${b.Label}`;
    if (b.HitChanceFraction > 0) return `${percent(b.HitChanceFraction)} more chance to hit ${b.Label}`;
    return b.Label || '-';
  };
  const savedText = (s: number) => (s > 0 ? `saves ${seconds(s)}` : s < 0 ? `costs ${seconds(-s)}` : 'no change');
  // a row is named by its what-if's id; a result recorded before rows had one falls back to its label
  const idOf = (row: result.RankRowPlain) => row.ID || row.WhatIf;
  // the rows run on the timeline first, then the estimates, each in the engine's order
  const run = $derived((ranking?.Rows ?? []).filter((x) => !x.Estimate));
  const estimated = $derived((ranking?.Rows ?? []).filter((x) => x.Estimate));
  const estimateTitle = $derived(
    `Estimated from the Config state's calc alone, not run on the timeline; an estimate sits up to about ${seconds(ranking?.EstimateErrorSeconds ?? 0)} from its own run on the rows run both ways`
  );
  const GRID = 'rank-grid';
  const WIDE = 'max-phone:hidden';
</script>

{#snippet rankRow(row: result.RankRowPlain)}
  <div
    role="row"
    class={['data-row gap-2.5 px-3 py-1.25', GRID]}
    data-rank={row.WhatIf}
    data-rank-id={row.ID}
    data-estimate={row.Estimate ? 'true' : 'false'}
    data-saved={row.SavedSeconds}
    data-delta-hits={row.DeltaExpectedHits}
    data-shrinks={row.Shrinks}>
    <span role="cell" class="min-w-0"
      ><span class="truncate">{row.WhatIf}</span> <span class="note-sm">{row.Category}</span>{#if row.Estimate}
        <abbr class="est" title={estimateTitle} data-estimate-mark>est.</abbr>{/if}</span>
    <span role="cell" class={['toned text-right font-mono', tone(row.SavedSeconds > 0 ? 'up' : row.SavedSeconds < 0 ? 'down' : 'muted')]}
      >{row.Estimate ? '~' : ''}{savedText(row.SavedSeconds)}</span>
    <span role="cell" class={['text-right font-mono', WIDE]}>{row.Estimate ? '~' : ''}{signedHits(Number(row.DeltaExpectedHits.toFixed(2)))}</span>
    <span role="cell" class={['text-12 text-text-2', WIDE]} data-breakpoint>{row.Estimate ? 'run it to see' : breakpoint(row.Breakpoint)}</span>
    <span role="cell" class={['text-12', WIDE]}>{row.Estimate ? '-' : rowLabel(row.Shrinks)}</span>
    <span role="cell" class={['flex justify-end gap-1', WIDE]}>
      {#if row.Estimate && onsimulate}
        <Button size="2xs" disabled={running} onclick={() => onsimulate([row.ID])} data-simulate={row.ID}>Run</Button>
      {/if}
      {#if onpreview}
        <Button size="2xs" onclick={() => onpreview(idOf(row))} aria-pressed={previewing === idOf(row)} data-preview={idOf(row)}>Preview on board</Button>
      {/if}
    </span>
  </div>
{/snippet}

<div class="flex flex-col gap-3 text-13" data-ranking-tab>
  <div class="flex flex-wrap items-center gap-3">
    {#if running}
      <span class="flex items-center gap-2" data-ranking-progress data-done={ranking?.Done ?? 0} data-total={ranking?.Total ?? 0}>
        <span role="progressbar" aria-label="Ranking" aria-valuemin={0} aria-valuemax={ranking?.Total || 1} aria-valuenow={ranking?.Done ?? 0} class="progress"
          ><span style:width="{ranking?.Total ? (ranking.Done / ranking.Total) * 100 : 0}%"></span></span>
        <span class="font-mono text-12">{ranking?.Done ?? 0} of {ranking?.Total || '…'}</span>
      </span>
      {#if onstop}<Button size="xs" onclick={onstop} data-ranking-stop>Stop</Button>{/if}
    {:else if onrank}
      <Button size="xs" variant="primary" onclick={onrank} data-ranking-start>{ranking ? 'Rank again' : 'Rank what-ifs'}</Button>
    {/if}
    <span class="contents" data-ranking-about
      ><InfoDot
        text="Ranks what-ifs by the time they save on {r.Encounter
          .Name}'s averaged fight: every what-if is estimated from one calc, then the best are run on the timeline."
        label="About the ranking" /></span>
  </div>

  {#if ranking?.Rows?.length}
    <p class="text-text-2" data-ranking-base={ranking.BaseDeadSeconds} data-done={ranking.Done} data-total={ranking.Total} data-running={running}>
      Now <abbr title={TTK_TITLE} class="no-underline">TTK</abbr>
      <span class="font-mono text-text">{seconds(ranking.BaseDeadSeconds)}</span>, expected hits
      <span class="font-mono text-text">{ranking.BaseExpectedHits.toFixed(2)}</span>{!running && ranking.Done < ranking.Total
        ? `; stopped after ${ranking.Done} of ${ranking.Total}`
        : ''}.
    </p>
    {#if estimated.length}
      <p
        class="flex flex-wrap items-center gap-2 text-text-2"
        data-estimate-caption
        data-estimated={estimated.length}
        data-error={ranking.EstimateErrorSeconds}>
        <span
          ><span class="font-mono text-text">{run.length}</span> run · <span class="font-mono text-text">{estimated.length}</span>
          <span class="est">est.</span>
          ±<span class="font-mono text-text">{seconds(ranking.EstimateErrorSeconds)}</span>{running && queued ? ` · ${queued} waiting` : ''}</span
        ><InfoDot
          text="Rows marked est. are estimates from the Config state's calc, each within about {seconds(
            ranking.EstimateErrorSeconds
          )} of its own run as far as the rows run both ways show; the others ran on the timeline."
          label="About the estimates" />
        {#if onsimulate && !running}<Button size="2xs" onclick={() => onsimulate('all')} data-simulate-all>Run every estimate</Button>{/if}
      </p>
    {/if}
    <div role="table" aria-label="What-ifs ranked by time saved">
      <div role="row" class={['data-row data-head gap-2.5 px-3 tracking-caps', GRID]}>
        <span role="columnheader">WHAT-IF</span><span role="columnheader" class="text-right">TIME SAVED</span>
        <span role="columnheader" class={['text-right', WIDE]}>Δ EXPECTED HITS</span><span role="columnheader" class={WIDE}>NEXT BREAKPOINT</span>
        <span role="columnheader" class={WIDE}>SHRINKS</span><span role="columnheader" class={WIDE}><span class="sr-only">Action</span></span>
      </div>
      {#each run as row, i (row.ID || `#${i}`)}
        {@render rankRow(row)}
      {/each}
      {#if estimated.length}
        <div role="row" class="data-row px-3 py-1 text-11 tracking-caps text-text-3" data-estimate-group>
          <span role="cell">ESTIMATED, NOT RUN ON THE TIMELINE</span>
        </div>
      {/if}
      {#each estimated as row (row.ID)}
        {@render rankRow(row)}
      {/each}
    </div>
    {#each ranking.Previews ?? [] as p (p.WhatIf)}
      <div class="overflow-x-auto" data-preview-of={p.WhatIf}>
        <table class="w-full" aria-label="{p.WhatIf} on every encounter">
          <caption class="pb-1 text-left font-semibold">{p.WhatIf} on every encounter</caption>
          <thead>
            <tr class="text-11 tracking-caps text-text-3">
              <th scope="col" class="px-2 py-1 text-left font-normal">ENCOUNTER</th>
              <th scope="col" class="px-2 py-1 text-right font-normal">NOW</th>
              <th scope="col" class="px-2 py-1 text-right font-normal">WITH IT</th>
              <th scope="col" class="px-2 py-1 text-right font-normal">CHANGE</th>
            </tr>
          </thead>
          <tbody>
            {#each p.Rows ?? [] as e (e.Encounter)}
              <tr class="border-t border-surface-2" data-preview-row={e.Encounter} data-change={e.ChangeSeconds}>
                <th scope="row" class="px-2 py-1 text-left font-normal">{e.Encounter}</th>
                <td class="px-2 py-1 text-right font-mono">{seconds(e.BaseDeadSeconds)}</td>
                <td class="px-2 py-1 text-right font-mono">{seconds(e.DeadSeconds)}</td>
                <td class={['toned px-2 py-1 text-right font-mono', tone(e.ChangeSeconds < 0 ? 'up' : e.ChangeSeconds > 0 ? 'down' : 'muted')]}
                  >{e.ChangeSeconds ? signedSeconds(e.ChangeSeconds) : '~0'}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/each}
  {:else if !running}
    <span class="text-text-3" data-ranking-empty>–</span>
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
  .progress {
    position: relative;
    display: block;
    height: 0.5rem;
    width: 10rem;
    overflow: hidden;
    border-radius: var(--radius-hair);
    background: var(--color-track);
  }
  .progress > span {
    position: absolute;
    top: 0;
    bottom: 0;
    left: 0;
    background: var(--color-accent);
  }
  .rank-grid {
    grid-template-columns: minmax(0, 1.4fr) 7rem 5.5rem minmax(0, 1.4fr) minmax(0, 1fr) 9.5rem;
  }
  .est {
    border: 1px dashed var(--color-line);
    border-radius: var(--radius-hair);
    padding: 0 0.25rem;
    font-size: 0.6875rem;
    color: var(--color-text-2);
    text-decoration: none;
  }
  @media (width < 40rem) {
    .rank-grid {
      grid-template-columns: minmax(0, 1fr) auto;
    }
  }
</style>
