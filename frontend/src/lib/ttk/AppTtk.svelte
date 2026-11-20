<script lang="ts">
  import { onDestroy, onMount, untrack } from 'svelte';
  import { goto } from '$app/navigation';
  import { base } from '$app/paths';
  import { logError } from '$lib/utils';
  import type { api, enemy, result } from '$lib/types';
  import Board, { type BoardLink } from './board/Board.svelte';
  import Headline from './headline/Headline.svelte';
  import Setup from './setup/Setup.svelte';
  import Timeline from './timeline/Timeline.svelte';
  import WhereTimeWent from './account/WhereTimeWent.svelte';
  import TtkTabs from './tabs/TtkTabs.svelte';
  import type { TabId } from './tabs/props';
  import { readStored, TAB_KEY } from './account/stored';
  import Button from '$lib/design/Button.svelte';
  import SetManager from '$lib/design/SetManager.svelte';
  import type { SetListOp } from '$lib/design/set_list';
  import { QUICK_PICKS, quickPicks } from './run/encounters';
  import type { Explain, TimeScale as BarScale } from './account/account';
  import { createTimeScale, fightBounds, timeToX, type TimeWindow } from './timeline/scale';
  import type { FightPick, Highlight, HoverSpan, Viewport, WindowRequest } from './timeline/types';
  import type { RunStore } from './run/store';
  import type { EncounterEditor } from './run/encounters';
  import { releasePageClient, ttkEditor, ttkStore } from './run/page';
  import Frame from './frame/Frame.svelte';
  import StripBand from './frame/StripBand.svelte';
  import HeadlineBand from './frame/HeadlineBand.svelte';
  import FightBand from './frame/FightBand.svelte';
  import DetailBand from './frame/DetailBand.svelte';

  // the page's shell: it owns the store and the encounter writes, ties the panels together (section 7.2) and hands them
  // plain values; it computes nothing a panel shows. The panels sit in the four bands of the frame.
  let {
    store = ttkStore(),
    editor = ttkEditor(),
    release = releasePageClient,
    viewport
  }: { store?: RunStore; editor?: EncounterEditor; release?: () => unknown; viewport?: Viewport } = $props();

  const view = store.view;

  onMount(() => store.setActive(true));
  onDestroy(() => {
    store.setActive(false);
    void Promise.resolve(release()).catch(logError);
  });

  const write = (p: Promise<unknown>) => void p.catch(logError);

  const rows = $derived($view.rows);
  const board = $derived(rows.find((r) => r.key === $view.selected) ?? rows[0]);
  // a map index's selected line shows that line's encounter in the panels below the map's table
  let mapLine = $state<string>();
  const lineRow = $derived(board?.summary.Kind === 'map' && mapLine ? rows.find((x) => x.key === mapLine) : undefined);
  const selected = $derived(lineRow ?? board);
  const r = $derived(selected?.result);
  const onselectline = (line: result.MapLinePlain) => {
    mapLine = line.Encounter && line.Encounter !== mapLine ? line.Encounter : undefined;
    if (mapLine) store.show(mapLine);
  };

  // the setup's pickers, read once from the worker
  let stock = $state<api.StockCataloguePlain>({ Enemies: [], Waits: [] });
  let mods = $state<api.ModCataloguePlain>({ Mods: [], Waits: [] });
  let cataloguesAsked = false;
  const loadCatalogues = () => {
    if (cataloguesAsked) return;
    cataloguesAsked = true;
    store.catalogues().then((c) => ((stock = c.stock), (mods = c.mods)), logError);
  };
  $effect(() => {
    if (selected) untrack(loadCatalogues);
  });

  // what the panels below the board show of the selected row's result; reset when that result changes
  let pick = $state<FightPick>();
  let picked = $state<result.FightPlain>();
  let trace = $state<result.WindowPlain>();
  let brushed = $state<result.WindowPlain>();
  let brushedBaseline = $state<result.WindowPlain>();
  let boundGhost = $state<result.WindowPlain>();
  let bound = $state<'low' | 'high'>('low');
  let rangedInput = $state<string>();
  let highlight = $state<Highlight>();
  let lit = $state<string>();
  let cursor = $state<number>();
  let holds = $state<result.HoldPlain[]>([]);
  let holding = $state<string[]>([]);
  const storedTab = readStored(TAB_KEY) as TabId | undefined;
  let tab = $state<TabId>(storedTab && ['ledger', 'distribution', 'assumed', 'ranking'].includes(storedTab) ? storedTab : 'ledger');
  let explain = $state<Explain>('dead');
  let stateShown = $state<number>();
  let lastWindow: WindowRequest | undefined;
  let lastBrush: WindowRequest | undefined;

  const boardKey = $derived(board?.key);
  $effect(() => {
    void boardKey;
    untrack(() => (mapLine = undefined));
  });

  const identity = $derived(`${selected?.key}|${selected?.run}|${r?.Status.Phases?.length ?? 0}`);
  $effect(() => {
    void identity;
    untrack(() => {
      pick = picked = trace = brushed = brushedBaseline = boundGhost = highlight = lit = stateShown = undefined;
      holds = [];
      holding = [];
      lastWindow = undefined;
    });
  });

  // the sampled fight by default, the averaged one by the switch, or one re-run from a seed
  const fight = $derived.by(() => {
    if (!r) return undefined;
    if (pick?.pick === 'averaged') return r.Averaged;
    if (pick?.pick === 'median') return r.Median ?? r.Averaged;
    return picked ?? r.Median ?? r.Averaged;
  });
  const ref = $derived(fight ? { Kind: fight.Kind, Seed: fight.Seed, Ranged: '', Bound: '' as const } : undefined);

  // between phase 1 and phase 2 the averaged fight is shown dimmed and labelled; a stale result is dimmed too
  const phaseOne = $derived(!!r && !r.Median && selected?.state === 'running');
  const dimmed = $derived(!!selected?.dimmed || phaseOne);

  // one seconds scale for the timeline and the bars, shared while the timeline shows the whole fight
  const scale = createTimeScale();
  const scaleLayout = scale.layout;
  const barScale = $derived.by((): BarScale | undefined => {
    const w = $scale;
    const b = r && fight ? fightBounds(r, fight, selected?.baseline) : undefined;
    if (!b || w.start > b.start + 1e-9 || w.end < b.end - 1e-9) return undefined;
    const px = $scaleLayout.width > 0 ? { ...$scaleLayout } : undefined;
    return { startSeconds: w.start, endSeconds: w.end, x: (s) => timeToX(s, w, 1), px };
  });

  const key = () => selected?.key ?? '';
  const sameRow = (k: string, id: string) => selected?.key === k && identity === id;

  // a zoom asks the worker for the window again at the plot's width
  const onwindow = (q: WindowRequest) => {
    lastWindow = q;
    const k = key();
    const id = identity;
    if (!ref) return;
    store.trace(k, ref, q).then((w) => {
      if (sameRow(k, id) && lastWindow === q) trace = w;
    }, logError);
  };

  const onfight = (p: FightPick) => {
    pick = p;
    picked = trace = undefined;
    if (p.pick === 'averaged' || p.pick === 'median') return;
    const k = key();
    const id = identity;
    store.seed(k, p.seed, lastWindow?.Columns ?? 512).then((f) => {
      if (sameRow(k, id) && pick === p) picked = f;
    }, logError);
  };

  // a brushed window re-scopes the bars and the ledger to that window
  const onbrush = (w: TimeWindow | undefined) => {
    brushed = brushedBaseline = undefined;
    if (!w || !ref) return;
    const k = key();
    const id = identity;
    const ask = { StartSeconds: w.start, EndSeconds: w.end, Columns: lastWindow?.Columns ?? 240 };
    lastBrush = ask;
    store.trace(k, ref, ask).then((win) => {
      if (sameRow(k, id) && lastBrush === ask) brushed = win;
    }, logError);
    // the same window of the baseline run, while the worker keeps it: the window's bars' ghosts
    store.traceBaseline(k, ask).then((win) => {
      if (sameRow(k, id) && lastBrush === ask) brushedBaseline = win;
    }, logError);
  };

  // the other bound of a ranged result is one ghost line on the timeline
  $effect(() => {
    const ranged = r?.Ranged;
    const other = bound === 'low' ? 'high' : 'low';
    const input = rangedInput ?? '*';
    if (!ranged || !fight) return;
    const k = untrack(key);
    const id = untrack(() => identity);
    const end = Math.max(ranged.AllLow.DeadSeconds, ranged.AllHigh.DeadSeconds, fight.EndSeconds);
    store.trace(k, { Kind: 'averaged', Seed: 0, Ranged: input, Bound: other }, { StartSeconds: 0, EndSeconds: end, Columns: 240 }).then((w) => {
      if (sameRow(k, id)) boundGhost = w;
    }, logError);
  });

  const causeRows = $derived([...(fight?.Dead?.Rows ?? []), ...(fight?.Lethal?.Rows ?? [])]);

  // a bar hovered on the account lights its spans and tracks on the timeline
  const onbarhover = (cause: string | undefined, spans: readonly result.SpanPlain[]) => {
    if (!cause) {
      highlight = undefined;
      return;
    }
    const row = causeRows.find((c) => c.Cause === cause);
    highlight = { spans, tracks: (row?.Parts ?? []).map((p) => p.Track).filter((t) => !!t) };
  };

  // a span hovered on the timeline lights the bar it feeds: by its track, else the bar whose spans overlap it most
  const overlap = (c: result.CauseRowPlain, a: number, b: number) =>
    (c.Spans ?? []).reduce((sum, sp) => sum + Math.max(0, Math.min(b, sp.EndSeconds) - Math.max(a, sp.StartSeconds)), 0);
  const onspanhover = (s: HoverSpan | undefined) => {
    if (!s) {
      lit = undefined;
      return;
    }
    const byTrack = s.track ? causeRows.find((c) => (c.Parts ?? []).some((p) => p.Track === s.track) || c.Cause === s.track) : undefined;
    let best: result.CauseRowPlain | undefined;
    let most = 0;
    for (const c of causeRows) {
      const o = overlap(c, s.startSeconds, s.endSeconds);
      if (o > most) [best, most] = [c, o];
    }
    lit = (byTrack ?? best)?.Cause;
  };

  // every board cell links to the panel or tab that explains it
  const panels: Record<string, HTMLElement | undefined> = $state({});
  // the inspector column's slots, which hold the timeline's readout and the cause panel
  let readoutAt = $state<HTMLElement>();
  let causeAt = $state<HTMLElement>();
  let shown = $state<string>();
  const show = (panel: string) => {
    shown = panel;
    panels[panel]?.scrollIntoView?.({ block: 'nearest', behavior: 'smooth' });
  };

  // clicking a bar zooms the timeline to its spans
  const onzoom = (_cause: string, spans: readonly result.SpanPlain[]) => {
    if (!spans.length) return;
    scale.set({ start: Math.min(...spans.map((s) => s.StartSeconds)), end: Math.max(...spans.map((s) => s.EndSeconds)) });
    show('timeline');
  };

  // "if this were gone" on click, a real re-run in the worker
  const onhold = (cause: string) => {
    if (holding.includes(cause)) return;
    const k = key();
    const id = identity;
    holding = [...holding, cause];
    const done = () => (holding = holding.filter((c) => c !== cause));
    store.hold(k, cause).then(
      (h) => {
        if (!sameRow(k, id)) return;
        done();
        if (h) holds = [...holds, h];
      },
      (e: Error) => {
        done();
        logError(e);
      }
    );
  };

  const onlink = (k: string, target: BoardLink) => {
    store.select(k);
    switch (target) {
      case 'lethal':
        cursor = rows.find((x) => x.key === k)?.result?.Averaged?.LethalSeconds;
        show('timeline');
        break;
      case 'timeline':
        show('timeline');
        break;
      case 'ranged':
        tab = 'assumed';
        show('tabs');
        break;
      case 'distribution':
        tab = 'distribution';
        show('tabs');
        break;
      default:
        show('account');
    }
  };

  // the saved encounters are managed (rename, reorder, duplicate, delete) with the set manager every set list uses
  let managing = $state(false);
  const saved = $derived(rows.filter((x) => x.saved));
  const custom = QUICK_PICKS[QUICK_PICKS.length - 1].encounter;
  const onmanage = (op: SetListOp) => {
    const at = (i: number) => saved[i]?.encounter;
    switch (op.op) {
      case 'new':
        write(editor.create({ ...custom, Name: op.title || custom.Name }));
        break;
      case 'copy':
        if (at(op.index)) write(editor.create({ ...at(op.index), Name: op.title }));
        break;
      case 'rename':
        if (at(op.index)) write(editor.update(op.index, { ...at(op.index), Name: op.title }));
        break;
      case 'delete':
        write(editor.remove(op.index));
        break;
      case 'move':
        write(editor.move(op.from, op.to));
    }
  };

  const onedit = (index: number | undefined, e: enemy.Encounter) => write(index === undefined ? editor.create(e) : editor.update(index, e));
  const ranking = $derived($view.ranking?.key === selected?.key ? $view.ranking : undefined);
  const visited = $derived(stateShown === undefined ? undefined : r?.States?.[stateShown]);
