// Pipelines, stages, fields and "required from stage" rules, shared by the web app, the demo portal and the Go API (npm run export-rules).
import { isHiddenField } from './fieldmeta';
export interface Stage { id: string; name: string; sort: number; color: string | null; semantics: 'process' | 'success' | 'failure' }
export interface Pipeline { entityTypeId: number; categoryId: number; name: string; stages: Stage[] }
export interface FieldDef {
  label: string; type: string; multiple: boolean; mandatory: boolean;
  items?: { id: string; value: string }[]; iblockId?: number; readonly?: boolean;
}
/** A Bitrix24 automation trigger: "move the record to stage `to` when …". From the export (scripts/import-schema.mjs).
 *  Enumeration values are option IDs; STAGE_ID values are stage IDs. */
export interface Trigger {
  id: number; name: string; et: number; code: string; to: string; watch: string[];
  when: { field: string; op: string; value?: string }[];
}
export interface Portal {
  generatedFrom?: string; generatedAt?: string;
  types: Record<string, { title: string }>;
  pipelines: Pipeline[];
  fields: Record<string, Record<string, FieldDef>>;
  required: Record<string, Record<string, [string, string][]>>;
  cards: Record<string, { title: string; fields: string[] }[]>;
  triggers?: Trigger[];
}

export const ENTITY = { DEAL: 2, CONTACT: 3, COMPANY: 4 } as const;

/** System fields as crm.item.* returns them (camelCase), with labels. */
export const SYSTEM_FIELDS: Record<string, FieldDef & { item: string }> = {
  TITLE: { item: 'title', label: 'Нэр', type: 'string', multiple: false, mandatory: false },
  ASSIGNED_BY_ID: { item: 'assignedById', label: 'Хариуцагч', type: 'employee', multiple: false, mandatory: false },
  COMMENTS: { item: 'comments', label: 'Тайлбар', type: 'text', multiple: false, mandatory: false },
  OPPORTUNITY: { item: 'opportunity', label: 'Дүн', type: 'money', multiple: false, mandatory: false },
  SOURCE_DESCRIPTION: { item: 'sourceDescription', label: 'Эх сурвалжийн тайлбар', type: 'text', multiple: false, mandatory: false },
  BEGINDATE: { item: 'begindate', label: 'Эхэлсэн', type: 'date', multiple: false, mandatory: false },
  CLOSEDATE: { item: 'closedate', label: 'Дуусах', type: 'date', multiple: false, mandatory: false },
};

/** Value of a field on an item from crm.item.get (useOriginalUfNames=Y). */
export function fieldValue(item: Record<string, unknown>, code: string): unknown {
  const sys = SYSTEM_FIELDS[code];
  return sys ? item[sys.item] : item[code];
}

const ID_TYPES = new Set(['iblock_element', 'enumeration', 'employee', 'crm', 'crm_status']);

export function isEmpty(v: unknown, type = ''): boolean {
  if (v === null || v === undefined || v === '' || v === false) return true;
  if (Array.isArray(v)) return v.length === 0 || v.every((x) => isEmpty(x, type));
  if (type === 'boolean' && (v === 'N' || v === 0 || v === '0')) return true;
  // Bitrix24 sends 0 for an empty list, staff or CRM link field (a school nobody picked)
  if (ID_TYPES.has(type) && (v === 0 || v === '0')) return true;
  return false;
}

export function pipelineOf(p: Portal, entityTypeId: number, categoryId: number) {
  return p.pipelines.find((x) => x.entityTypeId === entityTypeId && x.categoryId === categoryId);
}

/** The pipeline a stage ID belongs to. */
export function pipelineOfStage(p: Portal, stageId: string) {
  return p.pipelines.find((x) => x.stages.some((s) => s.id === stageId));
}

/** Deal fields the contract needs besides Bitrix24's own required ones, asked at the contract stage (Eduline, 23 Dec
 *  2026). The student's and parents' details are checked by the API (crm/contract_info.go). */
export const CONTRACT_FIELDS: Record<string, string[]> = {
  // Class, level, schedule, branch, teacher, start date
  'C3:UC_OQQN2T': ['UF_CRM_1791775656', 'UF_CRM_1782110589', 'UF_CRM_1781515601', 'UF_CRM_1791776987', 'UF_CRM_1791776373', 'UF_CRM_1782108767', 'UF_CRM_1782108610'],
  // Visa history (3), language centre, contract type; school and intake are Bitrix24's
  'C5:PREPARATION': ['UF_CRM_1779887855', 'UF_CRM_1779949846', 'UF_CRM_1792212830688', 'UF_CRM_1779950008', 'UF_CRM_1790518341559'],
  'C7:PREPAYMENT_INVOICE': ['UF_CRM_1779887855', 'UF_CRM_1779949846', 'UF_CRM_1792212830688', 'UF_CRM_1779950008', 'UF_CRM_1790518341559'],
  'C9:EXECUTING': ['UF_CRM_1790518341559'],
};

/** Bitrix24 asks for these on the way into the stage, but they only come during it: the dormitory's invoice and receipt
 *  at 1.9 (its trigger waits for the newer receipt field). The same rule is askedTooEarly in crm/portal.go. */
