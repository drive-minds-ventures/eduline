// What the dashboard keeps beside a student after the contract (backend/internal/modules/crm/journey.go): its data, and
// which of it matters at the step the student is at.
import { useQuery, useQueryClient } from '@tanstack/react-query';
import type { StudentJourney as Journey, StudentService as Service, PickupRun, TranslationRow as Translation, PaperItem, PaperBatch, KoreaTerm as Term, JourneyAlert as Alert } from '@eduline/api';
import { api, ApiError } from './api';
import { goPath } from './backend';
import { editsAll, type Persona } from '../shared/perms';
import { SP } from '../shared/teams';
import { KR } from '../shared/krflow';
import { todayIn } from '../shared/dates';
import { TR_STATUS, ownField } from '../shared/ownFields';

export type { Alert, Journey, PaperBatch, PaperItem, PickupRun, Service, Term, Translation };
export interface Papers { open: PaperItem[]; batches: PaperBatch[]; canSend: boolean; canReceive: boolean }
export interface Arrivals { groups: { run: PickupRun | null; students: Service[] }[]; noFlight: Service[]; canDecide: boolean; enough: number; hours: number }

/** What a consultant follows, one line each on the card. */
export type Line = 'translate' | 'essay' | 'notary' | 'extra' | 'app_fee' | 'parcel' | 'scholar' | 'embassy' | 'visa_seoul';

const PAPERS: Line[] = ['translate', 'essay', 'notary', 'extra'];
/** The lines each step of the way is about, in the order they are done. */
const STEPS: Record<string, Line[]> = {
  'DT1046_25:NEW': PAPERS, 'DT1046_25:UC_DGBEVJ': PAPERS, 'DT1046_25:PREPARATION': ['app_fee', 'translate'],
  'DT1046_25:UC_67QD00': ['app_fee', 'translate', 'parcel'], 'DT1046_25:UC_D3WEKG': ['parcel'], 'DT1046_25:CLIENT': ['parcel'],
  'DT1046_25:UC_EP0QW9': ['parcel', 'scholar'], 'DT1046_25:UC_1NFBPZ': ['scholar'], 'DT1046_25:UC_N5RWDO': ['scholar'],
  'DT1046_31:NEW': ['visa_seoul', 'embassy', 'notary', 'extra'], 'DT1046_31:UC_N7DNTQ': ['embassy', 'visa_seoul'],
  'DT1042_19:NEW': PAPERS, 'DT1042_19:UC_RSS1BZ': PAPERS, 'DT1042_19:PREPARATION': ['app_fee', 'translate'],
  'DT1042_19:UC_T9JOE9': ['scholar'], 'DT1042_19:UC_4C7R12': ['scholar'], 'DT1042_19:UC_SA20MK': ['scholar'],
  'DT1042_21:NEW': ['embassy', 'notary', 'extra'], 'DT1042_21:UC_DKSYXZ': ['embassy'],
};
/** D4 papers go to the school from foreign relations, not in the parcel to Seoul; its visa is applied for in Mongolia. */
const ALL: Record<number, Line[]> = {
  [SP.D2_MN]: ['translate', 'essay', 'notary', 'extra', 'app_fee', 'parcel', 'scholar', 'embassy', 'visa_seoul'],
  [SP.D4]: ['translate', 'essay', 'notary', 'extra', 'app_fee', 'scholar', 'embassy'],
};
/** Pipelines where these lines are worked on: applying and the visa. Later ones only have services. */
const FOLLOWED: Record<number, number[]> = { [SP.D2_MN]: [25, 31], [SP.D4]: [19, 21] };

/** The lines for now, and the rest to fold away. */
export function linesAt(r: { entityTypeId: number; categoryId: number; stageId: string }): { now: Line[]; rest: Line[] } {
  if (!FOLLOWED[r.entityTypeId]?.includes(r.categoryId)) return { now: [], rest: [] };
  const now = STEPS[r.stageId] || [];
  return { now, rest: ALL[r.entityTypeId].filter((x) => !now.includes(x)) };
}

/** A consultant pipeline's "contact again" stage and its "can't" stage (backend: flow_later.go). */
export const LATER: Record<number, { later: string; failed: string; team: string }> = {
  9: { later: KR.LATER, failed: KR.FAILED, team: 'd2kr' }, 7: { later: 'C7:UC_V03C74', failed: 'C7:UC_1AJE9D', team: 'd2mn' }, 5: { later: 'C5:LOSE', failed: 'C5:UC_41CK1S', team: 'd4mn' },
};
export const laterPipeline = (teamId: string) => Number(Object.keys(LATER).find((c) => LATER[Number(c)].team === teamId)) || null;

