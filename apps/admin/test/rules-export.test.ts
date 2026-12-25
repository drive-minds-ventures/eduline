// The Go API enforces the same rules this app uses (teams, permissions, sensitive and hidden fields, required
// fields by stage). Go can't import TypeScript, so this test writes the rules' data and a set of expected answers
// into backend/internal/modules/crm, and fails when those files are out of date:
//
//   data/rules.json             teams, scopes, sensitive and hidden field patterns (Go embeds it)
//   data/portal.json            the export snapshot (shared/portal.generated.json)
//   testdata/rule-cases.json    persona + record → expected answer, computed here; Go's tests must agree
//
// After changing shared/teams.ts, dates.ts, perms.ts, sensitive.ts, fieldmeta.ts, portal.ts or portal.generated.json:
//   npm run export-rules        (then port any logic change to backend/internal/modules/crm and run go test)
import { describe, it, expect } from 'vitest';
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import { dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { TEAMS, SEASON_SCOPE, ROLES, type Role } from '../shared/teams';
import { scopesFor, canRead, canEdit, sensitiveGroupsFor, ktAccess, type Persona, type RecordRef } from '../shared/perms';
import { SENSITIVE_CODES, PATTERNS, FILES_TO_BITRIX, sensitiveGroup } from '../shared/sensitive';
import { RETIRED, ROBOT_LABELS, HIDDEN_ITEM_SETS, isHiddenField, OTHER_SCHOOL_NAME, OTHER_OPTION, isOtherOption } from '../shared/fieldmeta';
import { MILESTONES, SCHOOL_FIELDS, shortSchool } from '../shared/milestones';
import { KR, KR_SPA, ITEM, F, KR_STEPS, MOVABLE, SKIPPABLE, DEFAULT_PREFS, SCHOOL_FIELD, OTHER_NAME, DEAL_SLOTS, SCHOOL_LIMIT, ONLINE_DONE, MN_DROPPED, MN_DONE, cleanPrefs, stepsFor, schoolKey, needsDecision, schoolMatchKey } from '../shared/krflow';
import { ADMISSIONS } from '../shared/admissions';
import { requiredAt, nextStage, SIDE_STAGES, NO_NEXT_STAGES, CONTRACT_FIELDS } from '../shared/portal';
import { entryRule, FORMS_OWNED } from '../shared/process';
import { SNAPSHOT } from '../shared/snapshot';
import { SCHOOL_ONLY, MAIN_SCHOOL_FIELD, skipsFor, schoolText } from '../shared/schoolOnly';
import { DATE_FIELDS } from '../shared/dates';
import { STUDENT_STAGES, ANSWER_STAGES } from '../shared/turns';
import { OWN_FIELDS } from '../shared/ownFields';

const CRM = fileURLToPath(new URL('../../../backend/internal/modules/crm/', import.meta.url));
const UPDATE = import.meta.env.MODE === 'update';

const re = (r: RegExp) => ({ source: r.source, flags: r.flags });

function rules() {
  return {
    note: 'Generated from apps/admin/shared by test/rules-export.test.ts (npm run export-rules). Do not edit.',
    roles: ROLES,
    teams: TEAMS,
    seasonScope: SEASON_SCOPE,
    sensitive: {
      codes: SENSITIVE_CODES,
      patterns: PATTERNS.map(([r, group]) => ({ ...re(r), group })),
    },
    filesToBitrix: FILES_TO_BITRIX,
    hidden: {
      retired: re(RETIRED),
      robotLabels: ROBOT_LABELS.map(re),
      itemSets: HIDDEN_ITEM_SETS.map((set) => set.map(re)),
    },
    sideStages: [...SIDE_STAGES],
    noNextStages: [...NO_NEXT_STAGES],
    contractFields: CONTRACT_FIELDS,
    formsOwned: [...FORMS_OWNED],
    schools: { fields: SCHOOL_FIELDS, otherName: OTHER_SCHOOL_NAME, otherOption: re(OTHER_OPTION) },
    schoolOnly: { rules: SCHOOL_ONLY, mainSchoolField: MAIN_SCHOOL_FIELD },
    milestones: MILESTONES,
    kr: {
      schoolLimit: SCHOOL_LIMIT, deal: KR, spa: KR_SPA, item: ITEM, steps: KR_STEPS, movable: MOVABLE, skippable: SKIPPABLE, defaultOrder: DEFAULT_PREFS.order,
      schoolField: SCHOOL_FIELD, otherName: OTHER_NAME, recontactDate: F.RECONTACT_DATE, recontactReason: F.RECONTACT_REASON,
      feeDate: F.FEE_DATE, slots: DEAL_SLOTS, onlineDone: ONLINE_DONE, mnDropped: MN_DROPPED, mnDone: MN_DONE,
    },
    // The student's key dates (GET /v1/key-dates) read the same date fields as the dashboard's Хуваарь
    dates: DATE_FIELDS,
    turns: { student: STUDENT_STAGES, answer: ANSWER_STAGES },
    ownFields: OWN_FIELDS.map((f) => ({ code: f.code, type: f.type, label: f.name.mn, options: f.options?.map((o) => ({ id: o.id, name: o.name.mn })) ?? [], manager: !!f.manager, check: f.check ?? '', pay: !!f.pay })),
    admissions: ADMISSIONS.flatMap(s => s.fields.map((x) => ({ section: s.id, title: s.title.mn, options: x.options?.map(o => o.mn) ?? [], key: x.key, type: x.type, label: x.label.mn, ...(x.sensitive ? { sensitive: x.sensitive } : {}), ...(x.required ? { required: true } : {}), ...(x.perItem ? { perItem: true } : {}) }))),
  };
}

/** Everyone the rules treat differently: each team as staff and as manager, accountants, mixes, admins. */
function personas(): Persona[] {
  const out: Persona[] = [];
  const p = (teams: string[], role: Role, bitrixUserId: number | null = 5): Persona => ({ email: 'case@test.local', name: 'Case', teams, role, bitrixUserId });
  for (const t of TEAMS) for (const role of t.roles) out.push(p([t.id], role));
  out.push(p(['d2kr'], 'staff', null));                // consultant who never signed in with Bitrix24
  out.push(p(['cc', 'd2kr'], 'manager'));
  out.push(p(['d2mn', 'docs'], 'staff'));
  out.push(p(['acc_mn', 'acc_kr'], 'accountant'));
  out.push(p(['surgalt', 'kt'], 'manager'));
  out.push(p([], 'staff'));
  out.push(p([], 'admin'));
  out.push(p(['d4mn'], 'admin'));
  out.push({ ...p(['mgmt'], 'manager'), hideRefunds: 'kr' }, { ...p(['d2kr'], 'manager'), hideRefunds: 'mn' }, { ...p([], 'admin'), hideRefunds: 'kr' }); // the refund approvers
  out.push(p(['nope'], 'manager'));                    // unknown team ids are ignored
  return out;
}

/** Records in every pipeline, at the first stage and at every stage a team's queue names, owned by 5, 6 or nobody. */
function refs(): RecordRef[] {
  const queueStages = new Set(TEAMS.flatMap((t) => t.scopes.flatMap((s) => s.stages || [])));
  const out: RecordRef[] = [];
  const pipes = [...SNAPSHOT.pipelines, { entityTypeId: 1056, categoryId: 57, stages: [{ id: 'DT1056_57:NEW' }] }, { entityTypeId: 2, categoryId: 99, stages: [{ id: 'C99:NEW' }] }];
  for (const pipe of pipes) {
    const stages = [pipe.stages[0]?.id, ...pipe.stages.map((s) => s.id).filter((id) => queueStages.has(id)), undefined];
    // Pipelines a scope filters by a field: records with an option it wants, one it refuses, another, and none
    const where = TEAMS.flatMap((t) => t.scopes).filter((s) => s.entityTypeId === pipe.entityTypeId && s.where).map((s) => s.where!);
    const values: (Record<string, unknown> | undefined)[] = where.length
      ? [{}, ...where.flatMap((w) => [...(w.in || []), ...(w.notIn || []), '1'].map((v) => ({ [w.field]: v }))), { [where[0].field]: [] }]
      : [undefined];
    for (const stageId of stages) for (const assignedById of [5, 6, null]) for (const v of values) {
      out.push({ entityTypeId: pipe.entityTypeId, categoryId: pipe.categoryId, ...(stageId ? { stageId } : {}), assignedById, ...(v ? { values: v } : {}) });
    }
  }
  return out;
}

/** Labels written to trip up a port: odd spaces, letter case, Korean, and near misses. */
const EDGE_LABELS: [string, string, string][] = [
  ['UF_X1', 'Регистрийн дугаар', 'string'],
  ['UF_X2', 'РЕГИСТРИЙН ДУГААР', 'string'],
  ['UF_X3', 'Пaспортын дугаар', 'string'],          // Latin "a" in the middle: not a match
  ['UF_X4', 'Паспортын дугаар', 'string'],
  ['UF_X5', 'Гадаад пасспортын дугаар', 'boolean'], // checkboxes are never sensitive
  ['UF_X6', 'Банкны данс', 'string'],
  ['UF_X7', 'Дансны дугаар', 'string'],
  ['UF_X8', 'Данс эзэмшигч', 'string'],
  ['UF_X9', '여권번호', 'string'],
  ['UF_X10', 'Нэвтрэх нэр, НУУЦ ҮГ', 'string'],
  ['UF_X11', 'g1 визний хүсэлт', 'string'],
  ['UF_X12', 'Passport Number', 'string'],
  ['UF_X13', 'passport no.', 'string'],
  ['UF_X14', 'Нууц үг', 'string'],              // no-break space: JS \s matches it, Go's does not
  ['UF_X15', 'Ethnic Korean', 'string'],
];
const EDGE_HIDDEN: { label: string; items?: { id: string; value: string }[] }[] = [
  { label: 'Сургууль (ашиглалтаас гарах)' },
  { label: 'Сургууль (АШИГЛАЛТААС  ГАРАХ)' },
  { label: 'Сургууль (ашиглалтаас гарах)' },
  { label: 'Сургууль (ашиглалтаас гарах)' },
  { label: 'Сургууль 2 item үүссэн' },
  { label: '  Автомат : мэдэгдэл' },
  { label: 'Хураамж нэмэгдсэн' },
  { label: 'Хураамж нэмэгдсэн эсэх' },
  { label: 'Сургуулийн нэр (имэйлд)' },
  { label: 'Төрөл', items: [{ id: '1', value: 'Төлбөртэй' }, { id: '2', value: ' ҮНЭГҮЙ ' }, { id: '3', value: 'Урамшуулалтай' }] },
  { label: 'Төрөл', items: [{ id: '1', value: 'Төлбөртэй' }, { id: '2', value: 'Үнэгүй' }] },
  { label: 'Төрөл', items: [{ id: '1', value: 'Төлбөртэй' }, { id: '2', value: 'Үнэгүй' }, { id: '3', value: 'Бусад' }] },
  { label: 'Энгийн талбар' },
];

const SCHOOL_NAMES = ['Gachon University', 'Korea University', 'Seoul National University', 'Ханян их сургууль', 'Дунгук сургууль (Сөүл)',
  'University of Seoul', '서울대학교', 'Busan University', 'Kyung Hee  College', '  Inha Institute of Technology ', 'Sejong Cyber University (online)'];
const OTHER_LABELS = ['Бусад', 'БУСАД СУРГУУЛЬ', 'Бусад / Сургуулийн нэр бичих/', 'Сургууль (бусад)', 'Сургууль/бусад', 'Бусадын', 'Сайн бусад', 'Ихбусад', ' бусад ', ''];
const PREFS: unknown[] = [null, {}, { order: ['exam', 'online'] }, { order: ['interview', 'interview', 'zzz'], skip: ['exam', 'online', 'exam'] }, { skip: ['interview', 'exam'] }];
const SCHOOL_VALUES: Record<string, unknown>[] = [{}, { [SCHOOL_FIELD]: '12' }, { [SCHOOL_FIELD]: ['12'], [OTHER_NAME]: '  Gachon  ' }, { [SCHOOL_FIELD]: '', [OTHER_NAME]: 'x' }, { [SCHOOL_FIELD]: 0 }, { [SCHOOL_FIELD]: '7', [OTHER_NAME]: 'Ж'.repeat(100) }];
const DECISION_SETS: { categoryId: number; stageId: string }[][] = [
  [], [{ categoryId: 27, stageId: ITEM.REJECTED }], [{ categoryId: 27, stageId: ITEM.REJECTED }, { categoryId: 27, stageId: ITEM.NOT_CHOSEN }],
  [{ categoryId: 27, stageId: ITEM.REJECTED }, { categoryId: 27, stageId: ITEM.PASSED }], [{ categoryId: 27, stageId: ITEM.SWAPPED }],
  [{ categoryId: 27, stageId: ITEM.REJECTED }, { categoryId: 27, stageId: ITEM.CANCELLED }, { categoryId: 33, stageId: 'DT1050_33:NEW' }],
  [{ categoryId: 27, stageId: ITEM.CHOSEN }, { categoryId: 27, stageId: ITEM.REJECTED }],
];

function cases() {
  const ps = personas();
  const rs = refs();
  const perms: (string | number | null | boolean | Record<string, unknown>)[][] = [];
  ps.forEach((p, i) => rs.forEach((r) => perms.push([i, r.entityTypeId, r.categoryId, r.stageId ?? null, r.assignedById ?? null, canRead(p, r), canEdit(p, r), r.values ?? null])));

  const fields: [string, string, string][] = [];
  for (const defs of Object.values(SNAPSHOT.fields)) for (const [code, f] of Object.entries(defs)) fields.push([code, f.label, f.type]);
  fields.push(...EDGE_LABELS);

  const hidden = [
    ...Object.values(SNAPSHOT.fields).flatMap((defs) => Object.values(defs)).map((f) => ({ label: f.label, items: f.items })),
    ...EDGE_HIDDEN,
  ];

  const stages: { et: number; cat: number; stage: string; required: string[]; next: string | null }[] = [];
  for (const pipe of SNAPSHOT.pipelines) for (const s of pipe.stages) {
    stages.push({ et: pipe.entityTypeId, cat: pipe.categoryId, stage: s.id, required: requiredAt(SNAPSHOT, pipe.entityTypeId, pipe.categoryId, s.id).sort(), next: nextStage(pipe, s.id)?.id ?? null });
  }

  // Stages and fields only one university asks for (shared/schoolOnly.ts), and the next step once they're skipped
  const SKIP_NAMES = [[], [''], ['Soongsil University'], ['SOONGSIL UNIV.'], ['Soong-sil'], ['Seoul National University'], ['Seoul National University', 'Soongsil University'],
    ['숭실대학교'], ['  '], ['Бусад']];
  const schoolSkips: unknown[] = [];
  for (const [et, cat] of [[1046, 25], [1046, 31], [1050, 27], [2, 7]]) for (const names of SKIP_NAMES) {
    const k = skipsFor(et, cat, names);
    schoolSkips.push([et, cat, names, [...k.stages].sort(), [...k.fields].sort()]);
  }
  const skipNext: unknown[] = [];
  for (const pipe of SNAPSHOT.pipelines) {
    const skip = skipsFor(pipe.entityTypeId, pipe.categoryId, ['Seoul National University']).stages;
    if (!skip.size) continue;
    for (const st of pipe.stages) skipNext.push([pipe.entityTypeId, pipe.categoryId, st.id, nextStage(pipe, st.id, skip)?.id ?? null]);
  }

  // The trigger a stage move follows (shared/process.ts entryRule): every trigger's target, from each stage its
  // conditions name, from its pipeline's first stage, and from nowhere.
  const entry: unknown[] = [];
  const seen = new Set<string>();
  for (const t of SNAPSHOT.triggers || []) {
    const pipe = SNAPSHOT.pipelines.find((x) => x.entityTypeId === t.et && x.stages.some((s) => s.id === t.to));
    const froms = [undefined, pipe?.stages[0]?.id, ...t.when.filter((w) => w.field === 'STAGE_ID').map((w) => w.value)];
    for (const from of froms) {
      const key = `${t.et}|${t.to}|${from ?? ''}`;
      if (seen.has(key)) continue;
      seen.add(key);
      const r = entryRule(SNAPSHOT, t.et, t.to, from);
      entry.push([t.et, t.to, from ?? null, r && { trigger: r.trigger.id, need: r.need, guards: r.guards, byForms: r.byForms }]);
    }
  }

  // The KT section's roles (perms.ts ktAccess; Go: kt.Rules): every persona above, plus KT team mixes.
  const ktPersonas: Persona[] = [...ps, ...([[['kt'], 'accountant'], [['kt'], 'admin'], [['kt', 'acc_mn'], 'staff'], [['kt', 'd2kr'], 'staff'], [['acc_kr'], 'manager']] as [string[], Role][])
    .map(([teams, role]) => ({ email: 'case@test.local', name: 'Case', teams, role, bitrixUserId: 5 }))];
  const kt = ktPersonas.map((p) => [p.teams, p.role, ktAccess(p)]);

  return {
    note: 'Generated by apps/admin/test/rules-export.test.ts from the TypeScript rules. Go must give the same answers.',
    personas: ps.map((p) => ({ teams: p.teams, role: p.role, bitrixUserId: p.bitrixUserId, ...(p.hideRefunds ? { hideRefunds: p.hideRefunds } : {}), scopes: scopesFor(p), sensitiveGroups: sensitiveGroupsFor(p) })),
    perms: { columns: ['persona', 'entityTypeId', 'categoryId', 'stageId', 'assignedById', 'canRead', 'canEdit', 'values'], rows: perms },
    sensitive: fields.map(([code, label, type]) => [code, label, type, sensitiveGroup(code, label, type)]),
    hidden: hidden.map((h) => [h.label, h.items ?? null, isHiddenField(h)]),
    stages,
    shortSchool: SCHOOL_NAMES.map((n) => [n, shortSchool(n)]),
    otherOption: OTHER_LABELS.map((l) => [l, isOtherOption(l)]),
    steps: PREFS.map((p) => [p, cleanPrefs(p as never), stepsFor(cleanPrefs(p as never)).map((x) => x.key)]),
    schoolKey: SCHOOL_VALUES.map((v) => [v, schoolKey(v)]),
    needsDecision: DECISION_SETS.map((set) => [set, needsDecision(set)]),
    entry,
    schoolSkips,
    skipNext,
    schoolText: [...SCHOOL_NAMES, ...OTHER_LABELS, 'SOONGSIL  UNIV.', 'Soong-sil', '숭실대학교'].map((n) => [n, schoolText(n)]),
    schoolMatchKey: [...SCHOOL_NAMES, ...OTHER_LABELS].flatMap((n) => [null, '', '  Gachon  Univ ', 'Ж'].map((o) => [n, o, schoolMatchKey(n, o)])),
    kt,
  };
}

// One row per line, so a diff shows which case changed.
function linesJSON(v: Record<string, unknown>): string {
  const out = ['{'];
  const keys = Object.keys(v);
  keys.forEach((k, i) => {
    const val = v[k];
    const comma = i < keys.length - 1 ? ',' : '';
    const rows = Array.isArray(val) ? val : (val as { rows?: unknown[] })?.rows;
    if (Array.isArray(val)) {
      out.push(`  ${JSON.stringify(k)}: [`, ...val.map((x, j) => `    ${JSON.stringify(x)}${j < val.length - 1 ? ',' : ''}`), `  ]${comma}`);
    } else if (rows) {
      const { rows: _r, ...rest } = val as { rows: unknown[] };
      out.push(`  ${JSON.stringify(k)}: {`, ...Object.entries(rest).map(([kk, vv]) => `    ${JSON.stringify(kk)}: ${JSON.stringify(vv)},`), '    "rows": [',
        ...rows.map((x, j) => `      ${JSON.stringify(x)}${j < rows.length - 1 ? ',' : ''}`), '    ]', `  }${comma}`);
    } else out.push(`  ${JSON.stringify(k)}: ${JSON.stringify(val)}${comma}`);
  });
  out.push('}', '');
  return out.join('\n');
}

const files: Record<string, () => string> = {
  'data/rules.json': () => `${JSON.stringify(rules(), null, 2)}\n`,
  'data/portal.json': () => readFileSync(new URL('../shared/portal.generated.json', import.meta.url), 'utf8'),
  'testdata/rule-cases.json': () => linesJSON(cases()),
};

describe('rules shared with the Go API (backend/internal/modules/crm)', () => {
  for (const [name, build] of Object.entries(files)) {
    it(`${name} is up to date`, () => {
      const path = CRM + name;
      const want = build();
      if (UPDATE) {
        mkdirSync(dirname(path), { recursive: true });
        writeFileSync(path, want);
        return;
      }
      let have = '';
      try { have = readFileSync(path, 'utf8').replace(/\r\n/g, '\n'); } catch { /* missing */ } // a Windows checkout has CRLF
      expect(have === want, `${name} is stale: run npm run export-rules in apps/admin, then port any logic change to Go`).toBe(true);
    });
  }
});
