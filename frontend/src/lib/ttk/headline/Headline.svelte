<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { BoardRow } from '../run/store';
  import { headlineForm } from '../run/headline';
  import Notice from '$lib/design/Notice.svelte';
  import Segmented from '$lib/design/Segmented.svelte';
  import ChangeCell from '../board/ChangeCell.svelte';
  import InfoDot from '../ui/InfoDot.svelte';
  import { amountText, deltaText, expectedHitsText, hitsText, percentText, rateText, ratioText, timeText, TTK_TITLE, TTL_TITLE } from '../board/format';

  // the headline of the selected fight (section 7.4): every number is a field of the result or its board summary
  type Props = {
    // the selected board row; undefined before the page has a row
    row?: BoardRow;
    // the baseline's label, with the undo steps since it
    baselineLabel?: string;
    // which ranged bound the timeline draws; the other is its ghost line
    bound?: 'low' | 'high';
    onbound?: (bound: 'low' | 'high') => void;
  };
  let { row, baselineLabel, bound = 'low', onbound }: Props = $props();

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
  // movement is not modelled: said behind an info dot on the leading time tile, more firmly over a long fight
  const movement = $derived.by(() => {
    if (!r || form === 'failed') return undefined;
    if (long || form === 'not-killed')
      return {
        kind: 'prominent',
        text: 'Movement and dodging are not modelled. Over a fight this long, time spent moving and dodging outweighs any single cause below.'
      };
    return { kind: 'plain', text: 'Movement and dodging are not modelled.' };
  });
  const at = (v: number) => (p && p.P95Seconds > p.P5Seconds ? ((v - p.P5Seconds) / (p.P95Seconds - p.P5Seconds)) * 100 : 50);
</script>

