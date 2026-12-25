import './CfoReport.css';
import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Download } from 'lucide-react';
import type { QPayList } from '@eduline/api';
import { api, qs } from '../api';
import { cfoRows, cfoTotals, type CfoRow } from '../cfo';
import { Card, ErrorBox, Skeleton } from '../components/ui';
import { F, PAY_METHODS, SYMBOL, saveXlsx, type Branch, type Payment } from '../finance';
import { useFin } from '../financeText';
import { useT } from '../i18n';

const money = new Intl.NumberFormat('en-US', { maximumFractionDigits: 2 });
export const reportMoney = (amount: number, currency: string) => money.format(amount) + ' ' + (SYMBOL[currency] || currency);

export const reportLabels = {
  mn: { ie: 'Орлого, зарлага', cash: 'Мөнгөн урсгал', pl: 'Сарын товчоо', basis: 'Гэрээний орлогыг гарын үсэг зурсан өдрөөр тооцно. Төлбөрийн хэлбэрийн шүүлтүүр зөвхөн гүйлгээнд үйлчилнэ.', overview: 'Ерөнхий тойм', students: 'Оюутны төлбөр', from: 'Эхлэх огноо', to: 'Дуусах огноо', invalid: 'Огноогоо шалгана уу.', restricted: 'Энэ салбарын төлбөрийг харах эрхгүй.' },
  en: { ie: 'Income and expenses', cash: 'Cash flow', pl: 'Monthly summary', basis: 'Contract income uses the signing date. Payment method filters transactions only.', overview: 'Overview', students: 'Student payments', from: 'Start date', to: 'End date', invalid: 'Check the selected dates.', restricted: 'No access to student payments for this branch.' },
  ko: { ie: '수입 및 지출', cash: '현금 흐름', pl: '월별 요약', basis: '계약 수입은 서명일 기준입니다. 결제 수단은 거래에만 적용됩니다.', overview: '전체 개요', students: '학생 납부 현황', from: '시작일', to: '종료일', invalid: '조회 기간을 확인하세요.', restricted: '이 지점의 납부 내역을 볼 권한이 없습니다.' },
};

