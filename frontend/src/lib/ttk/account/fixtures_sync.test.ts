import { describe, expect, it } from 'vitest';
import { readFile, writeFile } from 'node:fs/promises';
import * as prettier from 'prettier';
import { FIXTURE_NAMES, slim, type Json } from './fixtures';

// the stories cannot read the Go fixtures (they sit outside the dev server's allowed paths), so a slimmed copy lives
// here; TTK_FIXTURES_RECORD=1 rewrites it
const SOURCE = `${import.meta.dirname}/../../../../../ttk/result/testdata`;
const COPY = `${import.meta.dirname}/fixtures`;

describe('the slimmed copies of the result fixtures', () => {
  it.each(FIXTURE_NAMES)('%s matches the Go fixture', async (name) => {
    // a JSON round trip, as the copy has one: it turns -0 into 0
    const want = JSON.parse(JSON.stringify(slim(JSON.parse(await readFile(`${SOURCE}/${name}.json`, 'utf8')) as Json))) as Json;
    const file = `${COPY}/${name}.json`;
    if (process.env.TTK_FIXTURES_RECORD) {
      const options = await prettier.resolveConfig(file);
      await writeFile(file, await prettier.format(JSON.stringify(want), { ...options, filepath: file }));
    }
    const have = JSON.parse(await readFile(file, 'utf8')) as Json;
    expect(have, `stale copy: rerun with TTK_FIXTURES_RECORD=1`).toEqual(want);
  });
});
