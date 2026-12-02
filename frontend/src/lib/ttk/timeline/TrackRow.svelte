<script lang="ts">
  import type { result } from '$lib/types';
  import type { Value } from './at';
  import { timeText } from './format';
  import { timeToX, type TimeWindow } from './scale';
  import { areaPath, columnStart, coverageRuns, hitsAreSparse, paceRuns, stepsPath, visibleColumns } from './series';
  import type { Row } from './tracks';
  import type { HoverSpan } from './types';

  // one track on the plot's time axis: its series, the cursor through it and its own value at the cursor beside it
  type Props = {
    row: Row;
    result: result.ResultPlain;
    fight: result.FightPlain;
    win: result.WindowPlain;
    view: TimeWindow;
    width: number;
    height?: number;
    spans?: readonly { StartSeconds: number; EndSeconds: number }[];
    // the cursor's x in pixels and this track's value there
    cursorX?: number;
    at?: Value;
    onhover?: (s: HoverSpan | undefined) => void;
    // a click on an interval selects exactly its span
    onselect?: (start: number, end: number, label: string) => void;
  };
  let { row, result: r, fight, win, view, width, height = 16, spans = [], cursorX, at, onhover, onselect }: Props = $props();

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

  // a summary row's skills are drawn together, as one density strip
  const ofRow = (skill: number) => (row.skills ? row.skills.includes(skill) : skill === row.skill);
  const marks = $derived(row.kind === 'marks' && win.HitMarks && win.HitMarks.length === win.HitCount ? win.HitMarks.filter((h) => ofRow(h.Skill)) : undefined);
  const hitForm = $derived(row.kind !== 'marks' ? undefined : marks && !row.skills && (row.cooldown || hitsAreSparse(marks, x)) ? 'hits' : 'density');
  const skillColumns = $derived(row.kind === 'marks' ? (win.Skills ?? []).filter((c) => ofRow(c.Skill)) : []);
  const density = $derived.by(() => {
    if (hitForm !== 'density' || !skillColumns.length) return [];
    const [from, to] = visibleColumns(win, view);
    const out: { i: number; start: number; end: number; count: number; crits: number; misses: number }[] = [];
    const sumAt = (k: 'Hits' | 'Crits' | 'Misses', i: number) => skillColumns.reduce((n, c) => n + (c[k]?.[i] ?? 0), 0);
    for (let i = from; i < to; i++) {
      const hits = sumAt('Hits', i);
      const crits = sumAt('Crits', i);
      const misses = sumAt('Misses', i);
      if (hits + crits + misses > 0) out.push({ i, start: columnStart(win, i), end: columnStart(win, i + 1), count: hits + crits + misses, crits, misses });
    }
    return out;
  });
  const densityMax = $derived(Math.max(1, ...density.map((d) => d.count)));

  const stepMax = $derived(Math.max(1e-9, row.track?.MaxValue ?? 0, ...(s?.MaxValue ?? []), ...(s?.Steps ?? []).map((p) => p.Value)));
  const ys = (v: number) => height - (v / stepMax) * height;
  const listedSteps = $derived(s?.Steps && s.Steps.length === s.ElementCount ? s.Steps : undefined);

  // pace as runs of faster and slower than flat, each column read as the mean over a thirtieth of the view; hatched where
  // no damage can land
  const pace = $derived(row.kind === 'pace' ? (win.PaceFraction ?? []) : []);
  const runs = $derived(row.kind === 'pace' ? paceRuns(win, pace, view, x, (view.end - view.start) / 30) : []);
  const blocked = $derived(
    row.kind === 'pace' || row.kind === 'enemy' ? (fight.Annotations ?? []).filter((a) => a.Kind === 'immune' || a.Kind === 'guarded') : []
  );

  // the enemy's own windows: immune or guarded hatched, a monster mod's cycle, every other phase shaded
  const enemySpans = $derived(
    row.kind === 'enemy' ? (fight.Annotations ?? []).filter((a) => a.Kind === 'immune' || a.Kind === 'guarded' || a.Kind === 'mod-cycle') : []
  );
  const phases = $derived(row.kind === 'enemy' ? (fight.Annotations ?? []).filter((a) => a.Kind === 'phase') : []);

  const hover = (start: number, end: number) => onhover?.({ track: row.id, startSeconds: start, endSeconds: end });
  const pick = (e: MouseEvent, start: number, end: number) => {
    e.stopPropagation();
    onselect?.(start, end, row.full ?? row.label);
  };
  const flip = $derived(cursorX !== undefined && cursorX > width * 0.8);
