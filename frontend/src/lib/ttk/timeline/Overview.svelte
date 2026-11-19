<script lang="ts">
  import type { result } from '$lib/types';
  import { clampWindow, span, timeToX, xToTime, type TimeWindow } from './scale';
  import { columnPath } from './series';

  type Props = {
    fight: result.FightPlain;
    bounds: TimeWindow;
    view: TimeWindow;
    width: number;
    gutter: number;
    onview: (w: TimeWindow) => void;
  };
  let { fight, bounds, view, width, gutter, onview }: Props = $props();

  const H = 28;
  const pool = $derived(fight.PoolDamage > 0 ? fight.PoolDamage : 1);
  const x = (t: number) => timeToX(t, bounds, width);
  const y = (v: number) => 2 + (1 - v / pool) * (H - 4);
  const line = $derived(columnPath(fight.Overview, fight.Overview.PoolMinDamage, fight.Overview.PoolMaxDamage, x, y, bounds));

  let drag = $state<{ id: number; x0: number; from: TimeWindow; move: boolean } | undefined>();
  let select = $state<TimeWindow | undefined>();

  const localX = (e: PointerEvent) => e.clientX - ((e.currentTarget as Element).getBoundingClientRect?.().left ?? 0);

  const down = (e: PointerEvent) => {
    const px = localX(e);
    const t = xToTime(px, bounds, width);
    const inside = t >= view.start && t <= view.end && span(view) < span(bounds);
    (e.currentTarget as Element).setPointerCapture?.(e.pointerId);
    drag = { id: e.pointerId, x0: px, from: view, move: inside };
  };
  const move = (e: PointerEvent) => {
    if (!drag || e.pointerId !== drag.id) return;
    const px = localX(e);
    if (drag.move) {
      const dt = ((px - drag.x0) / width) * span(bounds);
      onview(clampWindow({ start: drag.from.start + dt, end: drag.from.end + dt }, bounds));
    } else if (Math.abs(px - drag.x0) > 4) {
      const a = xToTime(Math.min(px, drag.x0), bounds, width);
      const b = xToTime(Math.max(px, drag.x0), bounds, width);
      select = { start: a, end: b };
    }
  };
  const up = (e: PointerEvent) => {
    if (!drag || e.pointerId !== drag.id) return;
    if (!drag.move) {
      if (select) onview(clampWindow(select, bounds));
      else {
        const t = xToTime(drag.x0, bounds, width);
        const half = span(view) / 2;
        onview(clampWindow({ start: t - half, end: t + half }, bounds));
      }
    }
    drag = undefined;
    select = undefined;
  };
</script>

<div class="overview" style:padding-left="{gutter}px" data-overview data-start={bounds.start} data-end={bounds.end}>
  <svg
    {width}
    height={H}
    viewBox="0 0 {width} {H}"
    role="slider"
    tabindex="-1"
    aria-label="Overview of the whole fight; drag the window to move it"
    aria-valuemin={bounds.start}
    aria-valuemax={bounds.end}
    aria-valuenow={view.start}
    onpointerdown={down}
    onpointermove={move}
    onpointerup={up}
    onpointercancel={() => ((drag = undefined), (select = undefined))}>
    <rect class="ground" x="0" y="0" {width} height={H} />
    <path class="line" d={line} />
    {#if fight.Killed}
      <line class="mark ttl" x1={x(fight.LethalSeconds)} x2={x(fight.LethalSeconds)} y1="0" y2={H} />
      <line class="mark" x1={x(fight.DeadSeconds)} x2={x(fight.DeadSeconds)} y1="0" y2={H} />
    {/if}
    {#if select}<rect class="select" x={x(select.start)} y="0" width={x(select.end) - x(select.start)} height={H} />{/if}
    <rect
      class="window"
      x={x(view.start)}
      y="0.5"
      width={Math.max(2, x(view.end) - x(view.start))}
      height={H - 1}
      data-window-start={view.start}
      data-window-end={view.end} />
  </svg>
</div>

<style>
  .overview svg {
    display: block;
    touch-action: none;
    cursor: grab;
  }
  .ground {
    fill: var(--color-well);
  }
  .line {
    fill: none;
    stroke: var(--color-text-3);
  }
  .mark {
    stroke: var(--color-text-2);
  }
  .mark.ttl {
    stroke: var(--color-accent);
  }
  .select {
    fill: var(--color-text);
    opacity: 0.1;
  }
  .window {
    fill: var(--color-accent);
    fill-opacity: 0.1;
    stroke: var(--color-accent);
  }
</style>
