<script lang="ts">
  import type { result } from '$lib/types';
  import { clampWindow, span, timeToX, xToTime, type TimeWindow } from './scale';
  import { columnPath } from './series';

  // the zoom strip: the whole fight in miniature with the visible window on it. A drag zooms the plot and every track
  // to the dragged span (or moves the window, from inside it while zoomed); a double click shows the whole fight
  type Props = {
    fight: result.FightPlain;
    bounds: TimeWindow;
    view: TimeWindow;
    width: number;
    onview: (w: TimeWindow) => void;
  };
  let { fight, bounds, view, width, onview }: Props = $props();

  const uid = $props.id();
  const H = 26;
  const pool = $derived(fight.PoolDamage > 0 ? fight.PoolDamage : 1);
  const x = (t: number) => timeToX(t, bounds, width);
  const y = (v: number) => 2 + (1 - v / pool) * (H - 4);
  const line = $derived(columnPath(fight.Overview, fight.Overview.PoolMinDamage, fight.Overview.PoolMaxDamage, x, y, bounds));
  const blocked = $derived((fight.Annotations ?? []).filter((a) => a.Kind === 'immune' || a.Kind === 'guarded'));
  const pct = (t: number) => `${Math.min(100, Math.max(0, (x(t) / Math.max(1, width)) * 100))}%`;

  let drag = $state<{ id: number; x0: number; from: TimeWindow; move: boolean } | undefined>();
  let select = $state<TimeWindow | undefined>();

  const localX = (e: PointerEvent) => e.clientX - ((e.currentTarget as Element).getBoundingClientRect?.().left ?? 0);

  const down = (e: PointerEvent) => {
    const px = localX(e);
    const t = xToTime(px, bounds, width);
    const inside = t >= view.start && t <= view.end && span(view) < span(bounds);
    (e.currentTarget as Element).setPointerCapture?.(e.pointerId);
    drag = { id: e.pointerId, x0: px, from: view, move: inside };
    e.preventDefault();
  };
  const move = (e: PointerEvent) => {
    if (!drag || e.pointerId !== drag.id) return;
    const px = localX(e);
    if (drag.move) {
      const dt = ((px - drag.x0) / width) * span(bounds);
      onview(clampWindow({ start: drag.from.start + dt, end: drag.from.end + dt }, bounds));
    } else if (Math.abs(px - drag.x0) > 4) {
      const a = xToTime(Math.max(0, Math.min(px, drag.x0)), bounds, width);
      const b = xToTime(Math.min(width, Math.max(px, drag.x0)), bounds, width);
      select = { start: a, end: b };
      onview(clampWindow(select, bounds));
    }
  };
  const up = (e: PointerEvent) => {
    if (!drag || e.pointerId !== drag.id) return;
    drag = undefined;
    select = undefined;
  };
</script>

<div
  class="minimap"
  role="slider"
  tabindex="-1"
  aria-label="The whole fight: drag to zoom the plot and the tracks, double click to see all of it"
  aria-valuemin={bounds.start}
  aria-valuemax={bounds.end}
  aria-valuenow={view.start}
  onpointerdown={down}
  onpointermove={move}
  onpointerup={up}
  onpointercancel={() => ((drag = undefined), (select = undefined))}
  ondblclick={() => onview(bounds)}
  data-overview
  data-start={bounds.start}
  data-end={bounds.end}>
  <svg {width} height={H} viewBox="0 0 {width} {H}" aria-hidden="true">
    <defs>
      <pattern id="{uid}-hatch" width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
        <line x1="0" y1="0" x2="0" y2="6" class="hatch-line" />
      </pattern>
    </defs>
    {#each blocked as a, i (i)}
      <rect
        x={x(a.StartSeconds)}
        y="0"
        width={Math.max(0, x(a.EndSeconds) - x(a.StartSeconds))}
        height={H}
        fill="url(#{uid}-hatch)"
        data-overview-blocked={a.Kind} />
    {/each}
    <path class="line" d={line} />
  </svg>
  {#if fight.Killed}
    <i class="flag ttl" style:left={pct(fight.LethalSeconds)} data-flag="ttl" data-t={fight.LethalSeconds}></i>
    <i class="flag ttk" style:left={pct(fight.DeadSeconds)} data-flag="ttk" data-t={fight.DeadSeconds}></i>
  {:else}
    <i class="flag cap" style:left={pct(fight.EndSeconds)} data-flag="cap" data-t={fight.EndSeconds}></i>
  {/if}
  <i class="win" style:left={pct(view.start)} style:width="calc({pct(view.end)} - {pct(view.start)})" data-window-start={view.start} data-window-end={view.end}
  ></i>
</div>

<style>
  .minimap {
    position: relative;
    height: 28px;
    overflow: hidden;
    /* drawn inside, so a time is the same x here as on the plot and every track */
    box-shadow: inset 0 0 0 1px var(--color-line);
    border-radius: 3px;
    background: var(--color-well);
    cursor: ew-resize;
    touch-action: none;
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
  .line {
    fill: none;
    stroke: var(--color-text-soft);
  }
  .flag {
    position: absolute;
    top: 0;
    bottom: 0;
    width: 0;
    border-left: 1px solid;
  }
  .flag.ttk {
    border-color: var(--color-ttk);
  }
  .flag.ttl {
    border-color: var(--color-ttl);
    border-left-style: dashed;
  }
  .flag.cap {
    border-color: var(--color-worse);
  }
  .win {
    position: absolute;
    top: 0;
    bottom: 0;
    min-width: 2px;
    border: 1px solid var(--color-ttk);
    border-radius: 2px;
    background: color-mix(in srgb, var(--color-ttk) 14%, transparent);
    pointer-events: none;
  }
</style>
