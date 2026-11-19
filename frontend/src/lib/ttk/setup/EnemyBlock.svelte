<script lang="ts">
  import type { api, enemy } from '$lib/types';
  import Button from '$lib/design/Button.svelte';
  import NumberInput from '$lib/design/NumberInput.svelte';
  import SearchField from '$lib/design/SearchField.svelte';
  import Segmented from '$lib/design/Segmented.svelte';
  import { amountText, percentText } from '../board/format';
  import {
    customValue,
    isForked,
    isFullyCustom,
    pickCustom,
    pickStock,
    RARITIES,
    resetToStock,
    STOCK_GROUPS,
    withCustom,
    withEnemy,
    type DerivedValue,
    type EnemyDerived
  } from './edit';

  // the enemy block of the setup (section 7.10): a grouped, searchable picker, then the derived pool, defences and
  // phases, each with its source; editing one forks the stock enemy into a custom one
  type Props = {
    encounter: enemy.Encounter;
    stock: enemy.StockEntryPlain[];
    // tables the loaded game data does not carry yet, as the catalogue names them
    stockWaits?: string[];
    // the stock fights a run refuses until the game data has the tables named
    enemyWaits?: api.StockWaitsPlain[];
    enemyStats?: EnemyDerived;
    onedit: (next: enemy.Encounter) => void;
  };
  let { encounter, stock, stockWaits = [], enemyWaits = [], enemyStats, onedit }: Props = $props();
  const waitsOf = (id: string) => enemyWaits.find((w) => w.ID === id)?.Waits?.join('; ');

  let picking = $state(false);
  let query = $state('');

  const current = $derived(stock.find((s) => s.ID === encounter.Enemy.Stock));
  const fullyCustom = $derived(isFullyCustom(encounter.Enemy));
  const forked = $derived(!fullyCustom && isForked(encounter.Enemy));
  const enemyName = $derived(fullyCustom ? (encounter.Enemy.Custom?.Name ?? 'Custom enemy') : (current?.Name ?? (encounter.Enemy.Stock || 'Config enemy')));
  const groups = $derived.by(() => {
    const q = query.trim().toLowerCase();
    return STOCK_GROUPS.map((g) => ({
      ...g,
      entries: g.kind === 'custom' ? [] : stock.filter((s) => s.Kind === g.kind && (!q || s.Name.toLowerCase().includes(q)))
    })).filter((g) => (g.kind === 'custom' ? !q || 'custom'.includes(q) : g.entries.length > 0));
  });

  const FIELDS: { key: DerivedValue['Key']; label: string; unit: '' | '%' }[] = [
    { key: 'Life', label: 'Life', unit: '' },
    { key: 'EnergyShield', label: 'Energy shield', unit: '' },
    { key: 'Armour', label: 'Armour', unit: '' },
    { key: 'Evasion', label: 'Evasion', unit: '' },
    { key: 'AilmentThreshold', label: 'Ailment threshold', unit: '' },
    { key: 'Fire', label: 'Fire resistance', unit: '%' },
    { key: 'Cold', label: 'Cold resistance', unit: '%' },
    { key: 'Lightning', label: 'Lightning resistance', unit: '%' },
    { key: 'Chaos', label: 'Chaos resistance', unit: '%' }
  ];
  const show = (v: number, unit: '' | '%') => (unit === '%' ? `${v}%` : amountText(v));
  const valueText = (d: DerivedValue) => (d.Low === d.High ? show(d.Low, d.Unit) : `${show(d.Low, d.Unit)} – ${show(d.High, d.Unit)}`);
</script>

