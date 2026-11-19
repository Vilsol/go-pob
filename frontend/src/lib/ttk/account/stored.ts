// per-viewer conveniences (fold state, the open tab) in browser storage; a blocked or missing storage means defaults

export const readStored = (key: string): string | undefined => {
  try {
    return localStorage.getItem(key) ?? undefined;
  } catch {
    return undefined;
  }
};

export const writeStored = (key: string, value: string | undefined) => {
  try {
    if (value === undefined) localStorage.removeItem(key);
    else localStorage.setItem(key, value);
  } catch {
    // storage blocked: the choice lasts until the page closes
  }
};

export const FOLD_KEYS = { account: 'ttk:fold:account', tabs: 'ttk:fold:tabs' } as const;
export const TAB_KEY = 'ttk:tab';
