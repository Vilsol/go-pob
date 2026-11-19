<script lang="ts">
  import type { result } from '$lib/types';
  import Button from '$lib/design/Button.svelte';
  import { damageText, hitsText, percentText, timeText } from './format';
  import { columnAt, pointAt, stateAt, stepAt } from './series';
  import type { Row } from './tracks';

  type Props = {
    result: result.ResultPlain;
    fight: result.FightPlain;
    win: result.WindowPlain;
    rows: Row[];
    cursor?: number;
    // beside the plot, under it as a two-line strip, or as a bottom sheet on a phone
    form?: 'panel' | 'strip' | 'sheet';
    onstate?: (state: number) => void;
    onclose?: () => void;
  };
  let { result: r, fight, win, rows, cursor, form = 'panel', onstate, onclose }: Props = $props();

  type Item = { key: string; label: string; value: string; data?: number | string };

  const pool = $derived(fight.PoolDamage > 0 ? fight.PoolDamage : 1);
  const flat = $derived(fight.Dead.SidebarDPS > 0 ? fight.PoolDamage / fight.Dead.SidebarDPS : 0);

  const totals = $derived.by((): Item[] => {
    const out: Item[] = fight.Killed
      ? [
          { key: 'ttk', label: 'TTK', value: timeText(fight.DeadSeconds), data: fight.DeadSeconds },
          { key: 'ttl', label: 'TTL', value: timeText(fight.LethalSeconds), data: fight.LethalSeconds }
        ]
      : [{ key: 'cap', label: 'Not killed in', value: timeText(fight.EndSeconds), data: fight.EndSeconds }];
    out.push(
      { key: 'pool', label: 'Pool', value: damageText(fight.PoolDamage), data: fight.PoolDamage },
      { key: 'flat', label: 'Pool / DPS', value: timeText(flat), data: flat },
      { key: 'actions', label: 'Actions', value: hitsText(fight.Actions), data: fight.Actions },
      { key: 'hits', label: 'Hits', value: hitsText(fight.Hits), data: fight.Hits }
    );
    if (!fight.Killed) out.push({ key: 'left', label: 'Pool left', value: damageText(fight.EndPoolDamage), data: fight.EndPoolDamage });
    for (const row of rows)
      if (row.kind !== 'pace' && row.kind !== 'enemies') out.push({ key: `track:${row.id}`, label: row.label, value: row.value, data: row.number });
    return out;
  });

  const at = $derived.by(() => {
    if (cursor === undefined) return undefined;
    const t = cursor;
    const col = columnAt(win, t);
    const items: Item[] = [];
    const listed = win.HitMarks && win.HitMarks.length === win.HitCount ? win.HitMarks : undefined;
    if (listed) {
      let n = 0;
      for (const h of listed) if (h.TimeSeconds <= t + 1e-9) n = h.Ordinal;
      items.push({ key: 'hit', label: 'Hit', value: n ? `${hitsText(n)} of ${hitsText(fight.Hits)}` : 'before the first hit', data: n });
    } else if (col >= 0) {
      const n = (win.Skills ?? []).reduce((sum, s) => sum + (s.Hits?.[col] ?? 0) + (s.Crits?.[col] ?? 0) + (s.Misses?.[col] ?? 0), 0);
      items.push({ key: 'column-hits', label: 'Hits', value: `${hitsText(n)} in this column`, data: n });
    }
    const p = pointAt(win.Points, t);
    const poolNow = p ? p.PoolDamage : col >= 0 ? win.PoolMinDamage?.[col] : undefined;
    const pending = p
      ? p.PendingDamage
      : col >= 0 && win.PoolMinDamage && win.CommittedMinDamage
        ? win.PoolMinDamage[col] - win.CommittedMinDamage[col]
        : undefined;
    if (poolNow !== undefined) items.push({ key: 'pool', label: 'Pool', value: `${percentText(poolNow / pool)}, ${damageText(poolNow)}`, data: poolNow });
    if (pending !== undefined) items.push({ key: 'pending', label: 'Pending', value: `${percentText(pending / pool)}, ${damageText(pending)}`, data: pending });
    for (const row of rows) {
      const s = row.series;
      if (row.kind === 'steps') {
        const listedSteps = s?.Steps && s.Steps.length === s.ElementCount ? s.Steps : undefined;
        const v = listedSteps ? stepAt(listedSteps, t) : undefined;
        if (v !== undefined) items.push({ key: `track:${row.id}`, label: row.label, value: hitsText(Math.round(v * 10) / 10), data: v });
        else if (col >= 0 && s?.MaxValue) {
          const lo = s.MinValue?.[col] ?? s.MaxValue[col];
          const hi = s.MaxValue[col];
          items.push({ key: `track:${row.id}`, label: row.label, value: lo === hi ? hitsText(hi) : `${hitsText(lo)} to ${hitsText(hi)}`, data: hi });
        }
      } else if (row.kind === 'intervals') {
        const iv = s?.Intervals?.find((i) => t >= i.StartSeconds && t < i.EndSeconds);
        if (s?.Intervals && s.Intervals.length === s.ElementCount)
          items.push(
            iv
              ? {
                  key: `track:${row.id}`,
                  label: row.label,
                  value: `${iv.Label || 'up'}, ${timeText(iv.EndSeconds - t)} left${iv.ProbabilityFraction < 1 ? ` (${percentText(iv.ProbabilityFraction)} chance)` : ''}`,
                  data: iv.EndSeconds - t
                }
              : { key: `track:${row.id}`, label: row.label, value: 'down', data: 0 }
          );
        else if (col >= 0 && s?.CoverageFraction)
          items.push({
            key: `track:${row.id}`,
            label: row.label,
            value: `up ${percentText(s.CoverageFraction[col])} of the column`,
            data: s.CoverageFraction[col]
          });
      }
    }
    const state = stateAt(win, t);
    const calc = state !== undefined ? r.States?.[state]?.Calc : undefined;
    if (calc) items.push({ key: 'per-hit', label: 'Per hit', value: damageText(calc.HitDamage), data: calc.HitDamage });
    const pace = col >= 0 ? win.PaceFraction?.[col] : undefined;
    if (pace !== undefined) items.push({ key: 'rate', label: 'Rate', value: `${percentText(pace)} of reference`, data: pace });
    const visited = fight.Dead.States ?? [];
    const n = state === undefined ? -1 : visited.findIndex((u) => u.State === state);
    return { t, items, state, n, m: visited.length };
  });
