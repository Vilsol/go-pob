<script lang="ts">
  import type { result } from '$lib/types';
  import { TTK_TITLE } from '../run/headline';
  import { damageText, hitsText, percentText, timeText } from './format';
  import { ladderSlots, timeToX, type TimeWindow } from './scale';
  import { stepsPath } from './series';

  type Props = {
    result: result.ResultPlain;
    fight: result.FightPlain;
    view: TimeWindow;
    width: number;
    gutter: number;
  };
  let { result: r, fight, view, width, gutter }: Props = $props();

  const uid = $props.id();
  const x = (t: number) => gutter + timeToX(t, view, width);
  const right = $derived(gutter + width);
  const SLOT_H = 44;

  type Slot = { o: result.HitOutcomePlain; start: number; end: number; cum: number };
  const slotsOf = (h: result.HitsToKillPlain): Slot[] => {
    const outs = ladderSlots(h);
    let cum = 0;
    return outs.map((o, i) => {
      cum += o.ProbabilityFraction;
      const step = o.Seconds - (i ? outs[i - 1].Seconds : 0);
      return { o, start: o.Seconds, end: o.Seconds + step, cum };
    });
  };
  const modeOf = (h: result.HitsToKillPlain) =>
    (h.Outcomes ?? []).reduce<result.HitOutcomePlain | undefined>((m, o) => (!m || o.ProbabilityFraction > m.ProbabilityFraction ? o : m), undefined);

  const pack = $derived(r.Pack);
  const single = $derived(pack ? undefined : r.Hits);
  const slots = $derived(single ? slotsOf(single) : []);
  const pmax = (s: Slot[]) => Math.max(1e-12, ...s.map((sl) => sl.o.ProbabilityFraction));

  // the outcome rows: every slot, then the rest of the exact table folded into one line
  const outcomes = $derived(single?.Outcomes ?? []);
  let showAll = $state(false);
  const rest = $derived(outcomes.slice(slots.length));
  const restP = $derived(rest.reduce((a, o) => a + o.ProbabilityFraction, 0));

  // the expected fight's hits against the pool, with the overkill past it
  const levers = $derived(r.Levers);
  const overkill = $derived(r.Averaged?.Dead.OverkillDamage ?? 0);
  const pool = $derived(r.Averaged?.PoolDamage ?? fight.PoolDamage);
  const segments = $derived.by(() => {
    const cum = levers?.CumulativeDamage ?? [];
    if (!cum.length || !(pool > 0)) return [];
    const total = pool + overkill;
    const out: { label: string; damage: number; from: number; to: number; ofPool?: number; overkill?: boolean }[] = [];
    let prev = 0;
    cum.forEach((c, i) => {
      const n = (levers?.FirstHit ?? 1) + i;
      const label = i === 0 && n > 1 ? `hits 1 to ${hitsText(n)}` : `hit ${hitsText(n)}`;
      out.push({ label, damage: c - prev, from: prev / total, to: c / total, ofPool: c / pool });
      prev = c;
    });
    if (overkill > 0) out.push({ label: 'overkill', damage: overkill, from: prev / total, to: (prev + overkill) / total, overkill: true });
    return out;
  });
  const slack = $derived(levers?.SlackFraction ? levers.SlackFraction : undefined);
  const firstAction = $derived(slots[0]?.start ?? 0);
  const sidebar = $derived(r.Reference.SidebarDPS);
  const flat = $derived(sidebar > 0 ? pool / sidebar : 0);
</script>

