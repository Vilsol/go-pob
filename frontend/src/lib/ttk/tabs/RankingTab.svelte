<script lang="ts">
  import type { result } from '$lib/types';
  import Button from '$lib/design/Button.svelte';
  import { tone } from '$lib/design/tone';
  import { TTK_TITLE } from '../run/headline';
  import { percent, seconds, signedHits, signedSeconds } from '../account/format';

  type Props = {
    result: result.ResultPlain;
    ranking?: result.RankingPlain;
    running?: boolean;
    previewing?: string;
    onrank?: () => void;
    onstop?: () => void;
    onpreview?: (whatIf: string) => void;
  };
  let { result: r, ranking, running = false, previewing, onrank, onstop, onpreview }: Props = $props();

  const rowLabel = (cause: string) => r.Averaged?.Dead.Rows?.find((x) => x.Cause === cause)?.Label ?? cause;
  const breakpoint = (b: result.BreakpointPlain) => {
    if (b.MoreDamageFraction > 0) return `${percent(b.MoreDamageFraction)} more damage ${b.Label}`;
    if (b.HitChanceFraction > 0) return `${percent(b.HitChanceFraction)} more chance to hit ${b.Label}`;
    return b.Label || '-';
  };
  const savedText = (s: number) => (s > 0 ? `saves ${seconds(s)}` : s < 0 ? `costs ${seconds(-s)}` : 'no change');
  const GRID = 'rank-grid';
  const WIDE = 'max-phone:hidden';
</script>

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
    <span class="note">
      Ranks what-ifs by the time they save on {r.Encounter.Name}'s averaged fight. Each what-if is a run of its own, so this takes as long as many runs.
    </span>
  </div>

  {#if ranking?.Rows?.length}
    <p class="text-text-2" data-ranking-base={ranking.BaseDeadSeconds} data-done={ranking.Done} data-total={ranking.Total} data-running={running}>
      Now <abbr title={TTK_TITLE} class="no-underline">TTK</abbr>
      <span class="font-mono text-text">{seconds(ranking.BaseDeadSeconds)}</span>, expected hits
      <span class="font-mono text-text">{ranking.BaseExpectedHits.toFixed(2)}</span>{!running && ranking.Done < ranking.Total
        ? `; stopped after ${ranking.Done} of ${ranking.Total}`
        : ''}.
    </p>
    <div role="table" aria-label="What-ifs ranked by time saved">
      <div role="row" class={['data-row data-head gap-2.5 px-3 tracking-caps', GRID]}>
        <span role="columnheader">WHAT-IF</span><span role="columnheader" class="text-right">TIME SAVED</span>
        <span role="columnheader" class={['text-right', WIDE]}>Δ EXPECTED HITS</span><span role="columnheader" class={WIDE}>NEXT BREAKPOINT</span>
        <span role="columnheader" class={WIDE}>SHRINKS</span><span role="columnheader" class={WIDE}><span class="sr-only">Action</span></span>
      </div>
      {#each ranking.Rows as row, i (i)}
        <div
          role="row"
          class={['data-row gap-2.5 px-3 py-1.25', GRID]}
          data-rank={row.WhatIf}
          data-saved={row.SavedSeconds}
          data-delta-hits={row.DeltaExpectedHits}
          data-shrinks={row.Shrinks}>
          <span role="cell" class="min-w-0"><span class="truncate">{row.WhatIf}</span> <span class="note-sm">{row.Category}</span></span>
          <span role="cell" class={['toned text-right font-mono', tone(row.SavedSeconds > 0 ? 'up' : row.SavedSeconds < 0 ? 'down' : 'muted')]}
            >{savedText(row.SavedSeconds)}</span>
          <span role="cell" class={['text-right font-mono', WIDE]}>{signedHits(Number(row.DeltaExpectedHits.toFixed(2)))}</span>
          <span role="cell" class={['text-12 text-text-2', WIDE]} data-breakpoint>{breakpoint(row.Breakpoint)}</span>
          <span role="cell" class={['text-12', WIDE]}>{rowLabel(row.Shrinks)}</span>
          <span role="cell" class={['flex justify-end', WIDE]}>
            {#if onpreview}
              <Button size="2xs" onclick={() => onpreview(row.WhatIf)} aria-pressed={previewing === row.WhatIf} data-preview={row.WhatIf}
                >Preview on board</Button>
            {/if}
          </span>
        </div>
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
    <p class="note" data-ranking-empty>Not ranked yet.</p>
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
    grid-template-columns: minmax(0, 1.4fr) 7rem 5.5rem minmax(0, 1.4fr) minmax(0, 1fr) 7rem;
  }
  @media (width < 40rem) {
    .rank-grid {
      grid-template-columns: minmax(0, 1fr) auto;
    }
  }
</style>
