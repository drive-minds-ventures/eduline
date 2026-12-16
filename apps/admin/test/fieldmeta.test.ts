import { describe, it, expect } from 'vitest';
import { choiceSlot, defaultIntake, isRetired, topicOf, widgetFor, isHiddenField, subgroupOf, pickable, PICK_RULES, isIntakeSeason } from '../shared/fieldmeta';
import { SNAPSHOT } from '../shared/snapshot';

describe('field meaning', () => {
  it('reads university choice slots from field names', () => {
    expect(choiceSlot('Сонгосон сургууль')).toEqual({ n: 1, part: 'school' });
    expect(choiceSlot('3 дахь сургууль сонгох')).toEqual({ n: 3, part: 'school' });
    expect(choiceSlot('1 дэхь мэргэжил')).toEqual({ n: 1, part: 'major' });
    expect(choiceSlot('5 дахь сургуулийн элсэх хэл')).toEqual({ n: 5, part: 'lang' });
    expect(choiceSlot('Сонирхож буй мэргэжил')).toBeNull();
  });
  it('spots retired fields', () => {
    expect(isRetired('Хэлний онооны төрөл (ашиглалтаас гарах)')).toBe(true);
    expect(isRetired('Хэлний оноо')).toBe(false);
  });
  it('puts fields under sensible topics', () => {
    expect(topicOf('IELTS оноо').id).toBe('language');
    expect(topicOf('6+6 хөтөлбөрийн хичээллэх цаг').id).not.toBe('payment');
    expect(topicOf('Бүртгэлийн хураамжийн төрөл KR').id).toBe('payment');
    expect(topicOf('Гадаад пасспорт /Өөрийн/', 'boolean').id).toBe('documents');
    expect(topicOf('Элсэлтийн улирал').id).toBe('intake');
  });
  it('picks buttons, sliders and dropdowns', () => {
    const f = SNAPSHOT.fields['2'];
    expect(widgetFor(f.UF_CRM_1795355454, f.UF_CRM_1795355454.items)).toBe('buttons');  // TOPIK 1–6
    expect(widgetFor(f.UF_CRM_1795355675, f.UF_CRM_1795355675.items)).toBe('slider');   // IELTS 4.0–9.0
    expect(widgetFor(f.UF_CRM_1790518341559, f.UF_CRM_1790518341559.items)).toBe('buttons'); // Онлайн / Оффис
    expect(widgetFor(f.UF_CRM_1779951164, f.UF_CRM_1779951164.items)).toBe('select');   // 18 agencies
  });
  it('suggests the coming intake', () => {
    expect(defaultIntake(new Date(2026, 10, 23))).toEqual({ year: '2027', season: 'Хавар' });
    expect(defaultIntake(new Date(2027, 1, 10))).toEqual({ year: '2027', season: 'Хавар' });
    expect(defaultIntake(new Date(2027, 3, 1))).toEqual({ year: '2027', season: 'Намар' });
  });
});

describe('fields to hide, sliders and sub-groups', () => {
  const f = (code: string, et = '2') => SNAPSHOT.fields[et][code];
  it('hides the old KR fee-type list (Төлбөртэй / Үнэгүй / Урамшуулал) but not the other fee types', () => {
    expect(isHiddenField(f('UF_CRM_1795152318460'))).toBe(true);
    expect(isHiddenField(f('UF_CRM_1787840057199'))).toBe(false);
    expect(isHiddenField({ label: 'Хэлний оноотой эсэх (ашиглалтаас гарах)' })).toBe(true);
  });
  it('the discount percentage is a slider', () => {
    expect(widgetFor(f('UF_CRM_1795152770637'), undefined)).toBe('percent');
  });
  it('2nd-choice school, major and admission language form one sub-group', () => {
    const subs = ['2 дахь сургууль сонгох', '2 дахь мэргэжил', '2 дэх сургуулийн элсэх хэл'].map((l) => subgroupOf(l, 'choice')?.id);
    expect(new Set(subs)).toEqual(new Set(['slot-2']));
    expect(subgroupOf('TOPIK түвшин', 'language')?.id).toBe(subgroupOf('IELTS оноо', 'language')?.id);
    expect(subgroupOf('2-р улирлын ирц', 'semester')?.id).toBe('sem-2');
  });
});

