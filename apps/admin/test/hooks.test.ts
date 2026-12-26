import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

// A hook under an early return ("still loading") runs on the second render but not on the first, and React then takes
// the whole page down. Typecheck doesn't see it, so this looks at every component's own lines (two spaces in).
const files = readdirSync(join(__dirname, '../web'), { recursive: true }).map(String).filter((f) => f.endsWith('.tsx'));

function hooksAfterReturn(source: string): string[] {
  const found: string[] = [];
  let returned = false, block = false;
  for (const [i, line] of source.split('\n').entries()) {
    if (/^\S/.test(line)) { returned = block = false; continue; } // another function starts or this one ends
    if (/^ {2}if \(.*\) return\b/.test(line)) returned = true;
    else if (/^ {2}if \(.*\{$/.test(line)) block = true;
    else if (block && /^ {4}return\b/.test(line)) returned = true;
    else if (/^ {2}\}/.test(line)) block = false;
    else if (returned && /^ {2}(const .*= |void |)use[A-Z]\w*[(<]/.test(line)) found.push(`${i + 1}: ${line.trim().slice(0, 80)}`);
  }
  return found;
}

describe('hooks run on every render', () => {
  it.each(files)('%s', (f) => {
    expect(hooksAfterReturn(readFileSync(join(__dirname, '../web', f), 'utf8'))).toEqual([]);
  });
});
