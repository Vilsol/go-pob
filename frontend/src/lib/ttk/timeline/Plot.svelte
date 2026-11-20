<script lang="ts">
  import type { result } from '$lib/types';
  import { TTK_TITLE, TTL_TITLE } from '../run/headline';
  import { poolText, type At } from './at';
  import { damageText, hitsText, percentText, timeText } from './format';
  import { timeToX, type TimeWindow } from './scale';
  import { areaPath, columnPath, evenPath, pointsPath, stepsPath } from './series';
  import type { Highlight, HoverSpan } from './types';

  // the enemy pool over the visible window, drawn at the plot box's own width; labels and the cursor's tooltip are
  // HTML over the drawing
  type Props = {
    result: result.ResultPlain;
    fight: result.FightPlain;
    win: result.WindowPlain;
    view: TimeWindow;
    width: number;
    height: number;
    baseline?: result.SummaryPlain;
    boundGhost?: result.WindowPlain;
    highlight?: Highlight;
    cursor?: number;
    // the state at the cursor, for the tooltip; none on a phone
    tip?: At;
    brush?: TimeWindow;
    // the phone form: the plot alone with its two markers
    compact?: boolean;
    onhover?: (s: HoverSpan | undefined) => void;
  };
  let { result: r, fight, win, view, width, height, baseline, boundGhost, highlight, cursor, tip, brush, compact = false, onhover }: Props = $props();

  const uid = $props.id();
  const TOP = 18;
  const bins = $derived(compact ? [] : (r.Sampled?.Bins ?? []));
  const STRIP = 8;
  const strip = $derived(bins.length > 0 || !!r.Ranged);
  const bottom = $derived(height - (strip ? STRIP + 4 : 2));
  const inner = $derived(bottom - TOP);

  const pool = $derived(fight.PoolDamage > 0 ? fight.PoolDamage : 1);
  const x = (t: number) => timeToX(t, view, width);
  const y = (v: number) => TOP + (1 - v / pool) * inner;
  const maxRuns = $derived(Math.max(1, ...bins.map((b) => b.Runs)));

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
  const levels = $derived(annotations.filter((a) => a.Kind === 'low-life' || a.Kind === 'cull'));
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
  const yAlive = (v: number) => TOP + (1 - v / Math.max(1, alive?.Count ?? 1)) * inner;

  const hover = (a: result.AnnotationPlain) => onhover?.({ annotation: a.Kind, startSeconds: a.StartSeconds, endSeconds: a.EndSeconds });
  const clipW = (a: number, b: number) => Math.max(0, x(b) - x(a));
  const inView = (t: number) => t >= view.start - 1e-9 && t <= view.end + 1e-9;
  // a marker label sits left of its line, or right of it at the plot's left edge
  const labelSide = (t: number) => (x(t) < 72 ? 'right' : 'left');
  const tipFlip = $derived(cursor !== undefined && x(cursor) > width * 0.72);
</script>

