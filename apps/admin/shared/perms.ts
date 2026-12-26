// Who may see and change what. This mirrors the Bitrix24 CRM roles (CRM_ROLE in the configuration export):
//
//   Bitrix24 role                                         | Dashboard role | Sees in the team's pipelines
//   ------------------------------------------------------+----------------+-----------------------------------------
//   Сөүл салбар, Үндсэн анги, Сургалтын төв, Хэлний бэлтгэл | staff          | only records assigned to them (SELF)
//   Deputy supervisor (DEPARTMENT)                         | manager        | every student; lists open on their team
//   Supervisor, Administrator (ALL)                        | admin          | everything
//
// Queue teams (accounting, documents, KT phones) work on other people's students by design, so their stage
// queues are not limited to their own records.
import { TEAMS, SEASON_SCOPE, SP, REFUND_TYPE, REFUND_SEOUL_FEE, type Role, type Scope, type SensitiveGroup, type Team } from './teams';

export interface Persona {
  email: string;
  name: string;
  teams: string[];
  role: Role;
  bitrixUserId: number | null;
  /** A refund approver doesn't see the other side's refunds: 'kr' Seoul's service fees, 'mn' every other one (the API
   *  works it out from Settings → Rules → Refunds). */
  hideRefunds?: string;
  /** The sensitive groups the person sees, as the API works them out from the settings; without it, the teams' defaults. */
  sensitive?: SensitiveGroup[];
  /** A director who sees every team's overview and lists besides the approvals (set per person in Settings → Staff). */
  overview?: boolean;
  /** Set when an admin is viewing the dashboard as someone else. */
  viewAs?: { label: string };
}

export interface RecordRef {
  entityTypeId: number; categoryId: number; stageId?: string; assignedById?: number | null;
  /** The record's values of the fields a scope's `where` reads (WHERE_FIELDS); the API's crm module fills them. */
  values?: Record<string, unknown>;
}

/** Every field a team scope filters on, per entity type: lists and record reads must select them. */
export const WHERE_FIELDS: Record<number, string[]> = {};
for (const s of [...TEAMS.flatMap((t) => t.scopes), ...SEASON_SCOPE]) {
  if (!s.where) continue;
  const list = (WHERE_FIELDS[s.entityTypeId] ||= []);
  if (!list.includes(s.where.field)) list.push(s.where.field);
}

/** Option ids a list field holds, as strings ('' and null left out). */
const optionIds = (v: unknown): string[] =>
  (Array.isArray(v) ? v : [v]).filter((x) => x !== null && x !== undefined && x !== '' && x !== false).map(String);

/** Whether a record passes a scope's field condition. */
export function whereOk(s: Scope, r: RecordRef): boolean {
  if (!s.where) return true;
  const got = optionIds(r.values?.[s.where.field]);
  if (s.where.in && !got.some((x) => s.where!.in!.includes(x))) return false;
  if (s.where.notIn && got.some((x) => s.where!.notIn!.includes(x))) return false;
  return true;
}

/**
 * A manager of a consultant team, or a director: no field or stage of a student is closed to them, whichever team's
 * the student is (Cyberio, 24 Dec 2026: a mistake in the dashboard or the app must never stop the work). Lists still
 * open on their own team; the other teams' tables stay apart. Customer Center only takes in leads, so its managers
 * keep to those.
 */
export const editsAll = (p: Persona) => p.role === 'admin'
  || (p.role === 'manager' && TEAMS.some((t) => p.teams.includes(t.id) && (t.workspace === 'consultant' || t.id === 'mgmt')));

export const ALL_GROUPS: SensitiveGroup[] = ['identity', 'financial', 'credentials', 'immigration', 'property'];

const key = (s: { entityTypeId: number; categoryId: number }) => `${s.entityTypeId}:${s.categoryId}`;

/** A team's pipelines as this person may use them: consultants get only their own records. The Customer Center's people
 *  share one inbox: whoever is free picks someone up. */
export function teamScopes(p: Persona, t: Team): Scope[] {
  const own = p.role !== 'admin' && p.role !== 'manager' && t.kind === 'consultant' && t.workspace !== 'intake';
  const out: Scope[] = t.scopes.map((s) => ({ ...s, ...(own ? { own: true } : {}) }));
  if (p.role === 'manager' && t.kind === 'consultant') out.push(...peekScopes(p));
  return out;
}

