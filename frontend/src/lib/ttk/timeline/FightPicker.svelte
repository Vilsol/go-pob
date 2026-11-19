<script lang="ts">
  import type { result } from '$lib/types';
  import Segmented from '$lib/design/Segmented.svelte';
  import { percentText, timeText } from './format';
  import type { FightPick } from './types';

  type Props = { result: result.ResultPlain; fight: result.FightPlain; onfight?: (p: FightPick) => void };
  let { result: r, fight, onfight }: Props = $props();

  const sampled = $derived(r.Sampled);
  const current = $derived(fight.Kind === 'averaged' ? 'averaged' : fight.Pick || 'median');
  const options = $derived([
    ...(sampled && r.Median
      ? [
          { id: 'median', label: 'Median' },
          { id: 'fast', label: 'Fast' },
          { id: 'slow', label: 'Slow' },
          ...(fight.Pick === 'bin' ? [{ id: 'bin', label: 'From the spread' }] : [])
        ]
      : []),
    { id: 'averaged', label: 'Averaged' }
  ]);

  const pick = (id: string) => {
    if (id === 'averaged') onfight?.({ pick: 'averaged' });
    else if (id === 'median') onfight?.({ pick: 'median', seed: sampled!.MedianSeed });
    else if (id === 'fast') onfight?.({ pick: 'fast', seed: sampled!.FastSeed });
    else if (id === 'slow') onfight?.({ pick: 'slow', seed: sampled!.SlowSeed });
    else if (id === 'bin') onfight?.({ pick: 'bin', seed: fight.Seed });
  };

  const which = $derived(
    fight.Pick === 'fast' ? 'a fast one' : fight.Pick === 'slow' ? 'a slow one' : fight.Pick === 'bin' ? 'one from the bar picked in the spread' : 'the median'
  );
  const ending = $derived(fight.Killed ? `dead at ${timeText(fight.DeadSeconds)}` : `not killed in ${timeText(fight.EndSeconds)}`);
  const caption = $derived(
    fight.Kind === 'averaged'
      ? `The averaged fight: every hit deals its expected damage and chance-driven states are drawn partly filled, so no single fight looks like it. It is the fight behind the headline; ${ending}.`
      : `One sampled fight of ${sampled?.Runs ?? 'many'}, ${which} (${percentText(fight.PercentileFraction)} of fights are faster): ${ending}. Hits are marked as hit, crit or miss; the headline is the averaged fight.`
  );
</script>

<div class="picker" data-fight-picker data-current={current}>
  <span class="label">Show</span>
  <Segmented label="Which fight is shown" {options} value={current} chip onchange={pick} />
</div>
<p class="caption" data-caption={fight.Kind}>{caption}</p>

<style>
  .picker {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .label {
    color: var(--color-text-3);
    font-size: var(--text-12);
  }
  .caption {
    color: var(--color-text-3);
    font-size: var(--text-12);
  }
</style>
