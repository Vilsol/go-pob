<script lang="ts">
  import type { result } from '$lib/types';
  import type { Change } from '$lib/ttk/run/change';
  import { deltaText, expectedHitsText, percentText, signedPercentText } from './format';

  // the change against the baseline in the form the run store chose, in the better and worse tones; a change
  // inside the row's own range is neutral
  type Props = { change?: Change; current?: result.SummaryPlain; baseline?: result.SummaryPlain };
  let { change, current, baseline }: Props = $props();

  const OUTCOME: Record<result.Outcome, string> = { killed: 'killed', 'not-killed': 'not killed', failed: 'failed', cancelled: 'cancelled' };
  const toneOf = (better: boolean) => (better ? 'text-better' : 'text-worse');
  const time = $derived(change?.form === 'time' ? change : undefined);
  const inside = $derived(change?.form === 'inside' ? change : undefined);
  const hits = $derived(change?.form === 'hits' ? change : undefined);
  const outcome = $derived(change?.form === 'outcome' ? change : undefined);
</script>

{#if time}
  <span class={['font-mono', toneOf(time.better)]} data-change="time" data-seconds={time.seconds} data-fraction={time.fraction} data-better={time.better}
    >{deltaText(time.seconds)} <span class="text-11">({signedPercentText(time.fraction)})</span></span>
{:else if inside}
  <span
    class="font-mono text-text-2"
    data-change="inside"
    data-seconds={inside.seconds}
    title="The change is smaller than this row's own range or sampling error">~0 <span class="text-11">(inside range)</span></span>
{:else if hits}
  <span
    class={['inline-flex items-baseline gap-1.5 font-mono whitespace-nowrap', toneOf(hits.better)]}
    data-change="hits"
    data-hits={hits.hits}
    data-one-shot={hits.oneShot}
    data-better={hits.better}>
    <span>hits {baseline ? expectedHitsText(baseline.ExpectedHits) : '?'} → {current ? expectedHitsText(current.ExpectedHits) : '?'}</span>
    <span class="text-11">1-shot {baseline ? percentText(baseline.OneShotFraction) : '?'} → {current ? percentText(current.OneShotFraction) : '?'}</span>
  </span>
{:else if outcome}
  <span class={toneOf(outcome.better)} data-change="outcome" data-from={outcome.from} data-to={outcome.to} data-better={outcome.better}
    >now {OUTCOME[outcome.to]}</span>
{:else}
  <span class="text-text-3" data-change="none"></span>
{/if}
