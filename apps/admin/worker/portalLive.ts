// The portal's pipelines, stages and fields: the export snapshot, refreshed with live names and options from Bitrix24.
// Cached in KV for 10 minutes; Admin → Health can force a refresh.
import { type Portal, type FieldDef } from '../shared/portal';
import { SNAPSHOT } from '../shared/snapshot';
import type { Env } from './env';
import { batch, isDemo } from './bitrix/client';

const KEY = 'portal:v1';

export async function getPortal(env: Env, force = false): Promise<Portal & { live: boolean; warnings: string[] }> {
  if (!force) {
    const cached = await env.CACHE.get(KEY, 'json').catch(() => null);
    if (cached) return cached as Portal & { live: boolean; warnings: string[] };
  }
  const warnings: string[] = [];
  const portal: Portal = structuredClone(SNAPSHOT);
  let live = false;
  if (env.BITRIX_WEBHOOK_URL || isDemo(env)) {
    try {
      const cmds: Record<string, [string, Record<string, unknown>]> = {};
      for (const p of portal.pipelines) {
        const entityId = p.entityTypeId === 2 ? (p.categoryId ? `DEAL_STAGE_${p.categoryId}` : 'DEAL_STAGE') : `DYNAMIC_${p.entityTypeId}_STAGE_${p.categoryId}`;
        cmds[`s_${p.entityTypeId}_${p.categoryId}`] = ['crm.status.list', { filter: { ENTITY_ID: entityId }, order: { SORT: 'ASC' } }];
      }
      const types = new Set([2, 3, ...portal.pipelines.map((p) => p.entityTypeId)]);
      for (const et of types) cmds[`f_${et}`] = ['crm.item.fields', { entityTypeId: et, useOriginalUfNames: 'Y' }];
      const { results, errors } = await batch(env, cmds);
      for (const p of portal.pipelines) {
        const rows = results[`s_${p.entityTypeId}_${p.categoryId}`] as any[] | undefined;
        if (!rows?.length) { warnings.push(`No live stages for ${p.name}`); continue; }
        p.stages = rows.map((s) => ({
          id: s.STATUS_ID, name: s.NAME, sort: Number(s.SORT), color: s.COLOR || null,
          semantics: s.SEMANTICS === 'S' ? 'success' : s.SEMANTICS === 'F' ? 'failure' : 'process',
        }));
        p.stages.sort((a, b) => a.sort - b.sort);
      }
      for (const et of types) {
        const f = (results[`f_${et}`] as any)?.fields as Record<string, any> | undefined;
        if (!f) { warnings.push(`No live fields for type ${et}${errors[`f_${et}`] ? `: ${errors[`f_${et}`]}` : ''}`); continue; }
        const out = (portal.fields[String(et)] ||= {});
        for (const [key, d] of Object.entries(f)) {
          const code = String(d.upperName || key);
          if (!code.startsWith('UF_')) continue;
          const prev: Partial<FieldDef> = out[code] || {};
          out[code] = {
            ...prev,
            label: d.formLabel || d.listLabel || (d.title !== code ? d.title : prev.label) || code,
            type: d.type === 'crm_status' ? 'crm_status' : (prev.type || d.type),
            multiple: !!d.isMultiple,
            mandatory: !!d.isRequired,
            readonly: !!d.isReadOnly,
            ...(Array.isArray(d.items) && d.items.length ? { items: d.items.map((x: any) => ({ id: String(x.ID), value: x.VALUE })) } : {}),
            ...(d.settings?.IBLOCK_ID ? { iblockId: Number(d.settings.IBLOCK_ID) } : {}),
          };
        }
      }
      live = true;
    } catch (e) {
      warnings.push(`Live refresh failed, using the export snapshot: ${(e as Error).message}`);
    }
  } else {
    warnings.push('BITRIX_WEBHOOK_URL is not set: using the export snapshot only.');
  }
  const value = { ...portal, live, warnings };
  await env.CACHE.put(KEY, JSON.stringify(value), { expirationTtl: live ? 600 : 60 }).catch(() => undefined);
  return value;
}
