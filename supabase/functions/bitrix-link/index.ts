// bitrix-link: saves the signed-in student's profile and links it to Bitrix24.
//
// Called by the app right after sign-up (and again on sign-in while the link is still pending).
// 1. Verifies the caller's Supabase JWT.
// 2. Upserts public.students (the app can only read its own row; only this function writes).
// 3. Finds the Bitrix24 contact by phone, then email; creates one if none matches.
// 4. Creates a deal at the first stage of the pipeline for the student's group, unless an open one exists.
//    The stage is never moved from here: stage moves fire Bitrix robots (contracts, emails).
//
// Secrets (supabase secrets set …): BITRIX_WEBHOOK_URL, e.g. https://eduline.bitrix24.com/rest/<user>/<token>/
// Without it the profile is still saved and bitrix_status = 'skipped'.
// Field contract: frontend/docs/BITRIX24_FIELDS.md

import { createClient } from 'npm:@supabase/supabase-js@2.119.2';

type Group = 'academy' | 'language' | 'higher';
type Body = {
  firstName?: string;
  phone?: string;
  group?: Group;
  applyFrom?: 'mn' | 'kr';
  degree?: 'ba' | 'ma' | 'phd';
};

/** Deal pipeline (CATEGORY_ID) per group: C3 course, C5 language prep, C7 degree from MN, C9 degree from KR. */
function dealCategory(group: Group, applyFrom: 'mn' | 'kr') {
  if (group === 'academy') return 3;
  if (group === 'language') return 5;
  return applyFrom === 'kr' ? 9 : 7;
}

const cors = {
  'Access-Control-Allow-Origin': '*',
  'Access-Control-Allow-Headers': 'authorization, x-client-info, apikey, content-type',
  'Access-Control-Allow-Methods': 'POST, OPTIONS',
};

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), { status, headers: { ...cors, 'Content-Type': 'application/json' } });
}

function adminKey() {
  const keys = Deno.env.get('SUPABASE_SECRET_KEYS');
  if (keys) {
    try {
      const parsed = JSON.parse(keys) as Record<string, string>;
      if (parsed.default) return parsed.default;
    } catch {
      /* fall through */
    }
  }
  const legacy = Deno.env.get('SUPABASE_SERVICE_ROLE_KEY');
  if (!legacy) throw new Error('No Supabase secret key in the function environment');
  return legacy;
}

/* ───────────── Bitrix24 REST (inbound webhook) ───────────── */

async function bitrix<T>(base: string, method: string, params: unknown): Promise<T> {
  const url = `${base.replace(/\/?$/, '/')}${method}.json`;
  const res = await fetch(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(params),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok || data.error) {
    // Never log the URL: it contains the webhook secret.
    throw new Error(`Bitrix ${method}: ${data.error ?? res.status} ${data.error_description ?? ''}`.trim());
  }
  return data.result as T;
}

async function findContact(base: string, type: 'PHONE' | 'EMAIL', values: string[]) {
  if (!values.length) return null;
  const result = await bitrix<{ CONTACT?: number[] } | []>(base, 'crm.duplicate.findbycomm', {
    entity_type: 'CONTACT',
    type,
    values,
  });
  const ids = Array.isArray(result) ? [] : (result.CONTACT ?? []);
  // Several matches: take the oldest (lowest id); staff confirm the link (see BITRIX24_FIELDS.md, Identity).
  return ids.length ? Math.min(...ids.map(Number)) : null;
}

/** "+97699112233" → both the international and the local form, since staff type either. */
function phoneVariants(phone: string) {
  const local = phone.replace(/^\+(976|82)/, '');
  const kr = phone.startsWith('+82') ? [`0${local}`] : [];
  return [...new Set([phone, local, ...kr])];
}

/* ───────────── Handler ───────────── */

