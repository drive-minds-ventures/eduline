// Changes saved in our database that Bitrix24 doesn't have yet (backend/internal/crmsync/save.go). Waiting ones are a quiet
// line on the card. Refused ones stay on the card and in a bar on every page until someone sends them again or drops them.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { CircleAlert, Clock } from 'lucide-react';
import { api } from '../api';
import { useT } from '../i18n';
import { fieldDef, usePortal } from '../lib';
import { FieldValue } from './Field';
import { Callout, useToast } from './ui';

export interface UnsentChange {
  id: number; entityTypeId: number; itemId: number; title: string; status: 'waiting' | 'refused'; error: string; at: string; by: string;
  changes: { code: string; label: string; before: unknown; after: unknown }[]; comment: string;
  /** Fields someone changed in Bitrix24 while this change waited, with Bitrix24's values. */
  theirs?: Record<string, unknown>;
}

interface Text {
  waiting: (n: number) => string; refused: string; refusedHint: string; note: string; reason: string;
  again: string; drop: string; dropAsk: string; sentAgain: string; dropped: string; bar: (n: number) => string; open: string;
  conflict: string; conflictHint: string; there: string; yours: string; keepMine: string; takeTheirs: string; takeAsk: string;
}
const TEXT: Record<'mn' | 'en' | 'ko', Text> = {
  mn: {
    waiting: (n) => `Хадгалсан. ${n} өөрчлөлтийг Bitrix24 руу илгээж байна.`,
    refused: 'Bitrix24 энэ өөрчлөлтийг хүлээж авсангүй', refusedHint: 'Картад Bitrix24 дээрх утга харагдаж байна.',
    note: 'Тэмдэглэл', reason: 'Шалтгаан', again: 'Дахин илгээх', drop: 'Болих',
    dropAsk: 'Энэ өөрчлөлтийг болих уу? Bitrix24 дээрх утга хэвээр үлдэнэ.', sentAgain: 'Дахин илгээж байна', dropped: 'Өөрчлөлтийг болилоо',
    bar: (n) => `Bitrix24 таны хадгалсан ${n} өөрчлөлтийг хүлээж авсангүй`, open: 'Нээх',
    conflict: 'Энэ хооронд Bitrix24 дээр өөрчлөгдсөн', conflictHint: 'Хэн нэгэн Bitrix24 дээр ижил талбарыг өөрчилсөн. Аль утгыг үлдээхээ сонгоно уу.',
    there: 'Bitrix24 дээр', yours: 'Таны утга', keepMine: 'Миний утгыг үлдээх', takeTheirs: 'Bitrix24-ийнхийг авах',
    takeAsk: 'Bitrix24 дээрх утгыг авах уу? Таны өөрчлөлт болино.',
  },
  en: {
    waiting: (n) => `Saved. Sending ${n} ${n === 1 ? 'change' : 'changes'} to Bitrix24.`,
    refused: 'Bitrix24 did not accept this change', refusedHint: 'The card shows the value Bitrix24 has.',
    note: 'Note', reason: 'Reason', again: 'Send again', drop: 'Drop it',
    dropAsk: 'Drop this change? Bitrix24 keeps the value it has.', sentAgain: 'Sending again', dropped: 'Change dropped',
    bar: (n) => `Bitrix24 did not accept ${n} saved ${n === 1 ? 'change' : 'changes'}`, open: 'Open',
    conflict: 'Changed in Bitrix24 meanwhile', conflictHint: 'Someone changed the same field in Bitrix24. Choose which value to keep.',
    there: 'In Bitrix24', yours: 'Yours', keepMine: 'Keep mine', takeTheirs: "Take Bitrix24's",
    takeAsk: "Take Bitrix24's value? Your change is dropped.",
  },
  ko: {
    waiting: (n) => `저장했습니다. 변경 ${n}건을 Bitrix24로 보내는 중입니다.`,
    refused: 'Bitrix24가 이 변경을 받아들이지 않았습니다', refusedHint: '카드에는 Bitrix24의 값이 표시됩니다.',
    note: '메모', reason: '이유', again: '다시 보내기', drop: '취소',
    dropAsk: '이 변경을 취소할까요? Bitrix24의 값이 그대로 유지됩니다.', sentAgain: '다시 보내는 중', dropped: '변경을 취소했습니다',
    bar: (n) => `Bitrix24가 저장된 변경 ${n}건을 받아들이지 않았습니다`, open: '열기',
    conflict: '그사이 Bitrix24에서 변경됨', conflictHint: '누군가 Bitrix24에서 같은 항목을 변경했습니다. 남길 값을 선택하세요.',
    there: 'Bitrix24 값', yours: '내 값', keepMine: '내 값 유지', takeTheirs: 'Bitrix24 값 사용',
    takeAsk: 'Bitrix24의 값을 사용할까요? 내 변경은 취소됩니다.',
  },
};

/** Both values of each field changed on both sides, as the card shows them: option names, people and dates, not ids. */
export function BothSides({ c, there, yours }: { c: UnsentChange; there: string; yours: string }) {
  const portal = usePortal().data;
  return (
    <>
      {bothSides(c).map((f) => {
        const def = fieldDef(portal, c.entityTypeId, f.code);
        return (
          <div key={f.code}>
            <b>{def?.label || f.label}</b>: {there} <b><FieldValue def={def} value={f.there} /></b> · {yours} <b><FieldValue def={def} value={f.yours} /></b>
          </div>
        );
      })}
    </>
  );
}

/** Each field changed on both sides: its name, Bitrix24's value and the person's. */
function bothSides(c: UnsentChange) {
  return Object.entries(c.theirs || {}).map(([code, there]) => {
    const mine = c.changes.find((x) => x.code === code || x.code === `CONTACT.${code}`);
    return { code, label: mine?.label || code, there, yours: mine?.after };
  });
}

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
      {refused.map((c) => c.theirs && Object.keys(c.theirs).length > 0 ? (
        <Callout key={c.id} tone="warning" title={tx.conflict} action={(
          <div className="row-actions">
            <button className="btn btn-sm btn-primary" disabled={act.isPending} onClick={() => act.mutate({ id: c.id, again: true })}>{tx.keepMine}</button>
            <button className="btn btn-sm" disabled={act.isPending} onClick={() => { if (window.confirm(tx.takeAsk)) act.mutate({ id: c.id, again: false }); }}>{tx.takeTheirs}</button>
          </div>
        )}>
          {tx.conflictHint}{c.by && ` · ${c.by}`}
          <BothSides c={c} there={tx.there} yours={tx.yours} />
        </Callout>
      ) : (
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
