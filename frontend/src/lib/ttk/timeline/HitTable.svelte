<script lang="ts">
  import type { result } from '$lib/types';
  import { damageText, hitsText, percentText, timeText } from './format';

  // the readout of a short kill: one row per hit of the fight shown
  type Props = { result: result.ResultPlain; fight: result.FightPlain; form?: 'panel' | 'strip' | 'sheet' };
  let { result: r, fight, form = 'panel' }: Props = $props();

  const win = $derived(fight.Overview);
  const marks = $derived(win.HitMarks && win.HitMarks.length === win.HitCount ? win.HitMarks : undefined);
  const pool = $derived(fight.PoolDamage > 0 ? fight.PoolDamage : 1);
  const kinds = $derived(r.Pack?.Kinds);
</script>

<aside class="hits {form}" aria-label="Hits of this fight" data-readout="hits" data-form={form}>
  {#if marks}
    <table>
      <thead>
        <tr
          ><th scope="col">Time</th><th scope="col">Skill</th>{#if kinds}<th scope="col">Enemy</th>{/if}<th scope="col">Damage</th><th scope="col">Hit</th><th
            scope="col">Pool left</th
          ></tr>
      </thead>
      <tbody>
        {#each marks as h, i (i)}
          <tr data-hit-row={h.Ordinal} data-t={h.TimeSeconds} data-kind={h.Kind} data-damage={h.Damage} data-pool={h.PoolDamage}>
            <td class="num">{timeText(h.TimeSeconds)}</td>
            <td>{r.Rotation?.[h.Skill]?.Skill ?? `Skill ${h.Skill + 1}`}</td>
            {#if kinds}<td class="num">{h.Enemy + 1}</td>{/if}
            <td class="num">{damageText(h.Damage)}</td>
            <td class="kind {h.Kind}">{h.Kind}</td>
            <td class="num">{percentText(h.PoolDamage / pool)}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  {:else}
    <p data-hits-unlisted={win.HitCount}>{hitsText(win.HitCount)} hits; zoom in to list them.</p>
  {/if}
</aside>

<style>
  .hits {
    min-width: 0;
    padding: 0.5rem 0.625rem;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-soft);
    background: var(--color-surface-1);
    font-size: var(--text-12);
    overflow-x: auto;
  }
  .hits.panel {
    width: 18rem;
    flex: none;
    align-self: flex-start;
    max-height: 22rem;
    overflow-y: auto;
  }
  .hits.sheet {
    position: fixed;
    inset: auto 0 0 0;
    z-index: 30;
    max-height: 50dvh;
    overflow-y: auto;
  }
  table {
    border-collapse: collapse;
    width: 100%;
  }
  th {
    color: var(--color-text-3);
    font-weight: 400;
    text-align: left;
    padding-right: 0.5rem;
  }
  td {
    padding: 0.0625rem 0.5rem 0.0625rem 0;
    white-space: nowrap;
  }
  .num {
    font-family: var(--font-mono);
    text-align: right;
  }
  .kind.crit {
    color: var(--color-accent);
  }
  .kind.miss {
    color: var(--color-text-4);
  }
</style>
