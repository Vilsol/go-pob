<script lang="ts">
  import type { result } from '$lib/types';
  import Button from '$lib/design/Button.svelte';
  import type { TimeWindow } from './scale';
  import TrackRow from './TrackRow.svelte';
  import type { Group, Row } from './tracks';
  import type { Highlight, HoverSpan } from './types';

  type Props = {
    result: result.ResultPlain;
    fight: result.FightPlain;
    win: result.WindowPlain;
    view: TimeWindow;
    groups: Group[];
    constant: Row[];
    width: number;
    labelWidth: number;
    // the phone form: tracks as a list of name, number and a small bar
    list?: boolean;
    collapsed: string[];
    highlight?: Highlight;
    ontoggle: (group: string) => void;
    onhover?: (s: HoverSpan | undefined) => void;
  };
  let { result: r, fight, win, view, groups, constant, width, labelWidth, list = false, collapsed, highlight, ontoggle, onhover }: Props = $props();

  let showConstant = $state(false);

  const lit = (row: Row) => highlight?.tracks?.includes(row.id) ?? false;
  const stepsMax = $derived(Math.max(1e-9, ...groups.flatMap((g) => g.rows.filter((x) => x.kind === 'steps').map((x) => x.number))));
  // the small bar of the list form: uptime as it is, a stack maximum against the largest one shown
  const barOf = (row: Row) => (row.kind === 'intervals' ? row.number : row.kind === 'steps' ? row.number / stepsMax : undefined);
</script>

{#snippet label(row: Row)}
  <span class="name" title={row.label}>{row.label}</span>
  <span class="value" data-label-value={row.number}>{row.value}</span>
{/snippet}

<div class="tracks" style:--label="{labelWidth}px" data-tracks data-track-count={groups.reduce((n, g) => n + g.rows.length, 0)} data-list={list || undefined}>
  {#each groups as g (g.id)}
    {@const closed = collapsed.includes(g.id)}
    <div class="group" role="group" aria-label={g.label} data-group={g.id}>
      <button class="group-head" aria-expanded={!closed} onclick={() => ontoggle(g.id)} data-group-header={g.id} data-count={g.rows.length}>
        <span class="caret" aria-hidden="true">{closed ? '▸' : '▾'}</span>{g.label}<span class="count">{g.rows.length}</span>
      </button>
      {#if !closed}
        {#if list}
          <ul class="list">
            {#each g.rows as row (row.id)}
              {@const bar = barOf(row)}
              <li data-track={row.id} data-kind={row.kind}>
                {@render label(row)}
                {#if bar !== undefined}<span class="bar" aria-hidden="true"><span style:width="{Math.min(1, Math.max(0, bar)) * 100}%"></span></span>{/if}
              </li>
            {/each}
          </ul>
        {:else}
          {#each g.rows as row (row.id)}
            <div class="row" class:lit={lit(row)} data-track={row.id} data-group={row.group} data-kind={row.kind} data-lit={lit(row) || undefined}>
              <div class="label">{@render label(row)}</div>
              <TrackRow {row} result={r} {fight} {win} {view} {width} spans={lit(row) ? highlight?.spans : undefined} {onhover} />
            </div>
          {/each}
        {/if}
      {/if}
    </div>
  {/each}

  {#if constant.length}
    <div class="group" role="group" aria-label="Constant" data-group="constant">
      <div class="constant" data-constant data-count={constant.length}>
        <span class="group-title">Constant ({constant.length})</span>
        <span class="names">{constant.map((c) => c.label).join(', ')}</span>
        <span class="note">unchanged throughout</span>
        <Button size="2xs" variant="ghost" aria-expanded={showConstant} onclick={() => (showConstant = !showConstant)} data-constant-toggle
          >{showConstant ? 'Hide' : 'Show'}</Button>
      </div>
      {#if showConstant}
        {#each constant as row (row.id)}
          <div class="row" data-track={row.id} data-group="constant" data-kind={row.kind}>
            <div class="label">{@render label(row)}</div>
            {#if list}<span></span>{:else}<TrackRow {row} result={r} {fight} {win} {view} {width} {onhover} />{/if}
          </div>
        {/each}
      {/if}
    </div>
  {/if}
</div>

<style>
  .tracks {
    display: flex;
    flex-direction: column;
    font-size: var(--text-12);
  }
  .group-head {
    border: 0;
    background: none;
    cursor: pointer;
    display: flex;
    align-items: center;
    gap: 0.375rem;
    width: 100%;
    padding: 0.125rem 0;
    color: var(--color-text-3);
    font-size: var(--text-11);
    letter-spacing: var(--tracking-caps);
    text-transform: uppercase;
    text-align: left;
  }
  .group-head:hover {
    color: var(--color-text);
  }
  .count {
    font-family: var(--font-mono);
    color: var(--color-text-4);
  }
  .row {
    display: grid;
    grid-template-columns: var(--label) 1fr;
    align-items: center;
    min-height: 18px;
  }
  .row.lit {
    background: var(--color-hl);
  }
  .label {
    display: flex;
    gap: 0.375rem;
    align-items: baseline;
    min-width: 0;
    padding-right: 0.5rem;
  }
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--color-text-2);
  }
  .value {
    margin-left: auto;
    font-family: var(--font-mono);
    font-size: var(--text-11);
    color: var(--color-text);
    white-space: nowrap;
  }
  .constant {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-width: 0;
    color: var(--color-text-3);
  }
  .group-title {
    font-size: var(--text-11);
    letter-spacing: var(--tracking-caps);
    text-transform: uppercase;
    white-space: nowrap;
  }
  .names {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--color-text-2);
  }
  .note {
    white-space: nowrap;
  }
  .list {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }
  .list li {
    display: grid;
    grid-template-columns: 1fr auto 4rem;
    gap: 0.5rem;
    align-items: center;
  }
  .bar {
    height: 6px;
    background: var(--color-track);
    border-radius: var(--radius-hair);
  }
  .bar span {
    display: block;
    height: 100%;
    background: var(--color-better);
    border-radius: var(--radius-hair);
  }
</style>
