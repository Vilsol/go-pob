// per-viewer fold state in browser storage; storage can be absent or refuse, and the page works without it
export const FOLD_KEY = 'ttk:timeline:folded';
export const GROUPS_KEY = 'ttk:timeline:collapsed';

export const readStored = <T>(key: string): T | undefined => {
  try {
    const raw = globalThis.localStorage?.getItem(key);
    return raw == null ? undefined : (JSON.parse(raw) as T);
  } catch {
    return undefined;
  }
};

export const writeStored = (key: string, value: unknown) => {
  try {
    globalThis.localStorage?.setItem(key, JSON.stringify(value));
  } catch {
    // a full or blocked storage only loses the convenience
  }
};
