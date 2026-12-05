import { describe, it, expect } from 'vitest';
import { choiceSlot, defaultIntake, isRetired, topicOf, widgetFor, isHiddenField, subgroupOf } from '../shared/fieldmeta';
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
