<script lang="ts">
  import type { result } from '$lib/types';
  import Button from '$lib/design/Button.svelte';
  import { tone } from '$lib/design/tone';
  import { holdable, largest } from './account';
  import { holdOf, leversOf, resultLevers, REASONS } from './levers';
  import { percent, seconds, signedSeconds } from './format';

  type Props = {
    result: result.ResultPlain;
    fight?: result.FightPlain;
    account: result.AccountPlain;
    // the pinned or hovered row; 'end' is the result row; undefined shows the largest levers
    focus?: { key: string; row?: result.CauseRowPlain; seconds: number; label: string };
    labelOf: (row: result.CauseRowPlain) => string;
    holds?: readonly result.HoldPlain[];
    holding?: readonly string[];
    onhold?: (cause: string) => void;
  };
  let { result: r, fight, account, focus, labelOf, holds, holding = [], onhold }: Props = $props();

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
  const span = $derived(account.EndSeconds - account.StartSeconds || 1);
  const at = (s: number) => ((s - account.StartSeconds) / span) * 100;
</script>

{#snippet gone(row: result.CauseRowPlain, own: number)}
  {@const h = holdOf(row.Cause, r.Holds, holds)}
  <div class="flex flex-col gap-0.5" data-hold={row.Cause}>
    <span class="text-11 font-semibold tracking-caps text-text-3 uppercase">If this were gone</span>
    {#if h}
      <span data-hold-saved={h.SavedSeconds} data-hold-killed={h.Killed}>
        {#if h.Killed}
          <span class={['toned font-mono', tone(h.SavedSeconds > 0 ? 'up' : h.SavedSeconds < 0 ? 'down' : 'muted')]}>{signedSeconds(-h.SavedSeconds)}</span>, by
          a re-run (dead at {seconds(h.DeadSeconds)}); the bar says {signedSeconds(own)}.
        {:else}
          Still not killed within the cap, by a re-run.
        {/if}
      </span>
    {:else if holding.includes(row.Cause)}
      <span role="status" class="note" data-hold-pending>Re-running without it…</span>
    {:else if onhold}
      <Button size="2xs" onclick={() => onhold(row.Cause)} data-hold-request={row.Cause}>Re-run without it</Button>
    {/if}
  </div>
{/snippet}

<aside class="flex min-w-0 flex-col gap-3 text-13" aria-label="Cause" data-cause-panel={focus?.key ?? 'largest'}>
  {#if focus?.row}
    {@const row = focus.row}
    <header class="flex items-baseline justify-between gap-2">
      <h3 class="text-14 font-semibold">{focus.label}</h3>
      <span class="font-mono">{row.Group === 'start' ? seconds(focus.seconds) : signedSeconds(focus.seconds)}</span>
    </header>
    {#if row.Parts?.length}
      <div role="table" aria-label="What the row is made of" class="flex flex-col">
        {#each row.Parts as p, i (i)}
          <div role="row" class="flex justify-between gap-2 border-b border-surface-2 py-0.5" data-part={p.Term} data-seconds={p.Seconds}>
            <span role="cell">{p.Label} <span class="note-sm">{termLabel[p.Term] ?? p.Term}</span></span>
            <span role="cell" class="font-mono">{signedSeconds(p.Seconds)}</span>
          </div>
        {/each}
      </div>
    {/if}
    {#if row.Spans?.length}
      <div class="flex flex-col gap-1" data-spans={row.Spans.length}>
        <span class="text-11 font-semibold tracking-caps text-text-3 uppercase">When it cost time{row.Repeats > 1 ? ` · ${row.Repeats} windows` : ''}</span>
        <div class="when" aria-hidden="true">
          {#each row.Spans as s, i (i)}
            <span style:left="{at(s.StartSeconds)}%" style:width="{at(s.EndSeconds) - at(s.StartSeconds)}%" data-span-mark={s.StartSeconds}></span>
          {/each}
        </div>
        <ul class="m-0 list-none p-0 text-12 text-text-2">
          {#each row.Spans as s, i (i)}
            <li data-span-start={s.StartSeconds} data-span-end={s.EndSeconds} data-reason={s.Reason}>
              {seconds(s.StartSeconds)} to {seconds(s.EndSeconds)}{s.Reason ? ` · ${REASONS[s.Reason] ?? s.Reason}` : ''}
            </li>
          {/each}
        </ul>
      </div>
    {/if}
    <div class="flex flex-col gap-1">
      <span class="text-11 font-semibold tracking-caps text-text-3 uppercase">Levers</span>
      <ul class="m-0 flex list-none flex-col gap-0.5 p-0 text-12" data-levers>
        {#each leversOf(r, fight, account, row) as l (l.id)}<li data-lever={l.id}>{l.text}</li>{:else}<li class="note">No lever for this row</li>{/each}
      </ul>
    </div>
    {#if holdable(row) && account.Basis !== 'window'}{@render gone(row, focus.seconds)}{/if}
  {:else if focus?.key === 'end'}
    <header class="flex items-baseline justify-between gap-2">
      <h3 class="text-14 font-semibold">{focus.label}</h3>
      <span class="font-mono">{seconds(focus.seconds)}</span>
    </header>
    <ul class="m-0 flex list-none flex-col gap-0.5 p-0 text-12" data-levers>
      {#each resultLevers(r) as l (l.id)}<li data-lever={l.id}>{l.text}</li>{:else}<li class="note">No lever for the result</li>{/each}
      {#if r.Ranged}
        <li data-lever="range">
          With every ranged input low {seconds(r.Ranged.AllLow.DeadSeconds)}, high {seconds(r.Ranged.AllHigh.DeadSeconds)}
        </li>
      {/if}
    </ul>
  {:else}
    <h3 class="text-14 font-semibold">Largest levers</h3>
    {#each top as row (row.Cause)}
      <div class="flex flex-col gap-1 border-b border-surface-2 pb-2" data-largest={row.Cause}>
        <div class="flex items-baseline justify-between gap-2">
          <span class="font-semibold">{labelOf(row)}</span><span class="font-mono">{signedSeconds(row.Seconds)}</span>
        </div>
        {#each leversOf(r, fight, account, row).slice(0, 2) as l (l.id)}<span class="text-12 text-text-2" data-lever={l.id}>{l.text}</span>{/each}
        {#if account.Basis !== 'window'}{@render gone(row, row.Seconds)}{/if}
      </div>
    {:else}
      <p class="note">No row took time that a change could win back.</p>
    {/each}
  {/if}
  {#if sampled}
    <p class="note-sm" data-averaged-note>
      Levers and re-runs use the averaged fight; these bars are a sampled fight{fight?.PercentileFraction
        ? ` at the ${percent(fight.PercentileFraction)} point`
        : ''}.
    </p>
  {/if}
</aside>

<style>
  .when {
    position: relative;
    height: 0.5rem;
    border-radius: var(--radius-hair);
    background: var(--color-track);
  }
  .when > span {
    position: absolute;
    top: 0;
    bottom: 0;
    background: var(--color-worse);
  }
</style>