/** The other consultant teams' pipelines, for their managers: listed as tables of their own ('read'), edited like
 *  their own students' (editsAll). */
export function peekScopes(p: Persona): Scope[] {
  const mine = new Set(TEAMS.filter((t) => p.teams.includes(t.id)).flatMap((t) => t.scopes.map(key)));
  const seen = new Set<string>();
  const out: Scope[] = [];
  for (const t of TEAMS) {
    if (t.kind !== 'consultant' || p.teams.includes(t.id)) continue;
    for (const s of t.scopes) {
      const k = key(s);
      if (mine.has(k) || seen.has(k)) continue;
      seen.add(k);
      out.push({ entityTypeId: s.entityTypeId, categoryId: s.categoryId, access: 'read' });
    }
  }
  return out;
}

export function scopesFor(p: Persona): Scope[] {
  if (p.role === 'admin') return [{ entityTypeId: -1, categoryId: -1, access: 'edit' }];
  const out: Scope[] = [];
  const peeks = new Set<string>();
  for (const id of p.teams) {
    const t = TEAMS.find((x) => x.id === id);
    if (!t) continue;
    for (const s of teamScopes(p, t)) {
      if (s.access === 'read' && !s.stages) { if (peeks.has(key(s))) continue; peeks.add(key(s)); }
      out.push(s);
    }
  }
  if (ktOutsider(p)) return out; // the universities' season records are Eduline's
  for (const s of SEASON_SCOPE) out.push({ ...s, access: p.role === 'manager' ? 'edit' : 'read' });
  return out;
}

const matches = (s: Scope, r: RecordRef) =>
  (s.entityTypeId === -1 || s.entityTypeId === r.entityTypeId) && (s.categoryId === -1 || s.categoryId === r.categoryId) && whereOk(s, r);

const ownOk = (s: Scope, p: Persona, r: RecordRef) =>
  !s.own || (p.bitrixUserId !== null && r.assignedById !== undefined && r.assignedById !== null && Number(r.assignedById) === p.bitrixUserId);

/** The other approver's refund (Cyberio, 25 Dec 2026: "Hide the other's refunds"). Their own student's stays. */
export function refundHidden(p: Persona, r: RecordRef): boolean {
  if (!p.hideRefunds || r.entityTypeId !== SP.REFUND) return false;
  if (p.bitrixUserId !== null && r.assignedById !== undefined && r.assignedById !== null && Number(r.assignedById) === p.bitrixUserId) return false;
  return optionIds(r.values?.[REFUND_TYPE]).includes(REFUND_SEOUL_FEE) === (p.hideRefunds === 'kr');
}

/** Queue teams may read the whole pipeline (to see where a student went next), but list and edit only their stages;
 *  their managers edit at every stage of those pipelines. */
export function canRead(p: Persona, r: RecordRef): boolean {
  if (p.role !== 'admin' && refundHidden(p, r)) return false;
  if (editsAll(p)) return true;
  return scopesFor(p).some((s) => matches(s, r) && ownOk(s, p, r));
}

export function canEdit(p: Persona, r: RecordRef): boolean {
  if (p.role !== 'admin' && refundHidden(p, r)) return false;
  if (editsAll(p)) return true;
  return scopesFor(p).some((s) => matches(s, r) && ownOk(s, p, r) && s.access === 'edit' && (!s.stages || p.role === 'manager' || (!!r.stageId && s.stages.includes(r.stageId))));
}

export function sensitiveGroupsFor(p: Persona): SensitiveGroup[] {
  if (editsAll(p)) return ALL_GROUPS;
  if (p.sensitive) return p.sensitive;
  const out = new Set<SensitiveGroup>();
  for (const id of p.teams) for (const g of TEAMS.find((x) => x.id === id)?.sensitive || []) out.add(g);
  return [...out];
}

/** Who may take a list or a report out as a file; the server refuses the rest and writes each download down. Accountants
 *  only their finance reports. Mirrors CanExport in crm/exports.go. */
export const canExport = (p: Persona, finance = false) => isManager(p) || (finance && p.role === 'accountant');
export const isManager = (p: Persona) => p.role === 'manager' || p.role === 'admin';
/**
 * Who may confirm that a student paid their fee (a consultant pipeline's deal to its success stage, which finance
 * counts for bonus and income): accounting and managers only. The consultant earns a bonus on the deal, so they
 * send the receipt but don't confirm it (decided Dec 2026, replacing the process map's CP-006 to-be step).
 */