/** The five translation statuses, the same everywhere (shared/ownFields.ts). */
export const TR_STATUSES = ownField(TR_STATUS)!.options!;

/** The term a D4 student is in, from the card's stage: 1 to 8, or 0. */
const TERM_STAGES = ['NEW', 'UC_B2PLD6', 'UC_NO8FO5', 'UC_75D61X', 'UC_F7CJBG', 'UC_HV72R8', 'UC_5XGBMF', 'UC_ZRMNIE'];
export const termOf = (stageId: string) => TERM_STAGES.indexOf(stageId.replace('DT1042_43:', '')) + 1;

/** The terms to show: those with something known, and the one the student is in. */
export function termRows(terms: Term[], now: number): Term[] {
  if (!now || terms.some((t) => t.term === now)) return terms;
  return [...terms, { term: now, attendance: null, passed: null, grade: '', note: '', level: '', contactedAt: null } satisfies Term].sort((a, b) => a.term - b.term);
}

/** Papers of one parcel by university, for sending on from Seoul. */
export function bySchool(items: PaperItem[]): { school: string; items: PaperItem[] }[] {
  const by = new Map<string, PaperItem[]>();
  for (const x of items) by.set(x.school, [...(by.get(x.school) || []), x]);
  return [...by.entries()].map(([school, list]) => ({ school, items: list }));
}

/** Where a parcel is: on its way, at the Seoul office with papers still to send on, or finished. */
export const parcelAt = (b: PaperBatch): 'way' | 'seoul' | 'done' => (!b.receivedOn ? 'way' : b.items.every((x) => x.forwardedOn) ? 'done' : 'seoul');

export const useJourney = (et: number, id: number, enabled = true) =>
  useQuery({ queryKey: ['journey', et, id], enabled, queryFn: () => api.get<Journey>(`/api/journey/${et}/${id}`) });
export const useAlerts = (teamId: string, mine: boolean, who: string) =>
  useQuery({ queryKey: ['journey-alerts', teamId, mine, who], enabled: teamId === 'd2mn' || teamId === 'd4mn', refetchInterval: 600_000,
    queryFn: () => api.get<Alert[]>(`/api/journey-alerts?team=${teamId}${mine ? '&mine=1' : ''}`) });
export const usePapers = () => useQuery({ queryKey: ['paper-batches'], queryFn: () => api.get<Papers>('/api/paper-batches'), refetchInterval: 120_000 });
export const useArrivals = () => useQuery({ queryKey: ['arrivals'], queryFn: () => api.get<Arrivals>('/api/arrivals'), refetchInterval: 120_000 });
export const useTranslations = () =>
  useQuery({ queryKey: ['translations'], queryFn: () => api.get<{ rows: Translation[]; notGiven: Translation[] }>('/api/translations'), refetchInterval: 120_000 });
export const useServicesWaiting = (enabled = true) =>
  useQuery({ queryKey: ['services'], enabled, queryFn: () => api.get<{ confirm: Service[]; pay: Service[] }>('/api/services'), refetchInterval: 120_000 });

/** Everything these pages show about a student, after any change to it. */
export function useJourneyRefresh() {
  const qc = useQueryClient();
  return () => {
    for (const k of ['journey', 'journey-alerts', 'paper-batches', 'arrivals', 'translations', 'services', 'record', 'records', 'mywork']) void qc.invalidateQueries({ queryKey: [k] });
  };
}

// The same people the API answers (backend: paper_batches.go, pickups.go).
const inTeams = (p: Persona, ids: string[]) => editsAll(p) || p.teams.some((t) => ids.includes(t));
export const seesPapers = (p: Persona) => inTeams(p, ['docs', 'd2mn', 'd2kr']);
export const seesArrivals = (p: Persona) => inTeams(p, ['d2mn', 'd4mn', 'd2kr', 'fr']);

export const receiptHref = (s: Service) => goPath(`/api/services/${s.id}/receipt`);
export const errText = (e: unknown) => (e instanceof ApiError ? e.message : (e as Error).message);
export const isoToday = (zone = 'Asia/Ulaanbaatar') => todayIn(zone);
