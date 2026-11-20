import type { BoardRow } from '../run/store';
import { PHASE_LABELS } from '../run/store';
import type { Change } from '../run/change';
import { deltaText, expectedHitsText, rateText, timeText } from '../board/format';

// what an encounter card says: its leading figure, its change and one meta line; every figure is a field of the row
export type CardFigure = { text: string; unit?: string; tone?: 'ttk' | 'worse' | 'muted' };
export type CardChange = { text: string; tone: 'better' | 'worse' | 'muted' };

export const cardName = (r: BoardRow) => (r.saved ? r.encounter.Name : "Config's enemy");

const splitUnit = (t: string): [string, string | undefined] => (t.endsWith(' s') ? [t.slice(0, -2), 's'] : [t, undefined]);

// a pack leads with kills per second, a map index with its total, any other kill with its time to kill
export const cardFigure = (r: BoardRow): CardFigure => {
  const s = r.current;
  if (r.state === 'failed') return { text: '–', tone: 'worse' };
  if (r.state === 'not-killed' || s?.Outcome === 'not-killed') return { text: `> ${timeText(r.result?.Status.CapSeconds ?? 0)}`, tone: 'worse' };
  if (!s || s.Outcome !== 'killed') return { text: '–', tone: 'muted' };
  const muted = r.dimmed || r.state === 'running' || r.state === 'queued';
  if (r.summary.Kind === 'pack' && s.KillsPerSecond > 0)
    return { text: rateText(s.KillsPerSecond).replace('/s', ''), unit: 'kills/s', tone: muted ? 'muted' : undefined };
  const [num, unit] = splitUnit(timeText(r.summary.Kind === 'map' ? (r.result?.Map?.TotalSeconds ?? s.DeadSeconds) : s.DeadSeconds));
  return { text: num, unit, tone: muted ? 'muted' : 'ttk' };
};

// the change in the better or worse tone; inside the row's own range it reads ~0
export const cardChange = (c: Change | undefined): CardChange | undefined => {
  if (!c) return undefined;
  switch (c.form) {
    case 'time':
      return { text: `${c.better ? '▼' : '▲'} ${deltaText(c.seconds).replace(/^[+−]/, '').replace(/ s$/, '')}`, tone: c.better ? 'better' : 'worse' };
    case 'inside':
      return { text: '~0', tone: 'muted' };
    case 'hits':
      return { text: `${c.better ? '▼' : '▲'} ${expectedHitsText(Math.abs(c.hits))} hits`, tone: c.better ? 'better' : 'worse' };
    case 'outcome':
      return { text: c.better ? 'now killed' : 'now not killed', tone: c.better ? 'better' : 'worse' };
  }
};

// the encounter in one line: kind (a pack with its size), level, start, then its mods and every setting that is not the
// default, so two cards with different hidden settings never look alike
export const cardMeta = (r: BoardRow): string => {
  const s = r.summary;
  const pack = s.Kind === 'pack';
  const count = r.encounter.Settings.Count || r.result?.Pack?.Count;
  const per = r.encounter.Settings.TargetsPerAction || r.result?.Pack?.TargetsPerAction;
  return [
    pack && count ? `pack ×${count}` : s.Kind,
    ...(pack && per ? [`${per} per action`] : [`L${s.AreaLevel}`, s.Start]),
    ...(s.Tags?.length ? s.Tags : s.MonsterMods ? [`${s.MonsterMods} ${s.MonsterMods === 1 ? 'mod' : 'mods'}`] : []),
    // the start and a pack's size are said above; the settings repeat them
    ...(s.Settings ?? []).filter((x) => x !== `${s.Start} start` && (!pack || (x !== `${count} enemies` && x !== `${per} targets per action`)))
  ]
    .filter(Boolean)
    .join(' · ');
};

// what a card in a state other than fresh says in place of its meta line
export const cardStateLine = (r: BoardRow): string | undefined => {
  switch (r.state) {
    case 'running': {
      const p = r.progress;
      if (p?.Phase === 'sampled' && p.SamplesTotal > 0) return `sampling ${p.SamplesDone} / ${p.SamplesTotal}`;
      return r.phase ? PHASE_LABELS[r.phase] : 'running';
    }
    case 'queued':
      return 'queued';
    case 'failed':
      return r.reason || r.result?.Status.Reason || 'failed';
    case 'not-killed':
      return `not killed in ${timeText(r.result?.Status.CapSeconds ?? 0)}`;
    case 'idle':
      return 'not run';
    default:
      return r.saved ? undefined : 'not saved to the build';
  }
};

// the run's progress as a fraction, while the sampled fights count up; undefined while the phase has no count
export const cardProgress = (r: BoardRow): number | undefined => {
  const p = r.progress;
  return r.state === 'running' && p?.Phase === 'sampled' && p.SamplesTotal > 0 ? p.SamplesDone / p.SamplesTotal : undefined;
};

// a duplicate's name: the first "<name> (n)" the list does not have
export const copyName = (name: string, taken: readonly string[]) => {
  for (let n = 2; ; n++) if (!taken.includes(`${name} (${n})`)) return `${name} (${n})`;
};
