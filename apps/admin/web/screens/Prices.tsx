// Settings → Prices: what each programme's students pay us. D2 Korea has its school list (components/SchoolPrices.tsx).
// The others have the registration fee our app puts into the contract at 4.1 (backend crm/prices.go), and D2 Mongolia
// and D4 the agency fee's packages (crm/packages.go): one simple list each, where a row opens a small pop-up.
import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { AgencyPriceRow, PriceRow, PriceTable } from '@eduline/api';
import { api } from '../api';
import { money } from '../lib';
import { usePrices } from '../pricesText';
import { SchoolPrices } from '../components/SchoolPrices';
import { SettingLines } from '../components/SettingLines';
import { useDiscountText } from '../discountText';
import { Skeleton, ErrorBox, EmptyState, Modal, useToast, Card, Callout } from '../components/ui';

type Cat = 3 | 5 | 7 | 9;

/** What the student pays on a row: the price less its discount. */
const net = (r: PriceRow) => Math.round(r.price * (1 - r.discount / 100));
const rowName = (r: PriceRow) => r.feeTypeName || `#${r.feeType ?? ''}`;
const fee = (row: PriceRow, currency: string, free: string) => (row.price === 0 ? free : money(`${row.price}|${currency}`));

export function PricesScreen() {
  const p = usePrices();
  const [cat, setCat] = useState<Cat>(9);
  return (
    <div className="stack-lg">
      <p className="page-sub">{p.intro}</p>
      <div className="tabs" role="tablist">
        {([9, 7, 5, 3] as Cat[]).map((c) => (
          <button key={c} role="tab" aria-selected={cat === c} onClick={() => setCat(c)}>{c === 9 ? p.korea : c === 7 ? p.mongolia : c === 5 ? p.language : p.academy}</button>
        ))}
      </div>
      {cat === 9 ? <SchoolPrices /> : <FeeTypes key={cat} cat={cat} />}
    </div>
  );
}

function FeeTypes({ cat }: { cat: Exclude<Cat, 9> }) {
  const p = usePrices();
  const d = useDiscountText();
  const [edit, setEdit] = useState<PriceRow | null>(null);
  const q = useQuery({ queryKey: ['prices', cat], queryFn: () => api.get<PriceTable>(`/api/prices?categoryId=${cat}`) });
  const rows = useMemo(() => [...(q.data?.rows || [])].sort((a, b) => a.feeTypeName.localeCompare(b.feeTypeName)), [q.data]);
  const currency = q.data?.currency || 'MNT';
  return (
    <>
      {cat === 3 && <Callout>{p.academyNote}</Callout>}
      <Card title={d.title}><SettingLines keys={[`fees.discount.${cat === 7 ? 'd2mn' : cat === 5 ? 'd4mn' : 'surgalt'}`]} hints /></Card>
      {q.isLoading ? <Skeleton lines={6} /> : q.error ? <ErrorBox error={q.error} /> : (
        <Card title={cat === 3 ? p.classType : p.regFee} count={rows.length} flush>
          {rows.length === 0 ? <EmptyState title={p.empty} /> : (
            <div className="table-scroll"><table className="table">
              <thead><tr><th>{cat === 3 ? p.classType : p.feeType}</th><th>{p.fee}</th><th>{p.discount}</th><th>{p.pays}</th><th /></tr></thead>
              <tbody>
                {rows.map((r) => (
                  <tr key={r.id}>
                    <td>{rowName(r)}</td><td>{fee(r, currency, p.free)}</td><td>{r.discount ? `${r.discount}%` : '-'}</td><td><b>{fee({ ...r, price: net(r) }, currency, p.free)}</b></td>
                    <td><button className="btn btn-ghost btn-sm" onClick={() => setEdit(r)}>{p.editTitle}</button></td>
                  </tr>
                ))}
              </tbody>
            </table></div>
          )}
        </Card>
      )}
      {edit && <EditPrice row={edit} cat={cat} currency={currency} onClose={() => setEdit(null)} />}
      {cat !== 3 && <AgencyPrices et={cat === 7 ? 1046 : 1042} />}
    </>
  );
}

/** A package's name without the amount at its end: "2 сургууль - 385,000₮" → "2 сургууль". */
const bare = (label: string) => label.replace(/\s*-\s*[\d,. ]+₮\s*$/, '');

