<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';
  import { expect, within } from 'storybook/test';
  import Stat from './Stat.svelte';

  const { Story } = defineMeta({ title: 'TTK/Shared/Stat', component: Stat, parameters: { layout: 'padded' } });
</script>

<Story
  name="Six in a row"
  asChild
  play={async ({ canvasElement: el }) => {
    const canvasElement = el as HTMLElement;
    const c = within(canvasElement);
    const row = canvasElement.querySelector<HTMLElement>('[data-row]')!;
    // every figure keeps to its sixth of the row: a long sub-line is cut short rather than widening it
    const sixth = row.clientWidth / 6;
    for (const s of row.querySelectorAll<HTMLElement>('[data-stat]')) await expect(Math.abs(s.getBoundingClientRect().width - sixth)).toBeLessThanOrEqual(1);
    const long = canvasElement.querySelector<HTMLElement>('[data-stat="spread"] .stat-sub')!;
    await expect(long.scrollWidth).toBeGreaterThan(long.clientWidth);
    await expect(c.getByRole('button', { name: 'About TTK' })).toBeVisible();
    await expect(getComputedStyle(canvasElement.querySelector('[data-stat="ttk"] .stat-value')!).fontFamily).toMatch(/Mono/);
  }}>
  <div data-row class="grid grid-cols-6 rounded-md border border-line bg-tile" style="width: 72rem">
    <Stat
      data-stat="ttk"
      class="px-4 py-3"
      label="TTK"
      info="Time to kill: until the enemy is dead."
      value="18.3"
      unit="s"
      tone="ttk"
      sub="17.6 – 19.4 · barrier size"
      source="The averaged fight."
      go="Opens the Distribution tab"
      onsource={() => {}} />
    <Stat data-stat="ttl" class="px-4 py-3" label="TTL" info="Time to lethal." value="17.1" unit="s" tone="ttl" sub="1.2 s before death" />
    <Stat data-stat="flat" class="px-4 py-3" label="vs flat" value="×1.9" sub="pool / DPS 9.6 s" />
    <Stat data-stat="hits" class="px-4 py-3" label="Hits" value="63" sub="one-shot never" />
    <Stat
      data-stat="spread"
      class="px-4 py-3"
      label="Spread"
      value="18.3"
      unit="s"
      sub="median of 200 fights, the 5th to the 95th percentile, a sub-line far too long for its slot" />
    <Stat data-stat="change" class="px-4 py-3" label="Change" value="−0.6" unit="s" tone="better" sub="−3% · was 18.9 s" />
  </div>
</Story>
