// student-status: the signed-in student's live application status from Bitrix24 (read-only).
//
// Returns only allowlisted data (frontend/docs/BITRIX24_FIELDS.md, "My application"):
//   - the deal's pipeline and current stage (name, semantics, position among the pipeline's stages)
//   - the consultant: UF_CRM_1785660288 (Хариуцсан зөвлөх), else ASSIGNED_BY_ID — name, position and photo only
// Never moves a stage or writes anything.

import { bitrix, bitrixBase } from '../_shared/bitrix.ts';
import { adminClient, callerUser, cors, json } from '../_shared/supabase.ts';

const PIPELINES: Record<number, string> = {
  1: 'Customer center',
  3: 'Сургалт',
  5: 'Хэлний бэлтгэл',
  7: 'Үндсэн анги (Монголоос)',
  9: 'Үндсэн анги (Солонгосоос)',
};

/**
 * Side-lane stages that most students skip: "1.2 Eduline сурагч" is only for students who already studied at
 * Eduline's training centre. Left off the road (and "next stage") unless the deal is actually in one.
 * By STATUS_ID, so renaming a stage in Bitrix24 doesn't break this.
 */
const SIDE_STAGES = new Set([
  'C7:UC_CRYD6T', // 1.2 EDULINE- СУРАГЧ
  'C5:UC_QRD8L1', // 1.2. ЭДҮЛАЙН СУРГАЛТЫН СУРАГЧ
]);

type Deal = {
  ID: string;
  CATEGORY_ID: string;
  STAGE_ID: string;
  CONTACT_ID: string | null;
  ASSIGNED_BY_ID: string | null;
  DATE_MODIFY: string;
  UF_CRM_1785660288?: string | null;
};

type Status = {
  STATUS_ID: string;
  NAME: string;
  SORT: string;
  COLOR?: string;
  EXTRA?: { SEMANTICS?: string | null; COLOR?: string };
};

type BitrixUser = {
  ID: string;
  NAME?: string;
  LAST_NAME?: string;
  WORK_POSITION?: string;
  PERSONAL_PHOTO?: string;
};

type Semantics = 'process' | 'success' | 'failure';

function semantics(s: Status): Semantics {
  const v = s.EXTRA?.SEMANTICS;
  if (v === 'S' || v === 'success') return 'success';
  if (v === 'F' || v === 'failure' || v === 'apology') return 'failure';
  return 'process';
}

async function consultant(base: string, deal: Deal) {
  const id = deal.UF_CRM_1785660288 || deal.ASSIGNED_BY_ID;
  if (!id) return null;
  try {
    const [u] = await bitrix<BitrixUser[]>(base, 'user.get', { ID: id });
    if (!u) return null;
    const name = [u.NAME, u.LAST_NAME].filter(Boolean).join(' ').trim();
    return {
      name: name || 'Eduline зөвлөх',
      position: u.WORK_POSITION || null,
      photoUrl: u.PERSONAL_PHOTO || null,
    };
  } catch (e) {
    // The webhook may lack the `user` scope: the status still shows without a consultant.
    console.warn('[student-status] consultant', e instanceof Error ? e.message : e);
    return null;
  }
}

Deno.serve(async (req) => {
  if (req.method === 'OPTIONS') return new Response('ok', { headers: cors });

  const admin = adminClient();
  const user = await callerUser(req, admin);
  if (!user) return json({ error: 'unauthorized' }, 401);

  const { data: student } = await admin
    .from('students')
    .select('bitrix_contact_id, bitrix_deal_id')
    .eq('id', user.id)
    .maybeSingle();

  const base = bitrixBase();
  if (!base || !student?.bitrix_deal_id) return json({ linked: false });

  try {
    const deal = await bitrix<Deal>(base, 'crm.deal.get', { id: student.bitrix_deal_id });
    // Defense in depth: the deal must still belong to this student's contact.
    if (String(deal.CONTACT_ID) !== String(student.bitrix_contact_id)) return json({ linked: false });

    const categoryId = Number(deal.CATEGORY_ID);
    const statuses = await bitrix<Status[]>(base, 'crm.status.list', {
      order: { SORT: 'ASC' },
      filter: { ENTITY_ID: categoryId === 0 ? 'DEAL_STAGE' : `DEAL_STAGE_${categoryId}` },
    });

    const stages = statuses.map((s) => ({
      id: s.STATUS_ID,
      name: s.NAME,
      semantics: semantics(s),
      color: s.EXTRA?.COLOR ?? s.COLOR ?? null,
    }));
    const current = stages.find((s) => s.id === deal.STAGE_ID) ?? {
      id: deal.STAGE_ID,
      name: deal.STAGE_ID,
      semantics: 'process' as Semantics,
      color: null,
    };
    // The road ahead: in-progress stages plus the success stage. Failure stages are not a step,
    // and side-lane stages only count when the student is in one.
    const path = stages.filter((s) => s.semantics !== 'failure' && (!SIDE_STAGES.has(s.id) || s.id === current.id));
    const index = path.findIndex((s) => s.id === current.id);

    return json({
      linked: true,
      deal: {
        id: Number(deal.ID),
        pipeline: { id: categoryId, name: PIPELINES[categoryId] ?? `Pipeline ${categoryId}` },
        stage: { ...current, index, total: path.length },
        stages: path.map(({ id, name }) => ({ id, name })),
        updatedAt: deal.DATE_MODIFY,
        consultant: await consultant(base, deal),
      },
    });
  } catch (e) {
    console.error('[student-status]', e instanceof Error ? e.message : e);
    return json({ error: 'bitrix_unavailable' }, 502);
  }
});
