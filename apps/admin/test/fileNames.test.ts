import { readdirSync } from 'node:fs';
import { join } from 'node:path';
import { expect, it } from 'vitest';

// On Windows and Mac './Marks' also opens marks.ts, so two files whose names differ only in capitals break the page there.
it('no two files of a folder differ only in capitals', () => {
  const seen = new Map<string, string>();
  const clash: string[] = [];
  for (const root of ['web', 'shared']) for (const f of readdirSync(root, { recursive: true, withFileTypes: true })) {
    if (!f.isFile() || !/\.tsx?$/.test(f.name)) continue;
    const path = join(f.parentPath, f.name).replace(/\.tsx?$/, '');
    const was = seen.get(path.toLowerCase());
    if (was) clash.push(`${was} and ${path}`); else seen.set(path.toLowerCase(), path);
  }
  expect(clash).toEqual([]);
});
