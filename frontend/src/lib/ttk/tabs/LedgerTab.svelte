<script lang="ts">
  import type { result } from '$lib/types';
  import { damage, seconds } from '../account/format';

  type Props = { result: result.ResultPlain; fight?: result.FightPlain; brushed?: result.WindowPlain };
  let { result: r, fight, brushed }: Props = $props();

  const windowed = $derived(!!brushed?.Ledgers);
  const ledgers = $derived(brushed?.Ledgers ?? fight?.Ledgers ?? []);
  // a column per boss phase or time bucket: the fight's, or the fight's cut to a brushed window
  const buckets = $derived(windowed ? (brushed?.Buckets ?? []) : (fight?.Buckets ?? []));

  const enemyName = (l: result.LedgerPlain) => {
    const p = r.Pack;
    if (!p) return undefined;
    const kind = p.Enemies?.[l.Enemy]?.Kind ?? 0;
    const nth = (p.Enemies ?? []).slice(0, l.Enemy + 1).filter((e) => e.Kind === kind).length;
    return `${p.Kinds?.[kind]?.Label ?? 'Enemy'} ${nth}`;
  };

  const LINES: { id: keyof result.LedgerPlain; label: string }[] = [
    { id: 'PoolDamage', label: 'Pool at the start' },
    { id: 'AddedDamage', label: 'Added during the fight (recovery, guard)' },
    { id: 'CulledDamage', label: 'Removed by cull' },
    { id: 'EndPoolDamage', label: 'Left at the end' },
    { id: 'OverkillDamage', label: 'Overkill, inside the sources above' },
    { id: 'CommittedNeverDealtDamage', label: 'Committed but never dealt' }
  ];
</script>

<div class="flex flex-col gap-3" data-ledger-tab data-windowed={windowed || undefined}>
  {#if windowed && brushed}
    <span class="window-chip" title="The ledger follows the window selected on the timeline" data-ledger-window
      >{seconds(brushed.StartSeconds)} – {seconds(brushed.EndSeconds)}</span>
  {/if}
  {#each ledgers as l (l.Enemy)}
    {@const name = enemyName(l)}
    <div class="overflow-x-auto" data-ledger={l.Enemy}>
      <table class="w-full text-13" aria-label={name ? `Ledger of ${name}` : 'Ledger'}>
        {#if name}<caption class="pb-1 text-left font-semibold">{name}</caption>{/if}
        <thead>
          <tr class="text-11 tracking-caps text-text-3">
            <th scope="col" class="px-2 py-1 text-left font-normal">SOURCE</th>
            {#each buckets as b, i (i)}<th scope="col" class="px-2 py-1 text-right font-normal" data-bucket-head={i}>{b.Label.toUpperCase()}</th>{/each}
            <th scope="col" class="px-2 py-1 text-right font-normal">TOTAL</th>
          </tr>
        </thead>
        <tbody>
          {#each l.Sources ?? [] as s (s.Source)}
            <tr class="border-t border-surface-2" data-source={s.Source} data-damage={s.Damage}>
              <th scope="row" class="px-2 py-1 text-left font-normal">{s.Source}</th>
              {#each buckets as bucket, i (i)}
                <td class="px-2 py-1 text-right font-mono" data-bucket={i} data-bucket-label={bucket.Label} data-damage={s.BucketDamage?.[i]}
                  >{damage(s.BucketDamage?.[i] ?? 0)}</td>
              {/each}
              <td class="px-2 py-1 text-right font-mono">{damage(s.Damage)}</td>
            </tr>
          {/each}
        </tbody>
        <tbody class="text-text-2">
          {#each LINES as line (line.id)}
            <tr class="border-t border-surface-2" data-ledger-line={line.id} data-damage={l[line.id]}>
              <th scope="row" class="px-2 py-1 text-left font-normal" colspan={buckets.length + 1}>{line.label}</th>
              <td class="px-2 py-1 text-right font-mono">{damage(l[line.id] as number)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <span class="text-text-3" title={r.Map ? 'A map index has no single fight: select one of its lines in the Map tab.' : undefined} data-ledger-empty>–</span>
  {/each}
</div>

<style>
  .window-chip {
    align-self: flex-start;
    padding: 2px 8px;
    border: 1px solid var(--color-ttk);
    border-radius: 999px;
    color: var(--color-ttk);
    font-family: var(--font-mono);
    font-size: var(--text-11);
  }
  table {
    border-collapse: collapse;
  }
  th,
  td {
    vertical-align: top;
  }
</style>
