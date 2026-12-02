<script lang="ts">
  import { untrack } from 'svelte';
  import Segmented from '$lib/design/Segmented.svelte';
  import InfoDot from '../ui/InfoDot.svelte';
  import Readout from '../inspector/Readout.svelte';
  import { portal } from '../ui/tip';
  import FightPicker from './FightPicker.svelte';
  import { captionOf } from './caption';
  import HitLadder from './HitLadder.svelte';
  import Overview from './Overview.svelte';
  import Plot from './Plot.svelte';
  import TrackRow from './TrackRow.svelte';
  import { fightAt, trackAt } from './at';
  import { ticks } from './axis';
  import { timeText } from './format';
  import { createTimeScale, fightBounds, secondsPerPixel, span, timeToX, xToTime, zoomAbout, type TimeWindow } from './scale';
  import { eventTimes, nextEvent } from './series';
  import { trackRows, type Row } from './tracks';
  import { readStored, writeStored } from '../account/stored';
  import { altView, widthForm, type Selection, type TimelineProps } from './types';

  // the upper part of the fight panel, on one time axis with the bars below it: the fight picker, the zoom strip, the
  // plot (or the hit ladder or the pack's enemies in the plot's own box), the ticks and one row per track. One cursor
  // runs through the plot and every track; the inspector's first block is rendered in the inspector column.
  let {
    result: r,
    fight: shown,
    trace,
    baseline,
    boundGhost,
    scale,
    highlight,
    cursor = $bindable(),
    selection = $bindable(),
    brushed,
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
  const phone = $derived(widthForm(vp.width) === 'phone');

  const fight = $derived(shown ?? r.Median ?? r.Averaged);
  const own = createTimeScale();
  const ts = $derived(scale ?? own);
  const bounds = $derived(fight ? fightBounds(r, fight, baseline) : { start: 0, end: 1 });

  let view = $state<TimeWindow>({ start: 0, end: 1 });
  $effect(() => {
    ts.setBounds(bounds);
  });
  $effect(() => ts.subscribe((w) => (view = w)));

  // the plot's width in pixels: every row shares it, and the worker reduces every series to it
  let cellWidth = $state(0);
  const fallback = $derived(Math.max(160, Math.min(vp.width, 1920) - (vp.width >= 1100 ? 320 + 272 + 148 + 60 : vp.width >= 520 ? 96 + 60 : 72 + 48)));
  const plotWidth = $derived(Math.max(120, Math.round(cellWidth || fallback)));
  const plotHeight = $derived(phone ? 160 : 220);
  $effect(() => ts.setLayout({ gutter: 0, width: plotWidth }));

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
  const tracks = $derived(fight && win ? trackRows(r, fight, win) : { rows: [], constant: [] });
  let showConstant = $state(false);
  // the summary rows this viewer opened, kept across visits
  const FOLDS_KEY = 'ttk:fold:tracks';
  const storedFolds = (() => {
    try {
      const v: unknown = JSON.parse(readStored(FOLDS_KEY) ?? '[]');
      return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : [];
    } catch {
      return [];
    }
  })();
  let openFolds = $state<string[]>(storedFolds);
  const toggleFold = (id: string) => {
    openFolds = openFolds.includes(id) ? openFolds.filter((x) => x !== id) : [...openFolds, id];
    writeStored(FOLDS_KEY, openFolds.length ? JSON.stringify(openFolds) : undefined);
  };
  // the rows drawn: every row, and an open summary's own rows under it
  const shownRows = $derived(tracks.rows.flatMap((row) => (row.members && openFolds.includes(row.id) ? [row, ...row.members] : [row])));

  // a short kill offers its hit ladder and a pack its enemies, drawn in the plot's own box
  const alt = $derived(altView(r));
  let plotView = $state<'plot' | 'alt'>('plot');
  const altShown = $derived(!!alt && plotView === 'alt');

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

  // the selection: dragged on the plot or a track interval clicked; it re-scopes the bars and the ledger
  let dragging = $state<TimeWindow | undefined>();
  const brush = $derived(dragging ?? selection);
  const setBrush = (w: Selection | undefined) => {
    selection = w;
    onbrush?.(w ? { start: w.start, end: w.end } : undefined);
  };

  // the cursor under the pointer while it is on the plot or a track; the bound cursor otherwise (keyboard, outside)
  let scrub = $state<number>();
  const shownCursor = $derived(scrub ?? cursor);
  const near = $derived(secondsPerPixel(view, plotWidth) * 3);
  const at = $derived(fight && win && shownCursor !== undefined ? fightAt(r, fight, win, shownCursor, near) : undefined);
  const values = $derived(
    at && fight && win ? new Map(shownRows.map((row) => [row.id, trackAt(row, { result: r, fight, win, t: at.t, near })] as const)) : undefined
  );
  const cursorX = $derived(
    shownCursor !== undefined && shownCursor >= view.start && shownCursor <= view.end ? timeToX(shownCursor, view, plotWidth) : undefined
  );

  const timeAt = (px: number) => xToTime(px, view, plotWidth);
  const clampTime = (t: number) => Math.min(bounds.end, Math.max(bounds.start, t));
  let plotEl = $state<HTMLElement>();
  const plotX = (e: PointerEvent | WheelEvent | MouseEvent) => e.clientX - (plotEl?.getBoundingClientRect?.().left ?? 0);

  $effect(() => {
    const el = plotEl;
    if (!el) return;
    const wheel = (e: WheelEvent) => {
      if (altShown) return;
      e.preventDefault();
      if (Math.abs(e.deltaX) > Math.abs(e.deltaY)) ts.pan(e.deltaX * secondsPerPixel(view, plotWidth));
      else if (e.deltaY) ts.zoomAbout(timeAt(plotX(e)), e.deltaY > 0 ? 1.25 : 0.8);
    };
    el.addEventListener('wheel', wheel, { passive: false });
    return () => el.removeEventListener('wheel', wheel);
  });

  // pointer: hovering scrubs, a drag selects a window (scrubs on a phone), two pointers pinch the scale
  const pointers = new Map<number, number>();
  let press: { x: number; brushing: boolean } | undefined;
  let pinch: { d: number; t: number; from: TimeWindow } | undefined;
  const down = (e: PointerEvent) => {
    if (altShown) return;
    const px = plotX(e);
    (e.currentTarget as Element).setPointerCapture?.(e.pointerId);
    pointers.set(e.pointerId, px);
    if (pointers.size === 2) {
      const [a, b] = [...pointers.values()];
      pinch = { d: Math.max(1, Math.abs(a - b)), t: timeAt((a + b) / 2), from: view };
      press = undefined;
    } else press = { x: px, brushing: false };
  };
  const move = (e: PointerEvent) => {
    if (altShown) return;
    const px = plotX(e);
    if (!pointers.has(e.pointerId)) {
      if (e.pointerType !== 'touch') scrub = clampTime(timeAt(px));
      return;
    }
    pointers.set(e.pointerId, px);
    if (pinch && pointers.size >= 2) {
      const [a, b] = [...pointers.values()];
      ts.set(zoomAbout(pinch.from, pinch.t, pinch.d / Math.max(1, Math.abs(a - b)), bounds));
    } else if (press && phone) {
      // on a phone a drag scrubs the cursor and the inspector follows it
      press.x = px;
      cursor = clampTime(timeAt(px));
    } else if (press && (press.brushing || Math.abs(px - press.x) > 4)) {
      press.brushing = true;
      scrub = clampTime(timeAt(px));
      dragging = { start: Math.max(view.start, timeAt(Math.min(px, press.x))), end: Math.min(view.end, timeAt(Math.max(px, press.x))) };
    }
  };
  const up = (e: PointerEvent) => {
    if (!pointers.delete(e.pointerId)) return;
    if (pinch) {
      if (pointers.size < 2) pinch = undefined;
      return;
    }
    if (press?.brushing && dragging) setBrush(dragging);
    else if (press && phone) cursor = clampTime(timeAt(press.x));
    dragging = undefined;
    press = undefined;
  };
  const cancel = (e: PointerEvent) => {
    pointers.delete(e.pointerId);
    pinch = undefined;
    press = undefined;
    dragging = undefined;
  };
  const leave = () => {
    if (!press) scrub = undefined;
  };
  // the tracks share the plot's x: a pointer over any of them scrubs the same cursor
  const trackMove = (e: PointerEvent) => {
    if (e.pointerType === 'touch' || !plotEl) return;
    const px = plotX(e);
    scrub = px >= 0 && px <= plotWidth ? clampTime(timeAt(px)) : undefined;
  };

  const moveCursor = (t: number | undefined) => {
    if (t === undefined) return;
    cursor = t;
    ts.reveal(t);
  };
  const keydown = (e: KeyboardEvent) => {
    if (!fight || !win) return;
    const about = cursor ?? (view.start + view.end) / 2;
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
        ts.zoomAbout(about, 0.5);
        break;
      case '-':
        ts.zoomAbout(about, 2);
        break;
      case '0':
        ts.reset();
        break;
      case 'Escape':
        if (selection) setBrush(undefined);
        else cursor = undefined;
        break;
      default:
        return;
    }
    e.preventDefault();
  };

  const tickList = $derived(ticks(view, plotWidth));
  const tickText = (t: number, i: number) => {
    const text = span(view) >= 100 ? timeText(t) : String(Number(t.toFixed(3)));
    return i === 0 && span(view) < 100 ? `${text} s` : text;
  };
  const selectionText = (w: Selection) => `${w.name ? `${w.name} · ` : ''}${timeText(w.start).replace(/ s$/, '')} – ${timeText(w.end)}`;

  const HELP_AXIS =
    'Hover for the state at a time. Drag on the plot to select a window; double click or Esc clears it. Scroll on the plot, or drag on the strip above it, to zoom; double click the strip to see the whole fight.';
  const HELP_TRACKS =
    'What happened over time, on the same axis as the plot. Rows for skills, flasks, stacks and charges depend on the build. Pace, Enemy and the constant row are always here. Click an interval to select its span.';
  const HELP: Record<string, string> = {
    pace: 'How fast the enemy pool is falling compared with the flat rate, which is pool divided by sidebar DPS. Blue is faster than flat, orange is slower, hatched means no damage can land.',
    enemy: "The enemy's own state over the fight: boss phases, immune or guarded windows (hatched), low life and the cull range."
  };
