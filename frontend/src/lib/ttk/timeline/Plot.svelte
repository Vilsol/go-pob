<script lang="ts">
  import type { result } from '$lib/types';
  import { TTK_TITLE, TTL_TITLE } from '../run/headline';
  import { ticks } from './axis';
  import { damageText, timeText } from './format';
  import { timeToX, type TimeWindow } from './scale';
  import { areaPath, columnPath, evenPath, pointsPath, stepsPath } from './series';
  import type { Highlight, HoverSpan } from './types';

  type Props = {
    result: result.ResultPlain;
    fight: result.FightPlain;
    win: result.WindowPlain;
    view: TimeWindow;
    width: number;
    gutter: number;
    height: number;
    baseline?: result.SummaryPlain;
    boundGhost?: result.WindowPlain;
    highlight?: Highlight;
    cursor?: number;
    brush?: TimeWindow;
    // the phone form: the plot alone with its two markers
    compact?: boolean;
    onhover?: (s: HoverSpan | undefined) => void;
  };
  let { result: r, fight, win, view, width, gutter, height, baseline, boundGhost, highlight, cursor, brush, compact = false, onhover }: Props = $props();

  const uid = $props.id();
  const TOP = 16;
  const AXIS = 18;
  const STRIP = 12;

  const pool = $derived(fight.PoolDamage > 0 ? fight.PoolDamage : 1);
  const x = (t: number) => gutter + timeToX(t, view, width);
  const y = (v: number) => TOP + (1 - v / pool) * height;
  const bottom = $derived(TOP + height);
  const bins = $derived(compact ? [] : (r.Sampled?.Bins ?? []));
  const maxRuns = $derived(Math.max(1, ...bins.map((b) => b.Runs)));
  const stripTop = $derived(bottom + AXIS);
  const total = $derived(stripTop + (bins.length || r.Ranged ? STRIP + 4 : 0));
  const right = $derived(gutter + width);

  const band = $derived(compact ? undefined : (win.Band ?? r.Sampled?.Band));
  const points = $derived(win.Points?.length ? win.Points : undefined);
  const poolLine = $derived(
    points
      ? pointsPath(
          points.map((p) => ({ TimeSeconds: p.TimeSeconds, v: p.PoolDamage })),
          x,
          y
        )
      : columnPath(win, win.PoolMinDamage, win.PoolMaxDamage, x, y, view)
  );
  const committedLine = $derived(
    points
      ? pointsPath(
          points.map((p) => ({ TimeSeconds: p.TimeSeconds, v: p.PoolDamage - p.PendingDamage })),
          x,
          y
        )
      : columnPath(win, win.CommittedMinDamage, win.CommittedMaxDamage, x, y, view)
  );

  const annotations = $derived(fight.Annotations ?? []);
  const windows = $derived(annotations.filter((a) => a.Kind === 'immune' || a.Kind === 'guarded' || a.Kind === 'mod-cycle'));
  const levels = $derived(compact ? [] : annotations.filter((a) => a.Kind === 'low-life' || a.Kind === 'cull'));
  const boundaries = $derived(annotations.filter((a) => a.Kind === 'phase' && a.StartSeconds > 0));

  const sidebar = $derived(fight.Dead.SidebarDPS > 0 ? fight.Dead.SidebarDPS : r.Reference.SidebarDPS);
  const flatSeconds = $derived(sidebar > 0 ? fight.PoolDamage / sidebar : 0);

  const averaged = $derived(r.Averaged);
  const showAveragedTicks = $derived(
    fight.Kind === 'sampled' &&
      !!averaged?.Killed &&
      (Math.abs(averaged.DeadSeconds - fight.DeadSeconds) > 1e-9 || Math.abs(averaged.LethalSeconds - fight.LethalSeconds) > 1e-9)
  );
  const tinted = $derived(fight.Killed && fight.DeadSeconds - fight.LethalSeconds > 1e-9);

  const axisTicks = $derived(ticks(view, width));
  // a window traced against the baseline run carries its ghosts at the window's own columns, so they follow zoom;
  // otherwise the baseline's summary draws them over the whole fight
  const winGhost = $derived(!compact && !!win.GhostPoolDamage?.length);
  const winEnd = $derived(win.StartSeconds + win.Columns * win.ColumnSeconds);
  const ghost = $derived(
    winGhost
      ? evenPath(win.GhostPoolDamage, win.StartSeconds, winEnd, x, y)
      : !compact && baseline?.GhostPoolDamage?.length
        ? evenPath(baseline.GhostPoolDamage, 0, baseline.GhostEndSeconds, x, y)
        : ''
  );
  const ghostCommitted = $derived(
    winGhost
      ? evenPath(win.GhostCommittedDamage, win.StartSeconds, winEnd, x, y)
      : !compact && baseline?.GhostCommittedDamage?.length
        ? evenPath(baseline.GhostCommittedDamage, 0, baseline.GhostEndSeconds, x, y)
        : ''
  );
  const ghostEnd = $derived(winGhost ? winEnd : (baseline?.GhostEndSeconds ?? 0));
  const bound = $derived(!compact && boundGhost ? columnPath(boundGhost, boundGhost.PoolMinDamage, boundGhost.PoolMaxDamage, x, y, view) : '');
  const alive = $derived(r.Pack && !compact ? r.Pack : undefined);
  const yAlive = (v: number) => TOP + (1 - v / Math.max(1, alive?.Count ?? 1)) * height;

  const hover = (a: result.AnnotationPlain) => onhover?.({ annotation: a.Kind, startSeconds: a.StartSeconds, endSeconds: a.EndSeconds });
  const clipW = (a: number, b: number) => Math.max(0, x(b) - x(a));
