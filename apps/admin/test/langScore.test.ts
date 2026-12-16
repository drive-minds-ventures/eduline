import { describe, expect, it } from 'vitest';
import { canonScore, isScoreField, parseScores, pickerScores, formatScores, SCORES } from '../shared/langScore';
import { SNAPSHOT } from '../shared/snapshot';

describe('language scores in one format', () => {
  it('reads the ways people write a score', () => {
    for (const [inp, out] of [
      ['topik 3', 'TOPIK 3'], ['ТОПИК-3', 'TOPIK 3'], ['Топик 3 түвшин', 'TOPIK 3'], ['3 түвшин TOPIK', 'TOPIK 3'], ['TOPIK3', 'TOPIK 3'],
      ['TOPIK II 4', 'TOPIK 4'], ['토픽 5급', 'TOPIK 5'], ['Ielts 5,5', 'IELTS 5.5'], ['IELTS 6', 'IELTS 6.0'], ['айлтс 6.5', 'IELTS 6.5'],
      ['TOEFL 80', 'TOEFL 80'], ['topik 3, ielts 5.5', 'TOPIK 3, IELTS 5.5'], ['TOPIK 4 ба IELTS 6', 'TOPIK 4, IELTS 6.0'],
      ['оноогүй', 'Оноогүй'], ['Байхгүй', 'Оноогүй'], ['-', 'Оноогүй'], ['', ''], [null, ''],
    ] as [string | null, string][]) expect(canonScore(inp), String(inp)).toBe(out);
  });

  it('leaves text it cannot read exactly as written', () => {
    for (const s of ['TOPIK 2 (145)', 'TOPIK 7', 'IELTS 5.3', 'сайн', '3', 'Англи 5.5', 'TOPIK 3, сайн']) {
      expect(parseScores(s), s).toBeNull();
      expect(canonScore(s)).toBe(s);
    }
  });

  it('starts the picker from the scores, or the whole text as one typed entry', () => {
    expect(pickerScores('topik 3')).toEqual([{ test: 'TOPIK', score: '3' }]);
    expect(pickerScores('TOPIK 2 (145)')).toEqual([{ test: '', score: 'TOPIK 2 (145)' }]);
    expect(pickerScores('оноогүй')).toEqual([]);
    expect(formatScores([{ test: 'IELTS', score: '5.5' }, { test: '', score: ' Duolingo 110 ' }, { test: '', score: '' }])).toBe('IELTS 5.5, Duolingo 110');
    expect(SCORES.IELTS).toContain('6.0');
    expect(SCORES.IELTS![0]).toBe('1.0');
  });

  it('knows the four score fields, and they are free text in Bitrix24', () => {
    for (const [et, code] of [['2', 'UF_CRM_1785636278'], ['1042', 'UF_CRM_9_1787546738'], ['1046', 'UF_CRM_11_1785658958'], ['1050', 'UF_CRM_13_1786430284']]) {
      expect(isScoreField(code)).toBe(true);
      expect(SNAPSHOT.fields[et][code].type).toBe('string');
    }
    expect(isScoreField('PARENT.UF_CRM_1785636278')).toBe(true);
    expect(isScoreField('UF_CRM_1795355741')).toBe(false);
  });
});

describe('the sheet groups and filters scores in the one format', async () => {
  const { text } = await import('../web/sheet');
  const row = (v: string) => ({ key: '1046:1', entityTypeId: 1046, id: 1, title: '', stageId: 'DT1046_25:NEW', categoryId: 25, assignedById: null, updatedTime: '', contactId: 1, canEdit: true, values: { UF_CRM_11_1785658958: v, UF_CRM_11_OTHER: v } });
  const col = { key: 'UF_CRM_11_1785658958', label: 'Хэлний оноо', type: 'string' };
  const ctx = { options: {}, meId: null };
  it('reads old text as the picker writes it', () => {
    expect(text(row('топик-3'), col, ctx)).toBe('TOPIK 3');
    expect(text(row('TOPIK 2 (145)'), col, ctx)).toBe('TOPIK 2 (145)');
    expect(text(row('топик-3'), { ...col, key: 'UF_CRM_11_OTHER' }, ctx)).toBe('топик-3');
  });
});
