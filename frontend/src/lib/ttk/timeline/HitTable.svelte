<script lang="ts">
  import type { result } from '$lib/types';
  import { damageText, hitsText, percentText, timeText } from './format';

  // one row per hit of the window shown, when the window lists them
  type Props = { result: result.ResultPlain; fight: result.FightPlain; win?: result.WindowPlain };
  let { result: r, fight, win: given }: Props = $props();

  const win = $derived(given ?? fight.Overview);
  const marks = $derived(win.HitMarks && win.HitMarks.length === win.HitCount ? win.HitMarks : undefined);
  const pool = $derived(fight.PoolDamage > 0 ? fight.PoolDamage : 1);
  const kinds = $derived(r.Pack?.Kinds);
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="hits" role="region" aria-label="Hits of this fight" tabindex="0" data-readout="hits">
  {#if marks}
    <table>
      <thead>
        <tr
          ><th scope="col">Time</th><th scope="col">Skill</th>{#if kinds}<th scope="col">Enemy</th>{/if}<th scope="col">Damage</th><th scope="col">Hit</th><th
            scope="col">Pool</th
          ></tr>
      </thead>
      <tbody>
        {#each marks as h, i (i)}
          <tr data-hit-row={h.Ordinal} data-t={h.TimeSeconds} data-kind={h.Kind} data-damage={h.Damage} data-pool={h.PoolDamage}>
            <td class="num">{timeText(h.TimeSeconds)}</td>
            <td class="name">{r.Rotation?.[h.Skill]?.Skill ?? `Skill ${h.Skill + 1}`}</td>
            {#if kinds}<td class="num">{h.Enemy + 1}</td>{/if}
            <td class="num">{damageText(h.Damage)}</td>
            <td class="kind {h.Kind}">{h.Kind}</td>
            <td class="num">{percentText(h.PoolDamage / pool)}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  {:else}
    <p class="unit" data-hits-unlisted={win.HitCount}>{hitsText(win.HitCount)} hits; zoom in to list them.</p>
  {/if}
</div>

<style>
  .hits {
    max-height: 16rem;
    overflow: auto;
    font-size: var(--text-12);
  }
  table {
    border-collapse: collapse;
    width: 100%;
  }
  th {
    position: sticky;
    top: 0;
    background: var(--color-tile);
    color: var(--color-text-3);
    font-size: var(--text-11);
    font-weight: 400;
    text-align: right;
    padding: 0 0 0.125rem 0.5rem;
  }
  th:nth-child(2) {
    text-align: left;
  }
  td {
    padding: 0.0625rem 0 0.0625rem 0.5rem;
    white-space: nowrap;
    text-align: right;
  }
  .name {
    max-width: 6rem;
    overflow: hidden;
    text-align: left;
    text-overflow: ellipsis;
  }
  .num {
    font-family: var(--font-mono);
  }
  .kind.crit {
    color: var(--color-ttk);
  }
  .kind.miss {
    color: var(--color-life);
  }
  .unit {
    color: var(--color-text-3);
  }
</style>
