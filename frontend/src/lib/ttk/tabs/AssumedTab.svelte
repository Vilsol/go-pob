<script lang="ts">
  import type { result } from '$lib/types';
  import Button from '$lib/design/Button.svelte';
  import { TTK_TITLE } from '../run/headline';
  import { damage, seconds } from '../account/format';
  import { notSimulated } from './simulated';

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
  const simulated = $derived((r.Owned ?? []).filter((o) => o.Simulated));
  const notYet = $derived(notSimulated(r.Owned ?? []));
  const averaged = $derived(notYet.filter((n) => n.averaged));
  const leftToConfig = $derived(notYet.filter((n) => !n.averaged));
  const start = $derived(r.Encounter.Start);
</script>

<div class="flex flex-col gap-4 text-13" data-assumed-tab>
  <section aria-labelledby="{uid}-ranged" class="flex flex-col gap-1.5">
    <h3 id="{uid}-ranged" class="text-11 font-semibold tracking-caps text-text-3 uppercase">Ranged inputs</h3>
    {#if inputs.length}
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
                  <span class="block note-sm">{i.Why}. Settled by {i.Settle}.</span>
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
      <p class="note-sm" data-swing-caption>
        Swings are measured one input at a time and do not add up to the total range ({runText(r.Ranged!.AllLow)} to {runText(r.Ranged!.AllHigh)}). Click an
        input to draw its low and high fights on the timeline.
      </p>
    {:else}
      <p class="note" data-no-ranged>No input of this result is a range.</p>
    {/if}
  </section>

  <section aria-labelledby="{uid}-assumed" class="flex flex-col gap-1.5">
    <h3 id="{uid}-assumed" class="text-11 font-semibold tracking-caps text-text-3 uppercase">Assumed from Config</h3>
    <ul class="m-0 flex list-none flex-col p-0">
      {#each r.Assumed ?? [] as a (a.ConfigOption)}
        <li class="flex items-center justify-between gap-2 border-b border-surface-2 py-1" data-assumed={a.ConfigOption}>
          <span>{a.Label} <span class="font-mono text-text-2">{a.Value}</span></span>
          {#if onconfig}<Button size="2xs" onclick={() => onconfig(a.ConfigOption)} data-config-link={a.ConfigOption}>Config</Button>{/if}
        </li>
      {:else}
        <li class="note">Nothing is taken from Config.</li>
      {/each}
    </ul>
  </section>

  <section aria-labelledby="{uid}-simulated" class="flex flex-col gap-1.5">
    <h3 id="{uid}-simulated" class="text-11 font-semibold tracking-caps text-text-3 uppercase">Simulated here, Config value ignored</h3>
    {#if start}
      <p data-start={start}>
        {#if start === 'cold'}This fight starts cold: every state simulated here starts off, or at zero stacks, and builds up as the fight goes; Config's value
          for it is not used.
        {:else}This fight starts warm: every state simulated here starts as Config asserts it, then follows the fight.{/if}
      </p>
    {/if}
    <ul class="m-0 flex list-none flex-col p-0" data-simulated-list>
      {#each simulated as o (o.ID)}
        <li class="border-b border-surface-2 py-1" data-owned={o.ID} data-simulated="true">
          {o.Label}{#if o.ConfigOption}<span class="note-sm"> · {o.ConfigOption}</span>{/if}: Config says
          <span class="font-mono">{o.ConfigValue}</span>; here it {start === 'cold' ? 'starts off and is built up' : 'starts as Config says'} during the fight.
        </li>
      {/each}
      {#if !simulated.length}<li class="note">This result simulates no state of its own.</li>{/if}
    </ul>
    {#if averaged.length}
      <h4 class="text-12 font-semibold">Averaged, not simulated</h4>
      <ul class="m-0 flex list-none flex-col p-0" data-averaged-list>
        {#each averaged as n (n.state.ID)}
          <li class="border-b border-surface-2 py-1 text-text-2" data-owned={n.state.ID} data-simulated="false" data-averaged="true">
            {n.state.Label}{#if n.state.ConfigOption}<span class="note-sm"> · {n.state.ConfigOption}</span>{/if}: the fight uses
            <span class="font-mono">{n.state.ConfigValue}</span>.{#if n.why}<span class="note-sm" data-why>&#32;{n.why}</span>{/if}
          </li>
        {/each}
      </ul>
    {/if}
    {#if leftToConfig.length}
      <h4 class="text-12 font-semibold">Left at Config's value for the whole fight</h4>
      <ul class="m-0 flex list-none flex-col p-0" data-config-list>
        {#each leftToConfig as n (n.state.ID)}
          <li class="border-b border-surface-2 py-1 text-text-2" data-owned={n.state.ID} data-simulated="false" data-averaged="false">
            {n.state.Label}{#if n.state.ConfigOption}<span class="note-sm"> · {n.state.ConfigOption}</span>{/if}: Config's
            <span class="font-mono">{n.state.ConfigValue}</span>
            is used{start === 'cold' ? ', even though the fight starts cold' : ''}.{#if n.why}<span class="note-sm" data-why>&#32;{n.why}</span>{/if}
          </li>
        {/each}
      </ul>
    {/if}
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
