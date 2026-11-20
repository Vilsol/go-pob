<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';
  import { expect, fn, userEvent, waitFor, within } from 'storybook/test';
  import Sourced from './Sourced.svelte';

  const { Story } = defineMeta({ title: 'TTK/Shared/Sourced', component: Sourced, parameters: { layout: 'padded' } });
  const SOURCE = 'Pool 2.53M from the game tables ÷ sidebar Full DPS 264k from Calcs.';
  const go = fn();
</script>

<Story
  name="Known source, clickable"
  asChild
  play={async ({ canvasElement: el }) => {
    const canvasElement = el as HTMLElement;
    const c = within(canvasElement);
    const value = c.getByRole('button', { name: '9.6 s' });
    await expect(getComputedStyle(value).textDecorationStyle).toBe('dotted');
    await userEvent.hover(value);
    await expect(await within(document.body).findByRole('tooltip')).toHaveTextContent(`${SOURCE} Opens Calcs.`);
    await userEvent.click(value);
    await expect(go).toHaveBeenCalledTimes(1);
    await waitFor(() => expect(within(document.body).queryByRole('tooltip')).toBeNull());
  }}>
  <span class="font-mono">pool / DPS <Sourced source={SOURCE} go="Opens Calcs" onclick={go}>9.6 s</Sourced></span>
</Story>

<Story
  name="Known source, read only"
  asChild
  play={async ({ canvasElement: el }) => {
    const canvasElement = el as HTMLElement;
    const value = canvasElement.querySelector<HTMLElement>('[data-sourced]')!;
    await userEvent.tab();
    await expect(value).toHaveFocus();
    await expect(await within(document.body).findByRole('tooltip')).toHaveTextContent('From the boss sheet.');
  }}>
  <Sourced source="From the boss sheet." class="font-mono">2 phases</Sourced>
</Story>

<Story
  name="No source"
  asChild
  play={async ({ canvasElement: el }) => {
    const canvasElement = el as HTMLElement;
    const value = canvasElement.querySelector<HTMLElement>('[data-sourced]')!;
    await expect(value.dataset.sourced).toBe('none');
    await expect(getComputedStyle(value).textDecorationLine).toBe('none');
  }}>
  <Sourced class="font-mono">63</Sourced>
</Story>
