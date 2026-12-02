<script lang="ts">
  import type { result } from '$lib/types';
  import Button from '$lib/design/Button.svelte';
  import Sourced from '../ui/Sourced.svelte';
  import HitTable from '../timeline/HitTable.svelte';
  import { poolText, type At, type Value } from '../timeline/at';
  import { damageText, hitsText, percentText, timeText } from '../timeline/format';
  import type { Row } from '../timeline/tracks';
  import type { Selection } from '../timeline/types';
  import { summaryOf } from './summary';

  // the inspector's first block: the state at the cursor while the pointer is on the axis (or the keyboard holds the
  // cursor), else the selected window's totals, else the whole fight's
  type Props = {
    result: result.ResultPlain;
    fight: result.FightPlain;
    win: result.WindowPlain;
    rows: Row[];
    at?: At;
    values?: ReadonlyMap<string, Value | undefined>;
    selection?: Selection;
    // the worker's answer for the selection; until it lands the totals wait
    brushed?: result.WindowPlain;
    onstate?: (state: number) => void;
  };
  let { result: r, fight, win, rows, at, values, selection, brushed, onstate }: Props = $props();

  let hits = $state(false);
  const pool = $derived(fight.PoolDamage > 0 ? fight.PoolDamage : 1);
  const span = (a: number, b: number) => `${timeText(a).replace(/ s$/, '')} – ${timeText(b)}`;
  // the shell drops its answer whenever the selection changes, so an answer present is this selection's
  const summary = $derived(selection ? (brushed ? summaryOf(r, fight, rows, brushed, selection) : undefined) : summaryOf(r, fight, rows));
  const flatLabel = $derived(r.Reference.SidebarLabel || 'sidebar DPS');
  const owned = (row: Row) => r.Owned?.find((o) => o.Simulated && o.Track === row.id);
  const sourceOf = (row: Row) => {
    const o = owned(row);
    if (o) return `Simulated here, hit by hit. Config says ${o.ConfigValue} (${o.ConfigOption}); that value is not used in this fight.`;
    if (row.kind === 'enemy') return 'Phases and immune windows come from the boss sheet; low life and cull follow the pool.';
    return undefined;
  };
</script>