{#snippet tile(id: string, label: string, title: string | undefined, big: Snippet, sub?: Snippet)}
  <div class="flex min-w-0 flex-col gap-0.5 rounded-md border border-line px-3 py-2" data-tile={id}>
    <span class="flex items-center gap-1 text-11 font-semibold text-text-2 uppercase"
      >{#if title}<abbr {title}>{label}</abbr>{:else}{label}{/if}{#if movement && (id === 'ttk' || id === 'not-killed' || id === 'map')}<span
          class="contents"
          data-movement-notice={movement.kind}><InfoDot text={movement.text} label="Movement and dodging" /></span
        >{/if}</span>
    <span class="font-mono text-18 leading-tight font-semibold">{@render big()}</span>
    {#if sub}<span class="flex flex-wrap items-center gap-x-1.5 text-12 text-text-2">{@render sub()}</span>{/if}
  </div>
{/snippet}

<section
  class="flex flex-col gap-2"
  aria-label="Headline"
  data-headline={form ?? 'none'}
  data-dimmed={row?.dimmed}
  data-state={row?.state}
  data-ttk={fight?.DeadSeconds}
  data-ttl={fight?.LethalSeconds}>
  {#if !row || !r}
    <p class="text-13 text-text-2" data-headline-empty>
      {row?.state === 'running' || row?.state === 'queued' ? 'Running this encounter…' : 'No result for this encounter yet.'}
    </p>
  {:else}
    {#if row.dimmed}<p class="note-sm" data-earlier>From an earlier build state; the new result replaces it when it lands.</p>{/if}

    {#if form === 'failed'}
      <Notice kind="error" title="This fight could not be run" role="alert"><span data-reason>{r.Status.Reason}</span></Notice>
    {:else if form === 'not-killed'}
      <div class="flex flex-wrap gap-2" data-tiles>
        {#snippet nkBig()}<span data-cap={r.Status.CapSeconds}>Not killed in {timeText(r.Status.CapSeconds)}</span>{/snippet}
        {#snippet nkSub()}
          <span>The enemy recovers faster than the damage lands, so the fight reached the time cap.</span>
          {#if fight}<span data-pool-left={fight.EndPoolDamage}>Pool left {amountText(fight.EndPoolDamage)} of {amountText(fight.PoolDamage)}.</span>{/if}
        {/snippet}
        {@render tile('not-killed', 'Outcome', undefined, nkBig, nkSub)}
      </div>
    {:else if form === 'map'}
      <div class="flex flex-wrap gap-2" data-tiles>
        {#snippet mapBig()}<span data-map-total={r.Map?.TotalSeconds}>{timeText(r.Map?.TotalSeconds ?? 0)}</span>{/snippet}
        {#snippet mapSub()}<span>{r.Map?.Label}</span>{/snippet}
        {@render tile('map', 'Map index', 'An index for comparing builds, not a prediction of a real map', mapBig, mapSub)}
      </div>
    {:else}
      <div class="tiles grid gap-2" data-tiles>
        {#snippet kpsBig()}<span data-kps={r.Pack?.KillsPerSecond}>{rateText(r.Pack?.KillsPerSecond ?? 0)}</span>{/snippet}
        {#snippet kpsSub()}<span>{r.Pack?.Count} enemies, {r.Pack?.TargetsPerAction} per action</span>{/snippet}

        {#snippet hitsBig()}<span data-hits={r.Hits.ExpectedHits}>{exact ? expectedHitsText(r.Hits.ExpectedHits) : hitsText(r.Hits.ExpectedHits)}</span
          >{/snippet}
        {#snippet hitsSub()}
          {#if exact}<span data-one-shot={r.Hits.OneShotFraction}>one-shot {percentText(r.Hits.OneShotFraction)}</span>{:else}<span
              title="The exact hit distribution was not computed for this kill">one-shot -</span
            >{/if}
        {/snippet}

        {#snippet ttkBig()}<span>{timeText(fight?.DeadSeconds ?? 0)}</span>{/snippet}
        {#snippet ttkSub()}
          {#if ranged}
            <span data-range-low={ranged.AllLow.DeadSeconds} data-range-high={ranged.AllHigh.DeadSeconds}
              >{timeText(ranged.AllLow.DeadSeconds)} to {timeText(ranged.AllHigh.DeadSeconds)}</span>
            {#if ranged.Inputs?.length}<span data-largest-input={ranged.Inputs[0].ID}
                >({ranged.Inputs.length} ranged {ranged.Inputs.length === 1 ? 'input' : 'inputs'}; largest: {ranged.Inputs[0].Label})</span
              >{/if}
          {:else}
            <span>no ranged input</span>
          {/if}
        {/snippet}

        {#snippet ttlBig()}<span>{timeText(fight?.LethalSeconds ?? 0)}</span>{/snippet}
        {#snippet ttlSub()}
          {#if fight && fight.DeadSeconds > fight.LethalSeconds}<span data-before={fight.DeadSeconds - fight.LethalSeconds}
              >{deltaText(fight.DeadSeconds - fight.LethalSeconds).replace('+', '')} before death</span
            >{:else}<span>at the moment of death</span>{/if}
        {/snippet}

        {#snippet flatBig()}<span data-flat={flat}>{flat === undefined ? '-' : timeText(flat)}</span>{/snippet}
        {#snippet flatSub()}
          {#if flat !== undefined && fight}<span data-slower={fight.DeadSeconds / flat}
              >{fight.DeadSeconds >= flat
                ? `this fight is ${(fight.DeadSeconds / flat).toFixed(2)} times slower`
                : `this fight takes ${ratioText(fight.DeadSeconds / flat)} of it`}</span
            >{/if}
        {/snippet}

        {#snippet changeBig()}<ChangeCell change={row.change} current={row.current} baseline={row.baseline} />{/snippet}
        {#snippet changeSub()}
          {#if row.baseline}
            <span data-was={row.baseline.DeadSeconds}
              >was {exact ? `${expectedHitsText(row.baseline.ExpectedHits)} hits` : timeText(row.baseline.DeadSeconds)}</span>
            {#if baselineLabel}<span data-baseline-label>· {baselineLabel}</span>{/if}
          {:else}<span>no earlier run to compare</span>{/if}
        {/snippet}

        {#snippet sampledBig()}
          {#if !sampled || !p}<span class="text-text-2">pending</span>
          {:else if r.Spread === 'figure'}<span data-std-dev={sampled.StdDevSeconds}>±{timeText(sampled.StdDevSeconds)}</span>
          {:else}<span data-median={p.P50Seconds}>{timeText(p.P50Seconds)}</span>{/if}
        {/snippet}
        {#snippet sampledSub()}
          {#if sampled && p && r.Spread !== 'figure'}
            <span
              class="relative inline-block h-3 w-full"
              role="img"
              aria-label="Sampled kill times: 5th percentile {timeText(p.P5Seconds)}, median {timeText(p.P50Seconds)}, 95th percentile {timeText(p.P95Seconds)}"
              data-strip
              data-p5={p.P5Seconds}
              data-p25={p.P25Seconds}
              data-p50={p.P50Seconds}
              data-p75={p.P75Seconds}
              data-p95={p.P95Seconds}>
              <span class="strip-whisker" style:left="0%" style:right="0%"></span>
              <span class="strip-box" style:left="{at(p.P25Seconds)}%" style:right="{100 - at(p.P75Seconds)}%"></span>
              <span class="strip-median" style:left="{at(p.P50Seconds)}%"></span>
            </span>
            <span>median of {sampled.Runs} fights, {timeText(p.P5Seconds)} to {timeText(p.P95Seconds)}</span>
          {:else if sampled}
            <span>spread of {sampled.Runs} sampled fights; too narrow to draw</span>
          {:else}
            <span>the sampled fights run after the averaged one</span>
          {/if}
        {/snippet}

        {#if form === 'pack'}{@render tile('kps', 'Kills per second', 'Enemies in the pack over the pack time to lethal', kpsBig, kpsSub)}{/if}
        {#if form === 'hits'}{@render tile('hits', 'Hits to kill', 'Expected hits to kill, from the exact distribution', hitsBig, hitsSub)}{/if}
        {@render tile('ttk', form === 'pack' ? 'Pack TTK' : 'TTK', TTK_TITLE, ttkBig, ttkSub)}
        {@render tile('ttl', form === 'pack' ? 'Pack TTL' : 'TTL', TTL_TITLE, ttlBig, ttlSub)}
        {@render tile('flat', 'Pool / DPS', `Pool over ${r.Reference.SidebarLabel || 'the sidebar DPS'}`, flatBig, flatSub)}
        {#if form !== 'hits' && form !== 'pack'}{@render tile('hits', 'Hits', 'Expected hits to kill', hitsBig, hitsSub)}{/if}
        {@render tile('change', 'Since baseline', baselineLabel, changeBig, changeSub)}
        {@render tile(
          'sampled',
          r.Spread === 'figure' ? 'Spread' : 'Median',
          'From the sampled fights; TTK and TTL above are the averaged fight',
          sampledBig,
          sampledSub
        )}
      </div>

      {#if ranged}
        <div class="flex items-center gap-2 text-12" data-bound={bound}>
          <span class="text-text-2">The timeline draws the</span>
          <Segmented
            label="Ranged bound the timeline draws"
            options={[
              { id: 'low', label: `Low (${timeText(ranged.AllLow.DeadSeconds)})` },
              { id: 'high', label: `High (${timeText(ranged.AllHigh.DeadSeconds)})` }
            ]}
            value={bound}
            onchange={(id) => onbound?.(id as 'low' | 'high')} />
          <span class="text-text-2">bound; the other is a ghost line.</span>
        </div>
      {/if}
    {/if}
  {/if}
</section>

<style>
  .tiles {
    grid-template-columns: repeat(auto-fill, minmax(10.5rem, 1fr));
  }
  .strip-whisker {
    position: absolute;
    top: 50%;
    height: 1px;
    background: var(--color-text-3);
  }
  .strip-box {
    position: absolute;
    top: 0;
    bottom: 0;
    border-radius: 2px;
    background: color-mix(in srgb, var(--color-accent) 35%, transparent);
  }
  .strip-median {
    position: absolute;
    top: -1px;
    bottom: -1px;
    width: 2px;
    margin-left: -1px;
    background: var(--color-accent);
  }
</style>
