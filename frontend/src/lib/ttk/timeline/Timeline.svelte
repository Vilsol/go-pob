<script lang="ts">
  import { untrack } from 'svelte';
  import Button from '$lib/design/Button.svelte';
  import Menu from '$lib/design/Menu.svelte';
  import Segmented from '$lib/design/Segmented.svelte';
  import { TTK_TITLE, TTL_TITLE } from '../run/headline';
  import FightPicker from './FightPicker.svelte';
  import HitLadder from './HitLadder.svelte';
  import HitTable from './HitTable.svelte';
  import Overview from './Overview.svelte';
  import Plot from './Plot.svelte';
  import Readout from './Readout.svelte';
  import Tracks from './Tracks.svelte';
  import { resolutionText, timeText } from './format';
  import { createTimeScale, fightBounds, presets, secondsPerPixel, span, timeToX, windowText, xToTime, zoomAbout, type TimeWindow } from './scale';
  import { columnPath, eventTimes, nextEvent } from './series';
  import { FOLD_KEY, GROUPS_KEY, readStored, writeStored } from './storage';
  import { trackGroups } from './tracks';
  import { usesLadder, widthForm, type TimelineProps } from './types';
  import { portal } from '../ui/tip';

  let {
    result: r,
    fight: shown,
    trace,
    baseline,
    boundGhost,
    scale,
    highlight,
    cursor = $bindable(),
    dimmed = false,
    viewport,
    onwindow,
    onfight,
    onbrush,
    onhover,
    onstate,
    readoutTarget
  }: TimelineProps = $props();

  const uid = $props.id();
  let innerWidth = $state(1920);
  let innerHeight = $state(1080);
  const vp = $derived(viewport ?? { width: innerWidth, height: innerHeight });
  const form = $derived(widthForm(vp.width));
  const phone = $derived(form === 'phone');

  const fight = $derived(shown ?? r.Median ?? r.Averaged);
  const ladder = $derived(usesLadder(r));
  const own = createTimeScale();
  const ts = $derived(scale ?? own);
  const bounds = $derived(fight ? fightBounds(r, fight, baseline) : { start: 0, end: 1 });

  let view = $state<TimeWindow>({ start: 0, end: 1 });
  $effect(() => {
    ts.setBounds(bounds);
  });
  $effect(() => ts.subscribe((w) => (view = w)));

  // the plot's width in pixels: what the worker reduces every series to
  let mainWidth = $state(0);
  const labelWidth = $derived(form === 'narrow' ? 96 : phone ? 40 : 150);
  const fallback = $derived(Math.min(vp.width, 1920) - (form === 'wide' ? 520 : 80));
  const plotWidth = $derived(Math.max(120, Math.round((mainWidth || fallback) - labelWidth)));
  const plotHeight = $derived(phone ? 140 : 200);
  $effect(() => ts.setLayout({ gutter: labelWidth, width: plotWidth }));

  // a cursor set from outside, such as a board cell opening the timeline at TTL, is brought into view
  $effect(() => {
    const t = cursor;
    if (t !== undefined) untrack(() => ts.reveal(t));
  });

  // the trace answers the window asked for; until it covers the view, the overview is drawn and clipped
  const win = $derived.by(() => {
    if (!fight) return undefined;
    const eps = 1e-9;
    if (trace && trace.StartSeconds <= view.start + eps && trace.EndSeconds >= Math.min(view.end, fight.EndSeconds) - eps) return trace;
    return fight.Overview;
  });
  const tracks = $derived(fight && win ? trackGroups(r, fight, win, ladder) : { groups: [], constant: [] });
  const rows = $derived(tracks.groups.flatMap((g) => g.rows));

  // fold state is a per-viewer convenience: browser storage, every read and write guarded
  let folded = $state(readStored<boolean>(FOLD_KEY) ?? false);
  const storedGroups = readStored<string[]>(GROUPS_KEY);
  let collapsed = $state<string[]>(storedGroups ?? []);
  let groupsTouched = storedGroups !== undefined;
  $effect(() => {
    const short = vp.height < 800;
    const ids = tracks.groups.map((g) => g.id).filter((id) => id !== 'pace');
    untrack(() => {
      if (!groupsTouched) collapsed = short ? ids : [];
    });
  });
  const toggleGroup = (id: string) => {
    groupsTouched = true;
    collapsed = collapsed.includes(id) ? collapsed.filter((g) => g !== id) : [...collapsed, id];
    writeStored(GROUPS_KEY, collapsed);
  };
  const toggleFold = () => {
    folded = !folded;
    writeStored(FOLD_KEY, folded);
  };

  // a zoom asks for the window again at the plot's width; it never recomputes anything here
  let asked = '';
  let first = true;
  $effect(() => {
    const q = { StartSeconds: view.start, EndSeconds: view.end, Columns: plotWidth };
    const key = `${q.StartSeconds}:${q.EndSeconds}:${q.Columns}`;
    if (untrack(() => first)) {
      first = false;
      asked = key;
      return;
    }
    if (key === asked) return;
    const timer = setTimeout(() => {
      asked = key;
      onwindow?.(q);
    }, 120);
    return () => clearTimeout(timer);
  });

  const presetList = $derived(fight && !ladder ? presets(fight, bounds) : []);
  const presetNow = $derived(presetList.find((p) => Math.abs(p.window.start - view.start) < 1e-9 && Math.abs(p.window.end - view.end) < 1e-9)?.id ?? '');
  const zoomed = $derived(span(view) < span(bounds) - 1e-9);

  let brush = $state<TimeWindow | undefined>();
  const setBrush = (w: TimeWindow | undefined) => {
    brush = w;
    onbrush?.(w);
  };

  const timeAt = (px: number) => xToTime(px - labelWidth, view, plotWidth);
  const clampTime = (t: number) => Math.min(bounds.end, Math.max(bounds.start, t));
  const localX = (e: PointerEvent | WheelEvent | MouseEvent) => e.clientX - ((e.currentTarget as Element)?.getBoundingClientRect?.().left ?? 0);

  let plotEl = $state<HTMLElement>();
  $effect(() => {
    const el = plotEl;
    if (!el) return;
    const wheel = (e: WheelEvent) => {
      e.preventDefault();
      const px = e.clientX - el.getBoundingClientRect().left;
      if (Math.abs(e.deltaX) > Math.abs(e.deltaY)) ts.pan(e.deltaX * secondsPerPixel(view, plotWidth));
      else if (e.deltaY) ts.zoomAbout(timeAt(px), e.deltaY > 0 ? 1.25 : 0.8);
    };
    el.addEventListener('wheel', wheel, { passive: false });
    return () => el.removeEventListener('wheel', wheel);
  });

  // pointer: a click puts the cursor, a drag brushes a window (scrubs on a phone), two pointers pinch the scale
  const pointers = new Map<number, number>();
  let press: { x: number; brushing: boolean } | undefined;
  let pinch: { d: number; t: number; from: TimeWindow } | undefined;
  const down = (e: PointerEvent) => {
    const px = localX(e);
    (e.currentTarget as Element).setPointerCapture?.(e.pointerId);
    pointers.set(e.pointerId, px);
    if (pointers.size === 2) {
      const [a, b] = [...pointers.values()];
      pinch = { d: Math.max(1, Math.abs(a - b)), t: timeAt((a + b) / 2), from: view };
      press = undefined;
    } else press = { x: px, brushing: false };
  };
  const move = (e: PointerEvent) => {
    if (!pointers.has(e.pointerId)) return;
    const px = localX(e);
    pointers.set(e.pointerId, px);
    if (pinch && pointers.size >= 2) {
      const [a, b] = [...pointers.values()];
      ts.set(zoomAbout(pinch.from, pinch.t, pinch.d / Math.max(1, Math.abs(a - b)), bounds));
    } else if (press && phone) {
      // on a phone a drag scrubs the cursor and the readout follows in its sheet
      press.x = px;
      cursor = clampTime(timeAt(px));
    } else if (press && (press.brushing || Math.abs(px - press.x) > 4)) {
      press.brushing = true;
      const a = Math.max(view.start, timeAt(Math.min(px, press.x)));
      const b = Math.min(view.end, timeAt(Math.max(px, press.x)));
      brush = { start: a, end: b };
    }
  };
  const up = (e: PointerEvent) => {
    if (!pointers.delete(e.pointerId)) return;
    if (pinch) {
      if (pointers.size < 2) pinch = undefined;
      return;
    }
    if (press?.brushing && brush) setBrush(brush);
    else if (press) cursor = clampTime(timeAt(press.x));
    press = undefined;
  };
  const cancel = (e: PointerEvent) => {
    pointers.delete(e.pointerId);
    pinch = undefined;
    press = undefined;
  };

  const moveCursor = (t: number | undefined) => {
    if (t === undefined) return;
    cursor = t;
    ts.reveal(t);
  };
  const keydown = (e: KeyboardEvent) => {
    if (!fight || !win) return;
    const at = cursor ?? (view.start + view.end) / 2;
    switch (e.key) {
      case 'ArrowRight':
      case 'ArrowLeft': {
        const dir = e.key === 'ArrowRight' ? 1 : -1;
        if (e.shiftKey) ts.pan(dir * span(view) * 0.1);
        else moveCursor(nextEvent(eventTimes(win), cursor, dir));
        break;
      }
      case 'Home':
        moveCursor(bounds.start);
        break;
      case 'End':
        moveCursor(fight.EndSeconds);
        break;
      case '[':
        if (fight.Killed) moveCursor(fight.LethalSeconds);
        break;
      case ']':
        if (fight.Killed) moveCursor(fight.DeadSeconds);
        break;
      case '+':
      case '=':
        ts.zoomAbout(at, 0.5);
        break;
      case '-':
        ts.zoomAbout(at, 2);
        break;
      case '0':
        ts.reset();
        break;
      case 'Escape':
        if (brush) setBrush(undefined);
        else cursor = undefined;
        break;
      default:
        return;
    }
    e.preventDefault();
  };

  const readoutForm = $derived(readoutTarget ? 'outside' : phone ? 'sheet' : form === 'wide' ? 'panel' : 'strip');
  const resolution = $derived(resolutionText(secondsPerPixel(view, plotWidth)));

  // the folded strip: a sparkline of the fight with its two markers
  const STRIP_H = 48;
  const stripX = (t: number) => timeToX(t, bounds, plotWidth + labelWidth);
  const stripY = (v: number) => 4 + (1 - v / (fight?.PoolDamage || 1)) * (STRIP_H - 8);
