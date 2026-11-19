<script lang="ts">
  import type { enemy, result } from '$lib/types';
  import Button from '$lib/design/Button.svelte';
  import NumberInput from '$lib/design/NumberInput.svelte';
  import Segmented from '$lib/design/Segmented.svelte';
  import { timeText } from '../board/format';
  import { withSettings } from './edit';

  // the encounter's own settings (section 7.10): start state, action delay, reaction time, a pack's count and targets
  // per action, and the rotation as a read-only priority list
  type Props = {
    encounter: enemy.Encounter;
    summary: result.EncounterSummaryPlain;
    // the last result's rotation; undefined before the encounter has run
    rotation?: result.RotationEntryPlain[];
    onedit: (next: enemy.Encounter) => void;
    onskills: () => void;
  };
  let { encounter, summary, rotation, onedit, onskills }: Props = $props();

  const ROLES: Record<string, string> = {
    main: 'main skill',
    cooldown: 'when ready',
    independent: 'on its own clock',
    spam: 'never reached'
  };
  const dps = (v: number) => (v >= 1e6 ? `${(v / 1e6).toFixed(2)}M` : v >= 1e3 ? `${(v / 1e3).toFixed(1)}k` : v.toFixed(0));

  const s = $derived(encounter.Settings);
  const pack = $derived(summary.Kind === 'pack');
</script>

<section class="flex flex-col gap-2 text-12" aria-labelledby="ttk-setup-encounter" data-block="encounter">
  <h3 id="ttk-setup-encounter" class="text-12 font-semibold text-text-2 uppercase">Encounter</h3>
  <div class="flex flex-wrap items-center gap-2" data-start={s.Start || summary.Start}>
    <span class="text-text-2">Start</span>
    <Segmented
      label="Start state"
      options={[
        { id: 'cold', label: 'Cold' },
        { id: 'warm', label: 'Warm' }
      ]}
      value={s.Start || summary.Start}
      onchange={(id) => onedit(withSettings(encounter, { Start: id }))} />
    {#if !s.Start}<span class="text-text-2">(this kind's default)</span>{/if}
  </div>
  <div class="grid grid-cols-2 gap-x-3 gap-y-1.5">
    <span class="flex items-center gap-1.5" data-setting="delay"
      ><span class="text-text-2">Action delay</span><NumberInput
        size="xs"
        class="w-20"
        label="Action delay in seconds"
        min={0}
        step={0.01}
        value={s.ActionDelay}
        format={(v: number) => v.toFixed(2)}
        onchange={(v) => onedit(withSettings(encounter, { ActionDelay: v }))} /><span class="text-text-2">s</span></span>
    <span class="flex items-center gap-1.5" data-setting="reaction"
      ><span class="text-text-2">Reaction time</span><NumberInput
        size="xs"
        class="w-20"
        label="Reaction time in seconds"
        min={0}
        step={0.01}
        value={s.ReactionTime}
        format={(v: number) => v.toFixed(2)}
        onchange={(v) => onedit(withSettings(encounter, { ReactionTime: v }))} /><span class="text-text-2">s</span></span>
    {#if pack}
      <span class="flex items-center gap-1.5" data-setting="count"
        ><span class="text-text-2">Enemies</span><NumberInput
          size="xs"
          class="w-16"
          label="Enemies in the pack"
          min={1}
          value={s.Count || null}
          onchange={(v) => onedit(withSettings(encounter, { Count: v }))} /></span>
      <span class="flex items-center gap-1.5" data-setting="targets"
        ><span class="text-text-2">Targets per action</span><NumberInput
          size="xs"
          class="w-16"
          label="Targets per action"
          min={1}
          value={s.TargetsPerAction || null}
          onchange={(v) => onedit(withSettings(encounter, { TargetsPerAction: v }))} /></span>
    {/if}
  </div>

  <div class="flex flex-col gap-1" data-rotation>
    <div class="flex items-center gap-2">
      <span class="text-text-2">Rotation, by priority</span>
      <Button size="2xs" variant="ghost" onclick={onskills} data-open-skills>Edit on the Skills page</Button>
    </div>
    {#if rotation?.length}
      <ol class="rotation m-0 flex flex-col gap-0.5 p-0">
        {#each rotation as e, i (i)}
          <li data-skill={e.Skill} data-role={e.Role || undefined} data-cooldown={e.CooldownSeconds || undefined} data-scheduled-dps={e.ScheduledDPS}>
            {e.Skill}{#if e.Role}<span class="ml-1 text-text-2">{ROLES[e.Role] ?? e.Role}</span>{/if}{#if e.CooldownSeconds > 0}<span class="ml-1 text-text-2"
                >cooldown {timeText(e.CooldownSeconds)}{e.StoredUses > 1 ? `, ${e.StoredUses} uses stored` : ''}</span
              >{/if}{#if e.ScheduledDPS > 0 || e.CalcDPS > 0}<span
                class="ml-1 font-mono text-11 text-text-2"
                title="Damage per second as scheduled, and as the calc gives it">{dps(e.ScheduledDPS)} of {dps(e.CalcDPS)} DPS</span
              >{/if}
          </li>
        {/each}
      </ol>
    {:else}
      <p class="note-sm">The rotation shows once the encounter has run.</p>
    {/if}
  </div>
</section>

<style>
  .rotation {
    list-style: decimal inside;
  }
</style>
