import type { result } from '$lib/types';

export type TabId = 'ledger' | 'distribution' | 'assumed' | 'ranking';

export type TtkTabsProps = {
  result: result.ResultPlain;
  /** the fight the timeline shows, whose ledger is listed */
  fight?: result.FightPlain;
  /** a window brushed on the timeline, answered with its Ledgers */
  brushed?: result.WindowPlain;
  ranking?: result.RankingPlain;
  rankingRunning?: boolean;
  /** the what-if whose preview is on the board */
  previewing?: string;
  tab?: TabId;
  onseed?: (seed: number, bin: result.BinPlain) => void;
  onranged?: (input: result.RangedInputPlain) => void;
  onconfig?: (option: string) => void;
  onrank?: () => void;
  onstoprank?: () => void;
  onpreview?: (whatIf: string) => void;
};
