import type { result } from '$lib/types';

// which form the headline takes (section 7.4): short kills lead with hits, packs with kills per second, long kills
// with a figure instead of the strip, a ranged result with its input range, and a fight not killed within the cap
// says so
export type HeadlineForm = 'boss' | 'hits' | 'long' | 'ranged' | 'pack' | 'map' | 'not-killed' | 'failed';

export const headlineForm = (r: result.ResultPlain): HeadlineForm => {
  if (r.Status.Outcome === 'failed') return 'failed';
  if (r.Status.Outcome === 'not-killed') return 'not-killed';
  if (r.Map) return 'map';
  if (r.Pack) return 'pack';
  if (r.Hits?.Exact) return 'hits';
  if (r.Ranged) return 'ranged';
  if (r.Spread === 'figure') return 'long';
  return 'boss';
};

export const TTK_TITLE = 'Time to kill: until the enemy is dead';
export const TTL_TITLE = 'Time to lethal: until enough damage is committed that the enemy will die';

export const secondsText = (s: number | undefined) => (s === undefined ? '-' : s >= 100 ? `${(s / 60).toFixed(1)} min` : `${s.toFixed(2)} s`);