<section class="flex flex-col gap-2" aria-labelledby="ttk-setup-enemy" data-block="enemy">
  <h3 id="ttk-setup-enemy" class="text-12 font-semibold text-text-2 uppercase">Enemy</h3>
  <div class="flex flex-wrap items-center gap-2">
    <Button size="sm" aria-expanded={picking} aria-controls="ttk-enemy-picker" onclick={() => (picking = !picking)} data-enemy-current={encounter.Enemy.Stock}
      >{enemyName}</Button>
    {#if forked}<span class="text-12 text-text-2" data-forked>custom, from stock</span>{/if}
    {#if forked}<Button size="2xs" onclick={() => onedit(resetToStock(encounter))} data-reset>Reset to stock</Button>{/if}
  </div>

  {#if picking}
    <div id="ttk-enemy-picker" class="flex flex-col gap-1.5 rounded-md border border-line p-2" data-enemy-picker>
      <SearchField size="sm" label="Search enemies" placeholder="Search enemies" bind:value={query} />
      {#each groups as g (g.kind)}
        <div role="group" aria-label={g.label} class="flex flex-col gap-0.5" data-group={g.kind}>
          <span class="text-11 text-text-2">{g.label}</span>
          {#if g.kind === 'custom'}
            <button
              type="button"
              class="choice-card px-2 py-1 text-left text-13"
              aria-pressed={fullyCustom}
              data-pick="custom"
              onclick={() => {
                onedit(pickCustom(encounter));
                picking = false;
              }}>Custom enemy</button>
          {:else}
            {#each g.entries as s (s.ID)}
              <button
                type="button"
                class="choice-card px-2 py-1 text-left text-13"
                aria-pressed={s.ID === encounter.Enemy.Stock}
                data-pick={s.ID}
                onclick={() => {
                  onedit(pickStock(encounter, s));
                  picking = false;
                }}
                title={waitsOf(s.ID) ? `A run waits for game data not published yet: ${waitsOf(s.ID)}` : undefined}
                data-waits={waitsOf(s.ID)}
                >{s.Name}{#if s.Level}<span class="ml-1 text-11 text-text-2">L{s.Level}</span>{/if}{#if waitsOf(s.ID)}<span class="ml-1 text-11 text-text-3"
                    >waits for game data</span
                  >{/if}</button>
            {/each}
          {/if}
        </div>
      {/each}
      {#if stockWaits.length}<p class="note-sm" data-waits>Not in this data version yet: {stockWaits.join('; ')}</p>{/if}
    </div>
  {/if}

  <div class="flex flex-wrap items-center gap-3 text-12">
    <label class="flex items-center gap-1.5"
      ><span class="text-text-2">Area level</span><NumberInput
        size="xs"
        class="w-16"
        min={1}
        max={100}
        value={encounter.Enemy.Level || current?.Level || null}
        placeholder="stock"
        onchange={(v) => onedit(withEnemy(encounter, { Level: v }))} /></label>
    {#if current?.Kind === 'monster'}
      <Segmented
        label="Rarity"
        options={RARITIES.map((r) => ({ id: r, label: r }))}
        value={encounter.Enemy.Rarity || 'normal'}
        onchange={(id) => onedit(withEnemy(encounter, { Rarity: id }))} />
    {/if}
  </div>

  <table class="w-full text-12" aria-label="Derived values" data-derived>
    <thead class="sr-only"><tr><th scope="col">Value</th><th scope="col">Stock</th><th scope="col">This encounter</th><th scope="col">Source</th></tr></thead>
    <tbody>
      {#each FIELDS as f (f.key)}
        {@const d = enemyStats?.Values.find((v) => v.Key === f.key)}
        {@const own = customValue(encounter.Enemy, f.key)}
        <tr class="border-b border-surface-2" data-value={f.key} data-custom={own} data-low={d?.Low} data-high={d?.High}>
          <th scope="row" class="py-1 text-left font-normal text-text-2">{f.label}</th>
          <td class={['py-1 text-right font-mono', own !== undefined && 'text-text-3 line-through']}>{d ? valueText(d) : '-'}</td>
          <td class="py-1 pl-2">
            <NumberInput
              size="xs"
              class="w-24"
              label="{f.label} for this encounter"
              value={own ?? null}
              placeholder={d ? (d.Low === d.High ? String(d.Low) : 'range') : ''}
              onchange={(v: number) => onedit(withCustom(encounter, f.key, v, enemyStats))} />
          </td>
          <td class="py-1 pl-2 text-11 text-text-2">
            {#if own !== undefined}custom{:else if d}{d.Source}{#if d.Unchecked}<span class="ml-1 text-worse" data-unchecked>not checked in game</span
                >{/if}{:else}
              <span data-no-source>not derived</span>{/if}
          </td>
        </tr>
      {/each}
    </tbody>
  </table>
  {#if !enemyStats}<p class="note-sm" data-no-derived>
      The stock values and their sources are not available for this enemy; values typed here are used as they are.
    </p>{/if}

  {#if enemyStats?.Phases.length}
    <ul class="m-0 flex list-none flex-col gap-0.5 p-0 text-12" aria-label="Phases" data-phases>
      {#each enemyStats.Phases as ph, i (i)}
        <li class="flex flex-wrap gap-x-2" data-phase={ph.Label} data-from={ph.FromFraction} data-to={ph.ToFraction} data-immune={ph.ImmuneSeconds}>
          <span class="font-semibold">{ph.Label}</span>
          <span class="font-mono">{percentText(ph.FromFraction)} – {percentText(ph.ToFraction)}</span>
          {#if ph.ImmuneSeconds > 0}<span>immune {ph.ImmuneSeconds} s</span>{/if}
          <span class="text-11 text-text-2">{ph.Source}</span>
          {#if ph.Unchecked}<span class="text-11 text-worse" data-unchecked>not checked in game</span>{/if}
        </li>
      {/each}
    </ul>
  {/if}
</section>
