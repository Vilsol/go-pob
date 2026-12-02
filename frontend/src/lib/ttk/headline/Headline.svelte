<script lang="ts" module>
  // where a headline figure's click goes: a detail tab, the bars of the fight panel, or the Calcs page
  export type HeadlineLink = 'distribution' | 'assumed' | 'simulated' | 'compare' | 'bars' | 'calcs';
</script>

<script lang="ts">
  import type { result } from '$lib/types';
  import type { BoardRow } from '../run/store';
  import type { Change } from '../run/change';
  import { headlineForm, TTK_TITLE, TTL_TITLE } from '../run/headline';
  import Stat from '../ui/Stat.svelte';
  import Sourced from '../ui/Sourced.svelte';
  import { amountText, deltaText, expectedHitsText, hitsText, percentText, ratioText, signedPercentText, timeText } from '../board/format';

  // the headline of the selected fight (section 7.4): one row of six figures, the same six slots in every form; every
  // number is a field of the result or its board summary, and an empty slot is a muted dash
  type Props = {
    // the selected board row; undefined before the page has a row
    row?: BoardRow;
    // the baseline's label, with the undo steps since it
    baselineLabel?: string;
    // which ranged bound the timeline draws; the other is its ghost line
    bound?: 'low' | 'high';
    onbound?: (bound: 'low' | 'high') => void;
    ongo?: (to: HeadlineLink) => void;
  };
  let { row, baselineLabel, bound = 'low', onbound, ongo }: Props = $props();

  const r = $derived(row?.result);
  const s = $derived(row?.current);
  const form = $derived(r ? headlineForm(r) : undefined);
  const fight = $derived(r?.Averaged);
  const ranged = $derived(r?.Ranged);
  const sampled = $derived(r?.Sampled);
  const exact = $derived(!!r?.Hits.Exact);
  const flat = $derived(s && s.FlatSeconds > 0 ? s.FlatSeconds : undefined);
  const long = $derived((fight?.EndSeconds ?? 0) > 60);
  const p = $derived(sampled?.Percentiles);
  const change = $derived<Change | undefined>(row?.dimmed ? undefined : row?.change);
  const likeliest = $derived(
    (r?.Hits.Outcomes ?? []).reduce<result.HitOutcomePlain | undefined>(
      (best, o) => (!best || o.ProbabilityFraction > best.ProbabilityFraction ? o : best),
      undefined
    )
  );
  const changeText = $derived.by(() => {
    const c = change;
    if (!c) return undefined;
    if (c.form === 'time') return deltaText(c.seconds).replace(/ s$/, '');
    if (c.form === 'inside') return '~0';
    if (c.form === 'hits') return `${c.hits > 0 ? '+' : c.hits < 0 ? '−' : ''}${expectedHitsText(Math.abs(c.hits))}`;
    return `now ${c.to === 'killed' ? 'killed' : 'not killed'}`;
  });
  const oneHit = $derived(r?.Hits.Outcomes?.find((o) => o.Hits === 1));
  const mainSkill = $derived(r?.Rotation?.find((e) => e.Role === 'main')?.Skill);
  // every sampled fight ended at the same time, as written: no strip to draw
  const still = $derived(!!p && timeText(p.P5Seconds) === timeText(p.P95Seconds));

  // movement is not modelled: said behind the time slot's info dot, more firmly over a long fight
  const movement = $derived(
    long || form === 'not-killed'
      ? 'Movement and dodging are not modelled. Over a fight this long, time spent moving and dodging outweighs any single cause below.'
      : 'Movement and dodging are not modelled.'
  );
  const go = (to: HeadlineLink) => () => ongo?.(to);
  const GO: Record<HeadlineLink, string> = {
    distribution: 'Opens the Distribution tab',
    assumed: 'Opens the Assumed tab',
    simulated: 'Opens the Simulated tab',
    compare: 'Opens the Compare tab',
    bars: 'Goes to the bars below',
    calcs: 'Opens Calcs'
  };

  const split = (t: string): [string, string | undefined] => (t.endsWith(' s') ? [t.slice(0, -2), 's'] : [t, undefined]);
  const DASH = '–';

  // the spread's bars: each bin's share of the tallest, the median's bin marked
  const bins = $derived(sampled?.Bins ?? []);
  const tallest = $derived(Math.max(1, ...bins.map((b) => b.Runs)));
  const medianBin = $derived(p ? bins.findIndex((b) => p.P50Seconds >= b.StartSeconds && p.P50Seconds <= b.EndSeconds) : -1);
