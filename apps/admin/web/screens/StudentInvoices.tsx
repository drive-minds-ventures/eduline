import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import type { QPayCreate, QPayList } from '@eduline/api';
import type { AppStudent } from '../../shared/appapi';
import { api, ApiError } from '../api';
import { Modal, Callout, ErrorBox } from '../components/ui';
import { useT } from '../i18n';
import { F, fmt, useFinMe } from '../finance';

const path = F + '/qpay';
type Recipient = AppStudent & { email: string };

export function StudentInvoices({ rows }: { rows: AppStudent[] }) {
  const { lang } = useT();
  const t = (mn: string, en: string, ko: string) => lang === 'en' ? en : lang === 'ko' ? ko : mn;
  const me = useFinMe().data;
  const access = me?.access;
  const [batch, setBatch] = useState<Recipient[]>();
  if (!me?.invoicesEnabled || !access || access.readOnly || !(access.admin || access.accountant.includes('mn'))) return null;
  const eligible = rows.filter((s): s is Recipient => !!s.email);
  const title = t('Нэхэмжлэх илгээх', 'Send invoices', '청구서 발송');
  return <div>
    <button className="btn" disabled={!eligible.length} onClick={() => setBatch(eligible)}>{title}</button>
    {batch && <InvoiceDialog rows={batch} title={title} t={t} close={() => setBatch(undefined)} />}
  </div>;
}

function InvoiceDialog({ rows, title, close, t }: {
  rows: Recipient[]; title: string; close: () => void; t: (mn: string, en: string, ko: string) => string;
}) {
  const qc = useQueryClient();
  const list = useQuery({ queryKey: ['fin', 'qpay'], queryFn: () => api.get<QPayList>(path) });
  const [ids, select] = useState(new Set<string>());
  const [code, setCode] = useState('');
  const [amount, setAmount] = useState('');
  const [description, setDescription] = useState('');
  const [selection, setMethod] = useState<'qpay' | 'bank'>('qpay');
  const method = list.data?.mode === 'bank' ? 'bank' : selection;
  const [review, setReview] = useState(false);
  const [busy, setBusy] = useState(false);
  const [results, setResults] = useState<Record<string, string>>({});
  const selected = rows.filter(s => ids.has(s.id));
  const done = Object.keys(results).length;
  const reference = (s: Recipient) => code + '-' + s.id.replaceAll('-', '').toUpperCase();
  const duplicate = selected.some(s => list.data?.invoices.some(i => i.reference === reference(s)));
  const bank = t('Дансаар шилжүүлэх', 'Bank transfer', '계좌 이체');
  async function send() {
    if (busy || done || duplicate || !selected.length) return;
    setBusy(true);
    for (const s of selected) {
      const input: QPayCreate = { email: s.email, reference: reference(s), method, amount: Number(amount), description: description.trim() };
      let result = t('Илгээсэн', 'Sent', '발송 완료');
      try { await api.post(path, input); }
      catch (err) {
        result = err instanceof ApiError && err.status === 409
          ? t('Дугаар давхардсан', 'Reference already used', '중복 번호')
          : t('Санхүүгээс шалгана уу', 'Check in Finance', '재무에서 확인');
      }
      setResults(prev => ({ ...prev, [s.id]: result }));
    }
    setBusy(false);
    void qc.invalidateQueries({ queryKey: ['fin'] });
  }
  return <Modal title={title} onClose={() => { if (!busy) close(); }}>
    <form className="stack" onSubmit={e => { e.preventDefault(); if (!review) setReview(true); }}>
      <Callout tone="info">{list.data?.mode === 'mock' && 'MOCK · '}{t('Тусдаа төлбөр. Оюутны үе шат өөрчлөгдөхгүй.', 'Standalone fee. Payment will not advance the journey.', '별도 비용입니다. 결제해도 단계가 변경되지 않습니다.')}</Callout>
      {list.error && <ErrorBox error={list.error} />}
      {!review && <>
        <label><input type="checkbox" checked={ids.size === rows.length} onChange={e => select(new Set(e.target.checked ? rows.map(s => s.id) : []))} /> {t('Ачаалсан бүх оюутан', 'All loaded students with email', '불러온 이메일 보유 학생 전체')} ({rows.length})</label>
        <div style={{ maxHeight: '26vh', overflowY: 'auto' }}>
          {rows.map(s => <label key={s.id} style={{ display: 'block', padding: 7 }}>
            <input type="checkbox" checked={ids.has(s.id)} onChange={e => {
              const next = new Set(ids);
              if (e.target.checked) next.add(s.id); else next.delete(s.id);
              select(next);
            }} /> {s.lastName} {s.firstName} · {s.email}
          </label>)}
        </div>
        <label>{t('Багцын код', 'Batch code', '일괄 코드')} (A–Z, 0–9)
          <input required pattern="[A-Z0-9]{1,15}" placeholder="DEC2026" maxLength={15} value={code} onChange={e => setCode(e.target.value.toUpperCase())} />
        </label>
        <label>{t('Төлбөрийн нэр', 'Fee description', '비용명')}<input required maxLength={150} value={description} onChange={e => setDescription(e.target.value)} /></label>
        <label>{t('Нэг оюутанд', 'Per student', '학생당')} · ₮<input required type="number" min={1} max={999999999999} value={amount} onChange={e => setAmount(e.target.value)} /></label>
        <label>{t('Хэлбэр', 'Method', '결제 방법')}<select value={method} onChange={e => setMethod(e.target.value === 'bank' ? 'bank' : 'qpay')}>
          {list.data?.mode !== 'bank' && <option value="qpay">QPay</option>}{list.data?.transferEnabled && <option value="bank">{bank}</option>}
        </select></label>
      </>}
      <strong>{selected.length} × {fmt(Number(amount), 'MNT')} = {fmt(Number(amount) * selected.length, 'MNT')}</strong>
      {review && <>
        <div>{code} · {description} · {method === 'bank' ? bank : 'QPay'}</div>
        <div aria-live="polite" style={{ maxHeight: '35vh', overflow: 'auto' }}>
          {selected.map(s => <div key={s.id}>{s.email} <strong>{results[s.id]}</strong></div>)}
        </div>
      </>}
      {duplicate && !busy && !done && <Callout tone="warning">{t('Энэ кодоор нэхэмжилсэн оюутан байна.', 'A selected student already has this batch code.', '이미 청구된 학생이 있습니다.')}</Callout>}
      {!review ? <button className="btn btn-primary" disabled={!list.data || duplicate || !selected.length || !description.trim()}>{t('Хянах', 'Review', '검토')}</button>
        : busy || done ? <button type="button" className="btn" disabled={busy} onClick={close}>{done}/{selected.length} · {t('Хаах', 'Close', '닫기')}</button>
        : <div className="row">
          <button type="button" className="btn" onClick={() => setReview(false)}>{t('Буцах', 'Back', '뒤로')}</button>
          <button type="button" className="btn btn-primary" disabled={duplicate || !list.data} onClick={send}>{title} ({selected.length})</button>
        </div>}
    </form>
  </Modal>;
}