</script>

<svelte:window bind:innerWidth bind:innerHeight />

{#if !fight || !win}
  <section class="timeline" aria-label="Timeline" data-timeline="empty">
    <p class="note">{r.Map ? 'A map index has no timeline; pick one of its lines to see that fight.' : r.Status.Reason || 'No fight to show yet.'}</p>
  </section>
{:else}
  <section
    class="timeline"
    class:dimmed
    aria-label="Timeline"
    data-timeline={ladder ? 'ladder' : 'plot'}
    data-width={form}
    data-fight={fight.Kind}
    data-pick={fight.Pick || undefined}
    data-folded={folded || undefined}
    data-dimmed={dimmed || undefined}
    data-view-start={view.start}
    data-view-end={view.end}>
    <header class="bar">
      <h3 class="title">Timeline</h3>
      <FightPicker result={r} {fight} {onfight} />
      {#if !ladder && !folded}
        {#if form === 'wide' || form === 'mid'}
          <div class="presets" data-presets={presetList.length}>
            <span class="label">Zoom</span>
            <Segmented
              label="Zoom presets"
              chip
              options={presetList.map((p) => ({ id: p.id, label: p.label }))}
              value={presetNow}
              onchange={(id) => ts.set(presetList.find((p) => p.id === id)!.window)} />
          </div>
        {:else}
          <Menu
            label="Zoom presets"
            items={presetList.map((p) => ({ label: p.label, current: p.id === presetNow, onselect: () => ts.set(p.window) }))}
            class="top-full mt-1 w-max">
            {#snippet trigger(attrs)}<Button size="xs" {...attrs} data-presets={presetList.length}>Zoom</Button>{/snippet}
          </Menu>
        {/if}
        <span class="resolution" data-resolution={secondsPerPixel(view, plotWidth)}>{zoomed ? `${windowText(view)}, ` : ''}{resolution}</span>
      {/if}
      <Button size="2xs" variant="ghost" class="fold" aria-expanded={!folded} onclick={toggleFold} data-fold>{folded ? 'Unfold' : 'Fold'}</Button>
    </header>

    {#if dimmed}
      <p class="note" data-dimmed-note>
        {fight.Kind === 'averaged' && !r.Median ? 'The averaged fight, while the sampled fights run.' : 'The previous result, until the new run lands.'}
      </p>
    {/if}
    {#if folded}
      <svg
        class="strip"
        width={plotWidth + labelWidth}
        height={STRIP_H}
        viewBox="0 0 {plotWidth + labelWidth} {STRIP_H}"
        role="img"
        aria-label="The fight, folded"
        data-strip>
        <path class="strip-line" d={columnPath(fight.Overview, fight.Overview.PoolMinDamage, fight.Overview.PoolMaxDamage, stripX, stripY, bounds)} />
        {#if fight.Killed}
          <line
            class="strip-mark ttl"
            x1={stripX(fight.LethalSeconds)}
            x2={stripX(fight.LethalSeconds)}
            y1="0"
            y2={STRIP_H}
            data-marker="ttl"
            data-t={fight.LethalSeconds}><title>{TTL_TITLE}: {timeText(fight.LethalSeconds)}</title></line>
          <line
            class="strip-mark"
            x1={stripX(fight.DeadSeconds)}
            x2={stripX(fight.DeadSeconds)}
            y1="0"
            y2={STRIP_H}
            data-marker="ttk"
            data-t={fight.DeadSeconds}><title>{TTK_TITLE}: {timeText(fight.DeadSeconds)}</title></line>
        {:else}
          <line
            class="strip-mark cap"
            x1={stripX(fight.EndSeconds)}
            x2={stripX(fight.EndSeconds)}
            y1="0"
            y2={STRIP_H}
            data-marker="cap"
            data-t={fight.EndSeconds} />
        {/if}
      </svg>
    {:else}
      {#if brush}
        <p class="window-note" data-brushed data-start={brush.start} data-end={brush.end}>
          Window {windowText(brush)}: the bars and the ledger describe it. <Button size="2xs" variant="ghost" onclick={() => setBrush(undefined)}
            >Clear window</Button>
        </p>
      {/if}
      <div class="body" class:side={readoutForm === 'panel'}>
        <div class="main" bind:clientWidth={mainWidth}>
          {#if !ladder && !phone}
            <Overview {fight} {bounds} {view} width={plotWidth} gutter={labelWidth} onview={(w: TimeWindow) => ts.set(w)} />
          {/if}
          {#if ladder}
            <HitLadder result={r} {fight} {view} width={plotWidth} gutter={labelWidth} />
          {:else}
            <div
              class="plot-wrap"
              bind:this={plotEl}
              tabindex="0"
              role="slider"
              aria-label="Fight timeline cursor"
              aria-valuemin={bounds.start}
              aria-valuemax={bounds.end}
              aria-valuenow={cursor ?? bounds.start}
              aria-valuetext={cursor === undefined ? 'No cursor' : timeText(cursor)}
              aria-describedby="{uid}-keys"
              onkeydown={keydown}
              onpointerdown={down}
              onpointermove={move}
              onpointerup={up}
              onpointercancel={cancel}
              ondblclick={() => ts.reset()}>
              <p id="{uid}-keys" class="keys">
                Left and right step event by event, Home and End go to the ends, [ and ] jump to TTL and TTK, plus and minus zoom, 0 resets, Escape clears.
              </p>
              <Plot
                result={r}
                {fight}
                {win}
                {view}
                width={plotWidth}
                gutter={labelWidth}
                height={plotHeight}
                {baseline}
                {boundGhost}
                {highlight}
                {cursor}
                {brush}
                compact={phone}
                {onhover} />
            </div>
          {/if}
          {#if readoutForm === 'strip'}
            {#if ladder}<HitTable result={r} {fight} form="strip" />{:else}<Readout result={r} {fight} {win} {rows} {cursor} form="strip" {onstate} />{/if}
          {/if}
          <div class="track-scroll" class:short={vp.height < 800}>
            <Tracks
              result={r}
              {fight}
              {win}
              {view}
              groups={tracks.groups}
              constant={tracks.constant}
              width={plotWidth}
              {labelWidth}
              list={phone}
              {collapsed}
              {highlight}
              ontoggle={toggleGroup}
              {onhover} />
          </div>
        </div>
        {#if readoutForm === 'panel'}
          {#if ladder}<HitTable result={r} {fight} />{:else}<Readout result={r} {fight} {win} {rows} {cursor} {onstate} />{/if}
        {/if}
      </div>
      {#if readoutForm === 'outside'}
        <div class="readout-outside" use:portal={readoutTarget}>
          {#if ladder}<HitTable result={r} {fight} />{:else}<Readout result={r} {fight} {win} {rows} {cursor} {onstate} />{/if}
        </div>
      {/if}
      {#if readoutForm === 'sheet'}
        {#if ladder}<HitTable result={r} {fight} form="sheet" />{:else if cursor !== undefined}<Readout
            result={r}
            {fight}
            {win}
            {rows}
            {cursor}
            form="sheet"
            {onstate}
            onclose={() => (cursor = undefined)} />{/if}
      {/if}
    {/if}
  </section>
{/if}

<style>
  .timeline {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    min-width: 0;
    padding: 0.625rem 0.75rem;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-soft);
    background: var(--color-surface-1);
    color: var(--color-text);
    font-size: var(--text-12);
  }
  .timeline.dimmed {
    opacity: 0.55;
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem 1rem;
  }
  .title {
    color: var(--color-text-3);
    font-size: var(--text-11);
    font-weight: 600;
    letter-spacing: var(--tracking-caps);
    text-transform: uppercase;
  }
  .presets {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .label,
  .resolution {
    color: var(--color-text-3);
  }
  .resolution {
    font-family: var(--font-mono);
    font-size: var(--text-11);
  }
  .bar :global(.fold) {
    margin-left: auto;
  }
  .body {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    min-width: 0;
  }
  .body.side {
    flex-direction: row;
    align-items: flex-start;
  }
  .main {
    display: flex;
    flex-direction: column;
    gap: 0.375rem;
    flex: 1;
    min-width: 0;
  }
  .plot-wrap {
    outline: none;
    border-radius: var(--radius-xs);
    touch-action: pan-y;
    cursor: crosshair;
  }
  .plot-wrap:focus-visible {
    box-shadow: 0 0 0 1px var(--color-accent);
  }
  .keys {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }
  .track-scroll {
    max-height: 40vh;
    overflow-y: auto;
  }
  .track-scroll.short {
    max-height: 30vh;
  }
  .window-note {
    color: var(--color-text-2);
  }
  .note {
    color: var(--color-text-3);
  }
  .strip {
    display: block;
  }
  .strip-line {
    fill: none;
    stroke: var(--color-text-2);
  }
  .strip-mark {
    stroke: var(--color-text);
  }
  .strip-mark.ttl {
    stroke: var(--color-accent);
  }
  .strip-mark.cap {
    stroke: var(--color-worse);
  }
</style>
