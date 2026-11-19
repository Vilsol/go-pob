import { readFileSync, readdirSync, statSync } from 'node:fs';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { compile } from 'tailwindcss';
import { expect, it } from 'vitest';

const here = dirname(fileURLToPath(import.meta.url));
const ttk = resolve(here, '..');
const styles = resolve(here, '../../design/styles');
const tailwindDir = resolve(here, '../../../../node_modules/tailwindcss');

const loadStylesheet = (id: string, base: string) => {
  const path = id.startsWith('tailwindcss/') ? join(tailwindDir, id.slice('tailwindcss/'.length)) : resolve(base, id);
  return Promise.resolve({ content: readFileSync(path, 'utf8'), base: dirname(path) });
};

const walk = (dir: string): string[] =>
  readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    return statSync(p).isDirectory() ? walk(p) : name.endsWith('.svelte') ? [p] : [];
  });

// Tailwind generates a utility only when a file the stylesheet's @source globs reach uses it
it('the stylesheet scans every component of the page', async () => {
  const compiler = await compile(readFileSync(join(styles, 'spec.css'), 'utf8'), { base: styles, loadStylesheet });
  const covers = (file: string) =>
    compiler.globs.some(({ base, pattern }) => {
      const [dir, ext] = pattern.split('/**/*');
      const rel = relative(resolve(base, dir), file);
      return !rel.startsWith('..') && (ext === undefined || file.endsWith(ext));
    });
  const files = walk(ttk);
  expect(files.length).toBeGreaterThan(20);
  expect(files.filter((f) => !covers(f)).map((f) => relative(ttk, f))).toEqual([]);
});
