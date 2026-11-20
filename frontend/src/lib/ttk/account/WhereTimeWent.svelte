<script lang="ts">
  import type { result } from '$lib/types';
  import Button from '$lib/design/Button.svelte';
  import Dock from '$lib/design/mobile/Dock.svelte';
  import { TTK_TITLE, TTL_TITLE } from '../run/headline';
  import AccountBars from './AccountBars.svelte';
  import type { EndBar, Tail, WhereTimeWentProps } from './props';
  import CausePanel from './CausePanel.svelte';
  import MapIndexTable from './MapIndexTable.svelte';
  import { accountOf, axisOf, defaultScale, layoutAccount, type Explain, type Grouping, type ScaleMode } from './account';
  import { leversOf, REASONS } from './levers';
  import { seconds, signedSeconds } from './format';
  import { FOLD_KEYS, readStored, writeStored } from './stored';
  import { portal } from '../ui/tip';

  let {
    result: r,
    fight,
    timeScale,
    brushed,
    baseline,
    brushedBaseline,
    lit,
    holds,
    holding,
    selectedLine,
    explain = $bindable('dead'),
    onhover,
    onzoom,
    onhold,
    onselectline,
    onclearbrush,
    causeTarget
  }: WhereTimeWentProps = $props();

  const uid = $props.id();
  let folded = $state(readStored(FOLD_KEYS.account) === '1');
  let grouping = $state<Grouping>('cause');
  let scaleChoice = $state<ScaleMode>();
  let pinned = $state<string>();
  let hovered = $state<string>();
  let showBars = $state(false);
  let sheetFolded = $state(true);

  const shown = $derived(fight ?? r.Median ?? r.Averaged);
  const windowed = $derived(!!brushed?.Account);
  const lethalOk = $derived(!!shown?.Lethal);
  const basis = $derived<Explain>(explain === 'lethal' && lethalOk ? 'lethal' : 'dead');
  const account = $derived(brushed?.Account ?? accountOf(shown, basis));
  const byPhase = $derived(grouping === 'phase' && !windowed);
  const layout = $derived(account && layoutAccount(account, byPhase ? 'phase' : 'cause', shown?.Buckets ?? []));
  const scale = $derived(scaleChoice ?? (layout ? defaultScale(layout) : 'shared'));
  const phases = $derived(shown?.Annotations?.some((a) => a.Kind === 'phase') ?? false);

  const plain = $derived(basis === 'dead' && !windowed && !byPhase);
  // the baseline's rows for the view shown, keyed as the bars are: TTK or TTL by cause, or per bucket by phase
  const ghosts = $derived.by(() => {
    if (windowed) return new Map((brushedBaseline?.Account?.Rows ?? []).map((c) => [c.Cause, c.Seconds] as const));
    if (!baseline) return new Map<string, number>();
    if (byPhase) {
      const at = (label: string) => (shown?.Buckets ?? []).findIndex((b) => b.Label === label);
      return new Map((baseline.BucketCauses ?? []).filter((c) => at(c.Bucket) >= 0).map((c) => [`${c.Cause}@${at(c.Bucket)}`, c.Seconds] as const));
    }
    const list = basis === 'lethal' ? baseline.LethalCauses : baseline.Causes;
    return new Map((list ?? []).map((c) => [c.Cause, c.Seconds] as const));
  });
  const tails = $derived.by(() => {
    const out = new Map<string, Tail>();
    if (!plain) return out;
    for (const i of r.Ranged?.Inputs ?? []) {
      const t = out.get(i.Cause);
      out.set(
        i.Cause,
        t
          ? { low: Math.min(t.low, i.CauseLowSeconds), high: Math.max(t.high, i.CauseHighSeconds), inputs: [...t.inputs, i.ID] }
          : { low: i.CauseLowSeconds, high: i.CauseHighSeconds, inputs: [i.ID] }
      );
    }
    return out;
  });

  const killed = $derived(shown?.Killed ?? false);
  const end = $derived.by((): EndBar | undefined => {
    if (!account) return;
    const ranged = plain && r.Ranged ? { low: r.Ranged.AllLow.DeadSeconds, high: r.Ranged.AllHigh.DeadSeconds } : {};
    const common = { seconds: account.EndSeconds - account.StartSeconds, from: account.StartSeconds, to: account.EndSeconds, killed };
    if (windowed) return { ...common, label: `${seconds(account.StartSeconds)} to ${seconds(account.EndSeconds)}`, title: 'The brushed window' };
    if (!killed) return { ...common, label: `Not killed in ${seconds(r.Status.CapSeconds || account.EndSeconds)}`, title: TTK_TITLE };
    if (basis === 'lethal') return { ...common, label: 'TTL', title: TTL_TITLE };
    return { ...common, label: 'TTK', title: TTK_TITLE, lethal: shown?.LethalSeconds, ...ranged };
  });

  const extra = $derived([...ghosts.entries()].map(([k, s]) => (layout?.groups.flatMap((g) => g.rows).find((b) => b.key === k)?.from ?? 0) + s));
  const axis = $derived(layout && axisOf(layout, scale, [...extra, ...[...tails.values()].map((t) => t.high)], !windowed && !byPhase ? timeScale : undefined));
  // on the timeline's scale the track sits where the plot does, so the last bar ends under the TTK marker
  const aligned = $derived(axis && !axis.zoomed && !windowed && !byPhase ? timeScale?.px : undefined);

  const labelOf = (row: result.CauseRowPlain) =>
    r.Pack && row.Group === 'start' ? `Pack pool / (DPS × ${r.Pack.TargetsPerAction} targets per action)` : row.Label;
  const leverOf = (row: result.CauseRowPlain) => {
    if (!account) return;
    const first = leversOf(r, shown, account, row)[0]?.text;
    if (first) return first;
    const reasons = [...new Set((row.Spans ?? []).map((s) => s.Reason).filter(Boolean))].map((x) => REASONS[x] ?? x);
    return reasons.length ? reasons.join(', ') : undefined;
  };

  const rows = $derived(layout ? [...layout.groups.flatMap((g) => g.rows), ...layout.folded] : []);
  const focusKey = $derived(pinned ?? hovered);
  const focus = $derived.by(() => {
    if (!focusKey || !end) return;
    if (focusKey === 'end') return { key: 'end', seconds: end.seconds, label: end.label };
    const b = rows.find((x) => x.key === focusKey);
    return b && { key: b.key, row: b.row, seconds: b.seconds, label: labelOf(b.row) };
  });

  // a pin from another fight or explain mode that no longer has the row is dropped
  $effect(() => {
    if (pinned && pinned !== 'end' && !rows.some((b) => b.key === pinned)) pinned = undefined;
  });

  const enter = (key: string, row?: result.CauseRowPlain) => {
    hovered = key;
    onhover?.(row?.Cause, row?.Spans ?? []);
  };
  const leave = () => {
    hovered = undefined;
    onhover?.(undefined, []);
  };
  const pick = (key: string, row?: result.CauseRowPlain) => {
    pinned = pinned === key ? undefined : key;
    if (pinned) sheetFolded = false;
    if (pinned && row?.Spans?.length) onzoom?.(row.Cause, row.Spans);
  };

  const fold = () => {
    folded = !folded;
    writeStored(FOLD_KEYS.account, folded ? '1' : undefined);
  };

  const fightName = $derived(
    shown?.Kind === 'sampled' ? `one sampled fight (${shown.Pick === 'median' ? 'the median' : shown.Pick || 'picked'})` : 'the averaged fight'
  );
  const title = $derived(
    r.Map
      ? r.Map.Label
      : windowed && account
        ? `Where ${seconds(account.EndSeconds - account.StartSeconds)} from ${seconds(account.StartSeconds)} to ${seconds(account.EndSeconds)} went`
        : end
          ? `Where the ${seconds(end.seconds)} went`
          : 'Where the time went'
  );
  const exactSentence = $derived(r.Hits?.Exact && !windowed && layout && !showBars);
