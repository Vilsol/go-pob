// @vitest-environment jsdom

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render } from '@testing-library/svelte';
import type { result } from '$lib/types';
import WhereTimeWent from './WhereTimeWent.svelte';
import type { WhereTimeWentProps } from './props';
import { RESULTS } from './fixtures';
import { guardMounts, near, num } from './mount';

guardMounts();

const mount = (props: WhereTimeWentProps) => render(WhereTimeWent, { props });

const bars = (c: HTMLElement) => [...c.querySelectorAll<HTMLElement>('[data-bar]:not([data-end])')];
const endBar = (c: HTMLElement) => c.querySelector<HTMLElement>('[data-end]')!;
const bar = (c: HTMLElement, cause: string) => c.querySelector<HTMLElement>(`[data-bar][data-cause="${cause}"]`)!;

const showAll = async (c: HTMLElement) => {
  const more = c.querySelector<HTMLElement>('[data-show-bars]');
  if (more) await fireEvent.click(more);
  const folded = c.querySelector<HTMLElement>('[data-folded]');
  if (folded && folded.getAttribute('aria-expanded') === 'false') await fireEvent.click(folded);
};

// the rows drawn, read back from their data attributes, must sum to the time the end row shows: a check on the drawing
const sumsToEnd = (c: HTMLElement, acc: result.AccountPlain) => {
  const drawn = bars(c);
  expect(drawn.length).toBe(acc.Rows!.length);
  for (const row of acc.Rows!) near(num(bar(c, row.Cause), 'seconds'), row.Seconds);
  near(
    drawn.reduce((s, b) => s + num(b, 'seconds'), 0),
    num(endBar(c), 'seconds')
  );
  near(num(endBar(c), 'seconds'), acc.EndSeconds - acc.StartSeconds);
};

const FORMS = ['boss', 'twoHit', 'fourMinute', 'ranged', 'pack', 'notKilled'] as const;

// the fixtures predate CauseRow.Kind: a test names the kinds it relies on
const withKinds = (r: result.ResultPlain, kinds: Record<string, result.CauseKind>, levers: Partial<result.LeversPlain> = {}): result.ResultPlain => {
  const fight = (f: result.FightPlain | undefined) =>
    f && { ...f, Dead: { ...f.Dead, Rows: f.Dead.Rows?.map((row) => (kinds[row.Cause] ? { ...row, Kind: kinds[row.Cause] } : row)) } };
  return { ...r, Averaged: fight(r.Averaged), Median: fight(r.Median), Levers: r.Levers && { ...r.Levers, ...levers } };
};

describe('where the time went, from every fixture', () => {
  for (const name of FORMS) {
    const r = RESULTS[name];
    for (const which of ['Averaged', 'Median'] as const) {
      it(`${name}: the ${which.toLowerCase()} fight's rows sum to its time`, async () => {
        const fight = r[which]!;
        const { container } = mount({ result: r, fight });
        await showAll(container);
        expect(container.querySelector<HTMLElement>('[data-account]')!.dataset.fight).toBe(fight.Kind);
        sumsToEnd(container, fight.Dead);
      });
    }
  }
});