{#snippet slotStrip(s: Slot[], kind: string)}
  {@const top = pmax(s)}
  <svg
    class="slots"
    width={right}
    height={SLOT_H + 14}
    viewBox="0 0 {right} {SLOT_H + 14}"
    role="img"
    aria-label="Hits to kill{kind ? ` for ${kind}` : ''}, on the time axis">
    <rect
      class="windup"
      fill="url(#{uid}-hatch)"
      x={x(0)}
      y="2"
      width={Math.max(0, x(s[0]?.start ?? 0) - x(0))}
      height={SLOT_H}
      data-windup
      data-t={s[0]?.start ?? 0}><title>The first action's wind-up: the first hit lands after {timeText(s[0]?.start ?? 0)}</title></rect>
    {#each s as slot (slot.o.Hits)}
      {@const h = (slot.o.ProbabilityFraction / top) * (SLOT_H - 12)}
      <g data-slot={slot.o.Hits} data-t={slot.o.Seconds} data-p={slot.o.ProbabilityFraction} data-cum={slot.cum}>
        <line class="slot-edge" x1={x(slot.start)} x2={x(slot.start)} y1="2" y2={SLOT_H + 2} />
        <rect class="slot-bar" x={x(slot.start) + 1} y={SLOT_H + 2 - h} width={Math.max(1, x(slot.end) - x(slot.start) - 2)} height={h} />
        <text class="slot-label" x={x(slot.start) + 3} y="11">{percentText(slot.cum)}</text>
        <title
          >Dead by hit {slot.o.Hits} at {timeText(slot.o.Seconds)}: {percentText(slot.cum)} of fights ({percentText(slot.o.ProbabilityFraction)} on this hit)</title>
      </g>
    {/each}
    <text class="axis-label" x={gutter - 4} y={SLOT_H / 2} text-anchor="end">{kind || 'Dead by'}</text>
  </svg>
{/snippet}

<section class="ladder" aria-label="Hit ladder" data-ladder={pack ? 'pack' : 'single'}>
  <svg width="0" height="0" class="defs" aria-hidden="true">
    <defs>
      <pattern id="{uid}-hatch" width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
        <line x1="0" y1="0" x2="0" y2="6" class="hatch-line" />
      </pattern>
    </defs>
  </svg>

  {#if single}
    {@const mode = modeOf(single)}
    <div class="summary" data-ladder-summary>
      {#if mode}<span
          >Hits to kill <b data-mode={mode.Hits} data-p={mode.ProbabilityFraction}>{hitsText(mode.Hits)} ({percentText(mode.ProbabilityFraction)})</b></span
        >{/if}
      <span>One-shot <b data-one-shot={single.OneShotFraction}>{percentText(single.OneShotFraction)}</b></span>
      <span>Expected <b data-expected={single.ExpectedHits}>{hitsText(single.ExpectedHits)} hits</b></span>
      {#if r.Averaged?.Killed}<span><abbr title={TTK_TITLE}>TTK</abbr> <b>{timeText(r.Averaged.DeadSeconds)}</b></span>{/if}
      {#if flat}<span>Pool / DPS <b data-flat={flat}>{timeText(flat)}</b></span>{/if}
      <span>First action <b data-first-action={firstAction}>{timeText(firstAction)}</b></span>
    </div>

    {#if segments.length}
      <div class="expected" data-expected-bar data-pool={pool} data-overkill={overkill}>
        <span class="row-label">Expected hit</span>
        <div class="bar">
          {#each segments as seg, i (i)}
            <span
              class="seg"
              class:overkill={seg.overkill}
              style:left="{seg.from * 100}%"
              style:width="{(seg.to - seg.from) * 100}%"
              data-segment={seg.label}
              data-damage={seg.damage}
              title="{seg.label}: {damageText(seg.damage)}">{seg.label}: {damageText(seg.damage)}</span>
          {/each}
        </div>
        <span></span>
        <div class="marks" aria-hidden="true">
          {#each segments.filter((seg) => seg.ofPool !== undefined) as seg, i (i)}
            <span style:left="{seg.to * 100}%" data-pool-mark={seg.ofPool}>{percentText(seg.ofPool!)}</span>
          {/each}
        </div>
      </div>
    {/if}

    {@render slotStrip(slots, '')}

    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div class="outcomes-scroll" role="region" aria-label="Hits to kill" tabindex="0">
      <table class="outcomes" data-outcomes={outcomes.length}>
        <caption class="sr-only">Hits to kill, exact</caption>
        <thead
          ><tr
            ><th scope="col">Hits</th><th scope="col">Time</th><th scope="col">Chance</th><th scope="col"><span class="sr-only">Bar</span></th><th scope="col"
              >What it takes</th
            ></tr
          ></thead>
        <tbody>
          {#each showAll ? outcomes : slots.map((s) => s.o) as o (o.Hits)}
            <tr data-outcome={o.Hits} data-t={o.Seconds} data-p={o.ProbabilityFraction}>
              <td>{hitsText(o.Hits)} {o.Hits === 1 ? 'hit' : 'hits'}</td>
              <td class="num">{timeText(o.Seconds)}</td>
              <td class="num">{percentText(o.ProbabilityFraction)}</td>
              <td><span class="pbar"><span style:width="{o.ProbabilityFraction * 100}%"></span></span></td>
              <td class="cond">{o.Condition}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if rest.length}
      <button class="more" onclick={() => (showAll = !showAll)} data-tail={rest.length} data-tail-p={restP}
        >{showAll ? 'Fewer outcomes' : `${rest.length} more outcomes, together ${percentText(restP)}`}</button>
    {/if}

    {#if levers?.Breakpoints?.length || slack !== undefined}
      <div class="breakpoints" data-breakpoints={levers?.Breakpoints?.length ?? 0}>
        <h4>Nearest breakpoints</h4>
        <ul>
          {#each levers?.Breakpoints ?? [] as b, i (i)}
            <li data-breakpoint={b.Label} data-from={b.FromSeconds} data-to={b.ToSeconds} data-kills={b.KillsFraction}>
              <span>{b.Label}</span><span class="num">{timeText(b.FromSeconds)} to {timeText(b.ToSeconds)} on {percentText(b.KillsFraction)} of kills</span>
            </li>
          {/each}
        </ul>
        {#if slack !== undefined}
          <p data-slack={slack}>Slack: you can lose {percentText(slack)} damage before the expected kill needs another hit.</p>
        {/if}
      </div>
    {/if}
  {:else if pack}
    <div class="summary" data-ladder-summary>
      <span>Pack of <b data-count={pack.Count}>{pack.Count}</b>, <b data-targets={pack.TargetsPerAction}>{pack.TargetsPerAction}</b> targets per action</span>
      <span>First action <b>{timeText(slotsOf(pack.Kinds![0].Hits)[0]?.start ?? 0)}</b></span>
    </div>
    {#each pack.Kinds ?? [] as k, i (i)}
      {@const ks = slotsOf(k.Hits)}
      {@const mode = modeOf(k.Hits)}
      <div class="kind" data-ladder-kind={k.Label} data-kind-count={k.Count} data-slots={ks.length}>
        <div class="kind-head">
          <b>{k.Label} ×{k.Count}</b>
          {#if mode}<span data-mode={mode.Hits} data-p={mode.ProbabilityFraction}>{hitsText(mode.Hits)} hits ({percentText(mode.ProbabilityFraction)})</span
            >{/if}
          <span>one-shot {percentText(k.Hits.OneShotFraction)}</span>
          <span>pool {damageText(k.PoolDamage)}</span>
        </div>
        {@render slotStrip(ks, k.Label)}
      </div>
    {/each}
    {@const aliveY = (v: number) => 4 + (1 - v / Math.max(1, pack.Count)) * 40}
    <svg class="slots" width={right} height="64" viewBox="0 0 {right} 64" role="img" aria-label="Enemies alive, and each enemy's lethal and death">
      <path
        class="alive"
        d={stepsPath(pack.Alive ?? [], fight.EndSeconds, x, aliveY)}
        data-alive
        data-count={pack.Count}
        data-steps={pack.Alive?.length ?? 0} />
      <text class="axis-label" x={gutter - 4} y="24" text-anchor="end">Alive</text>
      {#each pack.Enemies ?? [] as e, i (i)}
        <g data-enemy={i} data-kind={e.Kind} data-lethal={e.LethalSeconds} data-dead={e.DeadSeconds}>
          <circle class="enemy-lethal" cx={x(e.LethalSeconds)} cy={52 + (i % 3) * 4} r="2" />
          <path class="enemy-dead" d="M{x(e.DeadSeconds) - 2},{50 + (i % 3) * 4}l4,4m0,-4l-4,4" />
          <title>{pack.Kinds?.[e.Kind]?.Label ?? 'Enemy'} {i + 1}: TTL {timeText(e.LethalSeconds)}, TTK {timeText(e.DeadSeconds)}</title>
        </g>
      {/each}
    </svg>
  {/if}
</section>

<style>
  .ladder {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    font-size: var(--text-12);
  }
  .defs {
    position: absolute;
  }
  .hatch-line {
    stroke: var(--color-line-bright);
    stroke-width: 1.5;
  }
  .summary {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem 1.25rem;
    color: var(--color-text-3);
  }
  .summary b {
    color: var(--color-text);
    font-family: var(--font-mono);
    font-weight: 500;
  }
  .expected {
    display: grid;
    grid-template-columns: 7rem 1fr;
    align-items: center;
  }
  .row-label {
    color: var(--color-text-3);
  }
  .bar {
    position: relative;
    height: 1.25rem;
    background: var(--color-well);
    border-radius: var(--radius-xs);
  }
  .seg {
    position: absolute;
    top: 0;
    bottom: 0;
    overflow: hidden;
    padding: 0 0.25rem;
    border-right: 1px solid var(--color-ground);
    background: color-mix(in oklab, var(--color-better) 45%, var(--color-surface-2));
    color: var(--color-text);
    font-size: var(--text-11);
    line-height: 1.25rem;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .marks {
    position: relative;
    height: 0.875rem;
    color: var(--color-text-3);
    font-family: var(--font-mono);
    font-size: var(--text-10);
  }
  .marks span {
    position: absolute;
    transform: translateX(-100%);
    padding-right: 0.125rem;
  }
  .seg.overkill {
    background: var(--color-surface-3);
    color: var(--color-text-2);
  }
  .slots {
    display: block;
    overflow: visible;
    font-family: var(--font-mono);
    font-size: var(--text-10);
  }
  .windup {
    stroke: var(--color-line-strong);
  }
  .slot-edge {
    stroke: var(--color-line);
  }
  .slot-bar {
    fill: var(--color-better);
    opacity: 0.75;
  }
  .slot-label,
  .axis-label {
    fill: var(--color-text-3);
  }
  /* a column narrower than the table scrolls it sideways */
  .outcomes-scroll {
    max-width: 100%;
    overflow-x: auto;
  }
  .outcomes {
    border-collapse: collapse;
    width: max-content;
    max-width: 100%;
  }
  .outcomes th {
    color: var(--color-text-3);
    font-weight: 400;
    text-align: left;
    padding: 0 0.75rem 0.125rem 0;
  }
  .outcomes td {
    padding: 0.0625rem 0.75rem 0.0625rem 0;
    white-space: nowrap;
  }
  .num {
    font-family: var(--font-mono);
    text-align: right;
  }
  .cond {
    color: var(--color-text-3);
  }
  .pbar {
    display: block;
    width: 8rem;
    height: 6px;
    background: var(--color-track);
  }
  .pbar span {
    display: block;
    height: 100%;
    background: var(--color-better);
  }
  .more {
    border: 0;
    background: none;
    padding: 0;
    cursor: pointer;
    align-self: flex-start;
    color: var(--color-link);
    font-size: var(--text-12);
  }
  .breakpoints h4 {
    color: var(--color-text-3);
    font-size: var(--text-11);
    letter-spacing: var(--tracking-caps);
    text-transform: uppercase;
  }
  .breakpoints li {
    display: flex;
    gap: 1rem;
  }
  .kind-head {
    display: flex;
    gap: 1rem;
    color: var(--color-text-3);
  }
  .kind-head b {
    color: var(--color-text);
  }
  .alive {
    fill: none;
    stroke: var(--color-life);
    stroke-width: 1.25;
  }
  .enemy-lethal {
    fill: var(--color-accent);
  }
  .enemy-dead {
    stroke: var(--color-text);
  }
</style>