</script>

<Frame data-ttk-page data-config-set={$view.configSet} data-shown={shown}>
  <StripBand>
    {#if $view.error}<p class="note" role="alert" data-ttk-error>{$view.error}</p>{/if}
    <div class="strip-content">
      <Board
        {rows}
        selected={board?.key}
        configSetTitle={$view.configSetTitle}
        autoRun={$view.autoRun}
        baseline={$view.baseline}
        status={$view.status}
        choices={$view.choices}
        onselect={(k: string) => store.select(k)}
        {onlink}
        onmove={(from: number, to: number) => write(editor.move(from, to))}
        onadd={(e: enemy.Encounter) => write(editor.create(e))}
        onaddmap={() => write(editor.addStandardMap())}
        quickPicks={quickPicks(stock.EnemyWaits)}
        preview={$view.preview}
        onrun={(k: string) => store.run(k)}
        onrunall={() => store.runAll()}
        onautorun={(on: boolean) => store.setAutoRun(on)}
        onpickbaseline={(b: string | undefined) => store.pick(b)}
        onpin={() => store.pin()}
        onunpin={() => store.unpin()} />
      {#if saved.length}
        <div class="flex items-center gap-2 text-13">
          <Button size="2xs" variant="ghost" onclick={() => (managing = true)} data-manage-encounters>Manage encounters</Button>
        </div>
        <SetManager
          bind:open={managing}
          title="Manage Encounters"
          noun="encounter"
          sets={saved.map((x) => x.encounter.Name)}
          current={Math.max(
            0,
            saved.findIndex((x) => x.key === board?.key)
          )}
          movable
          onactivate={(i: number) => saved[i] && store.select(saved[i].key)}
          onop={onmanage} />
      {/if}
    </div>
  </StripBand>

  <HeadlineBand flash={board?.key}>
    <Headline row={board} baselineLabel={$view.baseline?.label} {bound} onbound={(b: 'low' | 'high') => void (bound = b)} />
  </HeadlineBand>

  <FightBand flash={selected?.key}>
    {#snippet axis()}
      {#if lineRow && board?.result?.Map}
        <div data-panel="map" data-map-line-shown={mapLine}>
          <WhereTimeWent result={board.result} selectedLine={mapLine} {onselectline} />
        </div>
      {/if}

      {#if r && fight}
        <div bind:this={panels.timeline} data-panel="timeline">
          <Timeline
            result={r}
            {fight}
            {trace}
            baseline={selected?.baseline}
            boundGhost={r.Ranged ? boundGhost : undefined}
            {scale}
            {highlight}
            bind:cursor
            {dimmed}
            {viewport}
            {onwindow}
            {onfight}
            {onbrush}
            onhover={onspanhover}
            onstate={(i: number) => void (stateShown = i)}
            readoutTarget={readoutAt} />
        </div>
      {/if}

      {#if r && (fight || r.Map)}
        <div bind:this={panels.account} data-panel="account">
          <WhereTimeWent
            result={r}
            {fight}
            timeScale={barScale}
            {brushed}
            baseline={selected?.baseline}
            {lit}
            {holds}
            {holding}
            bind:explain
            onhover={onbarhover}
            {onzoom}
            {onhold}
            selectedLine={mapLine}
            {onselectline}
            {brushedBaseline}
            onclearbrush={() => (brushed = brushedBaseline = undefined)}
            causeTarget={causeAt} />
        </div>
      {/if}
    {/snippet}

    {#snippet inspector()}
      <Setup
        row={board}
        stock={[...(stock.Enemies ?? [])]}
        stockWaits={[...(stock.Waits ?? [])]}
        enemyWaits={[...(stock.EnemyWaits ?? [])]}
        mods={[...(mods.Mods ?? [])]}
        modWaits={[...(mods.Waits ?? [])]}
        sets={$view.sets}
        configSet={$view.configSet}
        configSetTitle={$view.configSetTitle}
        docked
        {onedit}
        oncopy={(set: number, names: string[]) => write(editor.copyFrom(set, names))}
        onskills={() => void goto(`${base}/skills`)} />
      <div class="contents" bind:this={readoutAt} data-inspector-slot="readout"></div>
      {#if visited && r}
        <aside class="flex flex-wrap items-center gap-3 text-13" aria-label="Visited state" data-visited-state={stateShown}>
          <span class="font-semibold">State {(stateShown ?? 0) + 1} of {r.States?.length}</span>
          {#each visited.Signature ?? [] as v (v.Owned)}<span data-owned={v.Owned}>{v.Owned}: {v.Value}</span>{/each}
          <span data-calc-dps={visited.Calc.DPS}>DPS {visited.Calc.DPS.toFixed(0)}</span>
          <span data-calc-hit={visited.Calc.HitDamage}>hit {visited.Calc.HitDamage.toFixed(0)}</span>
          <span>crit {(visited.Calc.CritChanceFraction * 100).toFixed(1)}%</span>
          <span>hit chance {(visited.Calc.HitChanceFraction * 100).toFixed(1)}%</span>
          <button type="button" class="underline" onclick={() => (stateShown = undefined)}>Close</button>
        </aside>
      {/if}
      <div class="contents" bind:this={causeAt} data-inspector-slot="cause"></div>
    {/snippet}
  </FightBand>

  <DetailBand>
    {#if r && (fight || r.Map)}
      <div bind:this={panels.tabs} data-panel="tabs">
        <TtkTabs
          result={r}
          {fight}
          {brushed}
          ranking={ranking?.ranking}
          rankingRunning={ranking?.running}
          rankingQueued={ranking?.queued}
          previewing={$view.preview?.whatIf}
          bind:tab
          onseed={(seed: number) => onfight({ pick: 'bin', seed })}
          onranged={(input: result.RangedInputPlain) => void (rangedInput = input.ID)}
          onconfig={() => void goto(`${base}/configuration`)}
          onrank={() => selected && store.rank(selected.key)}
          onstoprank={() => store.stopRank()}
          onpreview={(whatIf: string) => store.preview(whatIf)}
          onsimulate={ranking?.live ? (ids: string[] | 'all') => store.simulateRows(ids) : undefined} />
        {#if ranking?.error}<p class="note text-13" data-ranking-error>{ranking.error}</p>{/if}
        {#if $view.preview?.error}<p class="note text-13" data-preview-error>{$view.preview.error}</p>{/if}
      </div>
    {/if}
  </DetailBand>
</Frame>

<style>
  .strip-content {
    display: flex;
    flex: 1 0 auto;
    flex-direction: column;
    gap: calc(var(--spacing) * 2);
    min-width: 0;
    max-width: 100%;
  }
</style>