describe('the bars, their groups and their edge cases', () => {
  it('groups the rows by who can change them, in order, with time added and time removed apart', () => {
    const r = RESULTS.boss;
    const { container } = mount({ result: r, fight: r.Median });
    const heads = [...container.querySelectorAll<HTMLElement>('[data-group-head]')].map((h) => h.dataset.groupHead);
    expect(heads).toEqual(['yours', 'encounter', 'settings', 'not-split']);
    const luck = bar(container, 'luck');
    expect(num(luck, 'seconds')).toBeLessThan(0);
    expect(luck.querySelector('[data-bar-fill]')!.className).toContain('tone-better');
    expect(bar(container, 'immune').querySelector('[data-bar-fill]')!.className).toContain('tone-worse');
    expect(bar(container, 'luck').dataset.group).toBe('luck');
  });

  it('adds "Luck in this fight" for a sampled fight only, and says which fight the bars account for', () => {
    const r = RESULTS.boss;
    const avg = mount({ result: r, fight: r.Averaged });
    expect(avg.container.querySelector('[data-cause="luck"]')).toBeNull();
    expect(avg.container.querySelector('[data-account-caption]')!.textContent).toContain('the averaged fight; removing one cause changes the others');
    avg.unmount();
    const med = mount({ result: r });
    expect(med.container.querySelector('[data-cause="luck"]')).not.toBeNull();
    expect(med.container.querySelector('[data-account-caption]')!.textContent).toContain('one sampled fight (the median), luck included');
  });

  it('writes a recurring cause as one row with its count', () => {
    const r = RESULTS.boss;
    const { container } = mount({ result: r, fight: r.Averaged });
    const stacks = bar(container, 'stacks');
    expect(stacks.dataset.repeats).toBe('2');
    expect(stacks.textContent).toContain('2 windows');
  });

  it('keeps zero rows as one line without a bar, and folds more than three', async () => {
    const boss = mount({ result: RESULTS.boss, fight: RESULTS.boss.Averaged });
    const delays = bar(boss.container, 'delays');
    expect(delays.dataset.zero).toBe('true');
    expect(delays.querySelector('[data-bar-fill]')).toBeNull();
    expect(boss.container.querySelector('[data-folded]')).toBeNull();
    boss.unmount();

    const r = RESULTS.fourMinute;
    const zero = r.Averaged!.Dead.Rows!.filter((x) => x.Seconds === 0);
    expect(zero.length).toBeLessThanOrEqual(3);
    const t = RESULTS.twoHit;
    const tz = t.Averaged!.Dead.Rows!.filter((x) => x.Seconds === 0);
    expect(tz.length).toBeGreaterThan(3);
    const { container } = mount({ result: t, fight: t.Averaged });
    await fireEvent.click(container.querySelector('[data-show-bars]')!);
    const folded = container.querySelector<HTMLElement>('[data-folded]')!;
    expect(num(folded, 'folded')).toBe(tz.length);
    expect(folded.textContent).toContain(`${tz.length} causes had no effect`);
    expect(container.querySelectorAll('[data-zero]').length).toBe(0);
    await fireEvent.click(folded);
    expect(container.querySelectorAll('[data-zero]').length).toBe(tz.length);
  });

  it('shares the timeline scale by default, and zooms to the gap when it is under a quarter of the total', async () => {
    const boss = mount({ result: RESULTS.boss, fight: RESULTS.boss.Averaged, timeScale: { startSeconds: 0, endSeconds: 10, x: (s) => s / 10 } });
    const acc = boss.container.querySelector<HTMLElement>('[data-account]')!;
    expect(acc.dataset.scale).toBe('shared');
    expect(bar(boss.container, 'start').querySelector<HTMLElement>('[data-bar-fill]')!.style.width).toBe(`${(5.454545454545454 / 10) * 100}%`);
    expect(boss.container.querySelector('[data-zoom-caption]')).toBeNull();
    boss.unmount();

    const r = RESULTS.pack;
    const { container } = mount({ result: r, fight: r.Averaged });
    const a = container.querySelector<HTMLElement>('[data-account]')!;
    expect(a.dataset.scale).toBe('gap');
    expect(container.querySelector('[data-zoom-caption]')!.textContent).toContain('no longer line up with the timeline');
    expect(num(container.querySelector('[data-axis-lo]')!, 'axisLo')).toBeCloseTo(r.Averaged!.Dead.Rows![0].Seconds, 9);
    expect(bar(container, 'start').querySelector('[data-break]')).not.toBeNull();
    expect(endBar(container).querySelector('[data-break]')).not.toBeNull();
    await fireEvent.click(container.querySelector('[aria-label="Scale"] button')!);
    expect(a.dataset.scale).toBe('shared');
  });

  it('draws the ranged part of a row and of the result in a second texture', () => {
    const r = RESULTS.ranged;
    const { container } = mount({ result: r, fight: r.Averaged });
    const inputs = r.Ranged!.Inputs!;
    const fed = bar(container, inputs[0].Cause);
    expect(num(fed, 'rangeLow')).toBe(Math.min(...inputs.map((i) => i.CauseLowSeconds)));
    expect(num(fed, 'rangeHigh')).toBe(Math.max(...inputs.map((i) => i.CauseHighSeconds)));
    expect(fed.querySelector('[data-tail]')).not.toBeNull();
    expect(num(endBar(container), 'rangeLow')).toBe(r.Ranged!.AllLow.DeadSeconds);
    expect(num(endBar(container), 'rangeHigh')).toBe(r.Ranged!.AllHigh.DeadSeconds);
  });

  it("carries the baseline run's length on each bar as a ghost", () => {
    const r = RESULTS.boss;
    const causes = r.Averaged!.Dead.Rows!.map((x) => ({ Cause: x.Cause, Seconds: x.Seconds * 1.5 }));
    const { container } = mount({ result: r, fight: r.Averaged, baseline: { Causes: causes } as unknown as result.SummaryPlain });
    for (const c of causes) expect(num(bar(container, c.Cause), 'ghost')).toBe(c.Seconds);
    expect(bar(container, 'immune').querySelector('[data-ghost-bar]')).not.toBeNull();
  });

  it("explained by TTL, the ghosts are the baseline's TTL rows", () => {
    const r = RESULTS.boss;
    const rows = r.Averaged!.Lethal!.Rows!;
    const lethal = rows.map((x) => ({ Cause: x.Cause, Seconds: x.Seconds * 2 }));
    const { container } = mount({
      result: r,
      fight: r.Averaged,
      explain: 'lethal',
      baseline: { Causes: [], LethalCauses: lethal } as unknown as result.SummaryPlain
    });
    expect(container.querySelector<HTMLElement>('[data-account]')!.dataset.basis).toBe('lethal');
    for (const c of lethal) expect(num(bar(container, c.Cause), 'ghost')).toBe(c.Seconds);
  });

  it('marks lethal on the result bar and names the cap when the enemy was not killed', () => {
    const boss = mount({ result: RESULTS.boss, fight: RESULTS.boss.Averaged });
    expect(num(endBar(boss.container), 'lethal')).toBe(RESULTS.boss.Averaged!.LethalSeconds);
    expect(endBar(boss.container).textContent).toContain('TTK');
    boss.unmount();
    const r = RESULTS.notKilled;
    const { container } = mount({ result: r, fight: r.Averaged });
    expect(endBar(container).dataset.killed).toBe('false');
    expect(endBar(container).textContent).toContain('Not killed in 10:00');
    expect(container.querySelector<HTMLButtonElement>('[aria-label="Explain"] button:last-child')!.disabled).toBe(true);
  });

  it('starts a pack at pack pool over DPS times targets per action', () => {
    const r = RESULTS.pack;
    const { container } = mount({ result: r, fight: r.Averaged });
    expect(bar(container, 'start').textContent).toContain(`Pack pool / (DPS × ${r.Pack!.TargetsPerAction} targets per action)`);
  });

  it('shrinks a short kill to one sentence, with the bars one click away', async () => {
    const r = RESULTS.twoHit;
    const { container } = mount({ result: r, fight: r.Averaged });
    const sentence = container.querySelector('[data-exact-sentence]')!;
    expect(sentence.textContent).toContain('0.11 s');
    expect(sentence.textContent).toContain('0.23 s');
    expect(sentence.textContent).toContain('whole hits +0.05 s');
    expect(container.querySelector('[data-bars]')).toBeNull();
    await fireEvent.click(container.querySelector('[data-show-bars]')!);
    expect(container.querySelector('[data-bars]')).not.toBeNull();
  });
});