</script>

{#snippet dash()}<span class="muted" data-empty-slot>{DASH}</span>{/snippet}

{#snippet notKilledSub()}
  {#if fight}pool left <span class="num" data-pool-left={fight.EndPoolDamage}>{amountText(fight.EndPoolDamage)}</span> of
    <span class="num">{amountText(fight.PoolDamage)}</span>{:else}{@render dash()}{/if}
{/snippet}
{#snippet likeliestSub()}
  {#if likeliest}<span class="num">{percentText(likeliest.ProbabilityFraction)}</span> of kills{:else}{@render dash()}{/if}
{/snippet}
{#snippet packSub()}
  <span class="num">{r?.Pack?.Count}</span> enemies
{/snippet}
{#snippet ttkSub()}
  {#if ranged}
    {@const input = ranged.Inputs?.[0]}
    <span class="range" data-bound={bound} data-range-low={ranged.AllLow.DeadSeconds} data-range-high={ranged.AllHigh.DeadSeconds}
      ><button
        type="button"
        class="bound"
        aria-pressed={bound === 'low'}
        title="The timeline draws the low bound; the other is a ghost line"
        onclick={() => onbound?.('low')}
        data-bound-pick="low">{timeText(ranged.AllLow.DeadSeconds).replace(/ s$/, '')}</button
      >&nbsp;–&nbsp;<button
        type="button"
        class="bound"
        aria-pressed={bound === 'high'}
        title="The timeline draws the high bound; the other is a ghost line"
        onclick={() => onbound?.('high')}
        data-bound-pick="high">{timeText(ranged.AllHigh.DeadSeconds).replace(/ s$/, '')}</button
      >{#if input}&nbsp;·&nbsp;<Sourced
          source="Low and high result of {ranged.Inputs?.length} ranged {ranged.Inputs?.length === 1
            ? 'input'
            : 'inputs'}; the widest: {input.Label}, {input.Why}."
          go={GO.assumed}
          onclick={go('assumed')}><span data-largest-input={input.ID}>{input.Label.toLowerCase()}</span></Sourced
        >{/if}</span>
  {:else if form === 'hits' && fight}
    <span class="num" data-actions={fight.Actions}>{fight.Actions}</span> {fight.Actions === 1 ? 'action' : 'actions'}
  {:else if form === 'pack' && r}
    {r.Encounter.Start} start
  {:else if fight}averaged fight{:else}{@render dash()}{/if}
{/snippet}
{#snippet ttkSlot(label: string)}
  {@const [num, unit] = split(timeText(fight?.DeadSeconds ?? 0))}
  <Stat
    {label}
    value={num}
    {unit}
    tone="ttk"
    info="{TTK_TITLE}. The averaged fight's time, whichever fight the timeline shows. {movement}"
    source="The averaged fight: every hit deals its expected damage.{r?.Median && sampled
      ? ` The timeline shows one sampled fight, the median of ${sampled.Runs}.`
      : ''}"
    go={GO.distribution}
    onsource={go('distribution')}
    sub={ttkSub}
    data-slot="ttk"
    data-value={fight?.DeadSeconds}
    data-movement-notice={long ? 'prominent' : 'plain'} />
{/snippet}

{#snippet ttlSub()}
  {#if form === 'pack' && r?.Pack}
    <span class="num">{r.Pack.TargetsPerAction}</span> per action
  {:else if fight && fight.DeadSeconds > fight.LethalSeconds}<span class="num" data-before={fight.DeadSeconds - fight.LethalSeconds}
      >{deltaText(fight.DeadSeconds - fight.LethalSeconds).replace('+', '')}</span> before the kill{:else if fight}same as TTK{:else}{@render dash()}{/if}
{/snippet}
{#snippet ttlSlot(label: string)}
  {@const [num, unit] = split(timeText(fight?.LethalSeconds ?? 0))}
  <Stat
    {label}
    value={num}
    {unit}
    tone="ttl"
    info="{TTL_TITLE}. The same as TTK when nothing is still on its way to the enemy at the kill."
    source="When the damage already committed is enough to finish the enemy with no further action. Simulated in this fight."
    go={GO.simulated}
    onsource={go('simulated')}
    sub={ttlSub}
    data-slot="ttl"
    data-value={fight?.LethalSeconds} />
{/snippet}

{#snippet flatSub()}
  {#if flat !== undefined && fight && r}pool / DPS <Sourced
      source="Pool {amountText(fight.PoolDamage)} ÷ {r.Reference.SidebarLabel || 'sidebar DPS'} {amountText(r.Reference.SidebarDPS)} from Calcs."
      go={GO.calcs}
      onclick={go('calcs')}><span class="num">{timeText(flat)}</span></Sourced
    >{:else}{@render dash()}{/if}
{/snippet}
{#snippet flatSlot()}
  {@const ratio = flat !== undefined && fight ? fight.DeadSeconds / flat : undefined}
  <Stat
    label="vs flat"
    value={ratio === undefined ? dash : ratioText(ratio)}
    info="Kill time divided by pool over {r?.Reference.SidebarLabel || 'sidebar DPS'}."
    source={ratio === undefined || !fight
      ? undefined
      : `Kill time ${timeText(fight.DeadSeconds)} ÷ flat time ${timeText(flat!)}. The bars below account for the difference.`}
    go={GO.bars}
    onsource={go('bars')}
    sub={flatSub}
    data-slot="flat"
    data-value={ratio}
    data-flat={flat} />
{/snippet}

{#snippet hitsSub()}
  {#if exact && r}one-shot <span class="num" data-one-shot={r.Hits.OneShotFraction}
      >{r.Hits.OneShotFraction > 0 ? percentText(r.Hits.OneShotFraction) : 'never'}</span
    >{:else}<span data-main-skill>{mainSkill ?? 'main skill'}</span>{/if}
{/snippet}
{#snippet hitsSlot()}
  <Stat
    label="Hits to kill"
    value={r ? (exact ? expectedHitsText(r.Hits.ExpectedHits) : hitsText(r.Hits.ExpectedHits)) : DASH}
    info="The main skill's hits to kill, and the chance of a one-shot when the hits are exact. Other skills' hits, minions' included, are not counted."
    source="The main skill's hits in the averaged fight, the last one counted by the part of it that was needed."
    go={GO.distribution}
    onsource={go('distribution')}
    sub={hitsSub}
    data-slot="hits"
    data-value={r?.Hits.ExpectedHits} />
{/snippet}

{#snippet spreadValue()}
  {#if !sampled || !p}{@render dash()}
  {:else if r?.Spread === 'figure' || bins.length === 0 || still}±{timeText(sampled.StdDevSeconds)}
  {:else}
    <span class="spark" role="img" aria-label="Kill times of {sampled.Runs} sampled fights" data-spark>
      {#each bins as b, i (i)}<i class={[i === medianBin && 'mid']} style:height="{(b.Runs / tallest) * 100}%" data-bin={i} data-runs={b.Runs}></i>{/each}
    </span>
  {/if}
{/snippet}
{#snippet spreadSub()}
  {#if p && still}<Sourced source="All {sampled?.Runs} sampled fights ended at the same time." go={GO.distribution} onclick={go('distribution')}
      ><span class="num" data-still={p.P50Seconds}>{sampled?.Runs}</span> fights, all <span class="num">{timeText(p.P50Seconds)}</span></Sourced
    >{:else if p}<Sourced source="5th to 95th percentile of {sampled?.Runs} sampled fights." go={GO.distribution} onclick={go('distribution')}
      ><span class="num" data-p5={p.P5Seconds} data-p95={p.P95Seconds}>{timeText(p.P5Seconds).replace(/ s$/, '')} – {timeText(p.P95Seconds)}</span></Sourced
    >{:else if row?.state === 'running'}sampling…{:else}{@render dash()}{/if}
{/snippet}
{#snippet spreadSlot()}
  <Stat
    label="Spread"
    value={spreadValue}
    info={sampled ? `${sampled.Runs} sampled fights, 5th to 95th percentile.` : 'The sampled fights, 5th to 95th percentile.'}
    sub={spreadSub}
    data-slot="spread"
    data-form={r?.Spread}
    data-std-dev={sampled?.StdDevSeconds}
    data-median={p?.P50Seconds} />
{/snippet}

{#snippet changeValue()}
  {#if changeText === undefined}{@render dash()}{:else if change?.form === 'inside'}<span class="muted">{changeText}</span>{:else}{changeText}{/if}
{/snippet}
{#snippet changeSub()}
  {#if change?.form === 'time' && row?.baseline}<span class="num">{signedPercentText(change.fraction)}</span> · was
    <span class="num">{timeText(row.baseline.DeadSeconds)}</span>{:else if change?.form === 'inside' && row?.baseline}inside its range · was <span class="num"
      >{timeText(row.baseline.DeadSeconds)}</span
    >{:else if change?.form === 'hits' && row?.baseline}hits · was <span class="num">{expectedHitsText(row.baseline.ExpectedHits)}</span
    >{:else if !row?.baseline && !row?.dimmed}<span data-no-baseline>no earlier run</span>{:else}{@render dash()}{/if}
{/snippet}
{#snippet changeSlot()}
  <Stat
    label="Change"
    value={changeValue}
    unit={change?.form === 'time' ? 's' : change?.form === 'hits' ? 'hits' : undefined}
    tone={change && 'better' in change ? (change.better ? 'better' : 'worse') : undefined}
    info={baselineLabel ? `Against the baseline run: ${baselineLabel}.` : 'Against the baseline run.'}
    source={change && row?.baseline ? `Against ${baselineLabel ?? 'the baseline run'}. Was ${timeText(row.baseline.DeadSeconds)}.` : undefined}
    go={GO.compare}
    onsource={go('compare')}
    sub={changeSub}
    data-slot="change"
    data-change={change?.form}
    data-was={row?.baseline?.DeadSeconds} />
{/snippet}

{#snippet emptySlots(sub: string)}
  {#each ['TTK', 'TTL', 'vs flat', 'Hits to kill', 'Spread', 'Change'] as label, i (label)}
    <Stat {label} value={dash} sub={i === 0 ? sub : dash} data-slot="empty" />
  {/each}
{/snippet}

<section
  class="headline"
  aria-label={row ? `Figures of ${row.encounter.Name || "the Config page's enemy"}` : 'Figures'}
  data-headline={form ?? 'none'}
  data-dimmed={row?.dimmed}
  data-dim={row?.dimmed || undefined}
  data-state={row?.state}
  data-ttk={fight?.DeadSeconds}
  data-ttl={fight?.LethalSeconds}>
  {#if !row || !r}
    {@render emptySlots(row?.state === 'running' ? 'running…' : row?.state === 'queued' ? 'queued' : 'no result yet')}
  {:else if form === 'failed'}
    <Stat
      class="span-all"
      label="Run failed"
      value="failed"
      tone="worse"
      sub={r.Status.Reason}
      title={r.Status.Reason}
      data-slot="failed"
      data-reason={r.Status.Reason} />
  {:else if form === 'not-killed'}
    <Stat
      class="span-all"
      label="TTK"
      value="not killed in {timeText(r.Status.CapSeconds)}"
      tone="worse"
      info={movement}
      sub={notKilledSub}
      data-slot="not-killed"
      data-cap={r.Status.CapSeconds}
      data-movement-notice="prominent" />
  {:else if form === 'map'}
    {@const [num, unit] = split(timeText(r.Map?.TotalSeconds ?? 0))}
    <Stat
      label="Map index"
      value={num}
      {unit}
      tone="ttk"
      info="An index for comparing builds, not a prediction of a real map. {movement}"
      sub={r.Map?.Label}
      data-slot="map"
      data-map-total={r.Map?.TotalSeconds} />
    <Stat label="Lines" value={String(r.Map?.Lines?.length ?? 0)} sub="in the Map tab" data-slot="lines" />
    {#each ['vs flat', 'Hits to kill', 'Spread'] as label (label)}<Stat {label} value={dash} sub={dash} data-slot="empty" />{/each}
    {@render changeSlot()}
  {:else if form === 'hits'}
    <Stat
      label="Hits to kill"
      value={likeliest ? String(likeliest.Hits) : expectedHitsText(r.Hits.ExpectedHits)}
      info="Hits to kill, from the exact distribution."
      source="The likeliest number of hits; expected {expectedHitsText(r.Hits.ExpectedHits)}."
      go={GO.distribution}
      onsource={go('distribution')}
      sub={likeliestSub}
      data-slot="hits"
      data-value={r.Hits.ExpectedHits}
      data-likeliest={likeliest?.Hits} />
    <Stat
      label="One-shot"
      value={percentText(r.Hits.OneShotFraction)}
      info="The chance the first hit kills."
      sub={oneHit?.Condition || (r.Hits.OneShotFraction > 0 ? DASH : 'never')}
      data-slot="one-shot"
      data-value={r.Hits.OneShotFraction} />
    {@render ttkSlot('TTK')}
    {@render ttlSlot('TTL')}
    {@render flatSlot()}
    {@render changeSlot()}
  {:else if form === 'pack'}
    <Stat
      label="Kills"
      value={(r.Pack?.KillsPerSecond ?? 0).toFixed((r.Pack?.KillsPerSecond ?? 0) < 10 ? 2 : 1)}
      unit="/s"
      info="Enemies in the pack over the pack's time to lethal."
      sub={packSub}
      data-slot="kps"
      data-value={r.Pack?.KillsPerSecond} />
    {@render ttlSlot('Pack TTL')}
    {@render ttkSlot('Pack TTK')}
    {@render hitsSlot()}
    {@render flatSlot()}
    {@render changeSlot()}
  {:else}
    {@render ttkSlot('TTK')}
    {@render ttlSlot('TTL')}
    {@render flatSlot()}
    {@render hitsSlot()}
    {@render spreadSlot()}
    {@render changeSlot()}
  {/if}
</section>

<style>
  .headline {
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr));
    height: 100%;
    min-width: 0;
  }
  /* a stale result keeps its numbers, muted */
  .headline[data-dim] :global(.stat-value) {
    color: var(--color-text-3);
  }
  .headline > :global(.stat) {
    padding: calc(var(--spacing) * 1.5) calc(var(--spacing) * 4);
    border-left: 1px solid var(--color-line);
  }
  .headline > :global(.stat:first-child) {
    border-left: 0;
  }
  .headline > :global(.span-all) {
    grid-column: 1 / -1;
  }
  /* the sidebar's global .stat-label gives a fixed width and an indent */
  .headline :global(.stat-head .stat-label) {
    width: auto;
    padding-left: 0;
  }
  .headline :global(.stat-sub .num) {
    color: var(--color-text-soft);
    font-family: var(--font-mono);
    font-variant-numeric: tabular-nums;
    font-weight: 500;
  }
  .muted {
    color: var(--color-text-3);
    font-weight: 400;
  }
  .spark {
    display: flex;
    align-items: flex-end;
    gap: 2px;
    width: 100%;
    min-width: 6rem;
    height: 28px;
  }
  .spark > i {
    flex: 1;
    min-height: 1px;
    border-radius: 1px;
    background: var(--color-track);
  }
  .spark > i.mid {
    background: var(--color-ttk);
  }
  .bound {
    padding: 0;
    border: 0;
    background: none;
    color: var(--color-text-soft);
    font: 500 var(--text-11) var(--font-mono);
    line-height: inherit;
    cursor: pointer;
  }
  .bound[aria-pressed='true'] {
    color: var(--color-ttk);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  @media (width < 68.75rem) {
    .headline {
      grid-template-columns: repeat(3, minmax(0, 1fr));
    }
    .headline > :global(.stat:nth-child(4)) {
      border-left: 0;
    }
    .headline > :global(.stat:nth-child(n + 4)) {
      border-top: 1px solid var(--color-line);
    }
  }
  @media (width < 32.5rem) {
    .headline {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .headline > :global(.stat) {
      padding: calc(var(--spacing) * 2) calc(var(--spacing) * 3);
      border-top: 1px solid var(--color-line);
      border-left: 0;
    }
    .headline > :global(.stat:nth-child(-n + 2)) {
      border-top: 0;
    }
    .headline > :global(.stat:nth-child(even)) {
      border-left: 1px solid var(--color-line);
    }
  }
</style>
