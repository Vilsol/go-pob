<script lang="ts">
  import { tick } from 'svelte';
  import type { api } from '$lib/types';
  import type { BoardRow } from '../run/store';
  import Button from '$lib/design/Button.svelte';
  import Menu from '$lib/design/Menu.svelte';
  import type { MenuItem } from '$lib/design/menu';
  import Sourced from '../ui/Sourced.svelte';
  import { cardChange, cardFigure, cardMeta, cardName, cardProgress, cardStateLine } from './card';

  // one saved encounter (or the Config page's unsaved enemy) in the strip: its name, leading figure, change and one meta
  // line, the run state in place of the meta line, a pencil that opens the setup drawer and a menu for the rest
  type Props = {
    row: BoardRow;
    selected: boolean;
    // the other config sets a saved encounter can be copied to
    sets?: api.ConfigSetEncountersPlain[];
    // where the card sits among the saved ones, for a drag or Alt+arrow move; undefined when it cannot move
    order?: number;
    count?: number;
    onselect: () => void;
    onedit: () => void;
    onrun: () => void;
    onsave: () => void;
    onrename: (name: string) => void;
    onduplicate: () => void;
    oncopyto: (configSet: number) => void;
    ondelete: () => void;
    // from and to are positions among the saved cards
    onmove: (from: number, to: number) => void;
  };
  let { row, selected, sets = [], order, count = 0, onselect, onedit, onrun, onsave, onrename, onduplicate, oncopyto, ondelete, onmove }: Props = $props();

  const figure = $derived(cardFigure(row));
  const change = $derived(row.dimmed ? undefined : cardChange(row.change));
  const stateLine = $derived(cardStateLine(row));
  const meta = $derived(cardMeta(row));
  const progress = $derived(cardProgress(row));
  const name = $derived(cardName(row));

  let renaming = $state(false);
  let input = $state<HTMLInputElement>();
  const startRename = async () => {
    renaming = true;
    await tick();
    input?.select();
  };
  const finishRename = (keep: boolean) => {
    if (!renaming) return;
    renaming = false;
    const next = input?.value.trim() ?? '';
    if (keep && next && next !== row.encounter.Name) onrename(next);
  };

  const items = $derived<MenuItem[]>([
    { label: 'Run now', onselect: onrun },
    ...(row.saved
      ? [
          { label: 'Rename', onselect: () => void startRename() },
          { label: 'Duplicate', onselect: onduplicate },
          ...sets.map((s, i) => ({ label: s.Title, caption: i === 0 ? 'Copy to config set' : undefined, separator: i === 0, onselect: () => oncopyto(s.ID) })),
          { label: 'Delete', tone: 'down' as const, separator: true, onselect: ondelete }
        ]
      : [])
  ]);

  let over = $state(false);
</script>