describe('the two switches and the brushed window', () => {
  it('explains time to lethal on committed damage', async () => {
    const r = RESULTS.boss;
    const { container } = mount({ result: r, fight: r.Averaged });
    await fireEvent.click(container.querySelector('[aria-label="Explain"] button:last-child')!);
    expect(container.querySelector<HTMLElement>('[data-account]')!.dataset.basis).toBe('lethal');
    sumsToEnd(container, r.Averaged!.Lethal!);
    expect(endBar(container).textContent).toContain('TTL');
  });

  it('regroups the same rows by boss phase, still summing to the kill time', async () => {
    const r = RESULTS.boss;
    const { container } = mount({ result: r, fight: r.Averaged });
    await fireEvent.click(container.querySelector('[aria-label="Group"] button:last-child')!);
    const heads = [...container.querySelectorAll<HTMLElement>('[data-group-head]')].map((h) => h.textContent);
    expect(heads).toEqual(['Phase 1', 'Phase 2', 'Not split by phase']);
    const stacks = [...container.querySelectorAll<HTMLElement>('[data-bar][data-cause="stacks"]')].map((b) => num(b, 'seconds'));
    expect(stacks).toEqual(r.Averaged!.Dead.Rows!.find((x) => x.Cause === 'stacks')!.BucketSeconds!.filter((s) => s !== 0));
    near(
      bars(container).reduce((s, b) => s + num(b, 'seconds'), 0),
      r.Averaged!.DeadSeconds
    );
  });

  it('labels the grouping by time when the fight has no boss phases', () => {
    const { container } = mount({ result: RESULTS.fourMinute, fight: RESULTS.fourMinute.Averaged });
    expect(container.querySelector('[aria-label="Group"] button:last-child')!.textContent).toBe('By time');
  });

  it('re-scopes to a brushed window on its own scale and says which window', async () => {
    const r = RESULTS.fourMinute;
    const f = r.Averaged!;
    const b = f.Buckets![1];
    const rows = f.Dead.Rows!.map((x) => ({ ...x, Seconds: x.BucketSeconds![1], BucketSeconds: undefined, Spans: undefined }));
    const account = { ...f.Dead, Basis: 'window', StartSeconds: b.StartSeconds, EndSeconds: b.EndSeconds, Rows: rows } as result.AccountPlain;
    const brushed = { StartSeconds: b.StartSeconds, EndSeconds: b.EndSeconds, Account: account } as unknown as result.WindowPlain;
    const cleared: boolean[] = [];
    const { container } = mount({ result: r, fight: f, brushed, onclearbrush: () => cleared.push(true) });
    await showAll(container);
    const a = container.querySelector<HTMLElement>('[data-account]')!;
    expect(a.dataset.basis).toBe('window');
    expect(num(a, 'accountStart')).toBe(b.StartSeconds);
    sumsToEnd(container, account);
    expect(container.querySelector('[data-account-caption]')!.textContent).toContain('59.8 s to 2:00 of the averaged fight, on their own scale');
    expect(container.querySelector('[aria-label="Explain"]')).toBeNull();
    await fireEvent.click(container.querySelector('[data-clear-brush]')!);
    expect(cleared).toEqual([true]);
  });

  it("gives a brushed window's bars the baseline run's same window as ghosts", async () => {
    const r = RESULTS.fourMinute;
    const f = r.Averaged!;
    const b = f.Buckets![1];
    const window = (k: number) => {
      const rows = f.Dead.Rows!.map((x) => ({ ...x, Seconds: x.BucketSeconds![k], BucketSeconds: undefined, Spans: undefined }));
      const account = { ...f.Dead, Basis: 'window', StartSeconds: b.StartSeconds, EndSeconds: b.EndSeconds, Rows: rows } as result.AccountPlain;
      return { StartSeconds: b.StartSeconds, EndSeconds: b.EndSeconds, Account: account } as unknown as result.WindowPlain;
    };
    const brushedBaseline = window(0);
    const { container } = mount({ result: r, fight: f, brushed: window(1), brushedBaseline });
    await showAll(container);
    for (const c of brushedBaseline.Account!.Rows!) expect(num(bar(container, c.Cause), 'ghost'), c.Cause).toBe(c.Seconds);
    const without = mount({ result: r, fight: f, brushed: window(1) });
    await showAll(without.container);
    expect(without.container.querySelector('[data-ghost-bar]')).toBeNull();
  });
});

