<script lang="ts">
  import type { Snippet } from 'svelte';
  import { tick } from 'svelte';
  import type { api, enemy } from '$lib/types';
  import type { BoardRow } from '../run/store';
  import Button from '$lib/design/Button.svelte';
  import Icon from '$lib/design/Icon.svelte';
  import { drawerControl, type DrawerControl } from './drawer.svelte';
  import { isForked, isFullyCustom, resetToStock } from './edit';
  import EnemyBlock from './EnemyBlock.svelte';
  import ModsBlock from './ModsBlock.svelte';
  import EncounterBlock from './EncounterBlock.svelte';
  import type { EnemyDerived } from './edit';
  import { browserStorage, readFlag, SETUP_PINNED_KEY, writeFlag, type ViewStorage } from '../board/view_state';

  // the setup drawer (section 7.10), opened by an encounter card's pencil; docked, it takes the inspector's column, and
  // on its own it overlays the result and from 1500 px can be pinned beside it, so the result panels are its children
  type Props = {
    row?: BoardRow;
    // the stock-enemy catalogue
    stock: enemy.StockEntryPlain[];
    stockWaits?: string[];
    // the stock fights a run refuses until the game data has the tables named
    enemyWaits?: api.StockWaitsPlain[];
    // the monster-mod catalogue
    mods: api.MonsterModPlain[];
    modWaits?: string[];
    // what the enemy model derives for the selected encounter's enemy
    enemyStats?: EnemyDerived;
    // copying from another config set moved to the encounter strip; the page still passes these
    sets?: api.ConfigSetEncountersPlain[];
    configSet?: number;
    configSetTitle?: string;
    oncopy?: (configSet: number, names: string[]) => void;
    storage?: () => ViewStorage | undefined;
    // an edit of the selected encounter; index undefined: the unsaved row, which the edit saves
    onedit: (index: number | undefined, encounter: enemy.Encounter) => void;
    onskills: () => void;
    // from 1100 px wide the drawer covers its positioned container (the page's inspector column) instead of the window
    docked?: boolean;
    // the open state, when it is not the page's (a story's own)
    control?: DrawerControl;
    children?: Snippet;
  };
  let {
    row,
    stock,
    stockWaits,
    enemyWaits,
    mods,
    modWaits,
    enemyStats,
    storage = browserStorage,
    onedit,
    onskills,
    docked = false,
    control: given,
    children
  }: Props = $props();

  // the page opens the drawer from an encounter card's pencil; with no control it keeps its own state
  const control = given ?? drawerControl();
  let own = $state(!docked && (readFlag(storage, SETUP_PINNED_KEY) ?? false));
  const open = $derived(control ? control.open : own);
  const setOpen = (on: boolean) => (control ? (control.open = on) : (own = on));
  let pinned = $state(readFlag(storage, SETUP_PINNED_KEY) ?? false);
  let drawer = $state<HTMLElement>();

  const setPinned = (on: boolean) => {
    pinned = on;
    writeFlag(storage, SETUP_PINNED_KEY, on);
  };
  $effect(() => {
    if (open && drawer) void tick().then(() => drawer?.focus());
  });

  const forked = $derived(!!row && !isFullyCustom(row.encounter.Enemy) && isForked(row.encounter.Enemy));
  const edit = (next: enemy.Encounter) => row && onedit(row.saved ? row.index : undefined, next);
</script>

