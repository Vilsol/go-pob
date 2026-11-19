<script lang="ts">
  import type { result } from '$lib/types';
  import { timeText } from './format';
  import { timeToX, type TimeWindow } from './scale';
  import { areaPath, columnStart, coverageRuns, hitsAreSparse, stepsPath, visibleColumns } from './series';
  import type { Row } from './tracks';
  import type { HoverSpan } from './types';

  type Props = {
    row: Row;
    result: result.ResultPlain;
    fight: result.FightPlain;
    win: result.WindowPlain;
    view: TimeWindow;
    width: number;
    height?: number;
    spans?: readonly { StartSeconds: number; EndSeconds: number }[];
    onhover?: (s: HoverSpan | undefined) => void;
  };
  let { row, result: r, fight, win, view, width, height = 18, spans = [], onhover }: Props = $props();

  const uid = $props.id();
  const x = (t: number) => timeToX(t, view, width);
  const w = (a: number, b: number) => Math.max(0, x(b) - x(a));
  const s = $derived(row.series);

  // listed elements are complete only when the window holds no more than its raw limit
  const listedIntervals = $derived(s?.Intervals && s.Intervals.length === s.ElementCount ? s.Intervals : undefined);
  const intervalForm = $derived.by(() => {
    if (row.kind !== 'intervals') return undefined;
    if (listedIntervals && listedIntervals.every((i) => w(i.StartSeconds, i.EndSeconds) >= 1 || i.EndSeconds < view.start || i.StartSeconds > view.end))
      return 'intervals';
    if (s?.CoverageFraction?.length) return 'coverage';
    if (listedIntervals) return 'intervals';
    return row.track?.Constant ? 'constant' : 'empty';
  });

  const marks = $derived(
    row.kind === 'marks' && win.HitMarks && win.HitMarks.length === win.HitCount ? win.HitMarks.filter((h) => h.Skill === row.skill) : undefined
  );
  const hitForm = $derived(row.kind !== 'marks' ? undefined : marks && (row.cooldown || hitsAreSparse(marks, x)) ? 'hits' : 'density');
  const skillColumns = $derived(row.kind === 'marks' ? win.Skills?.find((c) => c.Skill === row.skill) : undefined);
  const density = $derived.by(() => {
    if (hitForm !== 'density' || !skillColumns) return [];
    const [from, to] = visibleColumns(win, view);
    const out: { i: number; start: number; end: number; count: number; crits: number; misses: number }[] = [];
    for (let i = from; i < to; i++) {
      const hits = skillColumns.Hits?.[i] ?? 0;
      const crits = skillColumns.Crits?.[i] ?? 0;
      const misses = skillColumns.Misses?.[i] ?? 0;
      if (hits + crits + misses > 0) out.push({ i, start: columnStart(win, i), end: columnStart(win, i + 1), count: hits + crits + misses, crits, misses });
    }
    return out;
  });
  const densityMax = $derived(Math.max(1, ...density.map((d) => d.count)));

  const stepMax = $derived(Math.max(1e-9, row.track?.MaxValue ?? 0, ...(s?.MaxValue ?? []), ...(s?.Steps ?? []).map((p) => p.Value)));
  const ys = (v: number) => height - 2 - (v / stepMax) * (height - 4);
  const listedSteps = $derived(s?.Steps && s.Steps.length === s.ElementCount ? s.Steps : undefined);

  const pace = $derived(row.kind === 'pace' ? (win.PaceFraction ?? []) : []);
  const mid = $derived(height / 2);
  const yp = (f: number) => Math.min(height, Math.max(0, mid - (f - 1) * (height / 2)));
  const ones = $derived(pace.map(() => 1));
  const over = $derived(pace.map((f) => Math.max(f, 1)));
  const under = $derived(pace.map((f) => Math.min(f, 1)));

  const hover = (start: number, end: number) => onhover?.({ track: row.id, startSeconds: start, endSeconds: end });
</script>

