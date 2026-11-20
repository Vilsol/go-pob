<script lang="ts">
  import type { api, enemy } from '$lib/types';
  import InfoDot from '../ui/InfoDot.svelte';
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
    STOCK_GROUPS,
    withCustom,
    withEnemy,
    type DerivedValue,
    type EnemyDerived
  } from './edit';

  // the enemy rows of the setup drawer (section 7.10): a grouped, searchable picker, then the derived pool, defences and
  // phases with their sources behind info dots; editing one forks the stock enemy into a custom one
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

<section class="flex flex-col gap-1.5" aria-label="Enemy" data-block="enemy">
  <div class="field">
    <span class="field-label">Enemy</span>
    <span class="flex min-w-0 items-center gap-1">
      {#if forked}<span class="text-11 text-text-3" title="A custom enemy forked from the stock one" data-forked>custom</span>{/if}
      <button
        type="button"
        class="field-input truncate"
        aria-expanded={picking}
        aria-controls="ttk-enemy-picker"
        onclick={() => (picking = !picking)}
        data-enemy-current={encounter.Enemy.Stock}>{enemyName} ▾</button>
    </span>
  </div>

  {#if picking}
    <div id="ttk-enemy-picker" class="flex flex-col gap-1.5 rounded-md border border-line p-2" data-enemy-picker>
      <SearchField size="sm" label="Search enemies" placeholder="Search enemies" bind:value={query} />
      {#each groups as g (g.kind)}
        <div role="group" aria-label={g.label} class="flex flex-col gap-0.5" data-group={g.kind}>
          <span class="text-11 text-text-3">{g.label}</span>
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
                >{s.Name}{#if s.Level}<span class="ml-1 text-11 text-text-3">L{s.Level}</span>{/if}{#if waitsOf(s.ID)}<span class="ml-1 text-11 text-text-3"
                    >waits</span
                  >{/if}</button>
            {/each}
          {/if}
        </div>
      {/each}
      {#if stockWaits.length}<span class="contents" data-waits={stockWaits.join('; ')}
          ><InfoDot text="Not in this data version yet: {stockWaits.join('; ')}" label="Enemies that wait for game data" /></span
        >{/if}
    </div>
  {/if}

  {#if current?.Kind === 'monster'}
    <div class="field">
      <span class="field-label">Rarity</span>
      <Segmented
        label="Rarity"
        options={RARITIES.map((r) => ({ id: r, label: r }))}
        value={encounter.Enemy.Rarity || 'normal'}
        onchange={(id) => onedit(withEnemy(encounter, { Rarity: id }))} />
    </div>
  {/if}
  <label class="field">
    <span class="field-label">Area level</span>
    <NumberInput
      size="xs"
      class="w-18"
      min={1}
      max={100}
      value={encounter.Enemy.Level || current?.Level || null}
      placeholder="stock"
      onchange={(v) => onedit(withEnemy(encounter, { Level: v }))} />
  </label>

  <div class="flex flex-col gap-1" role="group" aria-label="Derived values" data-derived={enemyStats ? 'true' : 'none'}>
    {#each FIELDS as f (f.key)}
      {@const d = enemyStats?.Values.find((v) => v.Key === f.key)}
      {@const own = customValue(encounter.Enemy, f.key)}
      <div
        class="field"
        data-value={f.key}
        data-custom={own}
        data-low={d?.Low}
        data-high={d?.High}
        data-source={d?.Source}
        data-unchecked={d?.Unchecked || undefined}>
        <span class="field-label"
          >{f.label}{#if d}<InfoDot
              text="{own !== undefined ? `Custom; stock ${valueText(d)}` : valueText(d)} from {d.Source}.{d.Unchecked ? ' Not checked in game.' : ''}"
              label="Where {f.label} comes from" />{/if}</span>
        <NumberInput
          size="xs"
          class="w-24"
          label="{f.label} for this encounter"
          value={own ?? null}
          placeholder={d ? valueText(d) : ''}
          onchange={(v: number) => onedit(withCustom(encounter, f.key, v, enemyStats))} />
      </div>
    {/each}
  </div>

  {#if enemyStats?.Phases.length}
    <div class="field" data-phases>
      <span class="field-label">Phases</span>
      <span class="flex flex-col items-end gap-0.5 text-12">
        {#each enemyStats.Phases as ph, i (i)}
          <span
            class="font-mono"
            title="{ph.Label}: {ph.Source}{ph.Unchecked ? '. Not checked in game.' : ''}"
            data-phase={ph.Label}
            data-from={ph.FromFraction}
            data-to={ph.ToFraction}
            data-immune={ph.ImmuneSeconds}
            data-unchecked={ph.Unchecked || undefined}
            >{percentText(ph.FromFraction)} – {percentText(ph.ToFraction)}{#if ph.ImmuneSeconds > 0}<span class="text-text-3">
                · immune {ph.ImmuneSeconds} s</span
              >{/if}</span>
        {/each}
      </span>
    </div>
  {/if}
</section>