Deno.serve(async (req) => {
  if (req.method === 'OPTIONS') return new Response('ok', { headers: cors });
  if (req.method !== 'POST') return json({ error: 'method_not_allowed' }, 405);

  const token = req.headers.get('Authorization')?.replace(/^Bearer\s+/i, '');
  if (!token) return json({ error: 'unauthorized' }, 401);

  const admin = createClient(Deno.env.get('SUPABASE_URL')!, adminKey(), {
    auth: { persistSession: false, autoRefreshToken: false },
  });

  const { data: auth, error: authError } = await admin.auth.getUser(token);
  if (authError || !auth.user) return json({ error: 'unauthorized' }, 401);
  const user = auth.user;

  const body = (await req.json().catch(() => ({}))) as Body;
  const group: Group = body.group && ['academy', 'language', 'higher'].includes(body.group) ? body.group : 'higher';
  const applyFrom = body.applyFrom === 'kr' ? 'kr' : 'mn';
  const degree = body.degree && ['ba', 'ma', 'phd'].includes(body.degree) ? body.degree : 'ba';
  const firstName = (body.firstName ?? '').trim().slice(0, 100);
  const phone = /^\+\d{8,15}$/.test(body.phone ?? '') ? body.phone! : null;
  const email = user.email ?? null;

  // 1. Profile row (keep an existing Bitrix link).
  const { data: existing } = await admin.from('students').select('*').eq('id', user.id).maybeSingle();
  const { error: upsertError } = await admin.from('students').upsert({
    id: user.id,
    email,
    first_name: firstName || existing?.first_name || '',
    phone: phone ?? existing?.phone ?? null,
    group,
    apply_from: applyFrom,
    degree,
  });
  if (upsertError) return json({ error: 'profile_save_failed', detail: upsertError.message }, 500);

  // 2. Bitrix24
  const base = Deno.env.get('BITRIX_WEBHOOK_URL');
  if (!base) {
    await admin.from('students').update({ bitrix_status: 'skipped' }).eq('id', user.id).is('bitrix_contact_id', null);
    return json({ status: 'skipped' });
  }

  try {
    let contactId: number | null = existing?.bitrix_contact_id ?? null;
    let status: 'matched' | 'created' = existing?.bitrix_status === 'created' ? 'created' : 'matched';

    if (!contactId) {
      contactId =
        (phone ? await findContact(base, 'PHONE', phoneVariants(phone)) : null) ??
        (email ? await findContact(base, 'EMAIL', [email]) : null);
      status = 'matched';
    }
    if (!contactId) {
      contactId = Number(
        await bitrix<number>(base, 'crm.contact.add', {
          fields: {
            NAME: firstName || email || 'Eduline app',
            OPENED: 'Y',
            ...(phone ? { PHONE: [{ VALUE: phone, VALUE_TYPE: 'MOBILE' }] } : {}),
            ...(email ? { EMAIL: [{ VALUE: email, VALUE_TYPE: 'HOME' }] } : {}),
            SOURCE_DESCRIPTION: 'Eduline student app',
          },
        }),
      );
      status = 'created';
    }

    // One open deal per pipeline: reuse it, otherwise create one at the pipeline's first stage.
    const categoryId = dealCategory(group, applyFrom);
    const open = await bitrix<{ ID: string }[]>(base, 'crm.deal.list', {
      filter: { CONTACT_ID: contactId, CATEGORY_ID: categoryId, CLOSED: 'N' },
      select: ['ID'],
      order: { ID: 'DESC' },
    });
    const dealId = open.length
      ? Number(open[0].ID)
      : Number(
          await bitrix<number>(base, 'crm.deal.add', {
            fields: {
              TITLE: `Апп бүртгэл: ${firstName || email}`,
              CATEGORY_ID: categoryId,
              CONTACT_ID: contactId,
              SOURCE_DESCRIPTION: 'Eduline student app',
              COMMENTS: 'Eduline оюутны аппаас бүртгүүлсэн.',
            },
          }),
        );

    await admin
      .from('students')
      .update({
        bitrix_contact_id: contactId,
        bitrix_deal_id: dealId,
        bitrix_status: status,
        bitrix_error: null,
        bitrix_linked_at: new Date().toISOString(),
      })
      .eq('id', user.id);

    // Only ids go back to the app; Bitrix field data is filtered per docs/BITRIX24_FIELDS.md when it is added.
    return json({ status, contactId, dealId });
  } catch (e) {
    const message = e instanceof Error ? e.message : String(e);
    console.error('[bitrix-link]', message);
    await admin.from('students').update({ bitrix_status: 'error', bitrix_error: message.slice(0, 500) }).eq('id', user.id);
    // The account itself is fine; the app carries on and staff can see the error in the table.
    return json({ status: 'error' }, 502);
  }
});