describe('options staff no longer pick', () => {
  const season = [{ id: '1', value: 'Хавар' }, { id: '2', value: 'Зун' }, { id: '3', value: 'Намар' }, { id: '4', value: 'Өвөл' }];
  const city = [{ id: '793', value: 'Улаанбаатар' }, { id: '795', value: 'Эрдэнэт' }];
  const ids = (o?: { id: string }[]) => o?.map((x) => x.id);

  it('the rules point at the fields the D2 team meant', () => {
    for (const r of PICK_RULES) for (const code of r.codes) expect(SNAPSHOT.fields[String(r.et)]?.[code], `${r.et} ${code}`).toBeDefined();
    expect(SNAPSHOT.fields['2'].UF_CRM_1782214312.label).toMatch(/Бүртгүүлж буй хот/);
    for (const [et, code] of [['2', 'UF_CRM_1785654620'], ['1046', 'UF_CRM_11_1785659504'], ['1050', 'UF_CRM_13_1786430257']]) {
      expect(isIntakeSeason(SNAPSHOT.fields[et][code].label)).toBe(true);
    }
  });
  it('drops Эрдэнэт from the registration city, but keeps it where it is already picked', () => {
    expect(ids(pickable(city, { et: 2, code: 'UF_CRM_1782214312', category: 7 }))).toEqual(['793']);
    expect(ids(pickable(city, { et: 2, code: 'UF_CRM_1782214312' }))).toEqual(['793']);
    expect(ids(pickable(city, { et: 2, code: 'UF_CRM_1782214312', category: 7 }, '795'))).toEqual(['793', '795']);
    expect(ids(pickable(city, { et: 2, code: 'UF_CRM_1782214312', category: 7 }, 795))).toEqual(['793', '795']);
  });
  it('offers only spring and autumn for D2, all four for D4 and unknown pipelines', () => {
    expect(ids(pickable(season, { et: 2, code: 'UF_CRM_1785654620', category: 7 }))).toEqual(['1', '3']);
    expect(ids(pickable(season, { et: 2, code: 'UF_CRM_1785654620', category: 9 }))).toEqual(['1', '3']);
    expect(ids(pickable(season, { et: 1046, code: 'UF_CRM_11_1785659504', category: 25 }))).toEqual(['1', '3']);
    expect(ids(pickable(season, { et: 1050, code: 'UF_CRM_13_1786430257' }))).toEqual(['1', '3']);
    expect(ids(pickable(season, { et: 2, code: 'UF_CRM_1785654620', category: 5 }))).toEqual(['1', '2', '3', '4']);
    expect(ids(pickable(season, { et: 2, code: 'UF_CRM_1785654620' }))).toEqual(['1', '2', '3', '4']);
    expect(ids(pickable(season, { et: 1042, code: 'UF_CRM_9_1787546688' }))).toEqual(['1', '2', '3', '4']);
    expect(ids(pickable(season, { et: 1046, code: 'UF_CRM_11_1785659504' }, ['2']))).toEqual(['1', '2', '3']);
  });
  it('leaves other fields alone and offers everything if a rule would leave nothing', () => {
    expect(ids(pickable(season, { et: 2, code: 'UF_CRM_OTHER', category: 7 }))).toEqual(['1', '2', '3', '4']);
    expect(ids(pickable(season, undefined))).toEqual(['1', '2', '3', '4']);
    const renamed = [{ id: '1', value: 'Spring' }, { id: '2', value: 'Fall' }];
    expect(ids(pickable(renamed, { et: 1046, code: 'UF_CRM_11_1785659504' }))).toEqual(['1', '2']);
    expect(pickable(undefined, { et: 1046, code: 'UF_CRM_11_1785659504' })).toBeUndefined();
  });
});
