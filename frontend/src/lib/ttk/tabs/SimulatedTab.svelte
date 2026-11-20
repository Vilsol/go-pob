<script lang="ts">
  import type { result } from '$lib/types';
  import InfoDot from '../ui/InfoDot.svelte';
  import Sourced from '../ui/Sourced.svelte';
  import { notSimulated } from './simulated';

  // the states this result owns: those simulated here, those averaged, and those left at Config's value, each beside what
  // Config says
  type Props = { result: result.ResultPlain; onconfig?: (option: string) => void };
  let { result: r, onconfig }: Props = $props();

  const start = $derived(r.Encounter.Start);
  const simulated = $derived((r.Owned ?? []).filter((o) => o.Simulated));
  const notYet = $derived(notSimulated(r.Owned ?? []));
  const START: Record<string, string> = {
    cold: 'This fight starts cold: every state simulated here starts off, or at zero stacks, and builds up as the fight goes; Config’s value for it is not used.',
    warm: 'This fight starts warm: every state simulated here starts as Config asserts it, then follows the fight.'
  };
</script>

{#snippet config(o: result.OwnedStatePlain)}
  {#if o.ConfigOption && onconfig}<Sourced source="Asserted on the Config page ({o.ConfigOption})." go="Opens Config" onclick={() => onconfig(o.ConfigOption)}
      ><span class="font-mono" data-config-link={o.ConfigOption}>{o.ConfigValue}</span></Sourced
    >{:else}<span class="font-mono">{o.ConfigValue}</span>{/if}
{/snippet}

<div class="overflow-x-auto text-13" data-simulated-tab data-start={start}>
  <table class="w-full" aria-label="Simulated here and Config's values">
    <thead>
      <tr class="text-11 tracking-caps text-text-3 uppercase">
        <th scope="col" class="px-2 py-1 text-left font-normal"
          >Effect{#if START[start]}&nbsp;<InfoDot text={START[start]} label="About the {start} start" />{/if}</th>
        <th scope="col" class="px-2 py-1 text-left font-normal">Here</th>
        <th scope="col" class="px-2 py-1 text-right font-normal">Config said</th>
      </tr>
    </thead>
    <tbody data-simulated-list>
      {#each simulated as o (o.ID)}
        <tr class="border-t border-line" data-owned={o.ID} data-simulated="true">
          <th scope="row" class="px-2 py-1 text-left font-normal">{o.Label}</th>
          <td class="px-2 py-1">{start === 'cold' ? 'built up' : 'followed the fight'}</td>
          <td class="px-2 py-1 text-right">{@render config(o)}</td>
        </tr>
      {/each}
      {#each notYet as n (n.state.ID)}
        <tr class="border-t border-line text-text-2" data-owned={n.state.ID} data-simulated="false" data-averaged={n.averaged}>
          <th scope="row" class="px-2 py-1 text-left font-normal"
            >{n.state.Label}{#if n.why}&nbsp;<span class="contents" data-why={n.why}><InfoDot text={n.why} label="Why {n.state.Label} is not simulated" /></span
              >{/if}</th>
          <td class="px-2 py-1 text-text-3">{n.averaged ? 'averaged' : 'Config value'}</td>
          <td class="px-2 py-1 text-right">{@render config(n.state)}</td>
        </tr>
      {/each}
      {#if !simulated.length && !notYet.length}<tr><td class="px-2 py-1 text-text-3" colspan="3">–</td></tr>{/if}
    </tbody>
  </table>
</div>

<style>
  table {
    border-collapse: collapse;
  }
</style>
