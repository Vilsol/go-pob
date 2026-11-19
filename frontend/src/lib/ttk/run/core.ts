import { builds, exposition, pob } from '$lib/types';
import type { api, enemy, result } from '$lib/types';
import { releaseWrapper } from '$lib/type_utils';

// one report of a run in progress: the result comes with it whenever a phase was filled since the last one
export type RunUpdate = {
  run: string;
  progress: result.ProgressPlain;
  phases: number;
  done: boolean;
  cancelled?: boolean;
  result?: result.ResultPlain;
  summary?: result.SummaryPlain;
};

export type EncounterOp =
  | { op: 'create'; line: string; encounter: enemy.Encounter }
  | { op: 'update'; line: string; index: number; encounter: enemy.Encounter }
  | { op: 'delete'; line: string; index: number }
  | { op: 'move'; line: string; from: number; to: number }
  | { op: 'copy'; from: string; to: string; names?: string[] }
  | { op: 'map'; line: string };

// a run gives the event loop back between steps, so a cancel posted meanwhile is read before the next one
const yieldToQueue = () =>
  new Promise<void>((resolve) => {
    const { port1, port2 } = new MessageChannel();
    port1.onmessage = () => {
      port1.close();
      resolve();
    };
    port2.postMessage(undefined);
  });

const STEP_MS = 25;

// the time-to-kill worker's side of the client: its own copy of the build, the runs it steps and the encounter list
// operations; it runs in the worker, or in the page's process in tests
export class TtkCore {
  private build?: pob.PathOfBuilding;
  private cancelled = new Set<string>();
  private active = new Set<string>();
  setBuild(code: string): api.BoardPlain {
    const xml = pob.DecodeDecompress(code).unwrap();
    const next = builds.ParseBuildStr(xml).unwrap();
    releaseWrapper(this.build);
    this.build = next;
    return exposition.TtkBoard(this.build).unwrap();
  }

  engine(): string {
    return exposition.TtkEngine();
  }

  useFixtures(files: api.FixtureFile[]) {
    exposition.TtkUseFixtures(files).unwrap();
  }

  async run(saved: enemy.Encounter, req: result.RunRequest, onUpdate?: (u: RunUpdate) => void): Promise<RunUpdate> {
    if (!this.build) throw new Error('the time-to-kill worker has no build yet');
    this.cancelled.delete(req.Run);
    exposition.TtkStart(this.build, saved, req).unwrap();
    this.active.add(req.Run);
    try {
      return await this.step(req, onUpdate);
    } finally {
      this.active.delete(req.Run);
    }
  }

  private async step(req: result.RunRequest, onUpdate?: (u: RunUpdate) => void): Promise<RunUpdate> {
    let phases = 0;
    for (;;) {
      if (this.cancelled.delete(req.Run)) {
        exposition.TtkCancel({ Run: req.Run });
        return {
          run: req.Run,
          progress: { Run: req.Run, Phase: 'averaged', StatesVisited: 0, SamplesDone: 0, SamplesTotal: 0 },
          phases,
          done: true,
          cancelled: true
        };
      }
      const step = (await exposition.TtkStep(req.Run, STEP_MS)).unwrap();
      const u: RunUpdate = { run: req.Run, progress: step.Progress, phases: step.Phases, done: step.Done };
      if (step.Phases > phases || step.Done) {
        phases = step.Phases;
        u.result = exposition.TtkResult(req.Run).unwrap();
        u.summary = exposition.TtkSummary(req.Run).unwrap();
      }
      if (step.Done) return u;
      onUpdate?.(u);
      await yieldToQueue();
    }
  }

  // stops a run between two steps; a finished run's traces are dropped with it
  cancel(run: string) {
    if (this.active.has(run)) this.cancelled.add(run);
    exposition.TtkCancel({ Run: run });
  }

  async trace(q: result.TraceQuery) {
    return (await exposition.TtkTrace(q)).unwrap();
  }

  async traceAgainst(q: result.TraceQuery, baseline: string) {
    return (await exposition.TtkTraceAgainst(q, baseline)).unwrap();
  }

  async seed(req: result.SeedRequest) {
    return (await exposition.TtkSeed(req)).unwrap();
  }

  async hold(req: result.HoldRequest) {
    return (await exposition.TtkHold(req)).unwrap();
  }

  async rank(req: result.RankRequest, onUpdate?: (s: api.RankStepPlain) => void): Promise<api.RankStepPlain> {
    if (!this.build) throw new Error('the time-to-kill worker has no build yet');
    const key = `rank:${req.Run}`;
    this.cancelled.delete(key);
    exposition.TtkRank(this.build, req).unwrap();
    this.active.add(key);
    try {
      return await this.rankSteps(req, key, onUpdate);
    } finally {
      this.active.delete(key);
    }
  }

  // runs estimated rows of a finished ranking on the timeline, stepped like the ranking itself
  async rankSimulate(req: api.RankSimulate, onUpdate?: (s: api.RankStepPlain) => void): Promise<api.RankStepPlain> {
    const key = `rank:${req.Run}`;
    this.cancelled.delete(key);
    exposition.TtkRankSimulate(req).unwrap();
    this.active.add(key);
    try {
      return await this.rankSteps({ Run: req.Run, Categories: [] }, key, onUpdate);
    } finally {
      this.active.delete(key);
    }
  }

  private async rankSteps(req: result.RankRequest, key: string, onUpdate?: (s: api.RankStepPlain) => void): Promise<api.RankStepPlain> {
    for (;;) {
      if (this.cancelled.delete(key)) {
        exposition.TtkCancelRank({ Run: req.Run });
        return { Done: true, Queued: 0, Simulated: 0 };
      }
      const step = (await exposition.TtkRankStep(req.Run, STEP_MS)).unwrap();
      if (step.Done) return step;
      onUpdate?.(step);
      await yieldToQueue();
    }
  }

  cancelRank(run: string) {
    if (this.active.has(`rank:${run}`)) this.cancelled.add(`rank:${run}`);
    exposition.TtkCancelRank({ Run: run });
  }

  async preview(req: result.PreviewRequest) {
    if (!this.build) throw new Error('the time-to-kill worker has no build yet');
    return (await exposition.TtkPreview(this.build, req)).unwrap();
  }

  stockEnemies() {
    return exposition.TtkStockEnemies();
  }

  monsterMods() {
    return exposition.TtkMonsterMods();
  }

  encounters(line: string): enemy.Encounter[] {
    return [...(exposition.TtkEncounters(line).unwrap() ?? [])];
  }

  edit(op: EncounterOp): api.EditPlain {
    switch (op.op) {
      case 'create':
        return exposition.TtkCreateEncounter(op.line, op.encounter).unwrap();
      case 'update':
        return exposition.TtkUpdateEncounter(op.line, op.index, op.encounter).unwrap();
      case 'delete':
        return exposition.TtkDeleteEncounter(op.line, op.index).unwrap();
      case 'move':
        return exposition.TtkMoveEncounter(op.line, op.from, op.to).unwrap();
      case 'copy':
        return exposition.TtkCopyEncounters(op.from, op.to, op.names).unwrap();
      case 'map':
        return exposition.TtkAddStandardMap(op.line).unwrap();
    }
  }
}