function EditPrice({ row, cat, currency, onClose }: { row: PriceRow; cat: Exclude<Cat, 9>; currency: string; onClose: () => void }) {
  const p = usePrices();
  const toast = useToast();
  const qc = useQueryClient();
  const [price, setPrice] = useState(String(row.price));
  const [discount, setDiscount] = useState(String(row.discount));
  const named = cat !== 3;
  const [title, setTitle] = useState(bare(row.feeTypeName));
  const save = useMutation({
    mutationFn: () => api.patch(`/api/prices/${row.id}`, { price: Number(price), discount: Number(discount), ...(named && title.trim() !== bare(row.feeTypeName) && { name: title.trim() }) }),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['portal'] }); qc.invalidateQueries({ queryKey: ['prices'] }); toast(p.saved); onClose(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const ok = price !== '' && Number(price) >= 0 && (!named || !!title.trim()) && discount !== '' && Number(discount) >= 0 && Number(discount) <= 100;
  return (
    <Modal title={`${p.editTitle}: ${rowName(row)}`} size="sm" onClose={onClose} footer={<>
      <button className="btn" onClick={onClose}>{p.cancel}</button>
      <button className="btn btn-primary" disabled={!ok || save.isPending} onClick={() => save.mutate()}>{p.save}</button></>}>
      <div className="stack">
        {named && <label className="form-row"><span className="form-label">{p.packageName}</span>
          <input value={title} maxLength={120} onChange={(e) => setTitle(e.target.value)} /></label>}
        <label className="form-row"><span className="form-label">{p.fee} ({currency})</span>
          <input type="number" min={0} step={1000} value={price} onChange={(e) => setPrice(e.target.value)} autoFocus /></label>
        <label className="form-row"><span className="form-label">{p.discount}</span>
          <input type="number" min={0} max={100} value={discount} onChange={(e) => setDiscount(e.target.value)} /></label>
        {ok && <p>{p.pays}: <b>{fee({ ...row, price: net({ ...row, price: Number(price), discount: Number(discount) }) }, currency, p.free)}</b></p>}
        <p className="muted small">{p.fromNow}</p>
        {row.updatedBy && <p className="muted small">{p.changedBy(row.updatedBy, new Date(row.updatedAt).toLocaleString())}</p>}
      </div>
    </Modal>
  );
}

/** The agency fee's packages (зуучлалын төлбөр) of D2 Mongolia (1046) or D4 (1042). */
function AgencyPrices({ et }: { et: number }) {
  const p = usePrices();
  const [edit, setEdit] = useState<AgencyPriceRow | null>(null);
  const q = useQuery({ queryKey: ['agency-prices'], queryFn: () => api.get<AgencyPriceRow[]>('/api/agency-prices') });
  if (q.isLoading) return <Skeleton lines={4} />;
  if (q.error) return <ErrorBox error={q.error} onRetry={() => q.refetch()} />;
  const rows = q.data!.filter((r) => r.entityTypeId === et);
  return (
    <Card title={p.agencyFee} count={rows.length} flush>
      <p className="muted small card-note">{et === 1046 ? p.agencyWhenMn : p.agencyWhenD4}</p>
      <div className="table-scroll"><table className="table">
        <thead><tr><th>{p.packageName}</th><th>{p.pays}</th><th /></tr></thead>
        <tbody>{rows.map((r) => (
          <tr key={r.optionId}><td>{r.name}</td><td><b>{r.amount === 0 ? p.free : money(`${r.amount}|MNT`)}</b></td>
            <td><button className="btn btn-ghost btn-sm" aria-label={`${p.editTitle}: ${r.name}`} onClick={() => setEdit(r)}>{p.editTitle}</button></td></tr>
        ))}</tbody>
      </table></div>
      <div className="card-note"><SettingLines keys={['times.agency_fee_days']} /></div>
      {edit && <EditAgency row={edit} onClose={() => setEdit(null)} />}
    </Card>
  );
}

function EditAgency({ row, onClose }: { row: AgencyPriceRow; onClose: () => void }) {
  const p = usePrices();
  const toast = useToast();
  const qc = useQueryClient();
  const [name, setName] = useState(row.name);
  const [amount, setAmount] = useState(String(row.amount));
  const save = useMutation({
    mutationFn: () => api.patch(`/api/agency-prices/${row.optionId}`, { name: name.trim(), amount: Number(amount) }),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['agency-prices'] }); qc.invalidateQueries({ queryKey: ['portal'] }); toast(p.saved); onClose(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const ok = !!name.trim() && /^\d+$/.test(amount.trim());
  // The normal price is written in the contract's own text (templates 61 and 55), not filled in
  const inContract = (row.optionId === 2585 || row.optionId === 1991) && ok && Number(amount) !== row.amount;
  return (
    <Modal title={`${p.editTitle}: ${row.name}`} size="sm" onClose={onClose} footer={<>
      <button className="btn" onClick={onClose}>{p.cancel}</button>
      <button className="btn btn-primary" disabled={!ok || save.isPending} onClick={() => save.mutate()}>{p.save}</button></>}>
      <div className="stack">
        <label className="form-row"><span className="form-label">{p.packageName}</span><input value={name} maxLength={120} onChange={(e) => setName(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{p.pays} (₮)</span><input inputMode="numeric" autoFocus value={amount} onChange={(e) => setAmount(e.target.value)} /></label>
        {inContract && <Callout tone="warning">{p.contractSays(money(`${row.amount}|MNT`))}</Callout>}
        <p className="muted small">{p.fromNow}</p>
        {row.updatedBy && <p className="muted small">{p.changedBy(row.updatedBy, new Date(row.updatedAt).toLocaleString())}</p>}
      </div>
    </Modal>
  );
}
