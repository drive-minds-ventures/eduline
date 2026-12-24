// Moving a record to another stage, from any button. Every move says which stage the person was looking at: when the
// record is somewhere else by now, the API changes nothing (409 stage_changed) and the screen says where it is and
// loads it again, instead of taking the student back and sending the e-mails a second time.
import { api, ApiError } from './api';
import { stageInfo } from './lib';
import type { Portal } from '../shared/portal';

export const moveRecord = (r: { entityTypeId: number; id: number }, fromStageId: string, stageId: string, fields: Record<string, unknown> = {}, reason?: string) =>
  api.post(`/api/record/${r.entityTypeId}/${r.id}/stage`, { stageId, fromStageId, fields, ...(reason === undefined ? {} : { reason }) });

export const isStageChanged = (e: unknown): e is ApiError => e instanceof ApiError && e.code === 'stage_changed';

/** What went wrong with a move, in the person's language when it is the record having moved already. */
export const moveProblem = (e: unknown, portal: Portal | undefined, t: { stageChanged: (stage: string) => string }): string =>
  isStageChanged(e) ? t.stageChanged(e.data?.stageId ? stageInfo(portal, e.data.stageId).name : '') : (e as Error).message;
