<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';
  import { expect, userEvent, within } from 'storybook/test';
  import Headline from './Headline.svelte';
  import { FIXTURES, fixtureRow } from '../board/fixtures';

  const { Story } = defineMeta({ title: 'TTK/Headline', component: Headline, parameters: { layout: 'padded' } });
  const vp = (value: 'min' | 'target' | 'phone') => ({ viewport: { value, isRotated: false } });
  const label = '2 edits ago: Equip Mageblood, Allocate Heart of Flame';
</script>

<script lang="ts">
  let bound = $state<'low' | 'high'>('low');
</script>

<Story
  name="Boss fight"
  asChild
  globals={vp('target')}
  play={async ({ canvasElement }) => {
    const c = within(canvasElement as HTMLElement);
    const slots = [...(canvasElement as HTMLElement).querySelectorAll<HTMLElement>('section[data-headline] > [data-slot]')];
    await expect(slots.map((s) => s.dataset.slot)).toEqual(['ttk', 'ttl', 'flat', 'hits', 'spread', 'change']);
    await expect(new Set(slots.map((s) => Math.round(s.getBoundingClientRect().top))).size).toBe(1);
    await expect(c.getByRole('button', { name: 'About TTK' }).dataset.infoDot).toContain('Movement and dodging are not modelled.');
  }}>
  <Headline row={fixtureRow('boss', { improvedBy: 0.6 })} baselineLabel={label} />
</Story>

<Story name="Short kill" asChild globals={vp('min')}>
  <Headline row={fixtureRow('two-hit', { improvedBy: 0.12 })} baselineLabel={label} />
</Story>

<Story name="Four-minute kill" asChild globals={vp('min')}>
  <Headline row={fixtureRow('four-minute', { improvedBy: -20 })} baselineLabel={label} />
</Story>

<Story
  name="Ranged input"
  asChild
  globals={vp('min')}
  play={async ({ canvasElement }) => {
    const c = within(canvasElement as HTMLElement);
    const high = (canvasElement as HTMLElement).querySelector<HTMLElement>('[data-bound-pick="high"]')!;
    await userEvent.click(high);
    await expect(high).toHaveAttribute('aria-pressed', 'true');
    await expect(c.getByText(FIXTURES.ranged.Result.Ranged!.Inputs![0].Label.toLowerCase())).toBeVisible();
  }}>
  <Headline row={fixtureRow('ranged')} {bound} onbound={(b: 'low' | 'high') => (bound = b)} />
</Story>

<Story name="Pack" asChild globals={vp('min')}>
  <Headline row={fixtureRow('pack', { improvedBy: 0.2 })} baselineLabel={label} />
</Story>

<Story name="Not killed within the cap" asChild globals={vp('min')}>
  <Headline row={fixtureRow('not-killed')} />
</Story>

<Story name="Map index" asChild globals={vp('min')}>
  <Headline row={fixtureRow('map')} />
</Story>

<Story name="Earlier result while running" asChild globals={vp('min')}>
  <Headline row={fixtureRow('boss', { state: 'running', dimmed: true })} />
</Story>

<Story name="Phone" asChild globals={vp('phone')}>
  <Headline row={fixtureRow('boss', { improvedBy: 0.6 })} baselineLabel={label} />
</Story>