</script>

<svg
  class="plot"
  width={right}
  height={total}
  viewBox="0 0 {right} {total}"
  role="img"
  aria-label="Enemy pool over time"
  data-plot
  data-pool={fight.PoolDamage}>
  <defs>
    <clipPath id="{uid}-clip"><rect x={gutter} y="0" {width} height={total} /></clipPath>
    <pattern id="{uid}-hatch" width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
      <line x1="0" y1="0" x2="0" y2="6" class="hatch-line" />
    </pattern>
  </defs>

  {#each [1, 0.5, 0] as f (f)}
    <line class="grid" x1={gutter} x2={right} y1={y(f * pool)} y2={y(f * pool)} />
    <text class="ylabel" x={gutter - 4} y={y(f * pool) + 3} text-anchor="end">{f * 100}%</text>
  {/each}

  <g clip-path="url(#{uid}-clip)">
    {#each highlight?.spans ?? [] as s, i (i)}
      <rect
        class="lit"
        x={x(s.StartSeconds)}
        y={TOP}
        width={clipW(s.StartSeconds, s.EndSeconds)}
        {height}
        data-highlight
        data-start={s.StartSeconds}
        data-end={s.EndSeconds} />
    {/each}

    {#each windows as a, i (i)}
      <rect
        role="presentation"
        class={a.Kind === 'mod-cycle' ? 'cycle' : 'window'}
        fill={a.Kind === 'mod-cycle' ? undefined : `url(#${uid}-hatch)`}
        x={x(a.StartSeconds)}
        y={TOP}
        width={clipW(a.StartSeconds, a.EndSeconds)}
        height={a.Kind === 'mod-cycle' ? 6 : height}
        data-annotation={a.Kind}
        data-start={a.StartSeconds}
        data-end={a.EndSeconds}
        onpointerenter={() => hover(a)}
        onpointerleave={() => onhover?.(undefined)}><title>{a.Label}{a.Source ? ` (${a.Source})` : ''}</title></rect>
    {/each}

    {#if tinted}
      <rect
        class="tint"
        x={x(fight.LethalSeconds)}
        y={TOP}
        width={clipW(fight.LethalSeconds, fight.DeadSeconds)}
        {height}
        data-span="lethal-dead"
        data-start={fight.LethalSeconds}
        data-end={fight.DeadSeconds}><title>Committed: no further action needed</title></rect>
    {/if}

    {#if band?.P5Damage?.length}
      <g data-band data-columns={band.Columns} data-start={band.StartSeconds} data-end={band.EndSeconds}>
        <path class="band-outer" d={areaPath(band, band.P5Damage, band.P95Damage, x, y, view)} data-band-range="5-95" />
        <path class="band-inner" d={areaPath(band, band.P25Damage, band.P75Damage, x, y, view)} data-band-range="25-75" />
      </g>
    {/if}

    {#if ghost}<path class="ghost" d={ghost} data-ghost="baseline" data-ghost-window={winGhost} data-end={ghostEnd}><title>Previous run</title></path>{/if}
    {#if ghostCommitted}<path class="ghost committed" d={ghostCommitted} data-ghost="baseline-committed" data-ghost-window={winGhost} data-end={ghostEnd}
        ><title>Previous run, committed damage</title></path
      >{/if}
    {#if bound}<path class="ghost" d={bound} data-ghost="bound" data-end={boundGhost!.EndSeconds}><title>The other bound</title></path>{/if}

    {#if flatSeconds > 0 && !compact}
      <line class="flat" x1={x(0)} y1={y(fight.PoolDamage)} x2={x(flatSeconds)} y2={y(0)} data-reference data-t={flatSeconds}
        ><title>Pool / {r.Reference.SidebarLabel || 'sidebar DPS'}: {timeText(flatSeconds)}</title></line>
    {/if}

    {#each levels as a, i (i)}
      <g data-level={a.Kind} data-fraction={a.LevelFraction}>
        <line class="level {a.Kind}" x1={x(a.StartSeconds)} x2={x(a.EndSeconds)} y1={y(a.LevelFraction * pool)} y2={y(a.LevelFraction * pool)} />
        <text class="level-label" x={right - 4} y={y(a.LevelFraction * pool) - 3} text-anchor="end">{a.Label || a.Kind}</text>
      </g>
    {/each}

    {#each boundaries as a, i (i)}
      <g data-phase-boundary data-t={a.StartSeconds}>
        <line class="boundary" x1={x(a.StartSeconds)} x2={x(a.StartSeconds)} y1={TOP} y2={bottom} />
        <text class="phase-label" x={x(a.StartSeconds) + 3} y={TOP + 9}>{a.Label}</text>
      </g>
    {/each}

    {#if committedLine}<path class="committed" d={committedLine} data-series="committed"><title>Pool once committed damage lands</title></path>{/if}
    <path class="pool" d={poolLine} data-series="pool" data-form={points ? 'points' : 'columns'} />

    {#if alive}
      <path
        class="alive"
        d={stepsPath(alive.Alive ?? [], fight.EndSeconds, x, yAlive)}
        data-alive
        data-count={alive.Count}
        data-steps={alive.Alive?.length ?? 0}><title>Enemies alive</title></path>
    {/if}

    {#if brush}
      <rect class="brush" x={x(brush.start)} y={TOP} width={clipW(brush.start, brush.end)} {height} data-brush data-start={brush.start} data-end={brush.end} />
    {/if}
  </g>

  <line class="axis" x1={gutter} x2={right} y1={bottom} y2={bottom} />
  {#each axisTicks as t (t)}
    <g data-tick={t}>
      <line class="axis" x1={x(t)} x2={x(t)} y1={bottom} y2={bottom + 4} />
      <text class="tick" x={x(t)} y={bottom + 14} text-anchor="middle">{timeText(t)}</text>
    </g>
  {/each}

  {#if flatSeconds > 0 && !compact}
    <g data-marker="flat" data-t={flatSeconds}>
      <circle class="flat-dot" cx={x(flatSeconds)} cy={bottom} r="3" /><title>Pool / DPS {timeText(flatSeconds)}</title>
    </g>
  {/if}

  {#if showAveragedTicks && averaged}
    <line
      class="avg-tick"
      x1={x(averaged.DeadSeconds)}
      x2={x(averaged.DeadSeconds)}
      y1={bottom - 6}
      y2={bottom + 6}
      data-marker="avg-ttk"
      data-t={averaged.DeadSeconds}><title>TTK of the averaged fight: {timeText(averaged.DeadSeconds)}</title></line>
    <line
      class="avg-tick"
      x1={x(averaged.LethalSeconds)}
      x2={x(averaged.LethalSeconds)}
      y1={bottom - 6}
      y2={bottom + 6}
      data-marker="avg-ttl"
      data-t={averaged.LethalSeconds}><title>TTL of the averaged fight: {timeText(averaged.LethalSeconds)}</title></line>
  {/if}

  {#if fight.Killed}
    <g data-marker="ttl" data-t={fight.LethalSeconds}>
      <line class="marker ttl" x1={x(fight.LethalSeconds)} x2={x(fight.LethalSeconds)} y1={TOP - 4} y2={bottom} />
      <text class="marker-label ttl" x={x(fight.LethalSeconds)} y={TOP - 6} text-anchor="end"><title>{TTL_TITLE}</title>TTL</text>
    </g>
    <g data-marker="ttk" data-t={fight.DeadSeconds} data-x={x(fight.DeadSeconds)}>
      <line class="marker ttk" x1={x(fight.DeadSeconds)} x2={x(fight.DeadSeconds)} y1={TOP - 4} y2={bottom} />
      <text class="marker-label" x={x(fight.DeadSeconds) + 2} y={TOP - 6}><title>{TTK_TITLE}</title>TTK</text>
    </g>
  {:else}
    <g data-marker="cap" data-t={fight.EndSeconds}>
      <line class="marker cap" x1={x(fight.EndSeconds)} x2={x(fight.EndSeconds)} y1={TOP - 4} y2={bottom} />
      <text class="marker-label" x={x(fight.EndSeconds) - 2} y={TOP - 6} text-anchor="end"
        >not killed in {timeText(fight.EndSeconds)}, {damageText(fight.EndPoolDamage)} left</text>
    </g>
  {/if}

  {#if bins.length || r.Ranged}
    <g clip-path="url(#{uid}-clip)" data-spread>
      {#each bins as b, i (i)}
        <rect
          class="bin"
          x={x(b.StartSeconds)}
          y={stripTop}
          width={clipW(b.StartSeconds, b.EndSeconds)}
          height={STRIP}
          opacity={b.Runs / maxRuns}
          data-bin
          data-start={b.StartSeconds}
          data-end={b.EndSeconds}
          data-runs={b.Runs}><title>{b.Runs} fights died between {timeText(b.StartSeconds)} and {timeText(b.EndSeconds)}</title></rect>
      {/each}
      {#if r.Ranged}
        <rect
          class="ranged"
          fill="url(#{uid}-hatch)"
          x={x(r.Ranged.AllLow.DeadSeconds)}
          y={stripTop}
          width={clipW(r.Ranged.AllLow.DeadSeconds, r.Ranged.AllHigh.DeadSeconds)}
          height={STRIP}
          data-span="ranged"
          data-start={r.Ranged.AllLow.DeadSeconds}
          data-end={r.Ranged.AllHigh.DeadSeconds}
          ><title>TTK with every ranged input low and high: {timeText(r.Ranged.AllLow.DeadSeconds)} to {timeText(r.Ranged.AllHigh.DeadSeconds)}</title></rect>
        <line
          class="marker ranged-mark"
          x1={x(r.Ranged.AllLow.DeadSeconds)}
          x2={x(r.Ranged.AllLow.DeadSeconds)}
          y1={stripTop}
          y2={stripTop + STRIP}
          data-marker="ranged-low"
          data-t={r.Ranged.AllLow.DeadSeconds} />
        <line
          class="marker ranged-mark"
          x1={x(r.Ranged.AllHigh.DeadSeconds)}
          x2={x(r.Ranged.AllHigh.DeadSeconds)}
          y1={stripTop}
          y2={stripTop + STRIP}
          data-marker="ranged-high"
          data-t={r.Ranged.AllHigh.DeadSeconds} />
      {/if}
    </g>
    <text class="ylabel" x={gutter - 4} y={stripTop + 9} text-anchor="end">{bins.length ? 'Spread' : 'Range'}</text>
  {/if}

  {#if cursor !== undefined}
    <line class="cursor" x1={x(cursor)} x2={x(cursor)} y1={TOP} y2={bottom} data-cursor data-t={cursor} />
  {/if}
</svg>

<style>
  .plot {
    display: block;
    overflow: visible;
    font-family: var(--font-mono);
    font-size: var(--text-10);
    user-select: none;
  }
  .grid {
    stroke: var(--color-line-faint);
  }
  .ylabel,
  .tick,
  .phase-label,
  .level-label {
    fill: var(--color-text-3);
  }
  .axis {
    stroke: var(--color-line-strong);
  }
  .hatch-line {
    stroke: var(--color-line-bright);
    stroke-width: 1.5;
  }
  .window {
    stroke: var(--color-line-strong);
  }
  .cycle {
    fill: var(--color-proposal);
    opacity: 0.35;
  }
  .lit {
    fill: var(--color-accent);
    opacity: 0.14;
  }
  .tint {
    fill: var(--color-accent);
    opacity: 0.1;
  }
  .band-outer {
    fill: var(--color-better);
    opacity: 0.12;
  }
  .band-inner {
    fill: var(--color-better);
    opacity: 0.2;
  }
  .ghost.committed {
    stroke-dasharray: 2 3;
  }
  .ghost {
    fill: none;
    stroke: var(--color-text-4);
    stroke-width: 1;
    opacity: 0.6;
  }
  .flat {
    stroke: var(--color-text-3);
    stroke-dasharray: 1 3;
  }
  .flat-dot {
    fill: var(--color-text-3);
  }
  .level {
    stroke: var(--color-text-3);
    stroke-dasharray: 4 3;
  }
  .level.cull {
    stroke: var(--color-worse);
  }
  .boundary {
    stroke: var(--color-line-bright);
    stroke-dasharray: 2 2;
  }
  .pool {
    fill: none;
    stroke: var(--color-text);
    stroke-width: 1.5;
  }
  .committed {
    fill: none;
    stroke: var(--color-accent);
    stroke-dasharray: 4 3;
  }
  .alive {
    fill: none;
    stroke: var(--color-life);
    stroke-width: 1.25;
  }
  .marker {
    stroke: var(--color-text);
  }
  .marker.ttl {
    stroke: var(--color-accent);
    stroke-dasharray: 3 2;
  }
  .marker.cap {
    stroke: var(--color-worse);
  }
  .marker-label {
    fill: var(--color-text);
  }
  .marker-label.ttl {
    fill: var(--color-accent);
  }
  .avg-tick {
    stroke: var(--color-text-2);
  }
  .bin {
    fill: var(--color-better);
  }
  .ranged {
    stroke: var(--color-line-bright);
  }
  .ranged-mark {
    stroke: var(--color-text-2);
  }
  .brush {
    fill: var(--color-text);
    opacity: 0.08;
    stroke: var(--color-text-3);
  }
  .cursor {
    stroke: var(--color-accent-hi);
  }
</style>
