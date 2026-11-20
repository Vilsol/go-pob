import type { result } from '$lib/types';
import type { Explain, TimeScale } from './account';

export type WhereTimeWentProps = {
  result: result.ResultPlain;
  /** the fight the timeline shows; defaults to the median sampled fight, else the averaged one */
  fight?: result.FightPlain;
  /** the timeline's seconds scale while it shows the whole fight */
  timeScale?: TimeScale;
  /** a window brushed on the timeline, answered with its Account (and Ledgers) */
  brushed?: result.WindowPlain;
  /** the baseline run's summary, for the ghosts of the bars */
  baseline?: result.SummaryPlain;
  /** the baseline run's averaged fight over the brushed window, for the ghosts of the window's bars */
  brushedBaseline?: result.WindowPlain;
  /** the cause whose time spans are hovered on the timeline */
  lit?: string;
  /** "if this were gone" runs that arrived on request, beside the result's own */
  holds?: readonly result.HoldPlain[];
  /** causes whose re-run is under way */
  holding?: readonly string[];
  /** the map line whose encounter the panels below show */
  selectedLine?: string;
  explain?: Explain;
  onhover?: (cause: string | undefined, spans: readonly result.SpanPlain[]) => void;
  onzoom?: (cause: string, spans: readonly result.SpanPlain[]) => void;
  onhold?: (cause: string) => void;
  onselectline?: (line: result.MapLinePlain) => void;
  onclearbrush?: () => void;
  // an element elsewhere on the page that holds the cause panel; the bars then take the whole width
  causeTarget?: HTMLElement;
};

export type EndBar = {
  label: string;
  title: string;
  seconds: number;
  from: number;
  to: number;
  killed: boolean;
  lethal?: number;
  low?: number;
  high?: number;
};
export type Tail = { low: number; high: number; inputs: string[] };
