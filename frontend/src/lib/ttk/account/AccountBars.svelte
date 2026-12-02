<script lang="ts">
  import type { result } from '$lib/types';
  import { rovingIndex } from '$lib/design/keys';
  import { CAUSE_GROUPS, draw, type Axis, type BarRow, type Layout } from './account';
  import type { EndBar, Tail } from './props';
  import { seconds, signedSeconds } from './format';

  // one row per cause on the plot's time axis: the start row, the three cause groups each with its rail, header and
  // subtotal, the rows outside them, and the result. Bars are coloured by kind, or by the change since the last run
  type Props = {
    layout: Layout;
    axis: Axis;
    end: EndBar;
    ghosts: ReadonlyMap<string, number>;
    tails: ReadonlyMap<string, Tail>;
    labelOf: (row: result.CauseRowPlain) => string;
    colour?: 'kind' | 'change';
    pinned?: string;
    lit?: string;
    onenter: (key: string, row?: result.CauseRowPlain) => void;
    onleave: () => void;
    onpick: (key: string, row?: result.CauseRowPlain) => void;
    onunpin: () => void;
  };
  let { layout, axis, end, ghosts, tails, labelOf, colour = 'kind', pinned, lit, onenter, onleave, onpick, onunpin }: Props = $props();

  // the axis box's width in pixels, read from the result's row: a figure is placed where it fits
  let track = $state(0);
  const measure = (el: HTMLElement) => {
    if (typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(() => (track = el.clientWidth));
    ro.observe(el);
    return { destroy: () => ro.disconnect() };
  };
  // a figure's width: monospace glyphs at the figure's 11 px, plus its padding
  const figureWidth = (text: string) => text.length * 0.6 * 11 + 12;
  // the furthest a figure can start from either side and still end inside the axis box
  const room = (text: string) => `calc(100% - ${text.length}ch - 0.75rem)`;
  // a bar's figure sits after its end, else before its start, else inside it, else as near its end as fits; never
  // outside the axis box
  const figureAt = (d: { left: number; width: number }, text: string) => {
    const w = track > 0 ? (figureWidth(text) / track) * 100 : 14;
    const to = d.left + d.width;
    if (to + w <= 100) return { left: `min(${to}%, ${room(text)})` };
    if (d.left >= w) return { right: `min(${100 - d.left}%, ${room(text)})`, before: true };
    if (d.width >= w) return { right: `${100 - to}%`, inside: true };
    return { left: `max(0px, min(${to}%, ${room(text)}))` };
  };

  let showFolded = $state(false);
  const endDrawn = $derived(draw(axis, end.from, end.to));

  const keys = $derived([...layout.groups.flatMap((g) => g.rows.map((r) => r.key)), ...(showFolded ? layout.folded.map((r) => r.key) : []), 'end']);
  const buttons: Record<string, HTMLButtonElement> = {};
  let focusKey = $state<string>();
  const current = $derived(focusKey && keys.includes(focusKey) ? focusKey : (pinned ?? keys[0]));

  const onkeydown = (e: KeyboardEvent, key: string) => {
    if (e.key === 'Escape') {
      e.preventDefault();
      onunpin();
      return;
    }
    const to = rovingIndex(e, keys.indexOf(key), keys.length, { orientation: 'vertical', wrap: false });
    if (to === undefined) return;
    e.preventDefault();
    focusKey = keys[to];
    buttons[keys[to]]?.focus();
  };

  // the change since the last run: the row's seconds less the baseline's, when the baseline has the row
  const changeOf = (b: BarRow) => {
    const g = ghosts.get(b.key);
    return g === undefined ? undefined : b.seconds - g;
  };
  const EPS = 0.005;
  const kindOf = (b: BarRow) =>
    b.row.Group === 'start'
      ? 'base'
      : b.seconds < 0
        ? 'gain'
        : b.row.Group === 'encounter' || b.row.Group === 'settings'
          ? 'theirs'
          : b.seconds > 0
            ? 'yours'
            : 'plain';
  const changeClass = (d: number | undefined) => (d === undefined || Math.abs(d) < EPS ? 'same' : d < 0 ? 'faster' : 'slower');
  const figureOf = (b: BarRow) => {
    if (colour === 'change') {
      const d = changeOf(b);
      return d === undefined ? '–' : Math.abs(d) < EPS ? '0' : signedSeconds(d).replace(/ s$/, '');
    }
    return (b.row.Group === 'start' ? seconds(b.seconds) : signedSeconds(b.seconds)).replace(/ s$/, '');
  };
  const toneOf = (b: BarRow) => {
    if (colour === 'change') return changeClass(changeOf(b)) === 'faster' ? 'better' : changeClass(changeOf(b)) === 'slower' ? 'worse' : '';
    return b.row.Group === 'start' ? '' : b.seconds < 0 ? 'better' : b.seconds > 0 ? 'worse' : '';
  };
  const subtotal = (rows: BarRow[]) => rows.reduce((s, b) => s + b.seconds, 0);

  const flat = $derived(layout.groups.flatMap((g) => g.rows));
  const zebra = (key: string) => flat.findIndex((b) => b.key === key) % 2 === 1;
</script>

{#snippet bar(b: BarRow, zero: boolean)}
  {@const tail = tails.get(b.row.Cause)}
  {@const d = draw(axis, b.from, b.to)}
  {@const text = figureOf(b)}
  {@const fig = figureAt(d, text)}
  {@const ghost = ghosts.get(b.key)}
  {@const change = changeOf(b)}
  <button
    bind:this={buttons[b.key]}
    type="button"
    class={['row', 'bars-row', zebra(b.key) && 'zebra', pinned === b.key && 'is-pinned', lit === b.row.Cause && 'is-lit']}
    tabindex={current === b.key ? 0 : -1}
    aria-pressed={pinned === b.key}
    data-bar={b.key}
    data-cause={b.row.Cause}
    data-group={b.row.Group}
    data-seconds={b.seconds}
    data-from={b.from}
    data-to={b.to}
    data-zero={zero || undefined}
    data-repeats={b.row.Repeats || undefined}
    data-ghost={ghost}
    data-change={change}
    data-range-low={tail?.low}
    data-range-high={tail?.high}
    data-pinned={pinned === b.key || undefined}
    data-lit={lit === b.row.Cause || undefined}
    onmouseenter={() => onenter(b.key, b.row)}
    onmouseleave={onleave}
    onfocus={() => ((focusKey = b.key), onenter(b.key, b.row))}
    onblur={onleave}
    onclick={() => onpick(b.key, b.row)}
    onkeydown={(e) => onkeydown(e, b.key)}>
    <span class="rl"
      ><span class="name">{labelOf(b.row)}</span>{#if b.row.Repeats > 1}<span class="num" data-each={b.row.EachSeconds || undefined}>×{b.row.Repeats}</span
        >{/if}{#if tail}<span class="unit">ranged</span>{/if}</span>
    <span class="bar" aria-hidden="true">
      {#if !zero}
        {#if ghost !== undefined && colour === 'kind'}
          {@const g = draw(axis, b.from, b.from + ghost)}
          {#if g.width > 0}<i class="ghost" style:left="{g.left}%" style:width="{g.width}%" data-ghost-bar data-clipped={g.clipped || undefined}></i>{/if}
        {/if}
        <i
          class={['fill', colour === 'change' ? changeClass(change) : kindOf(b), pinned === b.key && 'pinned']}
          style:left="{d.left}%"
          style:width="{d.width}%"
          data-bar-fill={b.key}
          data-broken={d.broken || undefined}
          data-clipped={d.clipped || undefined}></i>
        {#if d.broken}<span class="break" data-break>//</span>{/if}
        {#if tail}
          {@const t = draw(axis, b.from + tail.low, b.from + tail.high)}
          <i class="tail" style:left="{t.left}%" style:width="{t.width}%" data-tail data-clipped={t.clipped || undefined}></i>
        {/if}
      {/if}
      <b class={['figure', toneOf(b), fig.inside && 'inside', fig.before && 'before']} style:left={fig.left} style:right={fig.right} data-figure>{text}</b>
    </span>
  </button>
{/snippet}

<div class="bars" role="group" aria-label="Rows of the account" data-bars data-colour={colour}>
  {#each layout.groups as g (g.id)}
    {#if CAUSE_GROUPS.includes(g.id) || g.id.startsWith('bucket-') || g.id === 'whole'}
      <div class="cause-group g-{CAUSE_GROUPS.includes(g.id) ? g.id : 'phase'}" data-cause-group={g.id}>
        <div class="row group-head" data-group-head={g.id}>
          <span class="rl"><span class="name">{g.label}</span></span>
          <span class="gh-line"
            ><span class="unit">{g.rows.length} {g.rows.length === 1 ? 'cause' : 'causes'}</span><b class="num" data-subtotal={subtotal(g.rows)}
              >{signedSeconds(subtotal(g.rows))}</b
            ></span>
        </div>
        {#each g.rows as b (b.key)}{@render bar(b, b.seconds === 0)}{/each}
      </div>
    {:else}
      {#each g.rows as b (b.key)}{@render bar(b, b.seconds === 0)}{/each}
    {/if}
  {/each}
  {#if layout.folded.length}
    <div class="row">
      <span class="rl">
        <button type="button" class="fold unit" aria-expanded={showFolded} data-folded={layout.folded.length} onclick={() => (showFolded = !showFolded)}
          >{layout.folded.length} with no effect</button>
      </span>
      <span></span>
    </div>
    {#if showFolded}
      {#each layout.folded as b (b.key)}{@render bar(b, true)}{/each}
    {/if}
  {/if}
  <button
    bind:this={buttons.end}
    type="button"
    class={['row', 'bars-row', 'total', end.label === 'TTL' ? 'ttl' : end.killed ? 'ttk' : 'cap']}
    tabindex={current === 'end' ? 0 : -1}
    aria-pressed={pinned === 'end'}
    data-bar="end"
    data-end
    data-seconds={end.seconds}
    data-from={end.from}
    data-to={end.to}
    data-killed={end.killed}
    data-lethal={end.lethal}
    data-range-low={end.low}
    data-range-high={end.high}
    data-pinned={pinned === 'end' || undefined}
    onmouseenter={() => onenter('end')}
    onmouseleave={onleave}
    onfocus={() => ((focusKey = 'end'), onenter('end'))}
    onblur={onleave}
    onclick={() => onpick('end')}
    onkeydown={(e) => onkeydown(e, 'end')}>
    <span class="rl"><abbr title={end.title} class="name">{end.label}</abbr></span>
    <span class="bar" aria-hidden="true" use:measure>
      <i class="fill end" style:left="{endDrawn.left}%" style:width="{endDrawn.width}%" data-bar-fill="end" data-broken={endDrawn.broken || undefined}></i>
      {#if endDrawn.broken}<span class="break" data-break>//</span>{/if}
      {#if end.low !== undefined && end.high !== undefined}
        {@const t = draw(axis, end.low, end.high)}
        <i class="tail" style:left="{t.left}%" style:width="{t.width}%" data-tail></i>
      {/if}
      {#if end.lethal !== undefined}
        <i class="lethal" style:left="clamp(1px, {Math.max(0, Math.min(100, axis.x(end.lethal) * 100))}%, calc(100% - 1px))" data-lethal-mark></i>
      {/if}
      <b class={['figure', 'end-figure', figureAt(endDrawn, seconds(end.seconds)).inside && 'inside']} style:right="0" data-figure>{seconds(end.seconds)}</b>
    </span>
  </button>
</div>

<style>
  .bars {
    display: grid;
    gap: calc(var(--spacing) * 2);
  }
  .row {
    display: grid;
    grid-template-columns: var(--w-label) minmax(0, 1fr);
    align-items: center;
    column-gap: calc(var(--spacing) * 3);
    min-width: 0;
  }
  .bars-row {
    width: 100%;
    padding: 0;
    border: 0;
    border-radius: 3px;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .bars-row.zebra {
    background: color-mix(in srgb, var(--color-text) 4.5%, transparent);
  }
  .bars-row:hover,
  .bars-row.is-lit {
    background: var(--color-hl);
  }
  .bars-row:focus-visible {
    outline: 2px solid var(--color-ttk);
    outline-offset: -2px;
  }
  .bars-row.is-pinned .name {
    color: var(--color-text);
    font-weight: 600;
  }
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
    text-decoration: none;
  }
  .num {
    flex: none;
    font-family: var(--font-mono);
    font-weight: 600;
  }
  .unit {
    color: var(--color-text-3);
    font-weight: 400;
  }
  .bar {
    position: relative;
    height: 16px;
  }
  .bar > i {
    position: absolute;
    top: 2px;
    bottom: 2px;
    border-radius: 2px;
  }
  .fill.base,
  .fill.end {
    background: var(--color-line-strong);
  }
  .fill.plain,
  .fill.same {
    background: var(--color-track);
  }
  .fill.yours {
    background: var(--color-worse);
  }
  .fill.theirs {
    box-shadow: inset 0 0 0 1px var(--color-worse);
    background: repeating-linear-gradient(135deg, var(--color-worse) 0 3px, transparent 3px 6px);
  }
  .fill.gain,
  .fill.faster {
    background: var(--color-better);
  }
  .fill.slower {
    background: color-mix(in srgb, var(--color-worse) 70%, var(--color-tile));
  }
  .fill.pinned {
    outline: 2px solid var(--color-text);
    outline-offset: 1px;
  }
  /* an outline, not a border: a ghost at the axis's end keeps its box inside the axis */
  .bar > i.ghost {
    outline: 1px dashed var(--color-text-3);
    outline-offset: -1px;
    background: none;
  }
  .bar > i.tail {
    background: repeating-linear-gradient(135deg, var(--color-text-3) 0 2px, transparent 2px 5px);
    opacity: 0.8;
  }
  .bar > i.lethal {
    top: 0;
    bottom: 0;
    width: 2px;
    transform: translateX(-50%);
    background: var(--color-ttl);
  }
  .break {
    position: absolute;
    top: 0;
    left: 0;
    color: var(--color-text-2);
    font-family: var(--font-mono);
    font-size: var(--text-11);
    line-height: 16px;
  }
  .figure {
    position: absolute;
    top: 0;
    padding: 0 0.375rem;
    color: var(--color-text-soft);
    font-family: var(--font-mono);
    font-size: var(--text-11);
    font-weight: 600;
    line-height: 16px;
    white-space: nowrap;
  }
  .figure.inside {
    z-index: 1;
    color: var(--color-accent-ink);
  }
  .figure.better {
    color: var(--color-better);
  }
  .figure.worse {
    color: var(--color-worse);
  }
  .total .name,
  .total .end-figure {
    font-weight: 600;
  }
  .total.ttk .name,
  .total.ttk .end-figure {
    color: var(--color-ttk);
  }
  .total.ttl .name,
  .total.ttl .end-figure {
    color: var(--color-ttl);
  }
  .total.cap .name,
  .total.cap .end-figure {
    color: var(--color-worse);
  }
  .total .end-figure {
    padding-right: 0.25rem;
    background: color-mix(in srgb, var(--color-tile) 80%, transparent);
  }
  /* the cause groups: a coloured rail, a header in that colour with the group's subtotal, and space between groups */
  .cause-group {
    display: grid;
    gap: calc(var(--spacing) * 2);
    margin-top: calc(var(--spacing) * 2);
    margin-left: -10px;
    padding-left: 7px;
    border-left: 3px solid var(--g);
    border-radius: 2px;
  }
  .g-yours {
    --g: var(--color-worse);
  }
  .g-encounter {
    --g: var(--color-proposal);
  }
  .g-favour {
    --g: var(--color-better);
  }
  /* a phase's rail is a line; its header is text and keeps a text colour */
  .g-phase {
    --g: var(--color-line-strong);
    --g-ink: var(--color-text-2);
  }
  .group-head > .rl {
    color: var(--g-ink, var(--g));
    font-size: var(--text-11);
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
  }
  .gh-line {
    display: flex;
    align-items: center;
    gap: calc(var(--spacing) * 2);
    color: var(--g-ink, var(--g));
  }
  .gh-line::before {
    content: '';
    flex: 1;
    height: 1px;
    background: color-mix(in srgb, var(--g) 35%, transparent);
  }
  .gh-line .unit {
    font-size: var(--text-11);
  }
  .cause-group + .row {
    margin-top: calc(var(--spacing) * 2);
  }
  .fold {
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    cursor: pointer;
  }
  .fold:hover {
    color: var(--color-text);
  }
</style>