</script>

<aside class="readout {form}" aria-label="Readout" aria-live="polite" data-readout={at ? 'cursor' : 'totals'} data-t={at?.t} data-form={form}>
  <div class="head">
    {#if at}<span>At <b data-readout-time={at.t}>{timeText(at.t)}</b></span>{:else}<span>Fight totals</span>{/if}
    {#if form === 'sheet' && onclose}<Button size="2xs" variant="ghost" onclick={onclose}>Close</Button>{/if}
  </div>
  <dl>
    {#each at ? at.items : totals as item (item.key)}
      <div class="item" data-item={item.key} data-value={item.data}>
        <dt>{item.label}</dt>
        <dd>{item.value}</dd>
      </div>
    {/each}
  </dl>
  {#if at && at.n >= 0 && at.state !== undefined}
    <Button size="2xs" onclick={() => onstate?.(at.state!)} data-state={at.state} data-state-n={at.n + 1} data-state-m={at.m}
      >State {at.n + 1} of {at.m}</Button>
  {/if}
  {#if !at && form === 'panel'}<p class="hint">Click the plot or focus it for the state at a time; arrows step, [ and ] jump to TTL and TTK.</p>{/if}
</aside>

<style>
  .readout {
    display: flex;
    flex-direction: column;
    gap: 0.375rem;
    min-width: 0;
    padding: 0.5rem 0.625rem;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-soft);
    background: var(--color-surface-1);
    font-size: var(--text-12);
  }
  .readout.panel {
    width: 13.5rem;
    flex: none;
    align-self: flex-start;
  }
  .readout.strip {
    flex-direction: row;
    flex-wrap: wrap;
    align-items: baseline;
    column-gap: 1rem;
  }
  .readout.sheet {
    position: fixed;
    inset: auto 0 0 0;
    z-index: 30;
    max-height: 50dvh;
    overflow-y: auto;
    border-radius: var(--radius-ovl) var(--radius-ovl) 0 0;
    padding-bottom: calc(0.5rem + env(safe-area-inset-bottom));
  }
  .head {
    display: flex;
    justify-content: space-between;
    color: var(--color-text-3);
  }
  .head b {
    color: var(--color-text);
    font-family: var(--font-mono);
  }
  dl {
    display: flex;
    flex-direction: column;
    gap: 0.125rem;
  }
  .strip dl {
    flex-direction: row;
    flex-wrap: wrap;
    column-gap: 1rem;
  }
  .item {
    display: flex;
    justify-content: space-between;
    gap: 0.5rem;
  }
  dt {
    color: var(--color-text-3);
    white-space: nowrap;
  }
  dd {
    font-family: var(--font-mono);
    white-space: nowrap;
  }
  .hint {
    color: var(--color-text-4);
    font-size: var(--text-11);
  }
</style>