export const canConfirmFee = (p: Persona) => isManager(p) || p.role === 'accountant';
/** canConfirmFee, and never on a student assigned to the person themselves. Mirrors CanConfirmFeeOn in crm/perms.go. */
export const canConfirmFeeOn = (p: Persona, r: { assignedById?: number | null }) =>
  canConfirmFee(p) && (p.bitrixUserId === null || r.assignedById === undefined || r.assignedById === null || Number(r.assignedById) !== p.bitrixUserId);
/**
 * Who may change a Seoul deal's contract amount by hand, always with a reason. Bitrix24 works the amount out and
 * consultants earn a bonus on it (decided Dec 2026: lock the amount only). Mirrors CanChangeFee in crm/perms.go.
 */
export const canChangeFee = (p: Persona) => isManager(p) || p.role === 'accountant';
/** The Seoul (D2 → KR) deal pipeline, whose contract amount is locked. Mirrors isSeoulDeal in crm/writes.go. */
export const isSeoulDeal = (r: { entityTypeId: number; categoryId?: number | null }) => r.entityTypeId === 2 && Number(r.categoryId) === 9;
export const isAdmin = (p: Persona) => p.role === 'admin';
/** A consultant who only sees their own students. */
export const ownOnly = (p: Persona, t?: Team) => !!t && t.kind === 'consultant' && t.workspace !== 'intake' && !isManager(p);

/**
 * Mobile-app admin (data that lives in the app backend, not Bitrix24). Managers and admins run the app's content
 * and see every app user; the catalogue (schools, groups and packages) is admin-only; the training centre is for
 * admins and all Сургалт team members. Consultants don't get the
 * app menu: they see a student's app account and chat inside that student's card, which is already limited to
 * their own students by the Bitrix24 rules above.
 */
export function appAccess(p: Persona): import('./appapi').AppAccess {
  const mgr = isManager(p) && !ktOutsider(p);
  const adm = isAdmin(p);
  const training = adm || p.teams.includes('surgalt');
  return { menu: mgr, users: mgr, posts: mgr, announce: mgr, chatInbox: mgr, schools: adm, groups: adm, training };
}

/** KT's own person (team KT and no other, not an admin): not Eduline's staff, so none of the app's users but those who
 *  asked for KT. */
export const ktOutsider = (p: Persona) => p.role !== 'admin' && p.teams.length > 0 && p.teams.every((t) => t === 'kt');

/** What a person may see and do in the KT section (the KT workspace and the app's KT data). */
export interface KtAccess {
  /** The KT workspace at all. */
  workspace: boolean;
  /** The queue, deal drawer, numbers, plans and offers sent. */
  deals: boolean;
  /** Move deals, edit plans, upload and publish sheets, edit bills, send offers. */
  work: boolean;
  /** Every student's bills and paid marks. */
  bills: boolean;
  /** Commission across deals (the report). */
  commissionRead: boolean;
  /** Enter commission on a deal; the KT agent enters it but doesn't read it back. */
  commissionEnter: boolean;
  /** Change the KT settings. */
  settings: boolean;
  /** Ask for (and approve) a change of the account students pay KT into. */
  payToChange: boolean;
}

/**
 * The KT section's roles (the "Eduline KT section: design" doc): admins do everything; the KT agent (team kt, as
 * staff or manager) works the queue, plans, sheets, bills and offers and enters commission; accounting (accountants,
 * and the acc_mn / acc_kr teams) reads bills and commission. Only an admin changes settings or the pay-to account.
 * Mirrors Rules in backend/internal/modules/kt/kt.go, which also makes an app viewer read-only.
 */
export function ktAccess(p: Persona): KtAccess {
  const admin = p.role === 'admin';
  const agent = p.teams.includes('kt') && (p.role === 'staff' || p.role === 'manager');
  const accounting = p.role === 'accountant' || p.teams.includes('acc_mn') || p.teams.includes('acc_kr');
  return {
    workspace: admin || agent || accounting,
    deals: admin || agent,
    work: admin || agent,
    bills: admin || agent || accounting,
    commissionRead: admin || accounting,
    commissionEnter: admin || agent,
    settings: admin,
    payToChange: admin,
  };
}