const ASKED_TOO_EARLY: Record<string, string[]> = {
  'DT1042_19:UC_C8L9ZE': ['UF_CRM_9_1787827791660', 'UF_CRM_9_1787827811776'],
};

/** Codes required while an item sits in stageId (Bitrix24 "required from stage X to Y"), plus always-required fields. */
export function requiredAt(p: Portal, entityTypeId: number, categoryId: number, stageId: string): string[] {
  const pipe = pipelineOf(p, entityTypeId, categoryId);
  const rules = p.required[`${entityTypeId}:${categoryId}`] || {};
  const out = new Set<string>();
  if (pipe) {
    const sortOf = (id: string) => pipe.stages.find((s) => s.id === id)?.sort;
    const semOf = (id: string) => pipe.stages.find((s) => s.id === id)?.semantics;
    const here = sortOf(stageId);
    const hereSem = semOf(stageId);
    if (here !== undefined) {
      for (const [code, ranges] of Object.entries(rules)) {
        for (const [from, to] of ranges) {
          const a = sortOf(from), b = sortOf(to);
          if (a === undefined || b === undefined) continue;
          // A failure stage is only covered by ranges that name failure stages; the progress range covers process + success.
          const rangeIsFailure = semOf(from) === 'failure';
          if ((hereSem === 'failure') !== rangeIsFailure) continue;
          if (here >= Math.min(a, b) && here <= Math.max(a, b) && !ASKED_TOO_EARLY[stageId]?.includes(code)) out.add(code);
        }
      }
    }
  }
  const defs = p.fields[String(entityTypeId)] || {};
  if (entityTypeId === 2) for (const code of CONTRACT_FIELDS[stageId] ?? []) if (defs[code]) out.add(code);
  for (const [code, f] of Object.entries(defs)) if (f.mandatory) out.add(code);
  // Retired and replaced fields are never asked for, even if Bitrix24 still marks them required
  return [...out].filter((code) => !isHiddenField(defs[code]));
}

/** Empty fields that must be filled before moving item to stageId. */
export function missingFor(p: Portal, entityTypeId: number, item: Record<string, unknown>, stageId: string): string[] {
  const categoryId = Number(item.categoryId ?? 0);
  const defs = p.fields[String(entityTypeId)] || {};
  return requiredAt(p, entityTypeId, categoryId, stageId)
    .filter((code) => isEmpty(fieldValue(item, code), (defs[code] || SYSTEM_FIELDS[code])?.type));
}

/** Side entrances, not a step after the stage before them: "1.2 Эдүлайн сурагч" is where students already in
 *  Eduline classes start; "Анхаарах шаардлагатай" is for a D4 student in Korea with a problem, not what follows the 8th
 *  term. Next-step guidance skips them. */
export const SIDE_STAGES = new Set(['C5:UC_QRD8L1', 'C7:UC_CRYD6T', 'C9:UC_GUHVWY', 'DT1042_43:UC_95DQXS']);

/** 4. СОЛОНГОСТ БАЙГАА ОЮУТНУУД (D4): "Анхаарах шаардлагатай", a student someone has to contact. */
export const NEEDS_ATTENTION = 'DT1042_43:UC_95DQXS';
/** Stages with no next step of their own, though the pipeline lists one after them: after "Анхаарах шаардлагатай" comes
 *  "ҮЛ ХӨДЛӨХ ХӨРӨНГӨ СУЛЛАСАН" (the collateral is released), and after 8-р улирал comes "Анхаарах шаардлагатай".
 *  A person decides there: the card offers every stage, and nothing suggests one. */
export const NO_NEXT_STAGES = new Set(['DT1042_43:UC_ZRMNIE', NEEDS_ATTENTION]);

/** The next process stage after the current one, by sort order. `skip` holds stages that don't apply to this item
 *  (shared/schoolOnly.ts); the item's own stage always counts. */
export function nextStage(pipe: Pipeline, stageId: string, skip?: Set<string>): Stage | undefined {
  if (NO_NEXT_STAGES.has(stageId)) return undefined;
  const order = pipe.stages.filter((s) => s.semantics !== 'failure' && ((!SIDE_STAGES.has(s.id) && !skip?.has(s.id)) || s.id === stageId));
  const i = order.findIndex((s) => s.id === stageId);
  return i >= 0 ? order[i + 1] : undefined;
}

export function stageOf(p: Portal, stageId: string): Stage | undefined {
  return pipelineOfStage(p, stageId)?.stages.find((s) => s.id === stageId);
}

export function entityTitle(p: Portal, entityTypeId: number): string {
  if (entityTypeId === 2) return 'Deals';
  if (entityTypeId === 31) return 'Нэхэмжлэх';
  return p.types[String(entityTypeId)]?.title || `#${entityTypeId}`;
}

/** Link to the same record in Bitrix24. */
export function bitrixUrl(portalUrl: string, entityTypeId: number, id: number | string): string {
  const base = portalUrl.replace(/\/$/, '');
  if (entityTypeId === 2) return `${base}/crm/deal/details/${id}/`;
  if (entityTypeId === 3) return `${base}/crm/contact/details/${id}/`;
  return `${base}/crm/type/${entityTypeId}/details/${id}/`;
}
