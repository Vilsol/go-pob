<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';
  import { expect, userEvent, within } from 'storybook/test';
  import type { enemy } from '$lib/types';
  import Setup from './Setup.svelte';
  import Headline from '../headline/Headline.svelte';
  import Button from '$lib/design/Button.svelte';
  import { DrawerControl } from './drawer.svelte';
  import { MODS, STOCK, fixtureRow, fixtureSets } from '../board/fixtures';
  import { SAMPLE_DERIVED } from './fixtures';
  import type { BoardRow } from '../run/store';

  const { Story } = defineMeta({ title: 'TTK/Setup', component: Setup, parameters: { layout: 'fullscreen' } });
  const vp = (value: 'min' | 'target' | 'phone') => ({ viewport: { value, isRotated: false } });
  const memory = (pinned = false) => {
    const m = new Map<string, string>(pinned ? [['ttk:setup:pinned', '1']] : []);
    return () => ({ getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) });
  };
  const waits = ['WorldAreas, Maps and MapTiers (the map boss list)'];
</script>

<script lang="ts">
  let row = $state<BoardRow>(fixtureRow('boss', { mods: ['MonsterImmunePeriod', 'MonsterMovementSpeed'] }));
  const edit = (_index: number | undefined, next: enemy.Encounter) => (row = { ...row, encounter: next });
  const control = new DrawerControl();
</script>

{#snippet page(r: BoardRow, pinned: boolean)}
  <div class="p-4">
    <Button size="xs" onclick={() => (control.open = true)}>Edit encounter</Button>
    <Setup
      control={pinned ? undefined : control}
      row={r}
      stock={STOCK}
      stockWaits={waits}
      mods={MODS}
      enemyStats={SAMPLE_DERIVED}
      sets={fixtureSets}
      configSet={1}
      configSetTitle="Default"
      storage={memory(pinned)}
      onedit={edit}
      oncopy={() => {}}
      onskills={() => {}}>
      <Headline row={r} />
    </Setup>
  </div>
{/snippet}

<Story
  name="Drawer over the result"
  asChild
  globals={vp('min')}
  play={async ({ canvasElement }) => {
    const c = within(canvasElement);
    await userEvent.click(c.getByRole('button', { name: 'Edit encounter' }));
    const drawer = c.getByRole('dialog', { name: 'Edit encounter' });
    await expect(drawer).toBeVisible();
    await expect(within(drawer).queryByRole('button', { name: 'Pin beside the result' })).toBeNull();
    const cold = within(drawer).getByRole('spinbutton', { name: 'Cold resistance for this encounter' });
    await expect(within(drawer).getByRole('button', { name: 'Reset to stock' })).toBeDisabled();
    await userEvent.type(cold, '75{Enter}');
    await expect(within(drawer).getByRole('button', { name: 'Reset to stock' })).toBeEnabled();
    await userEvent.click(within(drawer).getByRole('button', { name: 'Done' }));
    await expect(c.queryByRole('dialog', { name: 'Edit encounter' })).toBeNull();
  }}>
  {@render page(row, false)}
</Story>

<Story
  name="Pinned beside the result at 1500 px and wider"
  asChild
  globals={vp('target')}
  play={async ({ canvasElement }) => {
    const c = within(canvasElement);
    const drawer = c.getByRole('dialog', { name: 'Edit encounter' });
    await expect(getComputedStyle(drawer).position).toBe('sticky');
    await expect(c.getByRole('button', { name: 'Unpin' })).toBeVisible();
  }}>
  {@render page(fixtureRow('pack'), true)}
</Story>

<Story
  name="Phone: a bottom sheet"
  asChild
  globals={vp('phone')}
  play={async ({ canvasElement }) => {
    const c = within(canvasElement);
    await userEvent.click(c.getByRole('button', { name: 'Edit encounter' }));
    const box = c.getByRole('dialog', { name: 'Edit encounter' }).getBoundingClientRect();
    await expect(Math.round(box.bottom)).toBe(window.innerHeight);
    await expect(Math.round(box.width)).toBe(window.innerWidth);
  }}>
  {@render page(fixtureRow('two-hit'), false)}
</Story>
