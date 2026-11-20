import type { Snippet } from 'svelte';
import type { result } from '$lib/types';

export type TabId = 'ledger' | 'distribution' | 'assumed' | 'simulated' | 'ranking' | 'compare' | 'map';

export const TAB_IDS: TabId[] = ['ledger', 'distribution', 'assumed', 'simulated', 'ranking', 'compare', 'map'];

export type TtkTabsProps = {
  /** the selected fight's result; undefined before it has one, when only Compare has something to show */
  result?: result.ResultPlain;
  /** the fight the timeline shows, whose ledger is listed */
  fight?: result.FightPlain;
  /** a window brushed on the timeline, answered with its Ledgers */
  brushed?: result.WindowPlain;
  ranking?: result.RankingPlain;
  rankingRunning?: boolean;
  /** the what-if whose preview is on the board, by its row's id */
  previewing?: string;
  /** rows of the ranking waiting for a timeline run */
  rankingQueued?: number;
  tab?: TabId;
  /** the full board of every encounter, and how many it lists */
  compare?: Snippet;
  compareCount?: number;
  /** the selected map index, whose lines the Map tab lists */
  map?: result.MapIndexPlain;
  mapLine?: string;
  onselectline?: (line: result.MapLinePlain) => void;
  onseed?: (seed: number, bin: result.BinPlain) => void;
  onranged?: (input: result.RangedInputPlain) => void;
  onconfig?: (option: string) => void;
  onrank?: () => void;
  onstoprank?: () => void;
  onpreview?: (whatIf: string) => void;
  /** run estimated rows on the timeline: by id, or every one */
  onsimulate?: (ids: string[] | 'all') => void;
};
