<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import Button from '$lib/design/Button.svelte';
  import Checkbox from '$lib/design/Checkbox.svelte';
  import { logError } from '$lib/utils';
  import type { enemy } from '$lib/types';
  import type { RunStore, BoardRow } from './run/store';
  import type { EncounterEditor } from './run/encounters';
  import { QUICK_PICKS } from './run/encounters';
  import { headlineForm, secondsText, TTK_TITLE, TTL_TITLE } from './run/headline';
  import { releasePageClient, ttkEditor, ttkStore } from './run/page';

  // the page's shell: it owns the store and the encounter writes and hands plain values down; until the board,
  // timeline and account parts land it shows them as plain text with data attributes
  let {
    store = ttkStore(),
    editor = ttkEditor(),
    release = releasePageClient
  }: { store?: RunStore; editor?: EncounterEditor; release?: () => unknown } = $props();

  const view = store.view;

  onMount(() => store.setActive(true));
  onDestroy(() => {
    store.setActive(false);
    void Promise.resolve(release()).catch(logError);
  });

  const write = (p: Promise<unknown>) => void p.catch(logError);

  const rows = $derived($view.rows);
  const saved = $derived(rows.filter((r) => r.saved));
  const selected = $derived(rows.find((r) => r.key === $view.selected) ?? rows[0]);
  const others = $derived($view.sets.filter((s) => s.ID !== $view.configSet && (s.Names?.length ?? 0) > 0));
  const result = $derived(selected?.result);

  const toggleStart = (r: BoardRow) => {
    const start = r.request.Start === 'warm' ? 'cold' : 'warm';
    const next: enemy.Encounter = { ...r.encounter, Settings: { ...r.encounter.Settings, Start: start } };
    write(editor.update(r.index, next));
  };
</script>