describe('the links with the timeline and the cause panel', () => {
  it('emits the spans of a hovered bar, lights a bar on request and zooms to a clicked one', async () => {
    const r = RESULTS.boss;
    const hovered: (string | undefined)[] = [];
    const zoomed: [string, number][] = [];
    const { container, rerender } = mount({
      result: r,
      fight: r.Averaged,
      onhover: (cause, spans) => hovered.push(cause && `${cause}:${spans.length}`),
      onzoom: (cause, spans) => zoomed.push([cause, spans.length])
    });
    await fireEvent.mouseEnter(bar(container, 'stacks'));
    await fireEvent.mouseLeave(bar(container, 'stacks'));
    expect(hovered).toEqual(['stacks:2', undefined]);
    await fireEvent.click(bar(container, 'immune'));
    expect(zoomed).toEqual([['immune', 1]]);
    expect(bar(container, 'immune').dataset.pinned).toBe('true');
    expect(container.querySelector<HTMLElement>('[data-cause-panel]')!.dataset.causePanel).toBe('immune');
    await rerender({ result: r, fight: r.Averaged, lit: 'flask' });
    expect(bar(container, 'flask').dataset.lit).toBe('true');
    expect(bar(container, 'stacks').dataset.lit).toBeUndefined();
  });

  it('shows the largest levers until a row is pinned or hovered', () => {
    const r = RESULTS.boss;
    const { container } = mount({ result: r, fight: r.Averaged });
    const largest = [...container.querySelectorAll<HTMLElement>('[data-largest]')].map((e) => e.dataset.largest);
    expect(largest).toEqual(['immune', 'enemy', 'stacks']);
  });

  it('says what a pinned row is made of, its levers and what a re-run without it returns', async () => {
    const r = withKinds(RESULTS.boss, { stacks: 'stacks' });
    const { container } = mount({ result: r, fight: r.Averaged });
    await fireEvent.click(bar(container, 'stacks'));
    const panel = container.querySelector<HTMLElement>('[data-cause-panel="stacks"]')!;
    expect(panel.querySelector<HTMLElement>('[data-part="deficit"]')!.dataset.seconds).toBe(
      String(r.Averaged!.Dead.Rows!.find((x) => x.Cause === 'stacks')!.Parts![0].Seconds)
    );
    expect([...panel.querySelectorAll<HTMLElement>('[data-reason]')].map((e) => e.dataset.reason)).toEqual(['not-built-yet', 'reset-by-phase']);
    expect(panel.querySelector('[data-lever="cap-poison"]')!.textContent).toBe('Poison stacks reaches 10 at 1.50 s');
    const hold = r.Holds!.find((h) => h.Cause === 'stacks')!;
    expect(num(panel.querySelector('[data-hold-saved]')!, 'holdSaved')).toBe(hold.SavedSeconds);
  });

  it('asks for "if this were gone" on click for a row without one, and shows it while it runs', async () => {
    const r = RESULTS.ranged;
    const asked: string[] = [];
    const { container, rerender } = mount({ result: r, fight: r.Averaged, onhold: (c) => asked.push(c) });
    await fireEvent.click(bar(container, 'flask:Flask 1'));
    await fireEvent.click(container.querySelector('[data-hold-request="flask:Flask 1"]')!);
    expect(asked).toEqual(['flask:Flask 1']);
    await rerender({ result: r, fight: r.Averaged, onhold: (c: string) => asked.push(c), holding: ['flask:Flask 1'] });
    expect(container.querySelector('[data-hold-pending]')).not.toBeNull();
    const arrived = { Cause: 'flask:Flask 1', Killed: true, DeadSeconds: 25, LethalSeconds: 25, SavedSeconds: 1.4 };
    await rerender({ result: r, fight: r.Averaged, onhold: (c: string) => asked.push(c), holds: [arrived] });
    expect(num(container.querySelector('[data-hold-saved]')!, 'holdSaved')).toBe(1.4);
  });

  it("takes a row's lever kind from CauseRow.Kind, not its cause id", async () => {
    const r = withKinds(RESULTS.boss, { stacks: 'flask' });
    const { container } = mount({ result: r, fight: r.Averaged });
    await fireEvent.click(bar(container, 'stacks'));
    const panel = container.querySelector<HTMLElement>('[data-cause-panel="stacks"]')!;
    expect(panel.querySelector('[data-lever="cap-poison"]')).toBeNull();
  });

  it('writes the levers the result now carries: slack, a culling hit, a flipped start, the enemy differences', async () => {
    const r = withKinds(
      RESULTS.boss,
      { stacks: 'stacks', enemy: 'enemy', 'whole-hits': 'whole-hits' },
      {
        SlackFraction: 0.11,
        FlippedStart: 'warm',
        FlippedDeadSeconds: 7,
        FlippedSavedSeconds: 1.25,
        EnemyDifferences: [{ Label: 'Fire resistance', ConfigOption: 'enemyFireResist', ConfigDefault: true, ConfigValue: 0, EncounterValue: 40 }]
      }
    );
    const { container } = mount({ result: r, fight: r.Averaged });
    const lever = (cause: string, id: string) => {
      const p = container.querySelector<HTMLElement>(`[data-cause-panel="${cause}"]`)!;
      return p.querySelector(`[data-lever="${id}"]`)?.textContent;
    };
    await fireEvent.click(bar(container, 'stacks'));
    expect(lever('stacks', 'flipped')).toBe('Start warm: \u22121.25 s, dead at 7.00 s');
    await fireEvent.click(bar(container, 'enemy'));
    expect(lever('enemy', 'enemy-0')).toBe('Fire resistance: 40 here, 0 in Config (its default)');
    await fireEvent.click(bar(container, 'whole-hits'));
    expect(lever('whole-hits', 'slack')).toBe('Slack: you can lose 11% damage before the kill needs another hit');
  });

  it('says levers use the averaged fight when the bars show a sampled one', () => {
    const r = RESULTS.boss;
    const { container } = mount({ result: r });
    expect(container.querySelector('[data-averaged-note]')!.textContent).toContain('Levers and re-runs use the averaged fight');
  });

  it('is operable from the keyboard', async () => {
    const r = RESULTS.boss;
    const { container } = mount({ result: r, fight: r.Averaged });
    const first = bar(container, 'start');
    expect(first.tabIndex).toBe(0);
    first.focus();
    await fireEvent.keyDown(first, { key: 'ArrowDown' });
    expect(document.activeElement).toBe(bar(container, 'enemy'));
    await fireEvent.keyDown(document.activeElement!, { key: 'End' });
    expect(document.activeElement).toBe(endBar(container));
    await fireEvent.keyDown(document.activeElement!, { key: 'Home' });
    await fireEvent.click(document.activeElement!);
    expect(first.dataset.pinned).toBe('true');
    await fireEvent.keyDown(first, { key: 'Escape' });
    expect(first.dataset.pinned).toBeUndefined();
  });
});

