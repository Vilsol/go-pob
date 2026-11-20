<script lang="ts">
  import type { result } from '$lib/types';
  import Sourced from '../ui/Sourced.svelte';
  import { TTK_TITLE } from '../run/headline';
  import { damage, seconds } from '../account/format';
  import InfoDot from '../ui/InfoDot.svelte';

  type Props = {
    result: result.ResultPlain;
    onranged?: (input: result.RangedInputPlain) => void;
    onconfig?: (option: string) => void;
  };
  let { result: r, onranged, onconfig }: Props = $props();
  const uid = $props.id();

  const inputs = $derived(r.Ranged?.Inputs ?? []);
  const widest = $derived(Math.max(1e-12, ...inputs.map((i) => Math.abs(i.SwingSeconds))));
  const rowLabel = (cause: string) => r.Averaged?.Dead.Rows?.find((x) => x.Cause === cause)?.Label ?? cause;
  const value = (v: number, unit: string) => (unit === 'damage' ? damage(v) : `${v} ${unit}`);
  const runText = (s: result.RunSummaryPlain) => (s.Killed ? seconds(s.DeadSeconds) : 'not killed');
</script>

<div class="flex flex-col gap-4 text-13" data-assumed-tab>
  {#if inputs.length}
    <section aria-labelledby="{uid}-ranged" class="flex flex-col gap-1.5">
      <h3 id="{uid}-ranged" class="flex items-center gap-1 text-11 font-semibold tracking-caps text-text-3 uppercase">
        Ranged inputs<span class="contents" data-swing-caption
          ><InfoDot
            text="Swings are measured one input at a time and do not add up to the total range ({runText(r.Ranged!.AllLow)} to {runText(
              r.Ranged!.AllHigh
            )}). Click an input to draw its low and high fights on the timeline."
            label="About the swings" /></span>
      </h3>
      <div class="overflow-x-auto">
        <table class="w-full" aria-label="Ranged inputs, largest swing first">
          <thead>
            <tr class="text-11 tracking-caps text-text-3">
              <th scope="col" class="px-2 py-1 text-left font-normal">INPUT</th>
              <th scope="col" class="px-2 py-1 text-right font-normal">LOW TO HIGH</th>
              <th scope="col" class="px-2 py-1 text-right font-normal"><abbr title={TTK_TITLE} class="no-underline">TTK</abbr> LOW TO HIGH</th>
              <th scope="col" class="px-2 py-1 text-left font-normal" style:width="20%">SWING</th>
              <th scope="col" class="px-2 py-1 text-left font-normal">FEEDS</th>
            </tr>
          </thead>
          <tbody>
            {#each inputs as i (i.ID)}
              <tr class="border-t border-surface-2" data-ranged={i.ID} data-swing={i.SwingSeconds} data-low={i.Low.DeadSeconds} data-high={i.High.DeadSeconds}>
                <th scope="row" class="px-2 py-1 text-left font-normal">
                  {#if onranged}
                    <button type="button" class="cell-link tone-text" onclick={() => onranged(i)} data-draw-ranged={i.ID}>{i.Label}</button>
                  {:else}{i.Label}{/if}
                  <InfoDot text="{i.Why}. Settled by {i.Settle}." label="Why {i.Label} is a range" />
                </th>
                <td class="px-2 py-1 text-right font-mono">{value(i.LowValue, i.Unit)} to {value(i.HighValue, i.Unit)}</td>
                <td class="px-2 py-1 text-right font-mono">{runText(i.Low)} to {runText(i.High)}</td>
                <td class="px-2 py-1">
                  <span class="flex items-center gap-1.5"
                    ><span class="swing" style:width="{(Math.abs(i.SwingSeconds) / widest) * 100}%" aria-hidden="true"></span><span class="font-mono text-12"
                      >{seconds(i.SwingSeconds)}</span
                    ></span>
                </td>
                <td class="px-2 py-1" data-feeds={i.Cause}>{rowLabel(i.Cause)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </section>
  {/if}

  <section aria-labelledby="{uid}-assumed" class="flex flex-col gap-1.5">
    <h3 id="{uid}-assumed" class="text-11 font-semibold tracking-caps text-text-3 uppercase">Assumed from Config</h3>
    <ul class="m-0 flex list-none flex-col p-0">
      {#each r.Assumed ?? [] as a (a.ConfigOption)}
        <li class="flex items-center justify-between gap-2 border-b border-surface-2 py-1" data-assumed={a.ConfigOption}>
          <span>{a.Label}</span>
          {#if onconfig}<Sourced
              source="Asserted on the Config page; this page does not simulate it."
              go="Opens Config"
              onclick={() => onconfig(a.ConfigOption)}><span class="font-mono" data-config-link={a.ConfigOption}>{a.Value}</span></Sourced
            >{:else}<span class="font-mono">{a.Value}</span>{/if}
        </li>
      {:else}
        <li class="text-text-3" data-no-assumed>–</li>
      {/each}
    </ul>
  </section>
</div>

<style>
  table {
    border-collapse: collapse;
  }
  th,
  td {
    vertical-align: top;
  }
  .swing {
    display: block;
    height: 0.5rem;
    border-radius: var(--radius-hair);
    background: var(--color-worse);
  }
</style>