<svg {width} {height} viewBox="0 0 {width} {height}" class="track" aria-hidden="true" data-series-of={row.id}>
  <defs><clipPath id="{uid}-c"><rect x="0" y="0" {width} {height} /></clipPath></defs>
  <g clip-path="url(#{uid}-c)">
    {#each spans as sp, i (i)}
      <rect
        class="lit"
        x={x(sp.StartSeconds)}
        y="0"
        width={w(sp.StartSeconds, sp.EndSeconds)}
        {height}
        data-highlight
        data-start={sp.StartSeconds}
        data-end={sp.EndSeconds} />
    {/each}

    {#if row.kind === 'pace'}
      <g data-pace data-columns={pace.length}>
        <path class="pace-over" d={areaPath(win, ones, over, x, yp, view)} />
        <path class="pace-under" d={areaPath(win, under, ones, x, yp, view)} />
        <line class="midline" x1="0" x2={width} y1={mid} y2={mid} />
      </g>
    {:else if row.kind === 'marks'}
      {#if hitForm === 'hits'}
        <g data-form="hits">
          {#each marks ?? [] as h, i (i)}
            <line
              class="hit {h.Kind}"
              x1={x(h.TimeSeconds)}
              x2={x(h.TimeSeconds)}
              y1={h.Kind === 'miss' ? height / 2 : 2}
              y2={height - 2}
              data-hit={h.Ordinal}
              data-t={h.TimeSeconds}
              data-kind={h.Kind}><title>Hit {h.Ordinal} at {timeText(h.TimeSeconds)}: {h.Kind}</title></line>
          {/each}
        </g>
      {:else}
        <g data-form="density" data-columns={density.length}>
          {#each density as d (d.i)}
            {@const bar = (d.count / densityMax) * (height - 2)}
            <rect
              class="density"
              x={x(d.start)}
              y={height - bar}
              width={Math.max(1, w(d.start, d.end))}
              height={bar}
              data-density={d.i}
              data-count={d.count}
              data-crits={d.crits}
              data-misses={d.misses} />
            {#if d.crits}<rect
                class="density crit"
                x={x(d.start)}
                y={height - bar}
                width={Math.max(1, w(d.start, d.end))}
                height={(d.crits / d.count) * bar} />{/if}
          {/each}
        </g>
      {/if}
    {:else if row.kind === 'intervals'}
      <g data-form={intervalForm}>
        {#if intervalForm === 'intervals'}
          {#each listedIntervals ?? [] as iv, i (i)}
            <rect
              role="presentation"
              class="interval"
              x={x(iv.StartSeconds)}
              y="3"
              width={w(iv.StartSeconds, iv.EndSeconds)}
              height={height - 6}
              opacity={iv.ProbabilityFraction}
              data-interval
              data-start={iv.StartSeconds}
              data-end={iv.EndSeconds}
              data-p={iv.ProbabilityFraction}
              data-reason={iv.Reason || undefined}
              onpointerenter={() => hover(iv.StartSeconds, iv.EndSeconds)}
              onpointerleave={() => onhover?.(undefined)}><title>{iv.Label} {timeText(iv.StartSeconds)} to {timeText(iv.EndSeconds)}</title></rect>
          {/each}
        {:else if intervalForm === 'coverage'}
          {#each coverageRuns(win, s!.CoverageFraction!, view) as run, i (i)}
            <rect
              role="presentation"
              class="interval"
              x={x(run.start)}
              y="3"
              width={Math.max(1, w(run.start, run.end))}
              height={height - 6}
              opacity={run.coverage}
              data-coverage={run.coverage}
              data-start={run.start}
              data-end={run.end}
              onpointerenter={() => hover(run.start, run.end)}
              onpointerleave={() => onhover?.(undefined)} />
          {/each}
        {:else if intervalForm === 'constant'}
          <rect
            class="interval"
            x={x(0)}
            y="3"
            width={w(0, fight.EndSeconds)}
            height={height - 6}
            data-interval
            data-start="0"
            data-end={fight.EndSeconds}
            data-p="1" />
        {/if}
      </g>
    {:else if row.kind === 'steps'}
      {#if listedSteps}
        <path class="steps" d={stepsPath(listedSteps, fight.EndSeconds, x, ys)} data-form="steps" data-steps={listedSteps.length} />
      {:else if s?.MaxValue?.length}
        <path class="steps-range" d={areaPath(win, s.MinValue, s.MaxValue, x, ys, view)} data-form="range" data-columns={s.MaxValue.length} />
      {/if}
    {:else if row.kind === 'enemies'}
      <g data-form="enemies">
        {#each r.Pack?.Enemies ?? [] as e, i (i)}
          {@const yy = 3 + (i % 3) * ((height - 6) / 2)}
          <g data-enemy={i} data-kind={e.Kind} data-lethal={e.LethalSeconds} data-dead={e.DeadSeconds}>
            <line class="enemy-span" x1={x(e.LethalSeconds)} x2={x(e.DeadSeconds)} y1={yy} y2={yy} />
            <circle class="enemy-lethal" cx={x(e.LethalSeconds)} cy={yy} r="2.5" />
            <path class="enemy-dead" d="M{x(e.DeadSeconds) - 2.5},{yy - 2.5}l5,5m0,-5l-5,5" /><title
              >{r.Pack?.Kinds?.[e.Kind]?.Label ?? 'Enemy'} {i + 1}: TTL {timeText(e.LethalSeconds)}, TTK {timeText(e.DeadSeconds)}</title>
          </g>
        {/each}
      </g>
    {/if}
  </g>
</svg>

<style>
  .track {
    display: block;
  }
  .lit {
    fill: var(--color-accent);
    opacity: 0.18;
  }
  .pace-over {
    fill: var(--color-better);
    opacity: 0.7;
  }
  .pace-under {
    fill: var(--color-worse);
    opacity: 0.7;
  }
  .midline {
    stroke: var(--color-line-bright);
    stroke-dasharray: 2 2;
  }
  .hit {
    stroke: var(--color-text-2);
  }
  .hit.crit {
    stroke: var(--color-accent);
    stroke-width: 1.5;
  }
  .hit.miss {
    stroke: var(--color-text-4);
    stroke-dasharray: 1 1;
  }
  .density {
    fill: var(--color-text-3);
  }
  .density.crit {
    fill: var(--color-accent);
  }
  .interval {
    fill: var(--color-better);
  }
  .steps {
    fill: none;
    stroke: var(--color-stat-chaos);
    stroke-width: 1.25;
  }
  .steps-range {
    fill: var(--color-stat-chaos);
    opacity: 0.6;
  }
  .enemy-span {
    stroke: var(--color-accent);
  }
  .enemy-lethal {
    fill: var(--color-accent);
  }
  .enemy-dead {
    stroke: var(--color-text);
    stroke-width: 1.25;
  }
</style>
