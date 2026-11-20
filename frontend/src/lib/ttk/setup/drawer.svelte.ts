import { getContext, setContext } from 'svelte';

// the setup drawer's open state, shared by the page so an encounter card's pencil can open it wherever the drawer is
// mounted
export class DrawerControl {
  open = $state(false);
}

const KEY = Symbol('ttk-setup-drawer');

export const provideDrawer = (control: DrawerControl) => setContext(KEY, control);
export const drawerControl = () => getContext<DrawerControl | undefined>(KEY);
export const drawerContext = (control: DrawerControl) => new Map<symbol, DrawerControl>([[KEY, control]]);
