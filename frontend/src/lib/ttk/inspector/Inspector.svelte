<script lang="ts">
  import type { result } from '$lib/types';
  import Button from '$lib/design/Button.svelte';
  import { damageText, percentText } from '../timeline/format';

  // the fight band's inspector column: the state at the cursor, a selection's totals or the whole fight's; then the
  // hovered or pinned cause. The fight panel renders both blocks into the two elements bound here.
  type Props = {
    readoutAt?: HTMLElement;
    causeAt?: HTMLElement;
    // the visited state opened with "State n of m"
    visited?: result.VisitedStatePlain;
    stateShown?: number;
    states?: number;
    onclose?: () => void;
  };
  let { readoutAt = $bindable(), causeAt = $bindable(), visited, stateShown, states = 0, onclose }: Props = $props();
</script>

<div class="inspector-blocks" data-inspector-blocks>
  <div class="slot" bind:this={readoutAt} data-inspector-slot="readout"></div>
  {#if visited}
    <section class="visited" aria-label="Visited state" data-visited-state={stateShown}>
      <div class="insp-title">
        <span class="label">State {(stateShown ?? 0) + 1} of {states}</span>
        <Button size="2xs" variant="ghost" onclick={onclose}>Close</Button>
      </div>
      <dl class="kv">
        {#each visited.Signature ?? [] as v (v.Owned)}<div data-owned={v.Owned}>
            <dt>{v.Owned}</dt>
            <dd class="num">{v.Value}</dd>
          </div>{/each}
        <div data-calc-dps={visited.Calc.DPS}>
          <dt>DPS</dt>
          <dd class="num">{damageText(visited.Calc.DPS)}</dd>
        </div>
        <div data-calc-hit={visited.Calc.HitDamage}>
          <dt>Per hit</dt>
          <dd class="num">{damageText(visited.Calc.HitDamage)}</dd>
        </div>
        <div>
          <dt>Crit chance</dt>
          <dd class="num">{percentText(visited.Calc.CritChanceFraction)}</dd>
        </div>
        <div>
          <dt>Hit chance</dt>
          <dd class="num">{percentText(visited.Calc.HitChanceFraction)}</dd>
        </div>
      </dl>
    </section>
  {/if}
  <hr />
  <div class="slot" bind:this={causeAt} data-inspector-slot="cause"></div>
</div>

<style>
  .inspector-blocks {
    display: flex;
    flex-direction: column;
    gap: calc(var(--spacing) * 3);
    min-width: 0;
  }
  .slot {
    display: contents;
  }
  hr {
    width: 100%;
    margin: 0;
    border: 0;
    border-top: 1px solid var(--color-line);
  }
  .visited {
    display: flex;
    flex-direction: column;
    gap: calc(var(--spacing) * 2);
  }
  .insp-title {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: calc(var(--spacing) * 2);
  }
  .label {
    color: var(--color-text-3);
    font-size: var(--text-11);
    letter-spacing: 0.06em;
    text-transform: uppercase;
  }
  .kv {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin: 0;
  }
  .kv > div {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    column-gap: calc(var(--spacing) * 3);
  }
  .kv dt {
    overflow: hidden;
    color: var(--color-text-3);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .kv dd {
    margin: 0;
    text-align: right;
  }
  .num {
    font-family: var(--font-mono);
    font-weight: 600;
  }
</style>
