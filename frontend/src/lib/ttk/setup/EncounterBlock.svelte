<script lang="ts">
  import type { enemy, result } from '$lib/types';
  import InfoDot from '../ui/InfoDot.svelte';
  import NumberInput from '$lib/design/NumberInput.svelte';
  import Segmented from '$lib/design/Segmented.svelte';
  import { timeText } from '../board/format';
  import { withSettings } from './edit';

  // the encounter's own settings (section 7.10): start state, action delay, reaction time, a pack's count and targets
  // per action, and the rotation as a read-only priority list with a link to the Skills page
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

<section class="flex flex-col gap-1.5" aria-label="Encounter" data-block="encounter">
  <div class="field" data-start={s.Start || summary.Start}>
    <span class="field-label"
      >Start{#if !s.Start}<span class="contents" data-start-default
          ><InfoDot
            text="This kind's default. Cold: every simulated state starts off and builds up; warm: it starts as Config asserts it."
            label="About the start" /></span
        >{/if}</span>
    <Segmented
      label="Start state"
      options={[
        { id: 'cold', label: 'Cold' },
        { id: 'warm', label: 'Warm' }
      ]}
      value={s.Start || summary.Start}
      onchange={(id) => onedit(withSettings(encounter, { Start: id }))} />
  </div>
  <label class="field" data-setting="delay">
    <span class="field-label">Action delay</span>
    <span class="flex items-center gap-1"
      ><NumberInput
        size="xs"
        class="w-18"
        label="Action delay in seconds"
        min={0}
        step={0.01}
        value={s.ActionDelay}
        format={(v: number) => v.toFixed(2)}
        onchange={(v) => onedit(withSettings(encounter, { ActionDelay: v }))} /><span class="text-text-3">s</span></span>
  </label>
  <label class="field" data-setting="reaction">
    <span class="field-label">Reaction time</span>
    <span class="flex items-center gap-1"
      ><NumberInput
        size="xs"
        class="w-18"
        label="Reaction time in seconds"
        min={0}
        step={0.01}
        value={s.ReactionTime}
        format={(v: number) => v.toFixed(2)}
        onchange={(v) => onedit(withSettings(encounter, { ReactionTime: v }))} /><span class="text-text-3">s</span></span>
  </label>
  {#if pack}
    <div class="field">
      <span class="field-label">Pack · enemies / per action</span>
      <span class="flex items-center gap-1">
        <span class="contents" data-setting="count"
          ><NumberInput
            size="xs"
            class="w-14"
            label="Enemies in the pack"
            min={1}
            value={s.Count || null}
            onchange={(v) => onedit(withSettings(encounter, { Count: v }))} /></span>
        <span class="contents" data-setting="targets"
          ><NumberInput
            size="xs"
            class="w-14"
            label="Targets per action"
            min={1}
            value={s.TargetsPerAction || null}
            onchange={(v) => onedit(withSettings(encounter, { TargetsPerAction: v }))} /></span>
      </span>
    </div>
  {/if}

  <div class="field items-start" data-rotation>
    <span class="field-label">Rotation</span>
    <span class="min-w-0 text-right">
      {#each rotation ?? [] as e, i (i)}{#if i > 0}<span class="text-text-3"> › </span>{/if}<span
          title={[
            e.Role && (ROLES[e.Role] ?? e.Role),
            e.CooldownSeconds > 0 && `cooldown ${timeText(e.CooldownSeconds)}${e.StoredUses > 1 ? `, ${e.StoredUses} uses stored` : ''}`,
            (e.ScheduledDPS > 0 || e.CalcDPS > 0) && `${dps(e.ScheduledDPS)} of ${dps(e.CalcDPS)} DPS as scheduled`
          ]
            .filter(Boolean)
            .join('; ') || undefined}
          data-skill={e.Skill}
          data-role={e.Role || undefined}
          data-cooldown={e.CooldownSeconds || undefined}
          data-scheduled-dps={e.ScheduledDPS}>{e.Skill}</span
        >{:else}<span class="text-text-3" data-rotation-empty>–</span>{/each}
      <button type="button" class="skills-link" onclick={onskills} data-open-skills>· Skills ↗</button>
    </span>
  </div>
</section>

<style>
  .skills-link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--color-text-3);
    font: inherit;
    white-space: nowrap;
    cursor: pointer;
  }
  .skills-link:hover {
    color: var(--color-text);
  }
</style>
