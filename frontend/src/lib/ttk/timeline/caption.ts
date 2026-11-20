import type { result } from '$lib/types';
import { percentText, timeText } from './format';

// what the shown fight is, said behind the section's info dot
export const captionOf = (r: result.ResultPlain, fight: result.FightPlain) => {
  const which =
    fight.Pick === 'fast' ? 'a fast one' : fight.Pick === 'slow' ? 'a slow one' : fight.Pick === 'bin' ? 'one from the bar picked in the spread' : 'the median';
  const ending = fight.Killed ? `dead at ${timeText(fight.DeadSeconds)}` : `not killed in ${timeText(fight.EndSeconds)}`;
  return fight.Kind === 'averaged'
    ? `The averaged fight: every hit deals its expected damage and chance-driven states are drawn partly filled, so no single fight looks like it. It is the fight behind the headline; ${ending}.`
    : `One sampled fight of ${r.Sampled?.Runs ?? 'many'}, ${which} (${percentText(fight.PercentileFraction)} of fights are faster): ${ending}. Hits are marked as hit, crit or miss; the headline is the averaged fight.`;
};