<article
  class="enc-card"
  aria-current={selected ? 'true' : undefined}
  aria-label={name}
  draggable={order !== undefined && !renaming}
  ondragstart={(e: DragEvent) => {
    e.dataTransfer?.setData('application/x-ttk-card', String(order));
    if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move';
  }}
  ondragover={(e: DragEvent) => {
    if (order === undefined || !e.dataTransfer?.types.includes('application/x-ttk-card')) return;
    e.preventDefault();
    over = true;
  }}
  ondragleave={() => (over = false)}
  ondrop={(e: DragEvent) => {
    over = false;
    const from = Number(e.dataTransfer?.getData('application/x-ttk-card'));
    if (order === undefined || !Number.isInteger(from) || from === order) return;
    e.preventDefault();
    onmove(from, order);
  }}
  data-card={row.key}
  data-ttk={row.current?.Outcome === 'killed' ? row.current.DeadSeconds : undefined}
  data-kps={row.current?.KillsPerSecond || undefined}
  data-state={row.state}
  data-kind={row.summary.Kind}
  data-saved={row.saved}
  data-dimmed={row.dimmed}
  data-selected={selected}
  data-over={over || undefined}>
  <span class="enc-top">
    {#if renaming}
      <input
        bind:this={input}
        class="enc-rename"
        aria-label="Name of {name}"
        value={row.encounter.Name}
        onkeydown={(e: KeyboardEvent) => {
          if (e.key === 'Enter') finishRename(true);
          else if (e.key === 'Escape') {
            e.preventDefault();
            finishRename(false);
          }
        }}
        onblur={() => finishRename(true)}
        data-rename />
    {:else}
      <button
        type="button"
        class="enc-name"
        aria-pressed={selected}
        onclick={onselect}
        onkeydown={(e: KeyboardEvent) => {
          if (!e.altKey || order === undefined) return;
          const to = e.key === 'ArrowLeft' ? order - 1 : e.key === 'ArrowRight' ? order + 1 : -1;
          if (to < 0 || to >= count) return;
          e.preventDefault();
          onmove(order, to);
        }}
        data-select>{name}</button>
    {/if}
    <span class="enc-tools">
      {#if !row.saved}<Button size="2xs" variant="dashed" onclick={onsave} data-save-row>Save</Button>{/if}
      <button type="button" class="icon-btn" aria-label="Edit {name}" title="Edit encounter" onclick={onedit} data-edit-encounter>✎</button>
      <Menu label="{name} actions" {items} class="top-full mt-1 w-48">
        {#snippet trigger(attrs)}<button
            type="button"
            class="icon-btn"
            aria-label="More for {name}"
            title="Run, rename, duplicate, delete"
            {...attrs}
            data-card-menu>⋯</button
          >{/snippet}
      </Menu>
    </span>
  </span>
  <span class="enc-fig">
    <span class={['num', figure.tone && `is-${figure.tone}`]} data-figure={figure.text}
      >{figure.text}{#if figure.unit}&nbsp;<span class="unit">{figure.unit}</span>{/if}</span>
    {#if change}<span class={['num', `is-${change.tone}`]} data-card-change={row.change?.form}>{change.text}</span>{:else if row.state === 'stale'}<span
        class="num is-muted">stale</span
      >{/if}
  </span>
  {#if stateLine}
    <span class={['enc-meta', row.state === 'failed' && 'is-worse']} title={stateLine} data-state-line>{stateLine}</span>
  {:else}
    <Sourced source="{meta}: this encounter's own settings." go="Opens Edit encounter" onclick={onedit} class="enc-meta"><span data-meta>{meta}</span></Sourced>
  {/if}
  {#if row.state === 'running'}
    <span
      class="prog"
      role="progressbar"
      aria-label="Running {name}"
      aria-valuemin={0}
      aria-valuemax={progress === undefined ? undefined : 1}
      aria-valuenow={progress}
      data-progress={progress}
      ><i class={[progress === undefined && 'pulse']} style:width={progress === undefined ? undefined : `${progress * 100}%`}></i></span>
  {/if}
</article>

<style>
  .enc-card {
    position: relative;
    display: grid;
    flex: 0 0 auto;
    grid-template-columns: minmax(0, 1fr);
    align-content: center;
    gap: 2px;
    min-width: 168px;
    max-width: 15rem;
    padding: calc(var(--spacing) * 1.5) calc(var(--spacing) * 3);
    overflow: hidden;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-soft);
    background: var(--color-tile);
  }
  .enc-card:hover {
    border-color: var(--color-line-strong);
    background: var(--color-hl);
  }
  .enc-card[aria-current='true'] {
    border-color: var(--color-ttk);
    background: var(--color-sel);
  }
  .enc-card[data-dimmed='true'] .enc-name {
    color: var(--color-text-soft);
  }
  .enc-card[data-saved='false'] {
    border-style: dashed;
  }
  .enc-card[data-over] {
    outline: 1px dashed var(--color-ttk);
    outline-offset: 1px;
  }
  .enc-top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: calc(var(--spacing) * 2);
    min-width: 0;
  }
  /* the name is the card's button: its box covers the card, the tools sit above it */
  .enc-name {
    min-width: 0;
    overflow: hidden;
    padding: 0;
    border: 0;
    background: none;
    color: var(--color-text);
    font: inherit;
    font-weight: 600;
    text-align: left;
    text-overflow: ellipsis;
    white-space: nowrap;
    cursor: pointer;
  }
  .enc-name::after {
    content: '';
    position: absolute;
    inset: 0;
  }
  .enc-name:focus-visible {
    outline: none;
  }
  .enc-name:focus-visible::after {
    border-radius: var(--radius-soft);
    outline: 2px solid var(--color-accent);
    outline-offset: -2px;
  }
  .enc-rename {
    min-width: 0;
    flex: 1;
    padding: 0 4px;
    border: 1px solid var(--color-line-strong);
    border-radius: 3px;
    background: var(--color-well);
    color: var(--color-text);
    font: inherit;
    font-weight: 600;
  }
  .enc-tools {
    position: relative;
    z-index: 1;
    display: flex;
    flex: none;
    align-items: center;
    gap: 2px;
  }
  .icon-btn {
    display: inline-grid;
    place-items: center;
    width: 18px;
    height: 18px;
    padding: 0;
    border: 1px solid var(--color-line);
    border-radius: 4px;
    background: none;
    color: var(--color-text-3);
    font: 600 var(--text-11) / 1 var(--font-sans);
    cursor: pointer;
  }
  .icon-btn:hover,
  .icon-btn:focus-visible {
    border-color: var(--color-text-soft);
    color: var(--color-text);
  }
  .enc-fig {
    display: flex;
    align-items: baseline;
    gap: calc(var(--spacing) * 3);
    min-width: 0;
    line-height: 18px;
    white-space: nowrap;
  }
  .num {
    font-family: var(--font-mono);
    font-size: var(--text-15);
    font-variant-numeric: tabular-nums;
    font-weight: 600;
  }
  .unit {
    color: var(--color-text-3);
    font-weight: 400;
  }
  .is-ttk {
    color: var(--color-ttk);
  }
  .is-better {
    color: var(--color-better);
  }
  .is-worse {
    color: var(--color-worse);
  }
  .is-muted {
    color: var(--color-text-3);
  }
  .enc-card :global(.enc-meta) {
    position: relative;
    z-index: 1;
    display: block;
    justify-self: start;
    line-height: 14px;
    max-width: 100%;
    overflow: hidden;
    color: var(--color-text-2);
    font-size: var(--text-11);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .enc-card :global(.enc-meta.is-worse) {
    color: var(--color-worse);
  }
  /* the progress runs along the card's foot, so a running card keeps its height */
  .prog {
    position: absolute;
    right: 0;
    bottom: 0;
    left: 0;
    height: 3px;
    background: var(--color-track);
  }
  .prog > i {
    display: block;
    height: 100%;
    background: var(--color-ttk);
  }
  .prog > i.pulse {
    width: 33%;
    animation: pulse 1.2s ease-in-out infinite alternate;
  }
  @keyframes pulse {
    to {
      opacity: 0.35;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .prog > i.pulse {
      animation: none;
    }
  }
</style>