describe('the map index and the fold', () => {
  it('lists the packs, travel and boss of a map with a selectable line', async () => {
    const r = RESULTS.map;
    const picked: string[] = [];
    const { container } = mount({ result: r, selectedLine: 'boss', onselectline: (l) => picked.push(l.Encounter) });
    const lines = [...container.querySelectorAll<HTMLElement>('[data-map-line]')];
    expect(lines.map((l) => num(l, 'total'))).toEqual(r.Map!.Lines!.map((l) => l.TotalSeconds));
    near(
      lines.reduce((s, l) => s + num(l, 'total'), 0),
      num(container.querySelector('[data-map-total]')!, 'mapTotal')
    );
    expect(container.querySelector<HTMLElement>('[data-map-line="boss"]')!.dataset.selected).toBe('true');
    await fireEvent.click(container.querySelector('[data-map-line="pack"] button')!);
    expect(picked).toEqual(['pack']);
    expect(container.querySelector('[data-map-line="travel"] button')).toBeNull();
  });

  it('remembers the fold per viewer, and works with storage blocked', async () => {
    localStorage.clear();
    const first = mount({ result: RESULTS.boss });
    await fireEvent.click(first.container.querySelector('[data-fold]')!);
    expect(localStorage.getItem('ttk:fold:account')).toBe('1');
    first.unmount();
    const again = mount({ result: RESULTS.boss });
    expect(again.container.querySelector('[data-fold]')!.getAttribute('aria-expanded')).toBe('false');
    again.unmount();
    localStorage.clear();

    const blocked = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    try {
      const view = mount({ result: RESULTS.boss });
      expect(view.container.querySelector('[data-bars]')).not.toBeNull();
    } finally {
      blocked.mockRestore();
    }
  });
});

describe('the cause panel held elsewhere on the page', () => {
  it('renders in the given element, follows a hovered bar there, and leaves with the panel', async () => {
    const r = RESULTS.boss;
    const target = document.body.appendChild(document.createElement('div'));
    const { container, unmount } = mount({ result: r, fight: r.Averaged, causeTarget: target });
    await showAll(container);
    expect(container.querySelector('[data-cause-panel]')).toBeNull();
    expect(target.querySelector<HTMLElement>('[data-cause-panel]')?.dataset.causePanel).toBe('largest');
    const first = bars(container)[0];
    await fireEvent.mouseEnter(first);
    expect(target.querySelector<HTMLElement>('[data-cause-panel]')?.dataset.causePanel).not.toBe('largest');
    unmount();
    expect(target.children.length).toBe(0);
    target.remove();
  });
});
