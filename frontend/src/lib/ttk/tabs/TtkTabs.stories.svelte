<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';
  import { expect, fn, userEvent, within } from 'storybook/test';
  import TtkTabs from './TtkTabs.svelte';
  import { RANKING, RESULTS } from '../account/fixtures';

  const { Story } = defineMeta({
    title: 'TTK/Tabs',
    component: TtkTabs,
    parameters: { layout: 'padded' },
    globals: { viewport: { value: 'target', isRotated: false } },
    args: { onseed: fn(), onranged: fn(), onconfig: fn(), onrank: fn(), onstoprank: fn(), onpreview: fn() }
  });

  const onseed = fn();
  const partial = { ...RANKING, Done: 2, Rows: RANKING.Rows!.slice(0, 2), Previews: [] };
</script>

<Story
  name="Ledger · boss"
  args={{ result: RESULTS.boss, tab: 'ledger' }}
  play={async ({ canvasElement }) => {
    const c = within(canvasElement as HTMLElement);
    await expect(c.getByRole('table', { name: 'Ledger' })).toBeVisible();
    await userEvent.click(c.getByRole('tab', { name: 'Distribution' }));
    await expect(c.getByRole('group', { name: 'Kill times of the sampled fights' })).toBeVisible();
  }} />

<Story name="Ledger · pack, per enemy" args={{ result: RESULTS.pack, tab: 'ledger' }} />

<Story
  name="Distribution · boss"
  args={{ result: RESULTS.boss, tab: 'distribution', onseed }}
  play={async ({ canvasElement }) => {
    await userEvent.click((canvasElement as HTMLElement).querySelector<HTMLElement>('[data-bin="5"]')!);
    await expect(onseed).toHaveBeenCalledWith(RESULTS.boss.Sampled!.Bins![5].Seed, expect.anything());
  }} />

<Story name="Distribution · two hits" args={{ result: RESULTS.twoHit, tab: 'distribution' }} />

<Story name="Distribution · pack" args={{ result: RESULTS.pack, tab: 'distribution' }} />

<Story name="Distribution · not killed" args={{ result: RESULTS.notKilled, tab: 'distribution' }} />

<Story name="Assumed and ranged · ranged" args={{ result: RESULTS.ranged, tab: 'assumed' }} />

<Story name="Assumed and ranged · boss" args={{ result: RESULTS.boss, tab: 'assumed' }} />

<Story name="Ranking · not started" args={{ result: RESULTS.boss, tab: 'ranking' }} />

<Story name="Ranking · running" args={{ result: RESULTS.boss, tab: 'ranking', ranking: partial, rankingRunning: true }} />

<Story name="Ranking · done" args={{ result: RESULTS.boss, tab: 'ranking', ranking: RANKING, previewing: '10% more damage' }} />

<Story name="Ranking · phone" args={{ result: RESULTS.boss, tab: 'ranking', ranking: RANKING }} globals={{ viewport: { value: 'phone', isRotated: false } }} />
