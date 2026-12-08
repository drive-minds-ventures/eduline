// The Go API enforces the same rules this app uses (teams, permissions, sensitive and hidden fields, required
// fields by stage). Go can't import TypeScript, so this test writes the rules' data and a set of expected answers
// into backend/internal/modules/crm, and fails when those files are out of date:
//
//   data/rules.json             teams, scopes, sensitive and hidden field patterns (Go embeds it)
//   data/portal.json            the export snapshot (shared/portal.generated.json)
//   testdata/rule-cases.json    persona + record → expected answer, computed here; Go's tests must agree
//
// After changing shared/teams.ts, perms.ts, sensitive.ts, fieldmeta.ts, portal.ts or portal.generated.json:
//   npm run export-rules        (then port any logic change to backend/internal/modules/crm and run go test)
import { describe, it, expect } from 'vitest';
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import { dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { TEAMS, SEASON_SCOPE, ROLES, type Role } from '../shared/teams';
import { scopesFor, canRead, canEdit, sensitiveGroupsFor, type Persona, type RecordRef } from '../shared/perms';
import { SENSITIVE_CODES, PATTERNS, sensitiveGroup } from '../shared/sensitive';
import { RETIRED, ROBOT_LABELS, HIDDEN_ITEM_SETS, isHiddenField } from '../shared/fieldmeta';
import { requiredAt, nextStage, SIDE_STAGES } from '../shared/portal';
import { SNAPSHOT } from '../shared/snapshot';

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
    hidden: {
      retired: re(RETIRED),
      robotLabels: ROBOT_LABELS.map(re),
      itemSets: HIDDEN_ITEM_SETS.map((set) => set.map(re)),
    },
    sideStages: [...SIDE_STAGES],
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
    for (const stageId of stages) for (const assignedById of [5, 6, null]) {
      out.push({ entityTypeId: pipe.entityTypeId, categoryId: pipe.categoryId, ...(stageId ? { stageId } : {}), assignedById });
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

function cases() {
  const ps = personas();
  const rs = refs();
  const perms: (string | number | null | boolean)[][] = [];
  ps.forEach((p, i) => rs.forEach((r) => perms.push([i, r.entityTypeId, r.categoryId, r.stageId ?? null, r.assignedById ?? null, canRead(p, r), canEdit(p, r)])));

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

  return {
    note: 'Generated by apps/admin/test/rules-export.test.ts from the TypeScript rules. Go must give the same answers.',
    personas: ps.map((p) => ({ teams: p.teams, role: p.role, bitrixUserId: p.bitrixUserId, scopes: scopesFor(p), sensitiveGroups: sensitiveGroupsFor(p) })),
    perms: { columns: ['persona', 'entityTypeId', 'categoryId', 'stageId', 'assignedById', 'canRead', 'canEdit'], rows: perms },
    sensitive: fields.map(([code, label, type]) => [code, label, type, sensitiveGroup(code, label, type)]),
    hidden: hidden.map((h) => [h.label, h.items ?? null, isHiddenField(h)]),
    stages,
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
      try { have = readFileSync(path, 'utf8'); } catch { /* missing */ }
      expect(have === want, `${name} is stale: run npm run export-rules in apps/admin, then port any logic change to Go`).toBe(true);
    });
  }
});
