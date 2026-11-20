<script lang="ts">
  import type { result } from '$lib/types';
  import Segmented from '$lib/design/Segmented.svelte';
  import { TTK_TITLE, TTL_TITLE } from '../run/headline';
  import InfoDot from '../ui/InfoDot.svelte';
  import { portal } from '../ui/tip';
  import CauseBlock from '../inspector/CauseBlock.svelte';
  import { fightBounds } from '../timeline/scale';
  import AccountBars from './AccountBars.svelte';
  import type { EndBar, Tail, WhereTimeWentProps } from './props';
  import MapIndexTable from './MapIndexTable.svelte';
  import { accountOf, axisOf, defaultScale, layoutAccount, type Explain, type Grouping, type ScaleMode, type TimeScale } from './account';
  import { seconds } from './format';

  // the lower part of the fight panel: one row per cause on the plot's time axis, re-scoped to a selected window; the
  // hovered or pinned cause is shown in the inspector column
  let {
    result: r,
    fight,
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
    causeTarget
  }: WhereTimeWentProps = $props();

  let grouping = $state<Grouping>('cause');
  let scaleChoice = $state<ScaleMode>();
  let colour = $state<'kind' | 'change'>('kind');
  let pinned = $state<string>();
  let hovered = $state<string>();

  const shown = $derived(fight ?? r.Median ?? r.Averaged);
  const windowed = $derived(!!brushed?.Account);
  const lethalOk = $derived(!!shown?.Lethal);
  const basis = $derived<Explain>(explain === 'lethal' && lethalOk ? 'lethal' : 'dead');
  const account = $derived(brushed?.Account ?? accountOf(shown, basis));
  const byPhase = $derived(grouping === 'phase' && !windowed);
  const layout = $derived(account && layoutAccount(account, byPhase ? 'phase' : 'cause', shown?.Buckets ?? []));
  const scale = $derived(scaleChoice ?? (layout ? defaultScale(layout) : 'shared'));
  const phases = $derived(shown?.Annotations?.some((a) => a.Kind === 'phase') ?? false);

  // the whole fight's seconds, as the zoom strip and the unzoomed plot draw them
  const whole = $derived.by((): TimeScale | undefined => {
    if (!shown) return undefined;
    const b = fightBounds(r, shown, baseline);
    return { startSeconds: b.start, endSeconds: b.end, x: (s) => (s - b.start) / (b.end - b.start || 1) };
  });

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
    if (windowed) return { ...common, label: 'Window', title: 'The selected window' };
    if (!killed) return { ...common, label: `Not killed in ${seconds(r.Status.CapSeconds || account.EndSeconds)}`, title: TTK_TITLE };
    if (basis === 'lethal') return { ...common, label: 'TTL', title: TTL_TITLE };
    return { ...common, label: 'TTK', title: TTK_TITLE, lethal: shown?.LethalSeconds, ...ranged };
  });

  const extra = $derived([...ghosts.entries()].map(([k, s]) => (layout?.groups.flatMap((g) => g.rows).find((b) => b.key === k)?.from ?? 0) + s));
  const axis = $derived(layout && axisOf(layout, scale, [...extra, ...[...tails.values()].map((t) => t.high)], whole));

  const labelOf = (row: result.CauseRowPlain) => (r.Pack && row.Group === 'start' ? `Pack pool / (DPS × ${r.Pack.TargetsPerAction})` : row.Label);

  const rows = $derived(layout ? [...layout.groups.flatMap((g) => g.rows), ...layout.folded] : []);
  const focusKey = $derived(pinned ?? hovered);
  const focus = $derived.by(() => {
    if (!focusKey || !end) return;
    if (focusKey === 'end') return { key: 'end', seconds: end.seconds, label: end.label, pinned: pinned === 'end' };
    const b = rows.find((x) => x.key === focusKey);
    return b && { key: b.key, row: b.row, seconds: b.seconds, label: labelOf(b.row), pinned: pinned === b.key };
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
    const p = rows.find((x) => x.key === pinned)?.row;
    onhover?.(p?.Cause, p?.Spans ?? []);
  };
  const pick = (key: string, row?: result.CauseRowPlain) => {
    pinned = pinned === key ? undefined : key;
    onhover?.(pinned ? row?.Cause : undefined, pinned ? (row?.Spans ?? []) : []);
  };

  const fightName = $derived(
    shown?.Kind === 'sampled' ? `one sampled fight (${shown.Pick === 'median' ? 'the median' : shown.Pick || 'picked'})` : 'the averaged fight'
  );
  const title = $derived(
    r.Map
      ? r.Map.Label
      : windowed && account
        ? `Where ${seconds(account.StartSeconds).replace(/ s$/, '')} – ${seconds(account.EndSeconds)} went`
        : end
          ? `Where the ${seconds(end.seconds)} went`
          : 'Where the time went'
  );
  const about = $derived(
    [
      windowed
        ? `The rows account for the selected window of ${fightName}.`
        : `The rows account for ${fightName}${shown?.Kind === 'sampled' ? ', luck included' : ''}; removing one cause changes the others.`,
      'Each row is drawn on the plot’s time axis after the one before it. Hover a row to light its time on the plot; click it to pin it in the inspector.',
      ghosts.size ? 'Dashed outlines are the last run; “by change since last run” colours each row by its difference from it.' : '',
      tails.size ? 'Hatched parts are ranged inputs.' : ''
    ]
      .filter(Boolean)
      .join(' ')
  );
</script>

<section
  class="account"
  aria-label="Where the time went"
  data-account
  data-fight={shown?.Kind}
  data-basis={account?.Basis}
  data-grouping={byPhase ? 'phase' : 'cause'}
  data-scale={axis?.zoomed ? 'gap' : 'shared'}
  data-colour={colour}
  data-account-start={account?.StartSeconds}
  data-account-end={account?.EndSeconds}>
  <div class="group-title">
    <span class="label" data-account-title>{title}</span>
    {#if layout && !r.Map}
      {#if !windowed}
        <Segmented
          label="Explain"
          options={[{ id: 'dead', label: 'TTK' }, ...(lethalOk ? [{ id: 'lethal', label: 'TTL' }] : [])]}
          value={basis}
          onchange={(id) => (explain = id as Explain)} />
        <Segmented
          label="Group"
          options={[
            { id: 'cause', label: 'By cause' },
            { id: 'phase', label: phases ? 'By phase' : 'By time' }
          ]}
          value={grouping}
          onchange={(id) => (grouping = id as Grouping)} />
      {/if}
      <Segmented
        label="Scale"
        options={[
          { id: 'shared', label: 'Shared scale' },
          { id: 'gap', label: 'Zoom to gap' }
        ]}
        value={scale}
        onchange={(id) => (scaleChoice = id as ScaleMode)} />
      <!-- without a last run the switch keeps its place, unseen, so the rows below do not move when one lands -->
      <span
        class={['colour', !ghosts.size && 'reserved']}
        aria-hidden={ghosts.size ? undefined : 'true'}
        inert={!ghosts.size}
        data-colour-switch={ghosts.size > 0}>
        <Segmented
          label="Colour"
          options={[
            { id: 'kind', label: 'Colour by kind' },
            { id: 'change', label: 'by change since last run' }
          ]}
          value={colour}
          onchange={(id) => (colour = id as 'kind' | 'change')} />
      </span>
      <span data-account-caption><InfoDot text={about} label="About these rows" /></span>
    {/if}
  </div>

  {#if r.Map}
    <MapIndexTable map={r.Map} selected={selectedLine} onselect={onselectline} />
  {:else if r.Status.Outcome === 'failed'}
    <p class="note" data-account-failed>The run failed: {r.Status.Reason}</p>
  {:else if !layout || !axis || !end || !account}
    <p class="note" data-account-empty>No fight to account for yet.</p>
  {:else}
    <AccountBars
      {layout}
      {axis}
      {end}
      {ghosts}
      {tails}
      {labelOf}
      {colour}
      {pinned}
      {lit}
      onenter={enter}
      onleave={leave}
      onpick={pick}
      onunpin={() => ((pinned = undefined), onhover?.(undefined, []))} />
    <div class={['cause-home', causeTarget && 'away']} use:portal={causeTarget}>
      <CauseBlock
        result={r}
        fight={shown}
        {account}
        {focus}
        {labelOf}
        {holds}
        {holding}
        {onhold}
        onzoom={(row: result.CauseRowPlain) => row.Spans?.length && onzoom?.(row.Cause, row.Spans)}
        onpin={(row: result.CauseRowPlain) => pick(row.Cause, row)} />
    </div>
  {/if}
</section>

<style>
  .account {
    display: grid;
    gap: calc(var(--spacing) * 2);
    min-width: 0;
    margin-top: calc(var(--spacing) * 2);
    font-size: var(--text-13);
  }
  .group-title {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: calc(var(--spacing) * 2);
  }
  .colour {
    display: contents;
  }
  .colour.reserved {
    display: inline-flex;
    visibility: hidden;
  }
  .group-title::after {
    content: '';
    flex: 1;
    min-width: 1rem;
    height: 1px;
    background: var(--color-line);
  }
  .label {
    color: var(--color-text-3);
    font-size: var(--text-11);
    letter-spacing: 0.06em;
    text-transform: uppercase;
    white-space: nowrap;
  }
  .cause-home.away {
    display: contents;
  }
  .note {
    color: var(--color-text-3);
  }
</style>
