// per-viewer conveniences (fold state, a pinned drawer) in browser storage; every read and write may throw or find
// nothing, and the page then falls back to its default

export type ViewStorage = { getItem(key: string): string | null; setItem(key: string, value: string): void };

export const browserStorage = (): ViewStorage | undefined => {
  try {
    return globalThis.localStorage ?? undefined;
  } catch {
    return undefined;
  }
};

export const readFlag = (storage: () => ViewStorage | undefined, key: string): boolean | undefined => {
  try {
    const v = storage()?.getItem(key);
    return v === '1' ? true : v === '0' ? false : undefined;
  } catch {
    return undefined;
  }
};

export const writeFlag = (storage: () => ViewStorage | undefined, key: string, on: boolean) => {
  try {
    storage()?.setItem(key, on ? '1' : '0');
  } catch {
    // storage refused (private window, quota): the choice lasts for this view only
  }
};

export const BOARD_FOLDED_KEY = 'ttk:board:folded';
export const SETUP_PINNED_KEY = 'ttk:setup:pinned';