export function StudentPayments({ onDetails, branches, enabled, from, to }: { onDetails?: () => void; branches: Branch[]; enabled: boolean; from: string; to: string }) {
  const { lang } = useT();
  const f = useFin();
  const t = (mn: string, en: string, ko: string) => lang === 'en' ? en : lang === 'ko' ? ko : mn;
  const [method, setMethod] = useState('');
  const [search, setSearch] = useState('');
  const [status, setStatus] = useState('');
  const branch = branches.length === 1 ? branches[0] : '';
  const cash = useQuery({
    queryKey: ['fin', 'student-payments', from, to, branch],
    queryFn: () => api.get<{ rows: Payment[] }>(F + '/payments?' + qs({ from, to, branch })),
    refetchInterval: 30000,
  });
  const register = useQuery({
    queryKey: ['fin', 'qpay'], enabled,
    queryFn: () => api.get<QPayList>(F + '/qpay'), refetchInterval: 30000,
  });
  const invoices = enabled ? register.data : undefined;
  const error = cash.error || (enabled && register.error);
  const labels = { paid: f.status.paid, refund: f.payKind.refund, open: t('Төлөгдөөгүй', 'Unpaid', '미납') };
  const lookup = t('Имэйл, CRM, нэхэмжлэх, гүйлгээ', 'Email, CRM, invoice or transaction', '이메일, CRM, 청구서, 거래');
  const q = search.trim().toLowerCase();
  const entries = useMemo(() => cfoRows(from, to, branches, cash.data?.rows ?? [], invoices?.invoices ?? []),
    [from, to, branches, cash.data, invoices]);
  const rows = entries.filter(r =>
    (!method || r.method === method) && (!status || r.status === status) && (!q || [r.email, r.deal, r.invoice, r.reference, r.description, r.ledger].join(' ').toLowerCase().includes(q)));
  const totals = cfoTotals(rows);
  const mode = invoices?.mode ?? 'off';
  const header = [f.colDate, f.colBranch, 'Email', 'CRM', f.colDesc, f.invoiceTitle, f.colStatus, f.payMethod, f.payRef, f.payNet, labels.open, f.colCurrency, f.rep.cash];
  const signed = (r: CfoRow) => r.status === 'refund' ? -r.amount : r.amount;
  const download = () => saveXlsx('payments-' + from + '-' + to, reportLabels[lang].students,
    [from, to, branch ? f.branch[branch] : f.allBranches, method && f.pm[method], mode.toUpperCase()].filter(Boolean).join(' · '),
    [header, ...rows.map(r => [r.date, f.branch[r.branch], r.email, r.deal ?? '', r.description, r.invoice, labels[r.status],
      f.pm[r.method], r.reference, r.status === 'open' ? '' : signed(r), r.status === 'open' ? r.amount : '', r.currency, r.ledger ?? ''])]);
  return <div className="stack">
    <div className="row-actions">
      <strong>{reportLabels[lang].students}</strong>
      {(mode === 'mock' || mode === 'sandbox') && <span className="finance-open">QPay · {t('Туршилтын төлбөр', 'Test payments', '테스트 결제')}</span>}
      {onDetails && <><span className="grow" /><button className="btn btn-sm" onClick={onDetails}>{t('Дэлгэрэнгүй', 'View payments', '결제 내역')} →</button></>}
    </div>
    {!onDetails && <div className="report-filters">
      <select aria-label={f.payMethod} value={method} onChange={e => setMethod(e.target.value)}>
        <option value="">{t('Бүх төлбөрийн хэлбэр', 'All payment methods', '모든 결제 수단')}</option>
        {PAY_METHODS.filter(Boolean).map(m => <option key={m} value={m}>{f.pm[m]}</option>)}
      </select>
      <select aria-label={f.colStatus} value={status} onChange={e => setStatus(e.target.value)}>
        <option value="">{t('Бүх төлөв','All statuses','모든 상태')}</option>
        {Object.entries(labels).map(([k,v]) => <option key={k} value={k}>{v}</option>)}
      </select>
      <input type="search" className="grow" aria-label={lookup} placeholder={lookup} value={search} onChange={e => setSearch(e.target.value)} />
      <button className="btn btn-sm" disabled={!rows.length || !!error || (enabled && !invoices)} onClick={download}><Download size={16}/>{f.download}</button>
    </div>}
    {error ? <ErrorBox error={error} />
      : !cash.data || (enabled && !invoices) ? <Skeleton lines={5} />
      : <>
        {totals.length > 0 && <Card flush><div className="table-wrap">
          <table className="table finance-records">
            <thead><tr>
              <th>{f.colBranch}</th><th className="num">{f.payIn}</th><th className="num">{labels.refund}</th>
              <th className="num">{f.payNet}</th>{mode !== 'off' && <th className="num">{labels.open}</th>}
            </tr></thead>
            <tbody>{totals.map(g => <tr key={g.branch + g.currency}>
              <td><strong>{f.branch[g.branch]} · {g.currency}</strong></td>
              <td data-label={f.payIn} className="num">{reportMoney(g.paid, g.currency)}</td>
              <td data-label={labels.refund} className="num">{reportMoney(g.refund, g.currency)}</td>
              <td data-label={f.payNet} className="num"><strong>{reportMoney(g.paid - g.refund, g.currency)}</strong></td>
              {mode !== 'off' && <td data-label={labels.open} className="num">{reportMoney(g.open, g.currency)}</td>}
            </tr>)}</tbody>
          </table>
        </div></Card>}
        <details className="report-note">
          <summary>{t('Төлбөрийг хэрхэн тооцдог вэ?', 'How are payments calculated?', '결제 계산 기준')}</summary>
        <p className="muted">{t('Төлбөр, буцаалтыг бүртгэсэн өдрөөр тооцно.', 'Fees and refunds use the booked date.', '결제와 환불은 장부일 기준입니다.')} {mode === 'off'
          ? t('Нэхэмжлэх идэвхгүй.', 'Invoices are disabled.', '청구서가 비활성화되었습니다.')
          : t('Үлдэгдэлд сонгосон хугацаанд үүссэн, одоо төлөгдөөгүй нэхэмжлэх орно.', 'Unpaid shows invoices issued during this period that are still open today.', '미납은 해당 기간에 발행된 청구서 중 현재 미납된 금액입니다.')}</p>
        </details>
        {onDetails && !rows.length && <p className="report-empty">{t('Энэ хугацаанд оюутны төлбөр бүртгэгдээгүй байна.', 'No student payments for this period.', '이 기간에 학생 결제가 없습니다.')}</p>}
        {!onDetails && <Card flush>{!rows.length ? <p className="report-empty">{t('Сонгосон нөхцөлд тохирох төлбөр олдсонгүй.', 'No payments match these filters.', '조건에 맞는 결제가 없습니다.')}</p> : <div className="table-wrap fin-scroll">
          <table className="table finance-records"><thead><tr>
            {[f.colDate, 'Email / CRM', f.invoiceTitle, f.colStatus, f.payMethod].map(h => <th key={h}>{h}</th>)}
            <th className="num">{f.colAmount}</th>
          </tr></thead><tbody>{rows.map(r => <tr key={r.ledger != null ? 'ledger-' + r.ledger : r.currency + r.invoice}>
            <td>{r.date}<div className="muted small">{f.branch[r.branch]}</div></td>
            <td data-label="Email / CRM">{r.email || r.reference || '—'}{r.deal && <div className="muted small">CRM #{r.deal}</div>}</td>
            <td data-label={f.invoiceTitle}>{r.description}<div className="muted small">{r.invoice}</div></td>
            <td data-label={f.colStatus}><span className={'payment-state ' + r.status}>{labels[r.status]}</span></td>
            <td data-label={f.payMethod}>{f.pm[r.method]}<div className="muted small">{r.reference !== r.invoice && r.email ? r.reference : ''}</div></td>
            <td data-label={f.colAmount} className="num"><strong>{reportMoney(signed(r), r.currency)}</strong></td>
          </tr>)}</tbody></table>
        </div>}</Card>}
      </>}
  </div>;
}
