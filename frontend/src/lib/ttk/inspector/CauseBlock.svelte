<script lang="ts">
  import type { result } from '$lib/types';
  import Button from '$lib/design/Button.svelte';
  import InfoDot from '../ui/InfoDot.svelte';
  import Sourced from '../ui/Sourced.svelte';
  import { holdable, largest } from '../account/account';
  import { holdOf, leversOf, resultLevers } from '../account/levers';
  import { percent, seconds, signedSeconds } from '../account/format';

  // the inspector's second block: the hovered or pinned cause, what it is made of, its levers and what a re-run without
  // it returns; with none, the causes that cost the most
  type Props = {
    result: result.ResultPlain;
    fight?: result.FightPlain;
    account: result.AccountPlain;
    // the pinned or hovered row; 'end' is the result row
    focus?: { key: string; row?: result.CauseRowPlain; seconds: number; label: string; pinned: boolean };
    labelOf: (row: result.CauseRowPlain) => string;
    holds?: readonly result.HoldPlain[];
    holding?: readonly string[];
    onhold?: (cause: string) => void;
    onzoom?: (row: result.CauseRowPlain) => void;
    onpin?: (row: result.CauseRowPlain) => void;
  };
  let { result: r, fight, account, focus, labelOf, holds, holding = [], onhold, onzoom, onpin }: Props = $props();

  const sampled = $derived(fight?.Kind === 'sampled');
  const termLabel: Record<string, string> = {
    sidebar: 'pool / sidebar DPS',
    enemy: 'this enemy',
    rotation: 'rotation',
    added: 'pool added',
    culled: 'pool culled',
    overkill: 'overkill',
    deficit: 'time lost',
    luck: 'luck'
  };
  const top = $derived(largest(account));
  const tone = (s: number, start = false) => (start ? '' : s > 0 ? 'worse' : s < 0 ? 'better' : '');
  const RERUN = 'A re-run of this encounter with this one cause held at its Config value.';
</script>

{#snippet title(label: string, figure: string, cls: string)}
  <div class="insp-title">
    <span class="label">{label}</span>
    <span class="num fig {cls}">{figure}</span>
  </div>
{/snippet}

<section class="cause" aria-label="Cause" data-cause-panel={focus?.key ?? 'largest'}>
  {#if focus?.row}
    {@const row = focus.row}
    {@const h = holdOf(row.Cause, r.Holds, holds)}
    {@render title(
      `${focus.pinned ? 'Pinned' : 'Hover'} · ${focus.label}`,
      row.Group === 'start' ? seconds(focus.seconds) : signedSeconds(focus.seconds),
      tone(focus.seconds, row.Group === 'start')
    )}
    <dl class="kv">
      {#each row.Parts ?? [] as p, i (i)}
        <div data-part={p.Term} data-seconds={p.Seconds}>
          <dt>{p.Label} <span class="unit">{termLabel[p.Term] ?? p.Term}</span></dt>
          <dd class="num">{signedSeconds(p.Seconds)}</dd>
        </div>
      {/each}
      {#if row.Spans?.length}
        <div data-spans={row.Spans.length}>
          <dt>Costs time in</dt>
          <dd><span class="num">{row.Spans.length}</span>&nbsp;<span class="unit">{row.Spans.length === 1 ? 'span' : 'spans'}</span></dd>
        </div>
      {/if}
      {#if holdable(row) && account.Basis !== 'window'}
        <div data-hold={row.Cause}>
          <dt>If this were gone</dt>
          <dd>
            {#if h}
              <span data-hold-saved={h.SavedSeconds} data-hold-killed={h.Killed}>
                {#if h.Killed}<Sourced source="{RERUN} Dead at {seconds(h.DeadSeconds)}; the row says {signedSeconds(focus.seconds)}."
                    ><span class="num {tone(-h.SavedSeconds)}">{signedSeconds(-h.SavedSeconds)}</span></Sourced
                  >{:else}<Sourced source={RERUN}><span class="unit">not killed</span></Sourced>{/if}
              </span>
            {:else if holding.includes(row.Cause)}
              <span role="status" class="unit" data-hold-pending>re-running…</span>
            {:else}
              <span class="unit">–</span>
            {/if}
          </dd>
        </div>
      {/if}
    </dl>
    <ul class="levers" data-levers>
      {#each leversOf(r, fight, account, row) as l (l.id)}<li data-lever={l.id}>{l.text}</li>{:else}<li class="unit">No lever for this row</li>{/each}
    </ul>
    <div class="actions">
      {#if holdable(row) && account.Basis !== 'window' && !h && !holding.includes(row.Cause) && onhold}
        <Button size="2xs" variant="primary" onclick={() => onhold(row.Cause)} data-hold-request={row.Cause}>Re-run without it</Button>
      {/if}
      {#if row.Spans?.length && onzoom}<Button size="2xs" onclick={() => onzoom(row)} data-zoom-to={row.Cause}>Zoom to it</Button>{/if}
    </div>
  {:else if focus?.key === 'end'}
    {@render title(`${focus.pinned ? 'Pinned' : 'Hover'} · ${focus.label}`, seconds(focus.seconds), '')}
    <ul class="levers" data-levers>
      {#each resultLevers(r) as l (l.id)}<li data-lever={l.id}>{l.text}</li>{:else}<li class="unit">No lever for the result</li>{/each}
      {#if r.Ranged}
        <li data-lever="range">With every ranged input low {seconds(r.Ranged.AllLow.DeadSeconds)}, high {seconds(r.Ranged.AllHigh.DeadSeconds)}</li>
      {/if}
    </ul>
  {:else}
    <div class="insp-title">
      <span class="label">Largest levers</span>
      {#if sampled}<span data-averaged-note
          ><InfoDot
            text="Levers and re-runs use the averaged fight; these rows are a sampled fight{fight?.PercentileFraction
              ? ` at the ${percent(fight.PercentileFraction)} point`
              : ''}." /></span
        >{/if}
    </div>
    <dl class="kv">
      {#each top as row (row.Cause)}
        <div data-largest={row.Cause}>
          <dt><button type="button" class="pick" onclick={() => onpin?.(row)}>{labelOf(row)}</button></dt>
          <dd class="num {tone(row.Seconds)}">{signedSeconds(row.Seconds)}</dd>
        </div>
      {:else}
        <p class="unit">No row took time that a change could win back.</p>
      {/each}
    </dl>
  {/if}
</section>

<style>
  .cause {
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
    white-space: nowrap;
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
  .levers {
    display: flex;
    flex-direction: column;
    gap: 2px;
    margin: 0;
    padding: 0;
    list-style: none;
    color: var(--color-text-2);
    font-size: var(--text-12);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: calc(var(--spacing) * 2);
  }
  .pick {
    max-width: 100%;
    overflow: hidden;
    padding: 0;
    border: 0;
    background: none;
    color: var(--color-text-soft);
    font: inherit;
    text-align: left;
    text-overflow: ellipsis;
    cursor: pointer;
  }
  .pick:hover {
    color: var(--color-text);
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
</style>