</script>

<div class="strip" style:height="{height}px" data-track-strip={row.id}>
  <svg {width} {height} viewBox="0 0 {width} {height}" class="track" aria-hidden="true" data-series-of={row.id}>
    <defs>
      <clipPath id="{uid}-c"><rect x="0" y="0" {width} {height} /></clipPath>
      <pattern id="{uid}-hatch" width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
        <line x1="0" y1="0" x2="0" y2="6" class="hatch-line" />
      </pattern>
    </defs>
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
        <g data-pace data-columns={pace.length} data-runs={runs.length}>
          {#each runs as run, i (i)}
            <rect
              class={run.faster ? 'pace-over' : 'pace-under'}
              x={x(run.start)}
              y="0"
              width={w(run.start, run.end)}
              {height}
              data-pace-run={run.faster ? 'faster' : 'slower'}
              data-start={run.start}
              data-end={run.end} />
          {/each}
          {#each blocked as a, i (i)}
            <rect class="blocked" x={x(a.StartSeconds)} y="0" width={w(a.StartSeconds, a.EndSeconds)} {height} />
            <rect x={x(a.StartSeconds)} y="0" width={w(a.StartSeconds, a.EndSeconds)} {height} fill="url(#{uid}-hatch)" data-pace-blocked={a.Kind} />
          {/each}
          <rect
            class="pace-end"
            x={x(win.StartSeconds)}
            y="0"
            width={w(win.StartSeconds, win.StartSeconds + win.Columns * win.ColumnSeconds)}
            {height}
            data-pace-end={win.StartSeconds + win.Columns * win.ColumnSeconds} />
        </g>
      {:else if row.kind === 'marks'}
        {#if hitForm === 'hits'}
          <g data-form="hits">
            {#each marks ?? [] as h, i (i)}
              <line
                class="hit {h.Kind}"
                class:cast={row.cooldown}
                x1={x(h.TimeSeconds)}
                x2={x(h.TimeSeconds)}
                y1={h.Kind === 'miss' ? height / 2 : 1}
                y2={height - 1}
                data-hit={h.Ordinal}
                data-t={h.TimeSeconds}
                data-kind={h.Kind}><title>Hit {h.Ordinal} at {timeText(h.TimeSeconds)}: {h.Kind}</title></line>
            {/each}
          </g>
        {:else}
          <g data-form="density" data-columns={density.length}>
            {#each density as d (d.i)}
              {@const bar = (d.count / densityMax) * height}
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
                y="0"
                width={w(iv.StartSeconds, iv.EndSeconds)}
                {height}
                opacity={0.25 + 0.75 * iv.ProbabilityFraction}
                data-interval
                data-start={iv.StartSeconds}
                data-end={iv.EndSeconds}
                data-p={iv.ProbabilityFraction}
                data-reason={iv.Reason || undefined}
                onpointerenter={() => hover(iv.StartSeconds, iv.EndSeconds)}
                onpointerleave={() => onhover?.(undefined)}
                onclick={(e) => pick(e, iv.StartSeconds, iv.EndSeconds)}
                ><title>{row.full ?? row.label}{iv.Label ? ` · ${iv.Label}` : ''} {timeText(iv.StartSeconds)} – {timeText(iv.EndSeconds)}</title></rect>
            {/each}
          {:else if intervalForm === 'coverage'}
            {#each coverageRuns(win, s!.CoverageFraction!, view) as run, i (i)}
              <rect
                role="presentation"
                class="interval"
                x={x(run.start)}
                y="0"
                width={Math.max(1, w(run.start, run.end))}
                {height}
                opacity={0.25 + 0.75 * run.coverage}
                data-coverage={run.coverage}
                data-start={run.start}
                data-end={run.end}
                onpointerenter={() => hover(run.start, run.end)}
                onpointerleave={() => onhover?.(undefined)} />
            {/each}
          {:else if intervalForm === 'constant'}
            <rect class="interval" x={x(0)} y="0" width={w(0, fight.EndSeconds)} {height} data-interval data-start="0" data-end={fight.EndSeconds} data-p="1" />
          {/if}
        </g>
      {:else if row.kind === 'steps'}
        {#if listedSteps}
          <path
            class="steps"
            d="{stepsPath(listedSteps, fight.EndSeconds, x, ys)}V{height}H{x(listedSteps[0].TimeSeconds)}Z"
            data-form="steps"
            data-steps={listedSteps.length} />
        {:else if s?.MaxValue?.length}
          <path class="steps-range" d={areaPath(win, s.MinValue, s.MaxValue, x, ys, view)} data-form="range" data-columns={s.MaxValue.length} />
        {/if}
      {:else if row.kind === 'enemy'}
        <g data-form="enemy">
          {#each phases as a, i (i)}
            {#if i % 2 === 1}<rect
                class="enemy phase"
                x={x(a.StartSeconds)}
                y="0"
                width={w(a.StartSeconds, a.EndSeconds)}
                {height}
                data-annotation="phase"
                data-start={a.StartSeconds}
                data-end={a.EndSeconds}><title>{a.Label} {timeText(a.StartSeconds)} – {timeText(a.EndSeconds)}</title></rect
              >{/if}
          {/each}
          {#each enemySpans as a, i (i)}
            <rect
              role="presentation"
              class="enemy {a.Kind}"
              fill={a.Kind === 'immune' || a.Kind === 'guarded' ? `url(#${uid}-hatch)` : undefined}
              x={x(a.StartSeconds)}
              y="0"
              width={w(a.StartSeconds, a.EndSeconds)}
              {height}
              data-annotation={a.Kind}
              data-start={a.StartSeconds}
              data-end={a.EndSeconds}
              onpointerenter={() => onhover?.({ annotation: a.Kind, startSeconds: a.StartSeconds, endSeconds: a.EndSeconds })}
              onpointerleave={() => onhover?.(undefined)}
              onclick={(e) => pick(e, a.StartSeconds, a.EndSeconds)}
              ><title>{a.Label || a.Kind} {timeText(a.StartSeconds)} – {timeText(a.EndSeconds)}{a.Source ? ` (${a.Source})` : ''}</title></rect>
          {/each}
          {#each phases.filter((a) => a.StartSeconds > 0) as a, i (i)}
            <line class="boundary" x1={x(a.StartSeconds)} x2={x(a.StartSeconds)} y1="0" y2={height} data-phase-boundary data-t={a.StartSeconds} />
          {/each}
        </g>
      {:else if row.kind === 'enemies'}
        <g data-form="enemies">
          {#each r.Pack?.Enemies ?? [] as e, i (i)}
            {@const yy = 3 + (i % 3) * ((height - 6) / 2)}
            <g data-enemy={i} data-kind={e.Kind} data-lethal={e.LethalSeconds} data-dead={e.DeadSeconds}>
              <line class="enemy-span" x1={x(e.LethalSeconds)} x2={x(e.DeadSeconds)} y1={yy} y2={yy} />
              <circle class="enemy-lethal" cx={x(e.LethalSeconds)} cy={yy} r="2" />
              <path class="enemy-dead" d="M{x(e.DeadSeconds) - 2},{yy - 2}l4,4m0,-4l-4,4" /><title
                >{r.Pack?.Kinds?.[e.Kind]?.Label ?? 'Enemy'} {i + 1}: TTL {timeText(e.LethalSeconds)}, TTK {timeText(e.DeadSeconds)}</title>
            </g>
          {/each}
        </g>
      {/if}
    </g>
  </svg>
  {#if cursorX !== undefined}
    <span class="lc" style:left="{cursorX}px" data-track-cursor></span>
    {#if at}
      <span
        class="lv"
        style:left={flip ? undefined : `${cursorX + 6}px`}
        style:right={flip ? `${width - cursorX + 6}px` : undefined}
        data-track-value={at.data}
        data-flip={flip || undefined}
        ><span class={['num', at.tone]}>{at.value}</span>{#if at.unit}&nbsp;<span class="unit">{at.unit}</span>{/if}</span>
    {/if}
  {/if}
</div>

<style>
  .strip {
    position: relative;
    overflow: hidden;
    border-radius: 3px;
    background: var(--color-well);
  }
  .track {
    display: block;
  }
  .hatch-line {
    stroke: var(--color-line-strong);
    stroke-width: 3;
  }
  .lit {
    fill: var(--color-worse);
    opacity: 0.25;
  }
  .pace-over {
    fill: color-mix(in srgb, var(--color-better) 60%, transparent);
  }
  .pace-under {
    fill: color-mix(in srgb, var(--color-worse) 55%, transparent);
  }
  .blocked {
    fill: var(--color-well);
  }
  .pace-end {
    fill: none;
  }
  .hit {
    stroke: var(--color-text-soft);
    opacity: 0.7;
  }
  .hit.crit,
  .hit.cast {
    stroke: var(--color-ttk);
    stroke-width: 2;
    opacity: 1;
  }
  .hit.miss {
    stroke: var(--color-life);
    stroke-width: 2;
    opacity: 1;
  }
  .density {
    fill: var(--color-text-3);
  }
  .density.crit {
    fill: var(--color-ttk);
  }
  .interval {
    fill: color-mix(in srgb, var(--color-better) 60%, transparent);
    cursor: pointer;
  }
  .interval:hover,
  .enemy:hover {
    filter: brightness(1.5);
  }
  .steps,
  .steps-range {
    fill: color-mix(in srgb, var(--color-stat-chaos) 65%, transparent);
  }
  .enemy {
    cursor: pointer;
  }
  .enemy.phase {
    fill: color-mix(in srgb, var(--color-life) 35%, transparent);
  }
  .enemy.mod-cycle {
    fill: color-mix(in srgb, var(--color-proposal) 45%, transparent);
  }
  .boundary {
    stroke: var(--color-text-3);
    stroke-dasharray: 2 2;
  }
  .enemy-span {
    stroke: var(--color-ttl);
  }
  .enemy-lethal {
    fill: var(--color-ttl);
  }
  .enemy-dead {
    stroke: var(--color-ttk);
    stroke-width: 1.25;
  }
  .lc {
    position: absolute;
    top: 0;
    bottom: 0;
    width: 0;
    border-left: 1px solid var(--color-text);
    pointer-events: none;
  }
  .lv {
    position: absolute;
    top: 0;
    height: 100%;
    padding: 0 0.375rem;
    border-radius: 2px;
    background: color-mix(in srgb, var(--color-ground) 86%, transparent);
    color: var(--color-text);
    font-family: var(--font-mono);
    font-size: var(--text-11);
    font-weight: 600;
    line-height: 16px;
    white-space: nowrap;
    pointer-events: none;
  }
  .lv .unit {
    color: var(--color-text-3);
    font-weight: 400;
  }
  .better {
    color: var(--color-better);
  }
  .worse {
    color: var(--color-worse);
  }
  .ttk {
    color: var(--color-ttk);
  }
  .ttl {
    color: var(--color-ttl);
  }
</style>
