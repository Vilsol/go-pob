<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';
  import { expect, userEvent, waitFor, within } from 'storybook/test';
  import SlotFlash from './SlotFlash.svelte';
  import Button from '$lib/design/Button.svelte';

  const { Story } = defineMeta({ title: 'TTK/Shared/SlotFlash', component: SlotFlash, parameters: { layout: 'padded' } });
</script>

<script lang="ts">
  let n = $state(0);
</script>

<Story
  name="Replaced content"
  asChild
  play={async ({ canvasElement: el }) => {
    const canvasElement = el as HTMLElement;
    const c = within(canvasElement);
    const slot = canvasElement.querySelector<HTMLElement>('.slot-flash')!;
    await expect(slot.hasAttribute('data-flash')).toBe(false);
    await userEvent.click(c.getByRole('button', { name: 'Next encounter' }));
    await waitFor(() => expect(slot.dataset.flash).toBe('on'));
    await waitFor(() => expect(slot.hasAttribute('data-flash')).toBe(false), { timeout: 2000 });
  }}>
  <div class="flex flex-col items-start gap-2">
    <Button onclick={() => n++}>Next encounter</Button>
    <SlotFlash key={n} class="rounded-md border border-line p-3 font-mono">encounter {n + 1}</SlotFlash>
  </div>
</Story>
