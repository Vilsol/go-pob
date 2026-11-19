<script lang="ts">
  import type { api, enemy } from '$lib/types';
  import Button from '$lib/design/Button.svelte';
  import Icon from '$lib/design/Icon.svelte';
  import SearchField from '$lib/design/SearchField.svelte';
  import { withMods } from './edit';

  // the monster mods of an encounter (section 7.10): rows with remove, and a picker over the monster-domain mods;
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
  {#if m?.Timed}<span class="text-11 text-text-2" title="Timed: the timeline schedules it" data-timed>◷ timed</span>{/if}
  {#if m?.WikiValue}<span class="text-11 text-worse" title="At least one of its numbers rests on the wiki alone" data-wiki>wiki value</span>{/if}
  {#if m?.Inert}<span class="text-11 text-text-2" data-inert>cannot change kill time</span>{/if}
{/snippet}

<section class="flex flex-col gap-1.5" aria-labelledby="ttk-setup-mods" data-block="mods">
  <div class="flex items-center gap-2">
    <h3 id="ttk-setup-mods" class="text-12 font-semibold text-text-2 uppercase">Monster mods</h3>
    <Button size="2xs" aria-expanded={adding} onclick={() => (adding = !adding)} data-add-mod>Add</Button>
  </div>
  {#if chosen.length === 0}
    <p class="note-sm">None.</p>
  {:else}
    <ul class="m-0 flex list-none flex-col gap-0.5 p-0 text-12" aria-label="Monster mods of this encounter">
      {#each chosen as id (id)}
        {@const m = byId.get(id)}
        <li class={['flex flex-wrap items-center gap-x-2', m?.Inert && 'text-text-3']} data-mod={id} data-inert={m?.Inert} data-timed={m?.Timed}>
          <span>{m?.Label ?? id}</span>
          {@render marks(m)}
          <Button
            variant="close"
            class="ml-auto"
            aria-label="Remove {m?.Label ?? id}"
            onclick={() =>
              onedit(
                withMods(
                  encounter,
                  chosen.filter((x) => x !== id)
                )
              )}
            data-remove-mod={id}><Icon name="close" size={12} /></Button>
        </li>
      {/each}
    </ul>
  {/if}

  {#if adding}
    <div class="flex flex-col gap-1 rounded-md border border-line p-2" data-mod-picker>
      <SearchField size="sm" label="Search monster mods" placeholder="Search monster mods" bind:value={query} />
      <ul class="m-0 flex max-h-75 list-none flex-col gap-0.5 overflow-auto p-0 text-12" aria-label="Monster mods to add">
        {#each offered as m (m.ID)}
          <li>
            <button
              type="button"
              class={['choice-card flex w-full flex-wrap items-center gap-x-2 px-2 py-1 text-left', m.Inert && 'text-text-3']}
              data-offer={m.ID}
              data-inert={m.Inert}
              onclick={() => {
                onedit(withMods(encounter, [...chosen, m.ID]));
                query = '';
              }}><span>{m.Label}</span>{@render marks(m)}</button>
          </li>
        {:else}
          <li class="note-sm">{mods.length ? 'No monster mod matches.' : 'The monster mods are not in this data version yet.'}</li>
        {/each}
      </ul>
      {#if modWaits.length}<p class="note-sm" data-waits>Not in this data version yet: {modWaits.join('; ')}</p>{/if}
    </div>
  {/if}
</section>
