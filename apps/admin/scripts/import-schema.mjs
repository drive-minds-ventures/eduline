#!/usr/bin/env node
// Refreshes shared/portal.generated.json from portal-schema.json, the machine-readable data dictionary made from a
// Bitrix24 configuration export (it comes with bitrix24-dev-dictionary.md, stages.csv, fields.csv ...).
//
//   node scripts/import-schema.mjs path/to/portal-schema.json
//
// It takes pipelines, stages, fields, list options, card layouts and the automation triggers from the schema.
// The schema has no "required from stage X" rules (they live only in the raw export's CRM_FIELDS ATTRIBUTE), so
// those are kept from the current snapshot, minus rules for fields or stages that no longer exist. When a raw
// export is at hand, `npm run import-config` reads the rules again (and keeps these triggers).
//
// Never commit the schema or the export itself: the export holds secrets in plain text.
import { readFileSync, writeFileSync } from 'node:fs';
import { join, dirname, basename } from 'node:path';
import { fileURLToPath } from 'node:url';

const src = process.argv[2];
if (!src) {
  console.error('Usage: node scripts/import-schema.mjs <portal-schema.json>');
  process.exit(1);
}
const schema = JSON.parse(readFileSync(src, 'utf8'));
const target = join(dirname(fileURLToPath(import.meta.url)), '..', 'shared', 'portal.generated.json');
const prev = JSON.parse(readFileSync(target, 'utf8'));

// ---- smart process titles
const types = {};
for (const sp of schema.smartProcesses || []) types[sp.entityTypeId] = { title: sp.title, ufPrefix: `b_crm_dynamic_items_${sp.entityTypeId}` };

// ---- pipelines and stages. Smart-process pipelines are named "<process> (<pipeline>)", as the raw import names them.
// The deal pipeline 0 (Bitrix24's English demo pipeline) is left out, as before.
const stage = (s) => ({ id: s.statusId, name: s.name, sort: Number(s.sort), color: s.color || null, semantics: s.semantics });
const pipelines = [];
for (const d of schema.dealPipelines || []) {
  if (!d.categoryId) continue;
  pipelines.push({ entityTypeId: 2, categoryId: d.categoryId, name: d.name, stages: d.stages.map(stage) });
}
for (const sp of schema.smartProcesses || []) {
  for (const c of sp.categories || []) pipelines.push({ entityTypeId: sp.entityTypeId, categoryId: c.categoryId, name: `${sp.title} (${c.name})`, stages: c.stages.map(stage) });
}
for (const p of pipelines) p.stages.sort((a, b) => a.sort - b.sort);
pipelines.sort((a, b) => a.entityTypeId - b.entityTypeId || a.categoryId - b.categoryId);

// ---- fields
const ENTITY = { deal: 2, contact: 3, company: 4 };
const etOf = (f) => ENTITY[f.entity] ?? Number(f.entityTypeId);
const fields = {};
const xml = {}; // field code -> xmlId -> option id, for trigger conditions
for (const f of schema.fields || []) {
  const et = String(etOf(f));
  const old = prev.fields?.[et]?.[f.field];
  const def = { label: f.label || old?.label || f.field, type: f.type, multiple: !!f.multiple, mandatory: !!f.mandatory };
  if (Array.isArray(f.options)) {
    const opts = [...f.options].sort((a, b) => Number(a.sort) - Number(b.sort));
    def.items = opts.map((o) => ({ id: String(o.id), value: o.value }));
    xml[`${et}:${f.field}`] = Object.fromEntries(opts.filter((o) => o.xmlId).map((o) => [o.xmlId, String(o.id)]));
  }
  if (f.iblockId) def.iblockId = Number(f.iblockId);
  (fields[et] ||= {})[f.field] = def;
}

// ---- card layouts: DEALC_9 → 2:9, DYNAMIC_1050C_27 → 1050:27, CONTACTC → 3:0
const cards = {};
for (const [k, sections] of Object.entries(schema.cardLayouts || {})) {
  let m, key;
  if (k === 'DEALC') key = '2:0';
  else if (k === 'CONTACTC') key = '3:0';
  else if ((m = k.match(/^DEALC_(\d+)$/))) key = `2:${m[1]}`;
  else if ((m = k.match(/^DYNAMIC_(\d+)C_(\d+)$/))) key = `${m[1]}:${m[2]}`;
  else continue;
  cards[key] = (sections || []).map((s) => ({ title: s.section, fields: s.fields || [] }));
}

// ---- "required from stage" rules: kept from the current snapshot (see the top of this file)
const stageIds = new Set(pipelines.flatMap((p) => p.stages.map((s) => s.id)));
const required = {};
let droppedRules = 0;
for (const [key, rules] of Object.entries(prev.required || {})) {
  const et = key.split(':')[0];
  for (const [code, ranges] of Object.entries(rules)) {
    const ok = ranges.filter(([a, b]) => stageIds.has(a) && stageIds.has(b));
    if (!fields[et]?.[code] || !ok.length) { droppedRules++; continue; }
    (required[key] ||= {})[code] = ok;
  }
}

// ---- automation triggers: "move the record to stage X when …". Enumeration values become option IDs.
const triggers = [];
for (const t of schema.triggers || []) {
  const et = Number(t.entityTypeId);
  if (et !== 2 && !types[et]) continue; // e-signature documents and other built-ins
  const when = [];
  for (const c of t.conditions || []) {
    const cond = { field: c.field, op: c.operator };
    if (c.field === 'STAGE_ID') cond.value = String(c.value);
    else if (c.value !== '' && c.value !== null && c.value !== undefined) {
      const opt = xml[`${et}:${c.field}`]?.[c.value];
      cond.value = opt ?? String(c.value);
    }
    // the schema flattens "any of" groups into one list: keep each condition once
    if (!when.some((w) => w.field === cond.field && w.op === cond.op && w.value === cond.value)) when.push(cond);
  }
  triggers.push({ id: Number(t.triggerId), name: t.name, et, code: t.code, to: t.movesToStage, watch: t.watchFields || [], when });
}
triggers.sort((a, b) => a.et - b.et || a.id - b.id);

const out = {
  generatedFrom: basename(String(schema.source || src)).replace(/ export.*$/, '').slice(0, 60) || basename(src),
  generatedAt: new Date().toISOString().slice(0, 10),
  types, pipelines, fields, required, cards, triggers,
};
writeFileSync(target, JSON.stringify(out));
console.log(`Wrote ${target}: ${pipelines.length} pipelines, ${Object.values(fields).reduce((n, f) => n + Object.keys(f).length, 0)} fields, ${Object.keys(required).length} required-rule sets (${droppedRules} stale rules dropped), ${Object.keys(cards).length} cards, ${triggers.length} triggers.`);
