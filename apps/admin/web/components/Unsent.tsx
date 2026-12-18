// Changes saved in our database that Bitrix24 doesn't have yet (backend/internal/crmsync/save.go). Waiting ones are a quiet
// line on the card. Refused ones stay on the card and in a bar on every page until someone sends them again or drops them.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { CircleAlert, Clock } from 'lucide-react';
import { api } from '../api';
import { useT } from '../i18n';
import { Callout, useToast } from './ui';

export interface UnsentChange {
  id: number; entityTypeId: number; itemId: number; title: string; status: 'waiting' | 'refused'; error: string; at: string; by: string;
  changes: { code: string; label: string; before: unknown; after: unknown }[]; comment: string;
}

interface Text {
  waiting: (n: number) => string; refused: string; refusedHint: string; note: string; reason: string;
  again: string; drop: string; dropAsk: string; sentAgain: string; dropped: string; bar: (n: number) => string; open: string;
}
const TEXT: Record<'mn' | 'en' | 'ko', Text> = {
  mn: {
    waiting: (n) => `Хадгалсан. ${n} өөрчлөлтийг Bitrix24 руу илгээж байна.`,
    refused: 'Bitrix24 энэ өөрчлөлтийг хүлээж авсангүй', refusedHint: 'Картад Bitrix24 дээрх утга харагдаж байна.',
    note: 'Тэмдэглэл', reason: 'Шалтгаан', again: 'Дахин илгээх', drop: 'Болих',
    dropAsk: 'Энэ өөрчлөлтийг болих уу? Bitrix24 дээрх утга хэвээр үлдэнэ.', sentAgain: 'Дахин илгээж байна', dropped: 'Өөрчлөлтийг болилоо',
    bar: (n) => `Bitrix24 таны хадгалсан ${n} өөрчлөлтийг хүлээж авсангүй`, open: 'Нээх',
  },
  en: {
    waiting: (n) => `Saved. Sending ${n} ${n === 1 ? 'change' : 'changes'} to Bitrix24.`,
    refused: 'Bitrix24 did not accept this change', refusedHint: 'The card shows the value Bitrix24 has.',
    note: 'Note', reason: 'Reason', again: 'Send again', drop: 'Drop it',
    dropAsk: 'Drop this change? Bitrix24 keeps the value it has.', sentAgain: 'Sending again', dropped: 'Change dropped',
    bar: (n) => `Bitrix24 did not accept ${n} saved ${n === 1 ? 'change' : 'changes'}`, open: 'Open',
  },
  ko: {
    waiting: (n) => `저장했습니다. 변경 ${n}건을 Bitrix24로 보내는 중입니다.`,
    refused: 'Bitrix24가 이 변경을 받아들이지 않았습니다', refusedHint: '카드에는 Bitrix24의 값이 표시됩니다.',
    note: '메모', reason: '이유', again: '다시 보내기', drop: '취소',
    dropAsk: '이 변경을 취소할까요? Bitrix24의 값이 그대로 유지됩니다.', sentAgain: '다시 보내는 중', dropped: '변경을 취소했습니다',
    bar: (n) => `Bitrix24가 저장된 변경 ${n}건을 받아들이지 않았습니다`, open: '열기',
  },
};

const what = (c: UnsentChange, tx: Text) => (c.comment ? `${tx.note}: ${c.comment}` : c.changes.map((x) => x.label).join(', '));

/** On the card: what waits, and each refused change with what to do about it. */
export function UnsentNotice({ list }: { list?: UnsentChange[] }) {
  const tx = TEXT[useT().lang];
  const qc = useQueryClient();
  const toast = useToast();
  const refresh = () => ['record', 'records', 'mywork', 'unsent'].forEach((k) => qc.invalidateQueries({ queryKey: [k] }));
  const act = useMutation({
    mutationFn: ({ id, again }: { id: number; again: boolean }) => (again ? api.post(`/api/unsent/${id}/retry`) : api.del(`/api/unsent/${id}`)),
    onSuccess: (_d, v) => { toast(v.again ? tx.sentAgain : tx.dropped); refresh(); },
    onError: (e) => { toast((e as Error).message, 'error'); refresh(); },
  });
  const waiting = (list || []).filter((c) => c.status === 'waiting').length;
  const refused = (list || []).filter((c) => c.status === 'refused');
  return (
    <>
      {refused.map((c) => (
        <Callout key={c.id} tone="danger" title={tx.refused} action={(
          <div className="row-actions">
            <button className="btn btn-sm btn-primary" disabled={act.isPending} onClick={() => act.mutate({ id: c.id, again: true })}>{tx.again}</button>
            <button className="btn btn-sm" disabled={act.isPending} onClick={() => { if (window.confirm(tx.dropAsk)) act.mutate({ id: c.id, again: false }); }}>{tx.drop}</button>
          </div>
        )}>
          <b>{what(c, tx)}</b>{c.by && ` · ${c.by}`}<br />{tx.reason}: {c.error}<br />{tx.refusedHint}
        </Callout>
      ))}
      {waiting > 0 && <p className="muted small" role="status"><Clock size={13} aria-hidden /> {tx.waiting(waiting)}</p>}
    </>
  );
}

/** On every page: the person's refused changes (an admin sees everyone's). Opens the newest one's card. */
export function UnsentBar({ open }: { open: (r: { entityTypeId: number; id: number }) => void }) {
  const tx = TEXT[useT().lang];
  const list = useQuery({ queryKey: ['unsent'], queryFn: () => api.get<{ refused: UnsentChange[] }>('/api/unsent'), refetchInterval: 30_000 }).data?.refused || [];
  if (!list.length) return null;
  // A student's own details (type 3) have no card of their own: the person finds them on the deal.
  const first = list.find((c) => c.entityTypeId !== 3);
  return (
    <div className="alerts-bar" role="alert">
      <CircleAlert size={16} className="text-danger" aria-hidden />
      <span><b>{tx.bar(list.length)}</b>: {[...new Set(list.map((c) => c.title))].slice(0, 3).join(', ')}</span>
      {first && <button className="btn btn-primary btn-sm" onClick={() => open({ entityTypeId: first.entityTypeId, id: first.itemId })}>{tx.open}</button>}
    </div>
  );
}