<div class="setup-layout" data-setup data-open={open} data-pinned={open && pinned} data-docked={docked || undefined}>
  <div class="flex min-w-0 flex-col gap-3">
    {@render children?.()}
  </div>

  {#if open && row}
    <button type="button" class="setup-backdrop" tabindex="-1" aria-label="Close the setup" onclick={() => setOpen(false)} data-backdrop></button>
    <div
      role="dialog"
      id="ttk-setup"
      class="drawer flex flex-col gap-3 border-line bg-surface-1 p-3 text-13"
      aria-label="Edit encounter"
      tabindex="-1"
      bind:this={drawer}
      onkeydown={(e) => {
        if (e.key === 'Escape') {
          e.preventDefault();
          setOpen(false);
        }
      }}
      data-drawer>
      <header class="flex items-center gap-2">
        <h2 class="drawer-title min-w-0 truncate">Edit · {row.encounter.Name || "Config's enemy"}</h2>
        <Button size="2xs" variant="ghost" class="pin-toggle ml-auto" aria-pressed={pinned} onclick={() => setPinned(!pinned)} data-pin-drawer
          >{pinned ? 'Unpin' : 'Pin beside the result'}</Button>
        <Button variant="close" class="ml-auto" aria-label="Close the setup" onclick={() => setOpen(false)}><Icon name="close" size={14} /></Button>
      </header>
      <EnemyBlock encounter={row.encounter} {stock} {stockWaits} {enemyWaits} {enemyStats} onedit={edit} />
      <ModsBlock encounter={row.encounter} {mods} {modWaits} onedit={edit} />
      <hr class="m-0 border-0 border-t border-line" />
      <EncounterBlock encounter={row.encounter} summary={row.summary} rotation={row.result?.Rotation} onedit={edit} {onskills} />
      <div class="flex flex-wrap gap-2">
        <Button size="xs" disabled={!forked} onclick={() => edit(resetToStock(row.encounter))} data-reset>Reset to stock</Button>
        <Button size="xs" variant="primary" onclick={() => setOpen(false)} data-done>Done</Button>
      </div>
    </div>
  {/if}
</div>

<style>
  /* one row per value: the label muted on the left, the value or its control right-aligned */
  .drawer :global(.field) {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: calc(var(--spacing) * 2);
    min-width: 0;
  }
  .drawer :global(.field-label) {
    display: flex;
    align-items: center;
    gap: calc(var(--spacing) * 1);
    min-width: 0;
    overflow: hidden;
    color: var(--color-text-3);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .drawer :global(.field-input) {
    max-width: 11rem;
    padding: 3px 8px;
    border: 1px solid var(--color-line-strong);
    border-radius: 4px;
    background: var(--color-well);
    color: var(--color-text);
    font: inherit;
    text-align: right;
    cursor: pointer;
  }
  .drawer :global(input) {
    text-align: right;
  }
  .drawer-title {
    color: var(--color-text-3);
    font-size: var(--text-11);
    letter-spacing: var(--tracking-caps);
    text-transform: uppercase;
  }
  /* under 1500 px the drawer overlays the result from the right; on a phone it is a bottom sheet */
  .drawer {
    position: fixed;
    top: 0;
    right: 0;
    bottom: 0;
    z-index: var(--z-index-overlay);
    width: min(26rem, 100vw);
    overflow-y: auto;
    border-left-width: 1px;
    box-shadow: var(--shadow-sheet, 0 0 1.5rem rgb(0 0 0 / 0.35));
  }
  .setup-backdrop {
    position: fixed;
    inset: 0;
    z-index: var(--z-index-overlay);
    border: 0;
    padding: 0;
    background: rgb(0 0 0 / 0.3);
  }
  .drawer :global(.pin-toggle) {
    display: none;
  }
  @media (width < 40rem) {
    .drawer {
      top: auto;
      left: 0;
      width: auto;
      max-height: 85vh;
      border-top-width: 1px;
      border-left-width: 0;
      border-radius: 0.75rem 0.75rem 0 0;
    }
  }
  /* docked, from 1100 px wide the drawer takes its container's box and needs no backdrop or pin */
  @media (width >= 68.75rem) {
    .setup-layout[data-docked] .drawer {
      position: absolute;
      inset: 0;
      width: auto;
      max-height: none;
      border-width: 0;
      border-radius: 0;
      box-shadow: none;
    }
    .setup-layout[data-docked] .setup-backdrop {
      display: none;
    }
  }
  /* at 1500 px and wider a pinned drawer sits beside the result */
  @media (width >= 93.75rem) {
    .setup-layout:not([data-docked]) .drawer :global(.pin-toggle) {
      display: inline-flex;
    }
    .setup-layout[data-pinned='true']:not([data-docked]) {
      display: grid;
      grid-template-columns: minmax(0, 1fr) 26rem;
      align-items: start;
      gap: 1rem;
    }
    .setup-layout[data-pinned='true']:not([data-docked]) .drawer {
      position: sticky;
      top: 0;
      max-height: 100vh;
      width: auto;
      border-width: 1px;
      border-radius: 0.5rem;
      box-shadow: none;
    }
    .setup-layout[data-pinned='true']:not([data-docked]) .setup-backdrop {
      display: none;
    }
  }
</style>
