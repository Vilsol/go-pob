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
    await expect(c.getByText(/^median of \d+ fights/)).toBeVisible();
    await expect(c.getByRole('button', { name: 'Movement and dodging' })).toHaveAttribute('data-info-dot', 'Movement and dodging are not modelled.');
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
    await userEvent.click(c.getByRole('button', { name: /^High/ }));
    await expect(c.getByRole('button', { name: /^High/ })).toHaveAttribute('aria-pressed', 'true');
    await expect(c.getByText(new RegExp(FIXTURES.ranged.Result.Ranged!.Inputs![0].Label.replace(/[()]/g, '.')))).toBeVisible();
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
