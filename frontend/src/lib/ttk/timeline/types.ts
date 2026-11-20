import type { result } from '$lib/types';
import type { TimeScale, TimeWindow } from './scale';

// which fight the timeline shows; the shell answers a pick with result.Median, result.Averaged or a fight from a seed
export type FightPick = { pick: 'averaged' } | { pick: 'median' | 'fast' | 'slow' | 'bin'; seed: number };

// a zoom asks for this window again at the plot's width; the shell adds the fight and calls the trace query
export type WindowRequest = { StartSeconds: number; EndSeconds: number; Columns: number };

// a span hovered on the timeline: a track's interval, or an annotation such as an immune window
export type HoverSpan = { track?: string; annotation?: result.AnnotationKind; startSeconds: number; endSeconds: number };

// what the account panel lights on the timeline while one of its bars is hovered
export type Highlight = { spans?: readonly { StartSeconds: number; EndSeconds: number }[]; tracks?: readonly string[] };

export type Viewport = { width: number; height: number };

export type TimelineProps = {
  result: result.ResultPlain;
  // the fight shown; result.Median when it exists, else result.Averaged
  fight?: result.FightPlain;
  // the trace answering the last window request; the fight's overview until one arrives
  trace?: result.WindowPlain;
  // the baseline's summary, drawn as the previous run's ghost line
  baseline?: result.SummaryPlain;
  // the other bound of a ranged result, drawn as a single ghost line
  boundGhost?: result.WindowPlain;
  // the seconds scale shared with the account panel; one is made when none is passed
  scale?: TimeScale;
  highlight?: Highlight;
  // the cursor's time, bindable: the shell sets it to open the timeline at a marker
  cursor?: number;
  // the previous result kept on screen while a new one runs
  dimmed?: boolean;
  // the window size; read from the browser when not passed
  viewport?: Viewport;
  onwindow?: (q: WindowRequest) => void;
  onfight?: (pick: FightPick) => void;
  onbrush?: (window: TimeWindow | undefined) => void;
  onhover?: (span: HoverSpan | undefined) => void;
  // "State n of m": the visited state's index into result.States
  onstate?: (state: number) => void;
  // an element elsewhere on the page that holds the readout, in its panel form at every width
  readoutTarget?: HTMLElement;
};

export type WidthForm = 'wide' | 'mid' | 'narrow' | 'phone';

// the widths of section 7.12, on the app's breakpoints
export const widthForm = (width: number): WidthForm => (width < 640 ? 'phone' : width < 1200 ? 'narrow' : width < 1500 ? 'mid' : 'wide');

// short kills switch the plot to the hit ladder when the engine says it used the exact distribution; a pack does so
// when every kind's distribution is exact
export const usesLadder = (r: result.ResultPlain) => {
  if (r.Pack) return (r.Pack.Kinds?.length ?? 0) > 0 && r.Pack.Kinds!.every((k) => k.Hits.Exact);
  return r.Hits.Exact;
};
