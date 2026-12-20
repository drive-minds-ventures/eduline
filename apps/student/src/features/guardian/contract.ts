import type { ContractSignInput, GuardianContractState } from '@eduline/api';

import { criticalFailure } from '@/features/diagnostics/criticalFailure';
import { api, ApiError } from '@/lib/api';
import { useSession } from '@/state/session';
import { useGet } from '@/lib/useGet';

import { useGuardianTodo } from './todo';

export type { GuardianContractState };

const path = (studentId: string, classId?: string) => {
  const base = `/v1/guardian/children/${encodeURIComponent(studentId)}/contract`;
  return classId ? `${base}?classId=${encodeURIComponent(classId)}` : base;
};

/**
 * A child's contract as the parent sees it (backend contracts/guardian.go): waiting_child until the child
 * signs, then ready to co-sign the same copy, then signed.
 */
export function useChildContract(studentId: string | undefined, classId?: string) {
  return useGet<GuardianContractState>(studentId ? path(studentId, classId) : null, { notFound: 'Гэрээ олдсонгүй эсвэл танд харагдахгүй байна.' });
}

export type CoSignResult = { ok: true; data: GuardianContractState } | { ok: false; message: string; reload?: boolean };

/** POST …/contract/sign with the version and hash of the copy the parent just read. */
export async function coSignContract(studentId: string, input: ContractSignInput, classId?: string): Promise<CoSignResult> {
  const reportFailure = criticalFailure('guardian_contract_sign');
  try {
    const signPath = `/v1/guardian/children/${encodeURIComponent(studentId)}/contract/sign${classId ? `?classId=${encodeURIComponent(classId)}` : ''}`;
    const data = await api<GuardianContractState>(signPath, { method: 'POST', body: input });
    const kids = useSession.getState().guardian?.children;
    if (kids) void useGuardianTodo.getState().load(kids);
    return { ok: true, data };
  } catch (e) {
    reportFailure(e);
    if (e instanceof ApiError) {
      if (e.code === 'contract_changed') return { ok: false, reload: true, message: 'Гэрээ шинэчлэгдсэн байна. Дахин уншаад гарын үсгээ зурна уу.' };
      if (e.code === 'already_signed') return { ok: false, reload: true, message: 'Энэ гэрээнд аль хэдийн гарын үсэг зурсан байна.' };
      if (e.code === 'child_not_signed') return { ok: false, reload: true, message: 'Хүүхэд тань эхлээд гарын үсгээ зурна.' };
      if (e.code === 'guardian_not_required') return { ok: false, reload: true, message: 'Хүүхэд тань 18 нас хүрсэн тул таны гарын үсэг шаардлагагүй.' };
      if (e.status === 400) return { ok: false, message: 'Нэрээ бүтэн бичиж, гарын үсгээ зурна уу.' };
    }
    return { ok: false, message: 'Илгээж чадсангүй. Интернэтээ шалгаад дахин оролдоно уу.' };
  }
}
