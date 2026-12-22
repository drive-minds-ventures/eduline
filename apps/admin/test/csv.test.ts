import { describe, expect, it } from 'vitest';
import { parseCSV } from '../web/csv';

describe('parseCSV', () => {
  it('parses quoted fields, escaped quotes, embedded commas, newlines, CRLF and BOM', () => {
    const input = '\uFEFFname,note,score\r\n"Bat, E.","said ""hi""\nline2",95\r\n"Сарнай",ok,100';
    const out = parseCSV(input);
    expect(out.truncated).toBe(false);
    expect(out.rows).toEqual([
      ['name', 'note', 'score'],
      ['Bat, E.', 'said "hi"\nline2', '95'],
      ['Сарнай', 'ok', '100'],
    ]);
  });

  it('truncates cleanly at maxRows', () => {
    const input = ['h1,h2', '1,a', '2,b', '3,c', '4,d'].join('\n');
    const out = parseCSV(input, 3);
    expect(out.truncated).toBe(true);
    expect(out.rows).toEqual([
      ['h1', 'h2'],
      ['1', 'a'],
      ['2', 'b'],
    ]);
  });

  it('handles empty input and trailing blank lines without false truncation', () => {
    expect(parseCSV('')).toEqual({ rows: [], truncated: false });
    expect(parseCSV('\n\r\n')).toEqual({ rows: [], truncated: false });
    expect(parseCSV('h1,h2\n1,a\n2,b\n\n', 3)).toEqual({
      rows: [['h1', 'h2'], ['1', 'a'], ['2', 'b']],
      truncated: false,
    });
  });

  it('handles unclosed trailing quote without throwing', () => {
    expect(parseCSV('a,b\n1,"hello')).toEqual({
      rows: [['a', 'b'], ['1', 'hello']],
      truncated: false,
    });
  });
});