<div class="plot-draw" style:height="{height}px" data-plot data-pool={fight.PoolDamage} data-width={width}>
  <svg {width} {height} viewBox="0 0 {width} {height}" role="img" aria-label="Enemy pool over time">
    <defs>
      <clipPath id="{uid}-clip"><rect x="0" y="0" {width} {height} /></clipPath>
      <pattern id="{uid}-hatch" width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
        <line x1="0" y1="0" x2="0" y2="6" class="hatch-line" />
      </pattern>
    </defs>

    <g clip-path="url(#{uid}-clip)">
      {#each highlight?.spans ?? [] as s, i (i)}
        <rect
          class="lit"
          x={x(s.StartSeconds)}
          y="0"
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
          y={a.Kind === 'mod-cycle' ? bottom - 6 : TOP}
          width={clipW(a.StartSeconds, a.EndSeconds)}
          height={a.Kind === 'mod-cycle' ? 6 : inner}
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
          height={inner}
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

      {#each levels as a, i (i)}
        <line
          class="level {a.Kind}"
          x1={x(a.StartSeconds)}
          x2={x(a.EndSeconds)}
          y1={y(a.LevelFraction * pool)}
          y2={y(a.LevelFraction * pool)}
          data-level={a.Kind}
          data-fraction={a.LevelFraction} />
      {/each}

      {#if ghost}<path class="ghost" d={ghost} data-ghost="baseline" data-ghost-window={winGhost} data-end={ghostEnd}><title>Previous run</title></path>{/if}
      {#if ghostCommitted}<path class="ghost committed" d={ghostCommitted} data-ghost="baseline-committed" data-ghost-window={winGhost} data-end={ghostEnd}
          ><title>Previous run, committed damage</title></path
        >{/if}
      {#if bound}<path class="ghost bound" d={bound} data-ghost="bound" data-end={boundGhost!.EndSeconds}><title>The other bound</title></path>{/if}

      {#if flatSeconds > 0 && !compact}
        <line class="flat" x1={x(0)} y1={y(fight.PoolDamage)} x2={x(flatSeconds)} y2={y(0)} data-reference data-t={flatSeconds}
          ><title>Pool / {r.Reference.SidebarLabel || 'sidebar DPS'}: {timeText(flatSeconds)}</title></line>
      {/if}

      {#each boundaries as a, i (i)}
        <line class="boundary" x1={x(a.StartSeconds)} x2={x(a.StartSeconds)} y1={TOP} y2={bottom} data-phase-boundary data-t={a.StartSeconds} />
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
        <rect class="brush" x={x(brush.start)} y="0" width={clipW(brush.start, brush.end)} {height} data-brush data-start={brush.start} data-end={brush.end} />
      {/if}

      {#if strip}
        <g data-spread>
          {#each bins as b, i (i)}
            <rect
              class="bin"
              x={x(b.StartSeconds)}
              y={height - STRIP - 1}
              width={clipW(b.StartSeconds, b.EndSeconds)}
              height={STRIP}
              opacity={0.2 + (0.8 * b.Runs) / maxRuns}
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
              y={height - STRIP - 1}
              width={clipW(r.Ranged.AllLow.DeadSeconds, r.Ranged.AllHigh.DeadSeconds)}
              height={STRIP}
              data-span="ranged"
              data-start={r.Ranged.AllLow.DeadSeconds}
              data-end={r.Ranged.AllHigh.DeadSeconds}
              ><title>TTK with every ranged input low and high: {timeText(r.Ranged.AllLow.DeadSeconds)} to {timeText(r.Ranged.AllHigh.DeadSeconds)}</title
              ></rect>
            <line
              class="ranged-mark"
              x1={x(r.Ranged.AllLow.DeadSeconds)}
              x2={x(r.Ranged.AllLow.DeadSeconds)}
              y1={height - STRIP - 1}
              y2={height - 1}
              data-marker="ranged-low"
              data-t={r.Ranged.AllLow.DeadSeconds} />
            <line
              class="ranged-mark"
              x1={x(r.Ranged.AllHigh.DeadSeconds)}
              x2={x(r.Ranged.AllHigh.DeadSeconds)}
              y1={height - STRIP - 1}
              y2={height - 1}
              data-marker="ranged-high"
              data-t={r.Ranged.AllHigh.DeadSeconds} />
          {/if}
        </g>
      {/if}

      {#if flatSeconds > 0 && !compact}
        <g data-marker="flat" data-t={flatSeconds}
          ><circle class="flat-dot" cx={x(flatSeconds)} cy={bottom} r="3" /><title>Pool / DPS {timeText(flatSeconds)}</title></g>
      {/if}

      {#if showAveragedTicks && averaged}
        <line
          class="avg-tick"
          x1={x(averaged.DeadSeconds)}
          x2={x(averaged.DeadSeconds)}
          y1={bottom - 6}
          y2={bottom}
          data-marker="avg-ttk"
          data-t={averaged.DeadSeconds}><title>TTK of the averaged fight: {timeText(averaged.DeadSeconds)}</title></line>
        <line
          class="avg-tick"
          x1={x(averaged.LethalSeconds)}
          x2={x(averaged.LethalSeconds)}
          y1={bottom - 6}
          y2={bottom}
          data-marker="avg-ttl"
          data-t={averaged.LethalSeconds}><title>TTL of the averaged fight: {timeText(averaged.LethalSeconds)}</title></line>
      {/if}

      {#if fight.Killed}
        <g data-marker="ttl" data-t={fight.LethalSeconds} data-x={x(fight.LethalSeconds)}>
          <line class="marker ttl" x1={x(fight.LethalSeconds)} x2={x(fight.LethalSeconds)} y1="0" y2={height} /><title>{TTL_TITLE}</title>
        </g>
        <g data-marker="ttk" data-t={fight.DeadSeconds} data-x={x(fight.DeadSeconds)}>
          <line class="marker ttk" x1={x(fight.DeadSeconds)} x2={x(fight.DeadSeconds)} y1="0" y2={height} /><title>{TTK_TITLE}</title>
        </g>
      {:else}
        <g data-marker="cap" data-t={fight.EndSeconds} data-x={x(fight.EndSeconds)}>
          <line class="marker cap" x1={x(fight.EndSeconds)} x2={x(fight.EndSeconds)} y1="0" y2={height} />
        </g>
      {/if}

      {#if cursor !== undefined}
        <line class="cursor" x1={x(cursor)} x2={x(cursor)} y1="0" y2={height} data-cursor data-t={cursor} />
      {/if}
    </g>
  </svg>

  <span class="ylab top" style:top="{y(pool)}px" data-level-label="full">100%</span>
  {#each levels as a, i (i)}
    <span class="ylab" style:top="{y(a.LevelFraction * pool)}px" data-level-label={a.Kind}>{percentText(a.LevelFraction)} {a.Label || a.Kind}</span>
  {:else}
    <span class="ylab" style:top="{y(pool / 2)}px">50%</span>
  {/each}
  {#if ghost && !compact}<span class="ylab note" style:top="{TOP + 12}px" data-ghost-note>grey = last run</span>{/if}

  {#if fight.Killed && timeText(fight.LethalSeconds) === timeText(fight.DeadSeconds)}
    <!-- lethal at death: one flag reads both -->
    {#if inView(fight.DeadSeconds)}<b
        class="mark-label ttk {labelSide(fight.DeadSeconds)}"
        style:left="{x(fight.DeadSeconds)}px"
        data-marker-label="ttk"
        data-both>TTL = TTK {timeText(fight.DeadSeconds).replace(/ s$/, '')}</b
      >{/if}
  {:else if fight.Killed}
    {#if inView(fight.LethalSeconds)}<b class="mark-label ttl {labelSide(fight.LethalSeconds)}" style:left="{x(fight.LethalSeconds)}px" data-marker-label="ttl"
        >TTL {timeText(fight.LethalSeconds).replace(/ s$/, '')}</b
      >{/if}
    {#if inView(fight.DeadSeconds)}<b
        class="mark-label ttk {labelSide(fight.DeadSeconds)}"
        style:left="{x(fight.DeadSeconds)}px"
        style:top="{TOP + 0}px"
        data-marker-label="ttk">TTK {timeText(fight.DeadSeconds).replace(/ s$/, '')}</b
      >{/if}
  {:else if inView(fight.EndSeconds)}
    <b class="mark-label cap left" style:left="{x(fight.EndSeconds)}px" data-marker-label="cap"
      >not killed in {timeText(fight.EndSeconds)}, {damageText(fight.EndPoolDamage)} left</b>
  {/if}

  {#if cursor !== undefined && tip && !compact}
    {@const p = tip.pool}
    <div
      class="tip"
      class:flip={tipFlip}
      style:left={tipFlip ? undefined : `${x(cursor) + 8}px`}
      style:right={tipFlip ? `${width - x(cursor) + 8}px` : undefined}
      data-tip
      data-t={tip.t}>
      <span class="t"
        ><span class="num">{timeText(tip.t)}</span>{#if tip.hit}<span class="unit">&nbsp;· hit {hitsText(tip.hit.n)} of {hitsText(tip.hit.of)}</span
          >{/if}</span>
      {#if p}
        {@const pt = poolText(p.pool, pool)}
        <span class="k">Pool</span><span class="num" data-tip-pool={p.pool}>{pt.value}&nbsp;<span class="unit">{pt.unit}</span></span>
        <span class="k">Pending</span><span class="num ttl" data-tip-pending={p.pending}>{percentText(p.pending / pool)}</span>
      {/if}
      {#if tip.pace !== undefined}<span class="k">Pace</span><span class="num {tip.pace >= 1 ? 'better' : 'worse'}" data-tip-pace={tip.pace}
          >{percentText(tip.pace)}</span
        >{/if}
    </div>
  {/if}
</div>

<style>
  .plot-draw {
    position: relative;
    overflow: hidden;
    font-family: var(--font-mono);
    font-size: var(--text-11);
    user-select: none;
  }
  svg {
    position: absolute;
    inset: 0;
    display: block;
  }
  .hatch-line {
    stroke: var(--color-line-strong);
    stroke-width: 3;
  }
  .window {
    stroke: none;
  }
  .cycle {
    fill: var(--color-proposal);
    opacity: 0.35;
  }
  .lit {
    fill: color-mix(in srgb, var(--color-worse) 10%, transparent);
    stroke: color-mix(in srgb, var(--color-worse) 55%, transparent);
  }
  .tint {
    fill: var(--color-ttk);
    opacity: 0.08;
  }
  .band-outer {
    fill: var(--color-better);
    opacity: 0.1;
  }
  .band-inner {
    fill: var(--color-better);
    opacity: 0.16;
  }
  .ghost {
    fill: none;
    stroke: var(--color-text-3);
    stroke-width: 1;
    opacity: 0.55;
  }
  .ghost.committed {
    stroke-dasharray: 2 3;
  }
  .flat {
    stroke: var(--color-text-3);
    stroke-opacity: 0.6;
    stroke-dasharray: 2 4;
  }
  .flat-dot {
    fill: var(--color-text-3);
  }
  .level {
    stroke: var(--color-life);
    stroke-opacity: 0.6;
    stroke-dasharray: 4 5;
  }
  .level.cull {
    stroke-opacity: 0.8;
    stroke-dasharray: 1 4;
  }
  .boundary {
    stroke: var(--color-line-strong);
    stroke-dasharray: 2 2;
  }
  .pool {
    fill: none;
    stroke: var(--color-text);
    stroke-width: 2;
  }
  .committed {
    fill: none;
    stroke: var(--color-ttl);
    stroke-width: 1.5;
    stroke-dasharray: 5 4;
  }
  .alive {
    fill: none;
    stroke: var(--color-life);
    stroke-width: 1.25;
  }
  .brush {
    fill: color-mix(in srgb, var(--color-proposal) 14%, transparent);
    stroke: var(--color-proposal);
  }
  .bin {
    fill: var(--color-better);
  }
  .ranged-mark {
    stroke: var(--color-text-soft);
  }
  .avg-tick {
    stroke: var(--color-text-soft);
  }
  .marker.ttk {
    stroke: var(--color-ttk);
  }
  .marker.ttl {
    stroke: var(--color-ttl);
    stroke-dasharray: 4 3;
  }
  .marker.cap {
    stroke: var(--color-worse);
  }
  .cursor {
    stroke: var(--color-text-soft);
  }
  .ylab {
    position: absolute;
    left: 0.375rem;
    transform: translateY(-50%);
    color: var(--color-text-3);
    white-space: nowrap;
    pointer-events: none;
  }
  /* under the pool line it names, not on it */
  .ylab.top {
    transform: translateY(2px);
  }
  .ylab.note {
    left: auto;
    right: 4rem;
  }
  .mark-label {
    position: absolute;
    top: 2px;
    font-weight: 600;
    white-space: nowrap;
    pointer-events: none;
  }
  .mark-label.left {
    transform: translateX(calc(-100% - 4px));
  }
  .mark-label.right {
    transform: translateX(4px);
  }
  .mark-label.ttk {
    color: var(--color-ttk);
  }
  .mark-label.ttl {
    color: var(--color-ttl);
  }
  .mark-label.cap {
    color: var(--color-worse);
  }
  .tip {
    position: absolute;
    top: 34%;
    display: grid;
    grid-template-columns: auto auto;
    column-gap: 0.75rem;
    row-gap: 2px;
    padding: 0.375rem 0.5rem;
    border: 1px solid var(--color-line-strong);
    border-radius: var(--radius-soft);
    background: var(--color-hl);
    font-family: var(--font-sans);
    font-size: var(--text-12);
    white-space: nowrap;
    pointer-events: none;
  }
  .tip .t {
    grid-column: 1 / -1;
  }
  .tip .k,
  .unit {
    color: var(--color-text-3);
    font-weight: 400;
  }
  .num {
    font-family: var(--font-mono);
    font-weight: 600;
  }
  .better {
    color: var(--color-better);
  }
  .worse {
    color: var(--color-worse);
  }
  .ttl {
    color: var(--color-ttl);
  }
</style>