</script>

<svelte:window bind:innerWidth bind:innerHeight />

{#snippet trackRow(row: Row, constant = false, member = false)}
  {@const lit = highlight?.tracks?.some((t) => t === row.id || row.members?.some((m) => m.id === t)) ?? false}
  {@const open = openFolds.includes(row.id)}
  <div
    class="row"
    class:lit
    class:member
    data-track={row.id}
    data-group={constant ? 'constant' : row.group}
    data-kind={row.kind}
    data-lit={lit || undefined}
    data-fold={row.members ? row.members.length : undefined}
    data-open={row.members ? open : undefined}
    data-member={member || undefined}
    data-parent={row.parent}>
    <span class="rl" title="{row.full ?? row.label}{row.value ? ` ${row.value}` : ''}"
      >{#if row.members}<button
          type="button"
          class="fold name"
          aria-expanded={open}
          title="{open ? 'Fold' : 'Open'}: {row.members.map((m) => m.label).join(', ')}"
          onclick={() => toggleFold(row.id)}
          data-fold-toggle={row.id}><span class="caret" aria-hidden="true">{open ? '▾' : '▸'}</span> {row.label}</button
        >{:else}<span class="name">{row.label}</span>{/if}{#if row.value}<span class="num" data-label-value={row.number}>{row.value}</span
        >{/if}{#if HELP[row.kind]}<InfoDot text={HELP[row.kind]} label="About the {row.label.toLowerCase()} track" />{/if}</span>
    {#if row.kind === 'stack'}
      {@const drawn = (row.members ?? []).filter((m) => !m.bare)}
      <div class="stack" data-stack={drawn.length}>
        {#each drawn as m (m.id)}
          <TrackRow
            row={m}
            result={r}
            fight={fight!}
            win={win!}
            {view}
            width={plotWidth}
            height={Math.floor(16 / Math.max(1, drawn.length))}
            {onhover}
            onselect={(start, end, name) => setBrush({ start, end, name })} />
        {/each}
        {#if cursorX !== undefined && !constant}<span class="stack-cursor" style:left="{cursorX}px" data-track-cursor></span>{/if}
      </div>
    {:else}
      <TrackRow
        {row}
        result={r}
        fight={fight!}
        win={win!}
        {view}
        width={plotWidth}
        spans={lit ? highlight?.spans : undefined}
        cursorX={constant ? undefined : cursorX}
        at={constant ? undefined : values?.get(row.id)}
        {onhover}
        onselect={(start, end, name) => setBrush({ start, end, name })} />
    {/if}
  </div>
{/snippet}

{#if !fight || !win}
  <section class="timeline" aria-label="Timeline" data-timeline="empty">
    <p class="note">{r.Map ? 'A map index has no timeline; pick one of its lines to see that fight.' : r.Status.Reason || 'No fight to show yet.'}</p>
  </section>
{:else}
  <section
    class="timeline"
    class:dimmed
    aria-label="Timeline"
    data-timeline={altShown ? 'ladder' : 'plot'}
    data-alt={alt}
    data-width={widthForm(vp.width)}
    data-fight={fight.Kind}
    data-pick={fight.Pick || undefined}
    data-dimmed={dimmed || undefined}
    data-view-start={view.start}
    data-view-end={view.end}
    data-plot-width={plotWidth}>
    <div class="row toolbar-row">
      <span class="label">Fight</span>
      <div class="toolbar">
        <FightPicker result={r} {fight} {onfight} />
        {#if alt}
          <Segmented
            label="What the plot's box shows"
            options={[
              { id: 'plot', label: 'Plot' },
              { id: 'alt', label: alt === 'ladder' ? 'Hit ladder' : 'Enemies' }
            ]}
            value={plotView}
            onchange={(id) => (plotView = id as 'plot' | 'alt')} />
        {/if}
        <span class="spacer"></span>
        {#if selection}
          <button type="button" class="chip reset" onclick={() => setBrush(undefined)} data-reset data-start={selection.start} data-end={selection.end}
            >{selectionText(selection)} selected · Reset</button>
        {/if}
        <span data-caption={fight.Kind}>
          <InfoDot label="About the fight panel">
            <p>{captionOf(r, fight)}</p>
            <p class="mt-1">{HELP_AXIS}</p>
            {#if dimmed}<p class="mt-1" data-dimmed-note>
                {fight.Kind === 'averaged' && !r.Median ? 'The averaged fight, while the sampled fights run.' : 'The previous result, until the new run lands.'}
              </p>{/if}
          </InfoDot>
        </span>
      </div>
    </div>

    <div class="row">
      <span class="rl unit">Whole fight</span>
      <Overview {fight} {bounds} {view} width={plotWidth} onview={(w: TimeWindow) => ts.set(w)} />
    </div>

    <div class="row">
      <span class="label">{altShown ? (alt === 'ladder' ? 'Hit ladder' : 'Enemies') : 'Enemy pool'}</span>
      <div class="plot-cell" bind:clientWidth={cellWidth}>
        <div
          class="plot-box"
          style:height="{plotHeight}px"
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
          onpointerleave={leave}
          ondblclick={() => !altShown && setBrush(undefined)}>
          <p id="{uid}-keys" class="keys">
            Left and right step event by event, Home and End go to the ends, [ and ] jump to TTL and TTK, plus and minus zoom, 0 resets, Escape clears.
          </p>
          <Plot
            result={r}
            {fight}
            {win}
            {view}
            width={plotWidth}
            height={plotHeight}
            {baseline}
            {boundGhost}
            {highlight}
            cursor={shownCursor}
            tip={phone ? undefined : at}
            {brush}
            {onhover} />
          {#if altShown}
            <div class="plot-alt" data-plot-alt={alt}>
              <HitLadder result={r} {fight} view={bounds} width={Math.max(120, plotWidth - 32 - 64)} gutter={64} />
            </div>
          {/if}
        </div>
      </div>
    </div>

    <div class="row">
      <span></span>
      <div class="ticks" aria-hidden="true">
        {#each tickList as t, i (t)}
          {@const x = timeToX(t, view, plotWidth)}
          <span class={['tick', x < 12 && 'first', x > plotWidth - 24 && 'last']} style:left="{x}px" data-tick={t}>{tickText(t, i)}</span>
        {/each}
      </div>
    </div>

    <div class="group-title"><span class="label">During the fight</span><InfoDot text={HELP_TRACKS} label="About the tracks" /></div>
    <div class="tracks" role="group" aria-label="Tracks" onpointermove={trackMove} onpointerleave={leave} data-tracks data-track-count={tracks.rows.length}>
      {#each tracks.rows as row (row.id)}
        {@render trackRow(row)}
        {#if row.members && openFolds.includes(row.id)}{#each row.members as m (m.id)}{@render trackRow(m, false, true)}{/each}{/if}
      {/each}
      {#if tracks.constant.length}
        <div class="row" data-group="constant" data-constant data-count={tracks.constant.length}>
          <span class="rl">
            <button type="button" class="fold unit" aria-expanded={showConstant} onclick={() => (showConstant = !showConstant)} data-constant-toggle
              >{tracks.constant.length} constant</button
            ><InfoDot
              text="Effects that never change during this fight, folded into one row so they do not take space. Open it to list them: {tracks.constant
                .map((c) => c.label)
                .join(', ')}."
              label="About the constant row" />
          </span>
          <span></span>
        </div>
        {#if showConstant}
          {#each tracks.constant as row (row.id)}{@render trackRow(row, true)}{/each}
        {/if}
      {/if}
    </div>

    <div class={['readout-home', readoutTarget && 'away']} use:portal={readoutTarget}>
      <Readout result={r} {fight} {win} rows={shownRows} {at} {values} selection={dragging ? undefined : selection} {brushed} {onstate} />
    </div>
  </section>
{/if}

<style>
  .timeline {
    display: grid;
    gap: calc(var(--spacing) * 2);
    align-content: start;
    min-width: 0;
    color: var(--color-text);
    font-size: var(--text-13);
  }
  .timeline.dimmed {
    opacity: 0.55;
  }
  /* every row of the fight panel: the label column and the plot's width, so a time is one x everywhere */
  .row {
    display: grid;
    grid-template-columns: var(--w-label) minmax(0, 1fr);
    align-items: center;
    column-gap: calc(var(--spacing) * 3);
    min-width: 0;
  }
  .row.lit {
    background: var(--color-hl);
  }
  .label {
    overflow: hidden;
    color: var(--color-text-3);
    font-size: var(--text-11);
    letter-spacing: 0.06em;
    text-align: right;
    text-overflow: ellipsis;
    text-transform: uppercase;
    white-space: nowrap;
  }
  /* right-aligned by an auto margin, so a label too long for the column is cut at its end, never its start */
  .rl {
    display: flex;
    align-items: center;
    gap: 0.375rem;
    min-width: 0;
    overflow: hidden;
    color: var(--color-text-soft);
    white-space: nowrap;
  }
  .rl > :first-child {
    margin-left: auto;
  }
  .rl .name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .rl .num {
    flex: none;
    color: var(--color-text);
    font-family: var(--font-mono);
    font-weight: 500;
  }
  .unit {
    color: var(--color-text-3);
  }
  .toolbar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: calc(var(--spacing) * 2);
    min-width: 0;
  }
  .spacer {
    flex: 1;
  }
  .reset {
    border-color: var(--color-ttk);
    color: var(--color-ttk);
    cursor: pointer;
  }
  .plot-cell {
    min-width: 0;
  }
  .plot-box {
    position: relative;
    overflow: hidden;
    border-radius: var(--radius-soft);
    background: var(--color-well);
    /* drawn inside, so a time is the same x here as on the tracks and the bars */
    box-shadow: inset 0 0 0 1px var(--color-line);
    outline: none;
    cursor: crosshair;
    touch-action: pan-y;
    user-select: none;
  }
  .plot-box:focus-visible {
    box-shadow: inset 0 0 0 1px var(--color-ttk);
  }
  .plot-alt {
    position: absolute;
    inset: 0;
    z-index: 5;
    overflow: auto;
    padding: calc(var(--spacing) * 3) calc(var(--spacing) * 4);
    border-radius: var(--radius-soft);
    background: var(--color-well);
    cursor: default;
  }
  .keys {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }
  .ticks {
    position: relative;
    height: 1rem;
    color: var(--color-text-3);
    font-family: var(--font-mono);
    font-size: var(--text-11);
  }
  .tick {
    position: absolute;
    top: 0;
    transform: translateX(-50%);
    white-space: nowrap;
  }
  .tick.first {
    transform: none;
  }
  .tick.last {
    transform: translateX(-100%);
  }
  .group-title {
    display: flex;
    align-items: center;
    gap: calc(var(--spacing) * 2);
    margin-top: calc(var(--spacing) * 2);
  }
  .group-title::after {
    content: '';
    flex: 1;
    height: 1px;
    background: var(--color-line);
  }
  .tracks {
    display: grid;
    gap: calc(var(--spacing) * 2);
    cursor: crosshair;
  }
  .tracks .rl {
    cursor: default;
  }
  .fold {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }
  .fold:hover {
    color: var(--color-text);
  }
  .caret {
    color: var(--color-text-3);
  }
  .row[data-parent] .rl .name,
  .member .rl .name {
    color: var(--color-text-3);
  }
  .stack-cursor {
    position: absolute;
    top: 0;
    bottom: 0;
    width: 0;
    border-left: 1px solid var(--color-text);
    pointer-events: none;
  }
  .stack {
    position: relative;
    display: grid;
    height: 16px;
    overflow: hidden;
    border-radius: 3px;
    background: var(--color-well);
  }
  .readout-home.away {
    display: contents;
  }
  .note {
    color: var(--color-text-3);
  }
  @media (width < 32.5rem) {
    .rl .num {
      display: none;
    }
    /* a track's name takes a line of its own above its strip, so a long one is read whole; the strip keeps the axis */
    .tracks > .row {
      row-gap: 2px;
    }
    .tracks > .row > .rl {
      grid-column: 1 / -1;
      white-space: normal;
    }
    .tracks > .row > .rl > :first-child {
      margin-left: 0;
    }
    .tracks > .row > .rl .name {
      overflow-wrap: anywhere;
    }
    .tracks > .row > .rl .num {
      display: inline;
    }
    .tracks > .row > :global(:not(.rl)) {
      grid-column: 2;
    }
  }
</style>
