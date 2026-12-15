// The Students page's sections: one per stage, in the order the team works through them (its pipelines in the
// team's journey order, then each pipeline's stage order). Rows keep the order they come in, so the chosen sort
// holds inside each section.
import { nice } from '../shared/text';
import { pipelineShort, stageInfo, type Row } from './lib';
import type { Portal } from '../shared/portal';

export interface StageSection { id: string; pipeline: string; name: string; rows: Row[] }

const pipeKey = (et: number, cat: number) => (et === 2 ? 'deal' : `${et}:${cat}`);

/** `journey`: the team's pipelines in order, as `deal` or `et:category` (team.scopes). */
export function stageSections(rows: Row[], portal: Portal | undefined, journey: string[]): StageSection[] {
  const m = new Map<string, StageSection & { pipeAt: number; sort: number }>();
  for (const r of rows) {
    let s = m.get(r.stageId);
    if (!s) {
      const info = stageInfo(portal, r.stageId);
      const p = info.pipeline;
      const at = journey.indexOf(pipeKey(r.entityTypeId, r.categoryId));
      s = {
        id: r.stageId,
        pipeline: p ? (p.entityTypeId === 2 ? nice(p.name) : pipelineShort(portal, p.entityTypeId, p.categoryId)) : '',
        name: info.name,
        rows: [],
        pipeAt: at >= 0 ? at : journey.length + r.entityTypeId,
        sort: info.stage?.sort ?? Number.MAX_SAFE_INTEGER,
      };
      m.set(r.stageId, s);
    }
    s.rows.push(r);
  }
  return [...m.values()]
    .sort((a, b) => a.pipeAt - b.pipeAt || a.sort - b.sort || a.id.localeCompare(b.id))
    .map(({ id, pipeline, name, rows: rs }) => ({ id, pipeline, name, rows: rs }));
}
