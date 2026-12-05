#!/usr/bin/env node
// Reads an unzipped Bitrix24 configuration export (CRM_STATUS, CRM_FIELDS, CRM_DETAIL_CONFIGURATION ...)
// and writes shared/portal.generated.json: pipelines, stages, fields, "required from stage" rules and card sections.
//
//   node scripts/import-config.mjs path/to/unzipped-export
//
// The dashboard reads stages and field labels live from Bitrix24 too; this snapshot supplies what REST can't
// (which fields are required at which stage, and the card layout), and is the data used in demo mode.
import { readFileSync, readdirSync, existsSync, writeFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const dir = process.argv[2];
if (!dir || !existsSync(join(dir, 'CRM_STATUS'))) {
  console.error('Usage: node scripts/import-config.mjs <unzipped export folder> (it must contain CRM_STATUS)');
  process.exit(1);
}
const read = (p) => JSON.parse(readFileSync(join(dir, p), 'utf8'));
const label = (v) => (typeof v === 'object' && v ? v.mn || v.en || Object.values(v)[0] : v) || '';

// ---- pipelines and stages
const pipelines = [];
for (const f of readdirSync(join(dir, 'CRM_STATUS'))) {
  let m = f.match(/^DEAL_STAGE_(\d+)\.json$/);
  let entityTypeId, categoryId;
  if (m) { entityTypeId = 2; categoryId = Number(m[1]); }
  else if ((m = f.match(/^DYNAMIC_(\d+)_STAGE_(\d+)\.json$/))) { entityTypeId = Number(m[1]); categoryId = Number(m[2]); }
  else continue;
  const d = read(join('CRM_STATUS', f));
  const name = d.ENTITY?.NAME || '';
  const stages = (d.ITEMS || []).map((s) => ({
    id: s.STATUS_ID, name: s.NAME, sort: Number(s.SORT), color: s.COLOR || null,
    semantics: s.SEMANTICS === 'S' ? 'success' : s.SEMANTICS === 'F' ? 'failure' : 'process',
  })).sort((a, b) => a.sort - b.sort);
  pipelines.push({ entityTypeId, categoryId, name, stages });
}
pipelines.sort((a, b) => a.entityTypeId - b.entityTypeId || a.categoryId - b.categoryId);

// ---- smart process titles
const types = {};
try {
  for (const t of read('CRM_DYNAMIC_TYPES/types.json').list || []) types[t.ENTITY_TYPE_ID] = { title: t.TITLE, ufPrefix: t.TABLE_NAME };
} catch { /* optional */ }

// ---- fields + required rules
const fields = {};   // entityTypeId -> code -> {label,type,multiple,mandatory,items?,iblockId?}
const required = {}; // "entityTypeId:categoryId" -> code -> [[startStageId, finishStageId], ...]
const ENTITY_IDS = { DEAL: 2, CONTACT: 3, COMPANY: 4 };
for (const f of readdirSync(join(dir, 'CRM_FIELDS'))) {
  const d = read(join('CRM_FIELDS', f));
  const name = d.ENTITY_TYPE_NAME || '';
  const entityTypeId = ENTITY_IDS[name] ?? (name.startsWith('DYNAMIC_') ? Number(name.slice(8)) : null);
  if (!entityTypeId) continue;
  const items = Array.isArray(d.ITEMS) ? Object.fromEntries(d.ITEMS.map((x) => [x.FIELD_NAME, x])) : d.ITEMS || {};
  const out = (fields[entityTypeId] ||= {});
  for (const [code, v] of Object.entries(items)) {
    const fld = {
      label: label(v.EDIT_FORM_LABEL) || label(v.LIST_COLUMN_LABEL) || code,
      type: v.USER_TYPE_ID, multiple: v.MULTIPLE === 'Y', mandatory: v.MANDATORY === 'Y',
    };
    const list = v.LIST || v.ENUM;
    if (list && typeof list === 'object') {
      fld.items = Object.values(list).sort((a, b) => Number(a.SORT) - Number(b.SORT)).map((x) => ({ id: String(x.ID), value: x.VALUE }));
    }
    if (v.SETTINGS?.IBLOCK_ID) fld.iblockId = Number(v.SETTINGS.IBLOCK_ID);
    out[code] = fld;
  }
  for (const a of d.ATTRIBUTE || []) {
    const cat = Number(a.OPTION?.CATEGORY_ID ?? 0);
    const key = `${entityTypeId}:${cat}`;
    for (const [code, confs] of Object.entries(a.CONFIG || {})) {
      for (const c of confs) {
        if (c.typeId !== 3) continue; // 3 = required
        for (const g of c.groups || []) for (const it of g.items || []) {
          ((required[key] ||= {})[code] ||= []).push([it.startPhaseId, it.finishPhaseId]);
        }
      }
    }
  }
}

// ---- card layouts
const cards = {};
const cfgDir = join(dir, 'CRM_DETAIL_CONFIGURATION');
if (existsSync(cfgDir)) for (const f of readdirSync(cfgDir)) {
  let m, key;
  if ((m = f.match(/^DEALC_(\d+)\.json$/))) key = `2:${m[1]}`;
  else if (f === 'DEALC.json') key = '2:0';
  else if (f === 'CONTACTC.json') key = '3:0';
  else if ((m = f.match(/^DYNAMIC_(\d+)C_(\d+)\.json$/))) key = `${m[1]}:${m[2]}`;
  else continue;
  const d = read(join('CRM_DETAIL_CONFIGURATION', f));
  cards[key] = (d.DATA || []).filter((s) => s.type === 'section').map((s) => ({
    title: s.title, fields: (s.elements || []).map((e) => e.name),
  }));
}

const target = join(dirname(fileURLToPath(import.meta.url)), '..', 'shared', 'portal.generated.json');
// Automation triggers come from portal-schema.json (scripts/import-schema.mjs); keep the ones already in the snapshot.
let triggers = [];
try { triggers = JSON.parse(readFileSync(target, 'utf8')).triggers || []; } catch { /* first import */ }
const out = { generatedFrom: dir.split(/[\\/]/).filter(Boolean).pop(), generatedAt: new Date().toISOString().slice(0, 10), types, pipelines, fields, required, cards, triggers };
writeFileSync(target, JSON.stringify(out));
console.log(`Wrote ${target}: ${pipelines.length} pipelines, ${Object.values(fields).reduce((n, f) => n + Object.keys(f).length, 0)} fields, ${Object.keys(required).length} required-rule sets, ${Object.keys(cards).length} cards.`);