{#snippet title(label: string, figure: string, data: number)}
  <div class="insp-title"><span class="label">{label}</span><span class="num fig" data-readout-figure={data}>{figure}</span></div>
{/snippet}

{#snippet value(v: Value | undefined)}
  {#if v}<span class={['num', v.tone]}>{v.value}</span>{#if v.unit}&nbsp;<span class="unit">{v.unit}</span>{/if}{:else}<span class="unit">–</span>{/if}
{/snippet}

<section
  class="readout"
  aria-label="Readout"
  aria-live="polite"
  data-readout={at ? 'cursor' : selection ? 'selection' : 'totals'}
  data-t={at?.t}
  data-selection-start={selection?.start}
  data-selection-end={selection?.end}>
  {#if at}
    {@render title('At cursor', timeText(at.t), at.t)}
    <dl class="kv">
      {#if at.pool}
        {@const pt = poolText(at.pool.pool, pool)}
        <div data-item="pool" data-value={at.pool.pool}>
          <dt>Pool</dt>
          <dd>
            <Sourced source="The enemy's pool from this encounter: its life and any barrier, from the game tables."
              ><span class="num">{pt.value}</span>&nbsp;<span class="unit">{pt.unit}</span></Sourced>
          </dd>
        </div>
        <div data-item="pending" data-value={at.pool.pending}>
          <dt>Pending</dt>
          <dd>
            <Sourced source="Damage already committed that has not landed yet, such as a poison's remaining damage. Simulated in this fight."
              ><span class="num ttl">{percentText(at.pool.pending / pool)}</span></Sourced>
          </dd>
        </div>
      {/if}
      {#if at.hit}
        <div data-item="hit" data-value={at.hit.n}>
          <dt>Hit</dt>
          <dd><span class="num">{hitsText(at.hit.n)}</span>&nbsp;<span class="unit">of {hitsText(at.hit.of)}</span></dd>
        </div>
      {/if}
      {#if at.perHit !== undefined}
        <div data-item="per-hit" data-value={at.perHit}>
          <dt>Per hit</dt>
          <dd>
            <Sourced
              source="Calcs: the average hit in the state the fight is in at this moment."
              go="Opens the visited state"
              onclick={at.state !== undefined && onstate ? () => onstate(at.state!) : undefined}><span class="num">{damageText(at.perHit)}</span></Sourced>
          </dd>
        </div>
      {/if}
      {#if at.pace !== undefined}
        <div data-item="pace" data-value={at.pace}>
          <dt>Pace vs flat</dt>
          <dd>
            <Sourced source="The damage rate here over the flat rate, which is pool / {flatLabel}."
              ><span class={['num', at.pace >= 1 ? 'better' : 'worse']}>{percentText(at.pace)}</span></Sourced>
          </dd>
        </div>
      {/if}
      {#each rows.filter((x) => x.kind !== 'pace') as row (row.id)}
        {@const v = values?.get(row.id)}
        <div data-item="track:{row.id}" data-value={v?.data}>
          <dt>{row.full ?? row.label}</dt>
          <dd>
            {#if sourceOf(row)}<Sourced source={sourceOf(row)}>{@render value(v)}</Sourced>{:else}{@render value(v)}{/if}
          </dd>
        </div>
      {/each}
    </dl>
    <div class="actions">
      {#if at.n >= 0 && at.state !== undefined}
        <Button size="2xs" onclick={() => onstate?.(at.state!)} data-state={at.state} data-state-n={at.n + 1} data-state-m={at.m}
          >State {at.n + 1} of {at.m}</Button>
      {/if}
      <Button size="2xs" aria-expanded={hits} onclick={() => (hits = !hits)} data-hits-table>Hits table</Button>
    </div>
  {:else}
    {@const a = selection?.start ?? 0}
    {@const b = selection?.end ?? (fight.Killed ? fight.DeadSeconds : fight.EndSeconds)}
    {@render title(selection ? `${selection.name ? `${selection.name} · ` : 'Selected · '}${span(a, b)}` : 'Whole fight', timeText(b - a), b - a)}
    {#if summary}
      <dl class="kv">
        <div data-item="dealt" data-value={summary.dealt}>
          <dt>Damage dealt</dt>
          <dd><Sourced source="The sum of the ledger's sources inside this window."><span class="num">{damageText(summary.dealt)}</span></Sourced></dd>
        </div>
        <div data-item="share" data-value={summary.share}>
          <dt>Share of the pool</dt>
          <dd><span class="num">{percentText(summary.share)}</span></dd>
        </div>
        <div data-item="hits" data-value={summary.hits}>
          <dt>Hits · all skills</dt>
          <dd>
            <Sourced
              source="Every hit in this fight: the main skill's on each enemy it reaches, and every other skill's, minions' included. The headline's hits to kill count the main skill's alone."
              ><span class="num">{hitsText(summary.hits)}</span></Sourced>
          </dd>
        </div>
        {#if summary.pace !== undefined}
          <div data-item="pace" data-value={summary.pace}>
            <dt>Pace vs flat, mean</dt>
            <dd>
              <Sourced source="The mean of the pace over the window. The flat rate is pool / {flatLabel}."
                ><span class={['num', summary.pace >= 1 ? 'better' : 'worse']}>{percentText(summary.pace)}</span></Sourced>
            </dd>
          </div>
        {/if}
        {#each summary.tracks as t (t.row.id)}
          <div data-item="track:{t.row.id}" data-value={t.value}>
            <dt>{t.row.full ?? t.row.label}{t.kind === 'uptime' ? ' up' : ', peak'}</dt>
            <dd>
              {#if sourceOf(t.row)}<Sourced source={sourceOf(t.row)}
                  ><span class="num">{t.kind === 'uptime' ? percentText(t.value) : hitsText(t.value)}</span></Sourced
                >{:else}<span class="num">{t.kind === 'uptime' ? percentText(t.value) : hitsText(t.value)}</span>{/if}
            </dd>
          </div>
        {/each}
        <div data-item="immune" data-value={summary.immune}>
          <dt>Immune</dt>
          <dd>
            {#if summary.immune > 0}<Sourced source="The immune and guarded windows come from the boss sheet."
                ><span class="num">{timeText(summary.immune).replace(/ s$/, '')}</span>&nbsp;<span class="unit">s</span></Sourced
              >{:else}<span class="unit">none</span>{/if}
          </dd>
        </div>
      </dl>
    {:else}
      <p class="unit" data-readout-waiting>Asking for the window…</p>
    {/if}
    <div class="actions">
      <Button size="2xs" aria-expanded={hits} onclick={() => (hits = !hits)} data-hits-table>Hits table</Button>
    </div>
  {/if}
  {#if hits}<HitTable result={r} {fight} {win} />{/if}
</section>

<style>
  .readout {
    display: flex;
    flex-direction: column;
    gap: calc(var(--spacing) * 3);
    min-width: 0;
  }
  .insp-title {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: calc(var(--spacing) * 2);
    min-width: 0;
  }
  .label {
    overflow: hidden;
    color: var(--color-text-3);
    font-size: var(--text-11);
    letter-spacing: 0.06em;
    text-overflow: ellipsis;
    text-transform: uppercase;
    white-space: nowrap;
  }
  .fig {
    font-size: var(--text-15);
  }
  .kv {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin: 0;
  }
  .kv > div {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    column-gap: calc(var(--spacing) * 3);
  }
  .kv dt {
    overflow: hidden;
    color: var(--color-text-3);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .kv dd {
    margin: 0;
    text-align: right;
    white-space: nowrap;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: calc(var(--spacing) * 2);
  }
  .num {
    font-family: var(--font-mono);
    font-variant-numeric: tabular-nums;
    font-weight: 600;
  }
  .unit {
    color: var(--color-text-3);
    font-weight: 400;
  }
  .better {
    color: var(--color-better);
  }
  .worse {
    color: var(--color-worse);
  }
  .ttk {
    color: var(--color-ttk);
  }
  .ttl {
    color: var(--color-ttl);
  }
</style>
