<script lang="ts">
  import type { api, enemy } from '$lib/types';
  import Button from '$lib/design/Button.svelte';
  import InfoDot from '../ui/InfoDot.svelte';
  import SearchField from '$lib/design/SearchField.svelte';
  import { withMods } from './edit';

  // the monster mods of an encounter (section 7.10): chips with remove, and a picker over the monster-domain mods;
  // timed mods carry a clock mark, wiki-only values say so, and mods that cannot change kill time are greyed
  type Props = {
    encounter: enemy.Encounter;
    mods: api.MonsterModPlain[];
    // tables the loaded game data does not carry yet, as the catalogue names them
    modWaits?: string[];
    onedit: (next: enemy.Encounter) => void;
  };
  let { encounter, mods, modWaits = [], onedit }: Props = $props();

  let adding = $state(false);
  let query = $state('');

  const chosen = $derived(encounter.Mods ?? []);
  const byId = $derived(new Map(mods.map((m) => [m.ID, m])));
  const offered = $derived.by(() => {
    const q = query.trim().toLowerCase();
    return mods.filter((m) => !chosen.includes(m.ID) && (!q || m.Label.toLowerCase().includes(q) || m.ID.toLowerCase().includes(q)));
  });
</script>

{#snippet marks(m: api.MonsterModPlain | undefined)}
  {#if m?.Timed}<span title="Timed: the timeline schedules it" data-timed>◷</span>{/if}
  {#if m?.WikiValue}<span class="text-worse" title="At least one of its numbers rests on the wiki alone" data-wiki>wiki</span>{/if}
  {#if m?.Inert}<span class="sr-only" data-inert>cannot change kill time</span>{/if}
{/snippet}

<section class="flex flex-col gap-1.5" aria-label="Monster mods" data-block="mods">
  <div class="field items-start">
    <span class="field-label">Monster mods</span>
    <span class="flex min-w-0 flex-wrap justify-end gap-1" aria-label="Monster mods of this encounter">
      {#each chosen as id (id)}
        {@const m = byId.get(id)}
        <span
          class={['mod-chip', m?.Inert && 'text-text-3']}
          title={m?.Inert ? `${m.Label}: cannot change kill time` : undefined}
          data-mod={id}
          data-inert={m?.Inert}
          data-timed={m?.Timed}
          ><span class="truncate">{m?.Label ?? id}</span>{@render marks(m)}<button
            type="button"
            class="mod-remove"
            aria-label="Remove {m?.Label ?? id}"
            onclick={() =>
              onedit(
                withMods(
                  encounter,
                  chosen.filter((x) => x !== id)
                )
              )}
            data-remove-mod={id}>✕</button
          ></span>
      {/each}
      <Button size="2xs" aria-expanded={adding} onclick={() => (adding = !adding)} data-add-mod>Add</Button>
    </span>
  </div>

  {#if adding}
    <div class="flex flex-col gap-1 rounded-md border border-line p-2" data-mod-picker>
      <SearchField size="sm" label="Search monster mods" placeholder="Search monster mods" bind:value={query} />
      <ul class="m-0 flex max-h-75 list-none flex-col gap-0.5 overflow-auto p-0 text-12" aria-label="Monster mods to add">
        {#each offered as m (m.ID)}
          <li>
            <button
              type="button"
              class={['choice-card flex w-full flex-wrap items-center gap-x-2 px-2 py-1 text-left', m.Inert && 'text-text-3']}
              title={m.Inert ? 'Cannot change kill time' : undefined}
              data-offer={m.ID}
              data-inert={m.Inert}
              onclick={() => {
                onedit(withMods(encounter, [...chosen, m.ID]));
                query = '';
              }}><span>{m.Label}</span>{@render marks(m)}</button>
          </li>
        {:else}
          <li class="text-text-3" data-no-offer>{mods.length ? 'No match' : '–'}</li>
        {/each}
      </ul>
      {#if modWaits.length}<span class="contents" data-waits={modWaits.join('; ')}
          ><InfoDot text="Not in this data version yet: {modWaits.join('; ')}" label="Monster mods that wait for game data" /></span
        >{/if}
    </div>
  {/if}
</section>

<style>
  .mod-chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    max-width: 100%;
    padding: 1px 4px 1px 8px;
    border: 1px solid var(--color-line);
    border-radius: 999px;
    font-size: var(--text-11);
  }
  .mod-remove {
    padding: 0 2px;
    border: 0;
    background: none;
    color: var(--color-text-3);
    font: inherit;
    cursor: pointer;
  }
  .mod-remove:hover {
    color: var(--color-text);
  }
</style>
