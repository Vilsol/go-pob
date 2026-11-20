<script lang="ts">
  import type { result } from '$lib/types';
  import Segmented from '$lib/design/Segmented.svelte';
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
</script>

<span class="picker" data-fight-picker data-current={current}>
  <Segmented label="Which fight is shown" {options} value={current} onchange={pick} />
</span>

<style>
  .picker {
    display: inline-flex;
  }
</style>
