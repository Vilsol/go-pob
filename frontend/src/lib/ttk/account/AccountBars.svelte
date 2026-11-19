<script lang="ts">
  import type { result } from '$lib/types';
  import { tone } from '$lib/design/tone';
  import { rovingIndex } from '$lib/design/keys';
  import { draw, type Axis, type BarRow, type Layout } from './account';
  import type { EndBar, Tail } from './props';
  import { seconds, signedSeconds } from './format';

  type Props = {
    layout: Layout;
    axis: Axis;
    end: EndBar;
    ghosts: ReadonlyMap<string, number>;
    tails: ReadonlyMap<string, Tail>;
    labelOf: (row: result.CauseRowPlain) => string;
    leverOf: (row: result.CauseRowPlain) => string | undefined;
    pinned?: string;
    lit?: string;
    onenter: (key: string, row?: result.CauseRowPlain) => void;
    onleave: () => void;
    onpick: (key: string, row?: result.CauseRowPlain) => void;
    onunpin: () => void;
    // the timeline's label column and plot width in pixels: the track is drawn where the plot is
    align?: { gutter: number; width: number };
  };
  let { layout, axis, end, ghosts, tails, labelOf, leverOf, pinned, lit, onenter, onleave, onpick, onunpin, align }: Props = $props();

  // aligned with the plot, a bar's value is written beside its segment: after its end, else before its start, else inside
  const valueAt = (d: { left: number; width: number }) => {
    const to = d.left + d.width;
    if (to <= 82) return { left: `calc(${to}% + 0.25rem)`, inside: false };
    if (d.left >= 18) return { right: `calc(${100 - d.left}% + 0.25rem)`, inside: false };
    return { right: `calc(${100 - to}% + 0.25rem)`, inside: true };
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

  // time added in the worse tone, time removed in the better one; the reference is neutral
  const toneOf = (b: BarRow) => (b.row.Group === 'start' ? '' : tone(b.seconds > 0 ? 'down' : b.seconds < 0 ? 'up' : 'muted'));
  const fillOf = (b: BarRow) => (b.row.Group === 'start' ? 'bg-text-3' : `bg-(--tone) ${toneOf(b)}`);

  // the row's layout lives in this component's style, so it holds wherever the page's utilities are generated
  const ROW = 'bar-row';
  const BTN = 'cursor-pointer rounded border-0 bg-transparent px-2 py-1 text-left font-sans text-13 text-text hover:bg-row-hover';
  const NAME = 'bar-name truncate';
  const TRACK = 'bar-track';
  const VALUE = 'bar-value text-right font-mono';
  const LEVER = 'bar-lever text-11 text-text-2 truncate';
</script>

{#snippet segValue(d: { left: number; width: number }, text: string)}
  {#if align}
    {@const at = valueAt(d)}
    <span class={['seg-value', at.inside && 'inside']} style:left={at.left} style:right={at.right} data-seg-value>{text}</span>
  {/if}
{/snippet}

{#snippet track(from: number, to: number, cls: string, key: string, ghost?: number, tail?: Tail, text = '')}
  {@const d = draw(axis, from, to)}
  <span class={TRACK} aria-hidden="true">
    {#if ghost !== undefined}
      {@const g = draw(axis, from, from + ghost)}
      <span class="ghost" style:left="{g.left}%" style:width="{g.width}%" data-ghost-bar></span>
    {/if}
    <span
      class={['fill', cls]}
      style:left="{d.left}%"
      style:width="{d.width}%"
      data-bar-fill={key}
      data-broken={d.broken || undefined}
      data-clipped={d.clipped || undefined}></span>
    {#if d.broken}<span class="break" data-break>//</span>{/if}
    {#if tail}
      {@const t = draw(axis, from + tail.low, from + tail.high)}
      <span class="tail" style:left="{t.left}%" style:width="{t.width}%" data-tail></span>
    {/if}
    {@render segValue(d, text)}
  </span>
{/snippet}

{#snippet bar(b: BarRow, zero: boolean)}
  {@const lever = zero ? undefined : leverOf(b.row)}
  {@const tail = tails.get(b.row.Cause)}
  <button
    bind:this={buttons[b.key]}
    type="button"
    class={[ROW, BTN]}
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
    data-ghost={ghosts.get(b.key)}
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
    <span class={NAME}
      >{labelOf(b.row)}{#if b.row.Repeats > 1}<span class="ml-1.5 text-11 text-text-2" data-each={b.row.EachSeconds || undefined}
          >{b.row.Repeats} windows{b.row.EachSeconds ? `, ${seconds(b.row.EachSeconds)} each` : ''}</span
        >{/if}{#if tail}<span class="ml-1.5 note-sm">ranged</span>{/if}</span>
    {#if !zero}{@render track(
        b.from,
        b.to,
        fillOf(b),
        b.key,
        ghosts.get(b.key),
        tail,
        b.row.Group === 'start' ? seconds(b.seconds) : signedSeconds(b.seconds)
      )}{/if}
    <span class={[VALUE, 'toned', toneOf(b)]}>{b.row.Group === 'start' ? seconds(b.seconds) : signedSeconds(b.seconds)}</span>
    {#if lever}<span class={LEVER}>{lever}</span>{/if}
  </button>
{/snippet}

<div
  class={['flex flex-col', align && 'aligned']}
  role="group"
  aria-label="Rows of the account"
  style:--bar-gutter={align ? `${align.gutter}px` : undefined}
  style:--bar-plot={align ? `${align.width}px` : undefined}
  data-bars
  data-aligned={!!align}>
  {#each layout.groups as g (g.id)}
    {#if g.id !== 'start' && g.id !== 'luck'}
      <div class="mt-1 px-2 pt-1 text-11 font-semibold tracking-caps text-text-3 uppercase" data-group-head={g.id}>{g.label}</div>
    {/if}
    {#each g.rows as b (b.key)}
      {@render bar(b, b.seconds === 0)}
    {/each}
  {/each}
  {#if layout.folded.length}
    <button
      type="button"
      class="mt-1 cursor-pointer self-start rounded border-0 bg-transparent px-2 py-1 font-sans text-12 text-text-3 hover:text-text"
      aria-expanded={showFolded}
      data-folded={layout.folded.length}
      onclick={() => (showFolded = !showFolded)}>{layout.folded.length} causes had no effect{showFolded ? '' : ' (show)'}</button>
    {#if showFolded}
      {#each layout.folded as b (b.key)}{@render bar(b, true)}{/each}
    {/if}
  {/if}
  <button
    bind:this={buttons.end}
    type="button"
    class={[ROW, BTN, 'result-row font-semibold']}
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
    <span class={NAME}>= <abbr title={end.title} class="no-underline">{end.label}</abbr></span>
    <span class={TRACK} aria-hidden="true">
      <span
        class="fill bg-text-3"
        style:left="{endDrawn.left}%"
        style:width="{endDrawn.width}%"
        data-bar-fill="end"
        data-x-end={align ? align.gutter + axis.x(end.to) * align.width : undefined}
        data-broken={endDrawn.broken || undefined}></span>
      {#if endDrawn.broken}<span class="break" data-break>//</span>{/if}
      {#if end.low !== undefined && end.high !== undefined}
        {@const t = draw(axis, end.low, end.high)}
        <span class="tail" style:left="{t.left}%" style:width="{t.width}%" data-tail></span>
      {/if}
      {#if end.lethal !== undefined}
        <span class="lethal" style:left="{Math.max(0, Math.min(100, axis.x(end.lethal) * 100))}%" data-lethal-mark></span>
      {/if}
      {@render segValue(endDrawn, seconds(end.seconds))}
    </span>
    <span class={[VALUE]}>{seconds(end.seconds)}</span>
  </button>
</div>

<style>
  .bar-row {
    display: grid;
    width: 100%;
    grid-template-columns: 13rem minmax(0, 1fr) 5.5rem;
    align-items: center;
    column-gap: 0.625rem;
    row-gap: 0.125rem;
  }
  .bar-row:focus-visible {
    outline: 2px solid var(--color-accent);
    outline-offset: -2px;
  }
  .bar-row[data-pinned] {
    background: var(--color-row-selected);
  }
  .bar-row[data-lit] {
    background: color-mix(in srgb, var(--color-accent) 12%, transparent);
  }
  .result-row {
    margin-top: 0.25rem;
    border-top: 1px solid var(--color-line);
  }
  .bar-name {
    grid-area: 1 / 1;
    min-width: 0;
  }
  .bar-track {
    grid-area: 1 / 2;
    position: relative;
    height: 0.875rem;
  }
  .bar-value {
    grid-area: 1 / 3;
  }
  .bar-lever {
    grid-area: 2 / 1 / 3 / 4;
  }
  .fill,
  .ghost,
  .tail {
    position: absolute;
    border-radius: var(--radius-hair);
  }
  .fill {
    top: 0.125rem;
    bottom: 0.125rem;
  }
  .ghost {
    top: 0;
    bottom: 0;
    border: 1px dashed var(--color-text-3);
  }
  .tail {
    top: 0;
    bottom: 0;
    background: repeating-linear-gradient(135deg, var(--color-text-3) 0 2px, transparent 2px 5px);
    opacity: 0.8;
  }
  .break {
    position: absolute;
    top: 0;
    left: -0.125rem;
    font-family: var(--font-mono);
    font-size: var(--text-10);
    line-height: 1;
    color: var(--color-text-2);
  }
  .lethal {
    position: absolute;
    top: -0.125rem;
    bottom: -0.125rem;
    width: 0.125rem;
    background: var(--color-accent);
  }
  /* on the timeline's scale: the name in the timeline's label column, the track exactly under the plot */
  .aligned .bar-row {
    grid-template-columns: calc(var(--bar-gutter) - 0.5rem) var(--bar-plot) minmax(0, 1fr);
    column-gap: 0;
  }
  .aligned .bar-value {
    display: none;
  }
  .seg-value {
    position: absolute;
    top: 50%;
    transform: translateY(-50%);
    font-family: var(--font-mono);
    font-size: var(--text-11);
    white-space: nowrap;
    color: var(--color-text-2);
  }
  .seg-value.inside {
    color: var(--color-surface-1);
  }
  /* phones: name and value, then the bar, then the lever */
  @media (width < 40rem) {
    .aligned .bar-row {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .aligned .bar-value {
      display: block;
    }
    .aligned .bar-track {
      margin-left: calc(var(--bar-gutter) - 0.5rem);
      width: var(--bar-plot);
    }
    .seg-value {
      display: none;
    }
    .bar-row {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .bar-value {
      grid-area: 1 / 2;
    }
    .bar-track {
      grid-area: 2 / 1 / 3 / 3;
    }
    .bar-lever {
      grid-area: 3 / 1 / 4 / 3;
    }
  }
</style>
