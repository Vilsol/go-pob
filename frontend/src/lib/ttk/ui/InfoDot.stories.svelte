<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';
  import { expect, userEvent, waitFor, within } from 'storybook/test';
  import InfoDot from './InfoDot.svelte';

  const { Story } = defineMeta({ title: 'TTK/Shared/InfoDot', component: InfoDot, parameters: { layout: 'padded' } });
  const TEXT = 'Time to kill: until the enemy is dead. Averaged fight.';
</script>

<Story
  name="Inside a clipping box"
  asChild
  play={async ({ canvasElement: el }) => {
    const canvasElement = el as HTMLElement;
    const c = within(canvasElement);
    const dot = c.getByRole('button', { name: 'About TTK' });
    const box = canvasElement.querySelector<HTMLElement>('[data-clip]')!.getBoundingClientRect();
    await userEvent.hover(dot);
    const tip = await within(document.body).findByRole('tooltip');
    await expect(tip).toHaveTextContent(TEXT);
    await expect(dot).toHaveAccessibleDescription(TEXT);
    // the box hides its overflow and scrolls; the tooltip still shows whole, below the dot and past the box's edge
    const placed = () => {
      const t = tip.getBoundingClientRect();
      // lifted into the top layer, above every band
      return t.top >= dot.getBoundingClientRect().bottom && t.bottom > box.bottom && tip.matches(':popover-open');
    };
    await waitFor(() => expect(placed()).toBe(true));
    await userEvent.unhover(dot);
    await waitFor(() => expect(within(document.body).queryByRole('tooltip')).toBeNull());
    await userEvent.tab();
    await expect(dot).toHaveFocus();
    await expect(await within(document.body).findByRole('tooltip')).toHaveTextContent(TEXT);
    await userEvent.tab();
    await waitFor(() => expect(within(document.body).queryByRole('tooltip')).toBeNull());
  }}>
  <div data-clip style="height: 2.5rem; width: 12rem; overflow: auto; border: 1px solid var(--color-line); padding: 0.5rem">
    <span class="text-11 text-text-3 uppercase">TTK</span>
    <InfoDot text={TEXT} label="About TTK" />
  </div>
</Story>

<Story name="Rich content" asChild>
  <InfoDot label="About the fight">
    <b>Hover</b> for the state at a time. Drag on the plot to select a window; double click or Esc clears it.
  </InfoDot>
</Story>