</script>

{#snippet seg(options: { id: string; label: string; title?: string; disabled?: boolean }[], value: string, label: string, choose: (id: string) => void)}
  <div role="group" aria-label={label} class="seg">
    {#each options as o (o.id)}
      <button type="button" class="seg-btn" title={o.title} disabled={o.disabled} aria-pressed={o.id === value} onclick={() => choose(o.id)}>{o.label}</button>
    {/each}
  </div>
{/snippet}

<section
  class="panel flex min-w-0 flex-col text-13"
  aria-labelledby="{uid}-title"
  data-account
  data-fight={shown?.Kind}
  data-basis={account?.Basis}
  data-grouping={byPhase ? 'phase' : 'cause'}
  data-scale={axis?.zoomed ? 'gap' : 'shared'}
  data-account-start={account?.StartSeconds}
  data-account-end={account?.EndSeconds}>
  <header class="flex flex-wrap items-center gap-x-3 gap-y-1.5 border-b border-line px-3.5 py-2.5">
    <button
      type="button"
      class="cursor-pointer border-0 bg-transparent p-0 font-sans text-text-3"
      aria-expanded={!folded}
      aria-controls="{uid}-body"
      onclick={fold}
      data-fold>{folded ? '▸' : '▾'}<span class="sr-only">{folded ? 'Show' : 'Fold'} where the time went</span></button>
    <h2 id="{uid}-title" class="text-14 font-semibold">{title}</h2>
    {#if layout && !folded}
      {#if !windowed}
        {@render seg(
          [
            { id: 'dead', label: 'TTK', title: `Explain ${TTK_TITLE.toLowerCase()}` },
            { id: 'lethal', label: 'TTL', title: `Explain ${TTL_TITLE.toLowerCase()}`, disabled: !lethalOk }
          ],
          basis,
          'Explain',
          (id) => (explain = id as Explain)
        )}
        {@render seg(
          [
            { id: 'cause', label: 'By cause' },
            { id: 'phase', label: phases ? 'By boss phase' : 'By time' }
          ],
          grouping,
          'Group',
          (id) => (grouping = id as Grouping)
        )}
      {/if}
      {@render seg(
        [
          { id: 'shared', label: windowed ? 'Window' : 'Shared scale' },
          { id: 'gap', label: 'Zoom to gap' }
        ],
        scale,
        'Scale',
        (id) => (scaleChoice = id as ScaleMode)
      )}
      {#if windowed && onclearbrush}<Button size="2xs" onclick={onclearbrush} data-clear-brush>Whole fight</Button>{/if}
    {/if}
  </header>

  <div id="{uid}-body" hidden={folded} class="p-3">
    {#if r.Map}
      <MapIndexTable map={r.Map} selected={selectedLine} onselect={onselectline} />
    {:else if r.Status.Outcome === 'failed'}
      <p class="note" data-account-failed>The run failed: {r.Status.Reason}</p>
    {:else if !layout || !axis || !end || !account}
      <p class="note" data-account-empty>No fight to account for yet.</p>
    {:else}
      <div class={['account-grid', (aligned || causeTarget) && 'aligned']} data-account-grid data-cause-below={(!!aligned && !causeTarget) || undefined}>
        <div class="flex min-w-0 flex-col gap-1.5">
          {#if exactSentence}
            {@const reference = layout.groups.find((g) => g.id === 'start')?.rows[0]}
            <p data-exact-sentence>
              {#if reference}{labelOf(reference.row)} says <span class="font-mono">{seconds(reference.seconds)}</span>;{/if}
              <abbr title={TTK_TITLE} class="no-underline">TTK</abbr> is <span class="font-mono">{seconds(end.seconds)}</span>:
              {rows
                .filter((b) => b.row.Group !== 'start' && b.seconds !== 0)
                .map((b) => `${labelOf(b.row).toLowerCase()} ${signedSeconds(b.seconds)}`)
                .join(', ')}.
            </p>
            <Button size="2xs" class="self-start" onclick={() => (showBars = true)} data-show-bars>Show the bars</Button>
          {:else}
            <div
              class={['flex justify-between font-mono text-11 text-text-3', aligned ? 'aligned-axis' : 'px-2']}
              style:margin-left={aligned ? `${aligned.gutter}px` : undefined}
              style:width={aligned ? `${aligned.width}px` : undefined}
              aria-hidden="true"
              data-axis-lo={axis.lo}
              data-axis-hi={axis.hi}>
              <span class="axis-lo">{axis.zoomed ? '// ' : ''}{seconds(axis.lo)}</span><span>{seconds(axis.hi)}</span>
            </div>
            <AccountBars
              {layout}
              align={aligned}
              {axis}
              {end}
              {ghosts}
              {tails}
              {labelOf}
              {leverOf}
              {pinned}
              {lit}
              onenter={enter}
              onleave={leave}
              onpick={pick}
              onunpin={() => (pinned = undefined)} />
          {/if}
          <p class="note-sm" data-account-caption>
            {#if windowed}
              The bars account for {seconds(account.StartSeconds)} to {seconds(account.EndSeconds)} of {fightName}, on their own scale.
            {:else}
              The bars account for {fightName}{shown?.Kind === 'sampled' ? ', luck included' : ''}; removing one cause changes the others.
            {/if}{#if axis.zoomed && !exactSentence}<span data-zoom-caption
                >&#32;The axis starts at {seconds(axis.lo)}{windowed ? '' : ', so the bars no longer line up with the timeline'}.</span
              >{/if}{#if ghosts.size}<span>&#32;Dashed outlines are the baseline run.</span>{/if}{#if tails.size}<span
                >&#32;Hatched parts are ranged inputs.</span
              >{/if}
          </p>
        </div>
        {#if causeTarget}
          <div class="cause-outside" use:portal={causeTarget}>
            <CausePanel result={r} fight={shown} {account} {focus} {labelOf} {holds} {holding} {onhold} />
          </div>
        {:else}
          <Dock active title={focus ? focus.label : 'Largest levers'} controls="{uid}-cause" bind:folded={sheetFolded}>
            <div id="{uid}-cause" class="cause-sheet">
              <CausePanel result={r} fight={shown} {account} {focus} {labelOf} {holds} {holding} {onhold} />
            </div>
          </Dock>
        {/if}
      </div>
    {/if}
  </div>
</section>

<style>
  /* the cause panel beside the bars, below them under 1500 px */
  .account-grid {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 20rem;
    gap: 1rem;
  }
  .axis-lo {
    margin-left: 13.5rem;
  }
  .aligned-axis .axis-lo {
    margin-left: 0;
  }
  .cause-sheet {
    min-width: 0;
  }
  @media (width < 93.75rem) {
    .account-grid {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  /* lined up with the timeline, the bars take the plot's width and the readout's column, so the cause panel goes below */
  .account-grid.aligned {
    grid-template-columns: minmax(0, 1fr);
  }
  @media (width < 40rem) {
    .axis-lo {
      margin-left: 0;
    }
    .cause-sheet {
      overflow-y: auto;
      padding: 0.75rem;
    }
  }
</style>
