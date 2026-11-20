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

// a selected window: dragged on the plot, or one track interval clicked and named after its track
export type Selection = TimeWindow & { name?: string };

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
  // the selected window, bindable
  selection?: Selection;
  // the worker's answer for the selected window: its account, ledgers and series, summed up in the inspector
  brushed?: result.WindowPlain;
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
  // the inspector's first block, rendered there: the state at the cursor, the selection's totals or the whole fight's
  readoutTarget?: HTMLElement;
};

export type WidthForm = 'wide' | 'mid' | 'narrow' | 'phone';

// the widths of section 7.12, on the app's breakpoints
export const widthForm = (width: number): WidthForm => (width < 640 ? 'phone' : width < 1200 ? 'narrow' : width < 1500 ? 'mid' : 'wide');

// a short kill whose engine used the exact distribution offers its hit ladder beside the plot; a pack offers its enemies
export const altView = (r: result.ResultPlain): 'ladder' | 'enemies' | undefined => (r.Pack ? 'enemies' : r.Hits.Exact ? 'ladder' : undefined);
