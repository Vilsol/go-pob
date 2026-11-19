<script lang="ts">
  import type { api } from '$lib/types';
  import Button from '$lib/design/Button.svelte';
  import Checkbox from '$lib/design/Checkbox.svelte';

  // "Copy from config set" (section 7.10): the other sets with their encounters; the user ticks all or some and they
  // are added to the active set
  type Props = {
    sets: api.ConfigSetEncountersPlain[];
    configSet: number;
    configSetTitle: string;
    oncopy: (configSet: number, names: string[]) => void;
  };
  let { sets, configSet, configSetTitle, oncopy }: Props = $props();

  const others = $derived(sets.filter((s) => s.ID !== configSet && (s.Names?.length ?? 0) > 0));
  let ticked = $state<Record<number, string[]>>({});
  const names = (id: number) => ticked[id] ?? [];
  const toggle = (id: number, name: string, on: boolean) => {
    const now = names(id).filter((n) => n !== name);
    ticked = { ...ticked, [id]: on ? [...now, name] : now };
  };
</script>

{#if others.length}
  <section class="flex flex-col gap-1.5 text-12" aria-labelledby="ttk-setup-copy" data-block="copy">
    <h3 id="ttk-setup-copy" class="text-12 font-semibold text-text-2 uppercase">Copy from config set</h3>
    {#each others as set (set.ID)}
      {@const all = set.Names ?? []}
      <fieldset class="m-0 flex flex-col gap-0.5 border-0 p-0" data-copy-set={set.ID}>
        <legend class="font-semibold">{set.Title}</legend>
        <Checkbox
          checked={names(set.ID).length === all.length}
          indeterminate={names(set.ID).length > 0 && names(set.ID).length < all.length}
          onchange={(e: Event) => (ticked = { ...ticked, [set.ID]: (e.currentTarget as HTMLInputElement).checked ? [...all] : [] })}
          data-copy-all>All</Checkbox>
        {#each all as n (n)}
          <Checkbox
            class="pl-4"
            checked={names(set.ID).includes(n)}
            onchange={(e: Event) => toggle(set.ID, n, (e.currentTarget as HTMLInputElement).checked)}
            data-copy-name={n}>{n}</Checkbox>
        {/each}
        <Button
          size="2xs"
          class="mt-0.5 self-start"
          disabled={names(set.ID).length === 0}
          onclick={() => {
            oncopy(
              set.ID,
              all.filter((n) => names(set.ID).includes(n))
            );
            ticked = { ...ticked, [set.ID]: [] };
          }}
          data-copy>Add {names(set.ID).length || ''} to {configSetTitle}</Button>
      </fieldset>
    {/each}
  </section>
{/if}
