import { Download, Search, SlidersHorizontal, X } from 'lucide-react';
import './QPayFilters.css';
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { BankReceipt, QPayList } from '@eduline/api';
import { api } from '../api';
import { F, branchToday, fmt, saveXlsx, type FinAccess } from '../finance';
import { useFin } from '../financeText';
import { useT } from '../i18n';
import { Card, EmptyState, ErrorBox, Skeleton, Callout } from '../components/ui';

const path = F + '/qpay';
export function QPayTab({ access }: { access: Pick<FinAccess, 'admin' | 'readOnly' | 'accountant'> }) {
  const canMatch = (currency: string) => !access.readOnly && (access.admin || access.accountant.includes(currency === 'KRW' ? 'kr' : 'mn'));
  const { lang } = useT();
  const t = (mn: string, en: string, ko: string) => lang === 'en' ? en : lang === 'ko' ? ko : mn;
  const f = useFin();
  const qc = useQueryClient();
  const reissue = useMutation({
    mutationFn: (id: string) => api.post(path + '/' + id + '/reissue', {}),
    onSuccess: () => { confirm.reset(); void qc.invalidateQueries({ queryKey: ['fin'] }); },
  });
  const retry = useMutation({
    mutationFn: (id: string) => api.post(path + '/' + id + '/retry', {}),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ['fin'] }); },
  });
  const confirm = useMutation({
    mutationFn: ({ id, receipt }: { id: string; receipt: BankReceipt }) => api.post(path + '/' + id + '/bank', receipt),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ['fin'] }); },
  });
  const [expanded, setExpanded] = useState(false);
  const [search, setSearch] = useState('');
  const [branch, setBranch] = useState('');
  const [month, setMonth] = useState('');
  const [method, setMethod] = useState('');
  const [state, setState] = useState('');
  const review = useMutation({
    mutationFn: ({ id, status }: { id: string; status: string }) => api.post(path + '/proofs/' + id, { status }),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ['fin'] }); },
  });
  const preview = useMutation({
    mutationFn: (id: string) => api.get<{url: string}>(path + '/proofs/' + id),
    onSuccess: ({url}) => window.open(url, '_blank', 'noopener'),
  });
  const bank = t('Дансаар шилжүүлэх', 'Bank transfer', '계좌 이체');
  const q = useQuery({
    queryKey: ['fin', 'qpay'],
    queryFn: () => api.get<QPayList>(path),
    refetchInterval: (query) => query.state.data?.invoices.some(i => !i.paidAt || i.progressPending) ? 5000 : 30000,
  });
  if (q.error) return <ErrorBox error={q.error} />;
  if (!q.data) return <Skeleton lines={3} />;
  const { mode, proofs } = q.data;
  const all = t('Бүгд', 'All', '전체');
  const pendingText = t('Төлөгдөөгүй', 'Unpaid', '미결제');
  const overdueText = t('Хугацаа хэтэрсэн', 'Overdue', '연체');
  const voidText = t('Бичилт хүчингүй', 'Cash entry voided', '기장 취소');
  const labels = { all, pending: pendingText, overdue: overdueText, paid: f.status.paid, void: voidText };
  type Invoice = QPayList['invoices'][number];
  const statusKey = (i: Invoice) => i.voided ? 'void' : i.paidAt ? 'paid' : i.overdue ? 'overdue' : 'pending';
  const status = (i: Invoice) => labels[statusKey(i)];
  const isBank = (i: Invoice) => !!i.transfer || i.paymentId?.startsWith('bank-');
  const matches = q.data.invoices.filter(i =>
    (!branch || i.currency === branch) &&
    (!method || (isBank(i) ? 'bank' : 'qpay') === method) &&
    (!month || (i.bookedOn || new Intl.DateTimeFormat('sv-SE', { timeZone: i.currency === 'MNT' ? 'Asia/Ulaanbaatar' : 'Asia/Seoul' }).format(new Date(i.createdAt))).startsWith(month)) &&
    [i.email, i.reference, i.description, i.paymentId, i.dealId].join(' ').toLowerCase().includes(search.trim().toLowerCase()));
  const invoices = state ? matches.filter(i => statusKey(i) === state) : matches;
  const filters = t('Шүүлтүүр', 'Filters', '필터');
  const clear = t('Арилгах', 'Clear', '지우기');
  const hint = t('Имэйл, төлбөр, дугаараар хайх', 'Search email, fee or reference', '이메일, 수수료, 번호 검색');
  const active = [
    { value: branch, label: branch === 'MNT' ? f.branch.mn : f.branch.kr, reset: setBranch },
    { value: method, label: method === 'bank' ? bank : 'QPay', reset: setMethod },
    { value: month, label: month, reset: setMonth },
  ].filter(item => item.value);
  function reset() {
    setSearch(''); setState(''); setBranch(''); setMethod(''); setMonth('');
  }
  const exportRows = () => saveXlsx('invoices', f.invoiceTitle, [mode, month, branch].join(' '), [
    ['№', 'Email', 'CRM', f.colDesc, f.colAmount, 'Currency', f.payMethod, f.payRef, f.colDate, 'Status', 'Cash ID'],
    ...invoices.map(i => [i.reference, i.email || '', i.dealId || '', i.description, i.amount, i.currency, isBank(i) ? bank : 'QPay', i.paymentId || '', i.bookedOn || '', status(i), i.ledgerId || '']),
  ]);
  if (mode === 'off') return <Callout tone="info">{t('QPay идэвхгүй байна.', 'QPay is disabled.', 'QPay가 비활성화되었습니다.')}</Callout>;
  const pending = invoices.filter(i => !i.paidAt);
  return (
    <div className="stack">
      {mode !== 'live' && mode !== 'bank' && <Callout tone="warning">QPay · {mode.toUpperCase()} · {t('Туршилтын төлбөр. Бодит мөнгө шилжихгүй.', 'Test payments only. No money moves.', '테스트 결제입니다. 실제로 송금되지 않습니다.')}</Callout>}
      <section className="invoice-tools" aria-label={filters}>
        <div className="invoice-bar">
          <label className="invoice-search">
            <Search size={17} aria-hidden />
            <input type="search" aria-label={hint} placeholder={hint} value={search} onChange={e => setSearch(e.target.value)} />
          </label>
          <button className="btn" aria-expanded={expanded} aria-controls="invoice-options" onClick={() => setExpanded(!expanded)}>
            <SlidersHorizontal size={16} />{filters}{active.length > 0 && <b>{active.length}</b>}
          </button>
          <button className="btn" disabled={!invoices.length} onClick={exportRows}><Download size={16} />Excel</button>
        </div>
        <div id="invoice-options" hidden={!expanded}>
          <label>{f.colBranch}
            <select value={branch} onChange={e => setBranch(e.target.value)}>
              <option value="">{all}</option><option value="MNT">{f.branch.mn}</option><option value="KRW">{f.branch.kr}</option>
            </select>
          </label>
          <label>{f.payMethod}
            <select value={method} onChange={e => setMethod(e.target.value)}>
              <option value="">{all}</option><option value="bank">{bank}</option><option value="qpay">QPay</option>
            </select>
          </label>
          <label>{t('Бичилт эсвэл нэхэмжилсэн сар', 'Booking or pending issue month', '기장 또는 청구 월')}
            <input type="month" value={month} onChange={e => setMonth(e.target.value)} />
          </label>
        </div>
        <div className="invoice-status" role="group" aria-label={t('Төлөв', 'Status', '상태')}>
          {Object.entries(labels).map(([key, label]) => {
            const value = key === 'all' ? '' : key;
            return <button key={key} aria-pressed={state === value} onClick={() => setState(value)}>
              {label}<span>{value ? matches.filter(i => statusKey(i) === key).length : matches.length}</span>
            </button>;
          })}
        </div>
        {(active.length > 0 || search || state) && <div className="invoice-tags">
          {active.map(item => <button key={item.value} aria-label={clear + ' ' + item.label} onClick={() => item.reset('')}>
            {item.label}<X size={14} />
          </button>)}
          <button className="invoice-reset" onClick={reset}>{t('Бүгдийг арилгах', 'Clear all', '모두 지우기')}</button>
        </div>}
      </section>
      {(reissue.error || retry.error || confirm.error || review.error || preview.error) && <ErrorBox error={reissue.error || retry.error || confirm.error || review.error || preview.error} />}
      <div className="stats stats-3">
        {[invoices, pending, invoices.filter(i => i.paidAt && !i.voided)].map((rows, i) => (
          <div key={i} className="stat">
            <div className="stat-label">{[f.invoiceTitle, pendingText, f.status.paid][i]} · {rows.length}</div>
            {Array.from(new Set(rows.map(row => row.currency))).map(cur => (
              <div className="stat-value" key={cur}>{fmt(rows.filter(row => row.currency === cur).reduce((sum, row) => sum + row.amount, 0), cur)}</div>
            ))}
            {!rows.length && <div className="stat-value">—</div>}
          </div>
        ))}
      </div>
      <Card flush>
        {!invoices.length ? <EmptyState /> : <div className="table-wrap fin-scroll">
          <table className="table finance-records">
            <thead><tr><th>{t('Нэхэмжлэх', 'Invoice', '청구서')}</th><th>{f.colDesc}</th><th className="num">{f.colAmount}</th><th>{t('Төлөв','Status','상태')}</th><th>{f.payRef}</th></tr></thead>
            <tbody>{invoices.map(i => <tr key={i.id}>
              <td className="invoice-identity"><strong>{i.email || i.reference}</strong><div className="muted small">{i.email && i.reference}{i.dealId ? ' · CRM #' + i.dealId : ''}</div><div className="muted small">{new Date(i.createdAt).toLocaleDateString()}</div></td><td data-label={f.colDesc}>{i.description}<div className="muted small">{isBank(i) ? bank : 'QPay'}</div></td>
              <td data-label={f.colAmount} className="num">{fmt(i.amount, i.currency)}</td>
              <td data-label={f.colStatus}>{i.voided ? voidText : i.paidAt ? <><strong className="finance-paid">✓ {f.status.paid}</strong><div className="muted small">{new Date(i.paidAt).toLocaleString()}</div>{i.progressPending && <div>
                {t('Үе шат шинэчлэгдээгүй', 'Stage update pending', '단계 업데이트 대기')}
                {canMatch(i.currency) && <button type="button" disabled={retry.isPending} onClick={() => retry.mutate(i.id)}>{t('Дахин оролдох', 'Retry', '재시도')}</button>}
              </div>}</> : <><strong className="finance-open">{status(i)}</strong><div className="muted small">{i.dueOn}</div></>}</td>
              <td data-label={f.payRef}>{mode === 'bank' && !i.paidAt && i.dealId && canMatch(i.currency) &&
                <button type="button" className="btn btn-sm" disabled={reissue.isPending} onClick={() => {
                  if (window.confirm(i.reference + '\n' + t('Нэхэмжлэхийг цуцлах уу? Төлбөр төлөх шаардлагатай хэвээр бол шинэ нэхэмжлэх үүснэ.', 'Cancel this invoice? A replacement will be issued if the fee is still due.', '청구서를 취소할까요? 미납 시 재발행됩니다.'))) reissue.mutate(i.id);
                }}>{t('Цуцалж шинэчлэх', 'Cancel and refresh', '취소 후 갱신')}</button>}
                {i.contractPending ? t('Гэрээ баталгаажихыг хүлээж байна', 'Awaiting contract confirmation', '계약 확인 대기') : !i.paidAt && canMatch(i.currency) ? (
                <details className="finance-match">
                  <summary>{t('Хуулгатай тулгах', 'Match statement', '입금 확인')}</summary>
                  <form className="stack" onSubmit={e => {
                    e.preventDefault();
                    const fields = new FormData(e.currentTarget);
                    confirm.mutate({ id: i.id, receipt: {
                      transaction: String(fields.get('transaction')).trim(), amount: i.amount,
                      paidOn: String(fields.get('paidOn')),
                    } });
                  }}>
                    <small className="muted">{i.transfer ? i.transfer.bank + ' · ' + i.transfer.account : t('Зөвхөн банкны шилжүүлэг', 'Bank transfers only', '계좌 이체만 해당')}</small>
                    <label>{t('Банкны гүйлгээний дугаар', 'Bank transaction ID', '은행 거래 번호')}
                      <input required name="transaction" autoComplete="off" maxLength={48} pattern="[A-Za-z0-9_\-]{1,48}" />
                    </label>
                    <label>{t('Орсон огноо', 'Deposit date', '입금일')}
                      <input required type="date" name="paidOn"
                        min={branchToday(i.currency === 'KRW' ? 'kr' : 'mn', new Date(i.createdAt))}
                        max={branchToday(i.currency === 'KRW' ? 'kr' : 'mn')}
                        defaultValue={branchToday(i.currency === 'KRW' ? 'kr' : 'mn')} />
                    </label>
                    <button className="btn btn-primary" disabled={confirm.isPending}>
                      {fmt(i.amount, i.currency)} · {t('Орлого батлах', 'Confirm deposit', '입금 확정')}
                    </button>
                  </form>
                </details>
              ) : i.paymentId || '—'}{i.ledgerId && <div className="muted small">{f.rep.cash} #{i.ledgerId} · {i.bookedOn}</div>}{i.mockReceipt && <small>{i.mockReceipt}</small>}</td>
            </tr>)}</tbody>
          </table>
        </div>}
      </Card>
      {!!proofs?.length && branch !== 'MNT' && <Card title={t('Сургуульд шилжүүлсэн баримт · KRW', 'School transfer receipts · KRW', '학교 이체 영수증 · KRW')}>
        {proofs.map(p => <div className="row" key={p.id} style={{ gap: 12, flexWrap: 'wrap' }}>
          <span>{p.email} · {new Date(p.createdAt).toLocaleDateString()} · {p.purpose === 'dorm' ? t('Дотуур байр','Dorm','기숙사') : t('Сургалт','Tuition','등록금')} · {fmt(p.amount, 'KRW')}</span>
          <button className="btn" onClick={() => preview.mutate(p.id)}>{t('Баримт үзэх','View receipt','영수증 보기')}</button>
          {p.status === 'pending' && canMatch('KRW') ? <>
            <button disabled={review.isPending} className="btn btn-primary" onClick={() => review.mutate({id:p.id,status:'approved'})}>{t('Батлах','Approve','승인')}</button>
            <button disabled={review.isPending} className="btn" onClick={() => review.mutate({id:p.id,status:'rejected'})}>{t('Буцаах','Return','반려')}</button>
          </> : <strong>{p.status === 'approved' ? f.status.approved : p.status === 'rejected' ? t('Буцаасан','Returned','반려됨') : f.proofTitle}</strong>}
        </div>)}
      </Card>}
    </div>
  );
}