<section class="flex flex-col gap-3" data-ttk-page data-config-set={$view.configSet}>
  <header class="flex flex-wrap items-center gap-3">
    <h2 class="text-16 font-semibold">
      <abbr title={TTK_TITLE}>TTK</abbr> / <abbr title={TTL_TITLE}>TTL</abbr>
    </h2>
    <span class="text-13 text-text-2">Encounters of config set {$view.configSetTitle}</span>
    <Checkbox checked={$view.autoRun} onchange={(e: Event) => store.setAutoRun((e.currentTarget as HTMLInputElement).checked)} data-auto-run
      >Auto-run while this page is open</Checkbox>
    {#if !$view.autoRun}<Button size="xs" onclick={() => store.runAll()} data-run-all>Run all</Button>{/if}
  </header>

  {#if $view.error}<p class="note" role="alert" data-ttk-error>{$view.error}</p>{/if}

  {#if $view.baseline}
    <p class="text-13" data-baseline={$view.baseline.build} data-pinned={$view.baseline.pinned}>
      Compared with {$view.baseline.label}{$view.baseline.pinned ? ' (pinned)' : ''}.
      {#if $view.baseline.pinned}<Button size="2xs" onclick={() => store.unpin()}>Unpin</Button>{:else}<Button size="2xs" onclick={() => store.pin()}
          >Pin</Button
        >{/if}
    </p>
    {#if $view.status}<p class="text-13" data-status>{$view.status.sentence}</p>{/if}
  {:else}
    <p class="text-13 text-text-2" data-baseline="">No earlier run to compare.</p>
  {/if}

  {#if saved.length === 0}
    <p class="text-13" data-empty>
      How long this build takes to kill an enemy: time to kill (TTK) until it is dead, and time to lethal (TTL) until enough damage is committed that it will
      die. Below is the Config page's enemy; nothing is saved to the build until you add an encounter.
    </p>
  {/if}
  <div class="flex flex-wrap items-center gap-2 text-13" data-quick-picks>
    <span>{saved.length === 0 ? 'Quick picks:' : 'Add:'}</span>
    {#each QUICK_PICKS as pick (pick.label)}
      <Button size="xs" onclick={() => write(editor.create(pick.encounter))} data-quick-pick={pick.label}>{pick.label}</Button>
    {/each}
  </div>

  {#if others.length}
    <div class="flex flex-wrap items-center gap-2 text-13" data-copy-from>
      <span>Copy from config set:</span>
      {#each others as set (set.ID)}
        <Button size="2xs" onclick={() => write(editor.copyFrom(set.ID))} data-copy-set={set.ID}>{set.Title} ({set.Names?.length})</Button>
      {/each}
    </div>
  {/if}

  <ol class="flex flex-col gap-1" data-board>
    {#each rows as r (r.key)}
      {@const s = r.current}
      <li
        class={['flex flex-wrap items-center gap-2 text-13', r.dimmed && 'opacity-60']}
        data-row={r.key}
        data-saved={r.saved}
        data-state={r.state}
        data-dimmed={r.dimmed}
        data-selected={r.key === selected?.key}
        data-outcome={s?.Outcome}
        data-ttk={s?.DeadSeconds}
        data-ttl={s?.LethalSeconds}
        data-change={r.change?.form}
        data-change-seconds={r.change && 'seconds' in r.change ? r.change.seconds : undefined}>
        <Button variant="bare" onclick={() => store.select(r.key)}>{r.encounter.Name}</Button>
        <span class="text-text-2"
          >{r.summary.Kind} · L{r.summary.AreaLevel} · {r.summary.Start} start · {r.summary.MonsterMods} mods{#each r.summary.Settings ?? [] as setting (setting)}
            · {setting}{/each}</span>
        <span data-row-state>{r.state}{r.state === 'running' && r.phase ? `: ${r.phase}` : ''}</span>
        {#if s && s.Outcome === 'killed'}<span
            ><abbr title={TTK_TITLE}>TTK</abbr> {secondsText(s.DeadSeconds)} · <abbr title={TTL_TITLE}>TTL</abbr> {secondsText(s.LethalSeconds)}</span
          >{/if}
        {#if r.state === 'not-killed'}<span>not killed in {secondsText(r.result?.Status.CapSeconds)}</span>{/if}
        {#if r.reason}<span data-reason>{r.reason}</span>{/if}
        <Button size="2xs" onclick={() => store.run(r.key)} data-run>Run</Button>
        {#if r.saved}
          <Button size="2xs" onclick={() => toggleStart(r)} data-toggle-start>Start {r.request.Start === 'warm' ? 'cold' : 'warm'}</Button>
          <Button size="2xs" disabled={r.index === 0} onclick={() => write(editor.move(r.index, r.index - 1))} data-move-up>Up</Button>
          <Button size="2xs" variant="danger" onclick={() => write(editor.remove(r.index))} data-delete>Delete</Button>
        {:else}
          <Button size="2xs" onclick={() => write(editor.create({ ...r.encounter, Name: 'Config enemy' }))} data-save-row>Save</Button>
        {/if}
      </li>
    {/each}
  </ol>

  {#if result && selected}
    {@const form = headlineForm(result)}
    <div
      class={['flex flex-wrap gap-4 text-14', selected.dimmed && 'opacity-60']}
      data-headline={form}
      data-ttk={result.Averaged?.DeadSeconds}
      data-ttl={result.Averaged?.LethalSeconds}
      data-hits={result.Hits.ExpectedHits}
      data-one-shot={result.Hits.Exact ? result.Hits.OneShotFraction : undefined}
      data-kps={result.Pack?.KillsPerSecond}
      data-range-low={result.Ranged?.AllLow.DeadSeconds}
      data-range-high={result.Ranged?.AllHigh.DeadSeconds}
      data-cap={result.Status.CapSeconds}
      data-map-total={result.Map?.TotalSeconds}>
      {#if form === 'failed'}
        <span>Failed: {result.Status.Reason}</span>
      {:else if form === 'not-killed'}
        <span>Not killed in {secondsText(result.Status.CapSeconds)}</span>
      {:else if form === 'map'}
        <span>Map: {secondsText(result.Map?.TotalSeconds)}</span>
      {:else}
        {#if form === 'pack'}<span>{result.Pack?.KillsPerSecond.toFixed(2)} kills per second</span>{/if}
        {#if form === 'hits'}<span>{result.Hits.ExpectedHits.toFixed(2)} hits, one-shot {(result.Hits.OneShotFraction * 100).toFixed(0)}%</span>{/if}
        <span><abbr title={TTK_TITLE}>TTK</abbr> {secondsText(result.Averaged?.DeadSeconds)}</span>
        <span><abbr title={TTL_TITLE}>TTL</abbr> {secondsText(result.Averaged?.LethalSeconds)}</span>
        {#if form === 'ranged'}<span>{secondsText(result.Ranged?.AllLow.DeadSeconds)} to {secondsText(result.Ranged?.AllHigh.DeadSeconds)}</span>{/if}
        {#if form === 'long'}<span>±{secondsText(result.Sampled?.StdDevSeconds)}</span>{/if}
      {/if}
    </div>
  {/if}
</section>
