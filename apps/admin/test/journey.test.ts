import { describe, expect, it } from 'vitest';
import { LATER, TR_STATUSES, bySchool, laterPipeline, linesAt, parcelAt, seesArrivals, seesPapers, termOf, termRows, type PaperBatch, type PaperItem, type Term } from '../web/journey';
import { waitingOn } from '../web/nextStep';
import { SHEET_TABS } from '../shared/sheetTabs';
import { TR_STATUS } from '../shared/ownFields';
import { pipelineOf } from '../shared/portal';
import { SNAPSHOT } from '../shared/snapshot';
import type { Persona } from '../shared/perms';

const at = (entityTypeId: number, categoryId: number, stageId: string) => ({ entityTypeId, categoryId, stageId });
const person = (teams: string[], role: Persona['role'] = 'staff'): Persona => ({ email: 'a@test.local', name: 'A', teams, role, bitrixUserId: 5 });

describe('what a step needs', () => {
  it('shows only its own lines, the others are kept for the fold', () => {
    const papers = linesAt(at(1046, 25, 'DT1046_25:UC_DGBEVJ'));
    expect(papers.now).toEqual(['translate', 'essay', 'notary', 'extra']);
    expect(papers.rest).toEqual(['app_fee', 'parcel', 'scholar', 'embassy', 'visa_seoul']);
    expect(linesAt(at(1046, 31, 'DT1046_31:NEW')).now[0]).toBe('visa_seoul');
  });
  it('has no parcel to Seoul for D4, and nothing to follow once in Korea', () => {
    const d4 = linesAt(at(1042, 19, 'DT1042_19:PREPARATION'));
    expect([...d4.now, ...d4.rest]).not.toContain('parcel');
    expect(linesAt(at(1042, 43, 'DT1042_43:NEW'))).toEqual({ now: [], rest: [] });
    expect(linesAt(at(1050, 27, 'DT1050_27:NEW'))).toEqual({ now: [], rest: [] });
  });
});

describe('the contact-later list', () => {
  it('has stages the portal has, for each consultant team', () => {
    for (const [cat, x] of Object.entries(LATER)) {
      const ids = pipelineOf(SNAPSHOT, 2, Number(cat))!.stages.map((s) => s.id);
      expect(ids).toEqual(expect.arrayContaining([x.later, x.failed]));
      expect(laterPipeline(x.team)).toBe(Number(cat));
    }
    expect(laterPipeline('docs')).toBeNull();
  });
});

describe('whose turn it is', () => {
  it('is the consultant’s when D2 Mongolia and D4 papers are checked, the documents team’s in Seoul’s Mongolia step', () => {
    expect(waitingOn(at(1046, 25, 'DT1046_25:UC_DGBEVJ'))).toBeNull();
    expect(waitingOn(at(1046, 25, 'DT1046_25:UC_67QD00'))).toBeNull();
    expect(waitingOn(at(1042, 21, 'DT1042_21:NEW'))).toBeNull();
    expect(waitingOn(at(1050, 33, 'DT1050_33:NEW'))).toBe('docs');
  });
});

describe('translation', () => {
  it('uses the sheet’s five statuses, in every team’s sheet', () => {
    expect(TR_STATUSES.map((s) => s.id)).toEqual(['met', 'waiting', 'doing', 'ready', 'sent']);
    for (const team of ['d2kr', 'd2mn', 'd4mn']) expect(SHEET_TABS[team].filter((t) => t.columns.includes(TR_STATUS)), team).toHaveLength(1);
  });
});

describe('terms in Korea', () => {
  const t = (term: number): Term => ({ term, attendance: 90, passed: true, grade: '', note: '', level: '', contactedAt: null });
  it('reads the term from the stage and always offers it', () => {
    expect(termOf('DT1042_43:NEW')).toBe(1);
    expect(termOf('DT1042_43:UC_ZRMNIE')).toBe(8);
    expect(termOf('DT1042_43:UC_95DQXS')).toBe(0);
    expect(termRows([t(1), t(3)], 2).map((x) => x.term)).toEqual([1, 2, 3]);
    expect(termRows([t(1)], 1)).toHaveLength(1);
    expect(termRows([], 0)).toEqual([]);
  });
});

describe('parcels', () => {
  const item = (school: string, forwardedOn: string | null) => ({ school, forwardedOn }) as PaperItem;
  const batch = (receivedOn: string | null, items: PaperItem[]) => ({ receivedOn, items }) as PaperBatch;
  it('are on the way, in Seoul until every school’s papers left, then done', () => {
    expect(parcelAt(batch(null, [item('A', null)]))).toBe('way');
    expect(parcelAt(batch('2026-12-20', [item('A', '2026-12-21'), item('B', null)]))).toBe('seoul');
    expect(parcelAt(batch('2026-12-20', [item('A', '2026-12-21')]))).toBe('done');
    expect(bySchool([item('A', null), item('B', null), item('A', null)]).map((g) => [g.school, g.items.length])).toEqual([['A', 2], ['B', 1]]);
  });
  it('and arrivals are for the teams that work on them', () => {
    expect(seesPapers(person(['docs']))).toBe(true);
    expect(seesPapers(person(['acc_mn']))).toBe(false);
    expect(seesArrivals(person(['fr']))).toBe(true);
    expect(seesArrivals(person(['docs']))).toBe(false);
    expect(seesArrivals(person([], 'admin'))).toBe(true);
  });
});
