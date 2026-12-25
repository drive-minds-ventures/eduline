// Settings → Prices: what each programme's students pay us. The registration fee our app puts into the contract at 4.1
// (backend crm/prices.go), and for D2 Mongolia and D4 the agency fee's packages (crm/packages.go). One simple list per
// programme; a row opens a small pop-up to change it.
import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Plus, Search } from 'lucide-react';
import type { AgencyPriceRow, PriceRow, PriceTable } from '@eduline/api';
import { api } from '../api';
import { money } from '../lib';
import { usePrices } from '../pricesText';
import { usePriceList } from '../sheetLines';
import { universityKey } from '../university';
import { isOtherOption } from '../../shared/fieldmeta';
import { SettingLines } from '../components/SettingLines';
import { useDiscountText } from '../discountText';
import { Skeleton, ErrorBox, EmptyState, Modal, useToast, Card, Callout } from '../components/ui';

type Cat = 3 | 5 | 7 | 9;

/** What the student pays on a row: the price less its discount. */
const net = (r: PriceRow) => Math.round(r.price * (1 - r.discount / 100));
const rowName = (r: PriceRow, cat: Cat) => (cat === 9 ? r.schoolName || `#${r.schoolIds[0] ?? ''}` : r.feeTypeName || `#${r.feeType ?? ''}`);
const programOf = (r: PriceRow, any: string) => (r.program === '*' ? any : r.programName || r.program);
const fee = (row: PriceRow, currency: string, free: string) => (row.price === 0 ? free : money(`${row.price}|${currency}`));

export function PricesScreen() {
  const p = usePrices();
  const [cat, setCat] = useState<Cat>(9);
  const [find, setFind] = useState('');
  const [edit, setEdit] = useState<PriceRow | null>(null);
  const [adding, setAdding] = useState<{ school?: string; program?: string; price?: number | null } | null>(null);
  const q = useQuery({ queryKey: ['prices', cat], queryFn: () => api.get<PriceTable>(`/api/prices?categoryId=${cat}`) });
  const rows = useMemo(() => {
    const all = q.data?.rows || [];
    const s = find.trim().toLowerCase();
    const shown = s ? all.filter((r) => r.schoolName.toLowerCase().includes(s)) : all;
    return [...shown].sort((a, b) => (a.schoolName || a.feeTypeName).localeCompare(b.schoolName || b.feeTypeName) || a.programName.localeCompare(b.programName));
  }, [q.data, find]);
  const d = useDiscountText();
  const currency = q.data?.currency || (cat === 9 ? 'KRW' : 'MNT');

  return (
    <div className="stack-lg">
      <p className="page-sub">{p.intro}</p>
      <div className="tabs" role="tablist">
        {([9, 7, 5, 3] as Cat[]).map((c) => (
          <button key={c} role="tab" aria-selected={cat === c} onClick={() => { setCat(c); setFind(''); }}>{c === 9 ? p.korea : c === 7 ? p.mongolia : c === 5 ? p.language : p.academy}</button>
        ))}
      </div>
      {cat === 9 ? <Card title={p.rulesTitle}><p className="muted small">{p.halfNote}</p>
        <SettingLines keys={['fees.kr.missing_price', 'fees.kr.free_step', 'fees.kr.full_price', 'fees.kr.full_again', 'fees.kr.cancelled']} /></Card>
        : cat === 3 && <Callout>{p.academyNote}</Callout>}
      <Card title={d.title}><SettingLines keys={[`fees.discount.${cat === 9 ? 'd2kr' : cat === 7 ? 'd2mn' : cat === 5 ? 'd4mn' : 'surgalt'}`]} hints /></Card>
      {q.isLoading ? <Skeleton lines={6} /> : q.error ? <ErrorBox error={q.error} /> : (
        <Card
          title={cat === 9 ? p.schoolPrices : cat === 3 ? p.classType : p.regFee}
          count={q.data!.rows.length}
          flush
          actions={cat === 9 && (
            <div className="row-actions">
              <label className="students-find">
                <Search size={16} aria-hidden />
                <input type="search" value={find} onChange={(e) => setFind(e.target.value)} placeholder={p.find} aria-label={p.find} />
              </label>
              <button className="btn btn-primary btn-sm" onClick={() => setAdding({})}><Plus size={15} /> {p.add}</button>
            </div>
          )}
        >
          {rows.length === 0 ? <EmptyState title={find ? p.noMatch : p.empty} /> : (
            <div className="table-scroll"><table className="table">
              <thead>
                <tr>
                  {cat === 9 ? <><th>{p.school}</th><th>{p.program}</th><th>{p.fee}</th></> : <><th>{cat === 3 ? p.classType : p.feeType}</th><th>{p.fee}</th><th>{p.discount}</th><th>{p.pays}</th></>}
                  <th />
                </tr>
              </thead>
              <tbody>
                {rows.map((r) => (
                  <tr key={r.id}>
                    {cat === 9
                      ? <><td>{rowName(r, 9)}</td><td>{programOf(r, p.anyProgram)}</td><td>{fee(r, currency, p.free)}</td></>
                      : <><td>{rowName(r, 7)}</td><td>{fee(r, currency, p.free)}</td><td>{r.discount ? `${r.discount}%` : '-'}</td><td><b>{fee({ ...r, price: net(r) }, currency, p.free)}</b></td></>}
                    <td><button className="btn btn-ghost btn-sm" onClick={() => setEdit(r)}>{p.editTitle}</button></td>
                  </tr>
                ))}
              </tbody>
            </table></div>
          )}
        </Card>
      )}
      {edit && <EditPrice row={edit} cat={cat} currency={currency} onClose={() => setEdit(null)} />}
      {cat === 9 && q.data && <Missing table={q.data} onAdd={setAdding} />}
      {(cat === 7 || cat === 5) && <AgencyPrices et={cat === 7 ? 1046 : 1042} />}
      {adding && q.data && <AddPrice table={q.data} start={adding} onClose={() => setAdding(null)} />}
    </div>
  );
}

/** A package's name without the amount at its end: "2 сургууль - 385,000₮" → "2 сургууль". */
const bare = (label: string) => label.replace(/\s*-\s*[\d,. ]+₮\s*$/, '');

function EditPrice({ row, cat, currency, onClose }: { row: PriceRow; cat: Cat; currency: string; onClose: () => void }) {
  const p = usePrices();
  const toast = useToast();
  const qc = useQueryClient();
  const [price, setPrice] = useState(String(row.price));
  const [discount, setDiscount] = useState(String(row.discount));
  const named = cat === 5 || cat === 7;
  const [title, setTitle] = useState(bare(row.feeTypeName));
  const [confirm, setConfirm] = useState(false);
  const done = (msg: string) => { qc.invalidateQueries({ queryKey: ['prices'] }); toast(msg); onClose(); };
  const save = useMutation({
    mutationFn: () => api.patch(`/api/prices/${row.id}`, cat !== 9 ? { price: Number(price), discount: Number(discount), ...(named && title.trim() !== bare(row.feeTypeName) && { name: title.trim() }) } : { price: Number(price) }),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['portal'] }); done(p.saved); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const remove = useMutation({
    mutationFn: () => api.del(`/api/prices/${row.id}`),
    onSuccess: () => done(p.removed),
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const name = rowName(row, cat);
  const ok = price !== '' && Number(price) >= 0 && (!named || !!title.trim()) && (cat === 9 || (discount !== '' && Number(discount) >= 0 && Number(discount) <= 100));
  return (
    <Modal
      title={`${p.editTitle}: ${name}`}
      size="sm"
      onClose={onClose}
      footer={confirm ? (
        <>
          <button className="btn" onClick={() => setConfirm(false)}>{p.cancel}</button>
          <button className="btn btn-danger" disabled={remove.isPending} onClick={() => remove.mutate()}>{p.remove}</button>
        </>
      ) : (
        <>
          {cat === 9 && <button className="btn btn-danger-soft" style={{ marginRight: 'auto' }} onClick={() => setConfirm(true)}>{p.remove}</button>}
          <button className="btn" onClick={onClose}>{p.cancel}</button>
          <button className="btn btn-primary" disabled={!ok || save.isPending} onClick={() => save.mutate()}>{p.save}</button>
        </>
      )}
    >
      {confirm ? <p>{p.removeConfirm(name)}</p> : (
        <div className="stack">
          {cat === 9 && <p className="muted small">{programOf(row, p.anyProgram)}</p>}
          {named && <label className="form-row"><span className="form-label">{p.packageName}</span>
            <input value={title} maxLength={120} onChange={(e) => setTitle(e.target.value)} /></label>}
          <label className="form-row"><span className="form-label">{p.fee} ({currency})</span>
            <input type="number" min={0} step={1000} value={price} onChange={(e) => setPrice(e.target.value)} autoFocus />
          </label>
          {cat !== 9 && (
            <label className="form-row"><span className="form-label">{p.discount}</span>
              <input type="number" min={0} max={100} value={discount} onChange={(e) => setDiscount(e.target.value)} />
            </label>
          )}
          {cat !== 9 && ok && <p>{p.pays}: <b>{fee({ ...row, price: net({ ...row, price: Number(price), discount: Number(discount) }) }, currency, p.free)}</b></p>}
          <p className="muted small">{p.fromNow}</p>
          {row.updatedBy && <p className="muted small">{p.changedBy(row.updatedBy, new Date(row.updatedAt).toLocaleString())}</p>}
        </div>
      )}
    </Modal>
  );
}

function AddPrice({ table, start, onClose }: { table: PriceTable; start: { school?: string; program?: string; price?: number | null }; onClose: () => void }) {
  const p = usePrices();
  const toast = useToast();
  const qc = useQueryClient();
  const [school, setSchool] = useState(start.school ?? '');
  const [program, setProgram] = useState(start.program ?? '*');
  const [price, setPrice] = useState(start.price === null || start.price === undefined ? '' : String(start.price));
  const schools = useMemo(() => [...(table.schools || [])].sort((a, b) => a.value.localeCompare(b.value)), [table.schools]);
  const add = useMutation({
    mutationFn: () => api.post('/api/prices', { categoryId: 9, schoolId: school, program, price: Number(price) }),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['prices'] }); toast(p.added); onClose(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const ok = school !== '' && price !== '' && Number(price) >= 0;
  return (
    <Modal
      title={p.addTitle}
      size="sm"
      onClose={onClose}
      footer={<>
        <button className="btn" onClick={onClose}>{p.cancel}</button>
        <button className="btn btn-primary" disabled={!ok || add.isPending} onClick={() => add.mutate()}>{p.save}</button>
      </>}
    >
      <div className="stack">
        <label className="form-row"><span className="form-label">{p.school}</span>
          <select value={school} onChange={(e) => setSchool(e.target.value)} autoFocus>
            <option value="">{p.pickSchool}</option>
            {schools.map((s) => <option key={s.id} value={s.id}>{s.value}</option>)}
          </select>
        </label>
        <label className="form-row"><span className="form-label">{p.program}</span>
          <select value={program} onChange={(e) => setProgram(e.target.value)}>
            <option value="*">{p.anyProgram}</option>
            {(table.programs || []).map((o) => <option key={o.id} value={o.id}>{o.value}</option>)}
          </select>
        </label>
        <label className="form-row"><span className="form-label">{p.fee} ({table.currency})</span>
          <input type="number" min={0} step={1000} value={price} onChange={(e) => setPrice(e.target.value)} />
          <span className="muted small">{p.zeroIsFree}</span>
        </label>
      </div>
    </Modal>
  );
}

// The degrees a Seoul student applies for; the other options of the list are rare.
const DEGREES = ['717', '719', '721'];

/** Schools the list has no price for: their contracts take the "missing price" setting. */
function Missing({ table, onAdd }: { table: PriceTable; onAdd: (x: { school: string; program: string; price: number | null }) => void }) {
  const p = usePrices();
  const sheet = usePriceList(true).data?.prices;
  const gaps = useMemo(() => {
    const names = new Map((table.programs || []).map((o) => [o.id, o.value]));
    const theirs = new Map((sheet || []).map((x) => [x.key, x]));
    return (table.schools || []).filter((s) => !isOtherOption(s.value)).flatMap((s) => DEGREES.filter((d) => names.has(d) && !table.rows.some((r) => r.schoolIds.includes(Number(s.id)) && (r.program === '*' || r.program === d)))
      .map((d) => { const x = theirs.get(universityKey(s.value)); return { school: s.id, name: s.value, program: d, programName: names.get(d) || d, price: (d === '717' ? x?.serviceUg : x?.serviceGrad) ?? null }; }))
      .sort((a, b) => a.name.localeCompare(b.name));
  }, [table, sheet]);
  if (!gaps.length) return null;
  return (
    <details className="price-gaps">
      <summary>{p.missing(gaps.length)}</summary>
      <p className="muted small">{p.missingHint}</p>
      <div className="table-scroll"><table className="table"><tbody>{gaps.map((g) => (
        <tr key={`${g.school}:${g.program}`}><td>{g.name}</td><td>{g.programName}</td>
          <td className="muted">{g.price !== null && p.inSheet(g.price === 0 ? p.free : money(`${g.price}|KRW`))}</td>
          <td><button className="btn btn-ghost btn-sm" onClick={() => onAdd(g)}>{p.addPrice}</button></td></tr>
      ))}</tbody></table></div>
    </details>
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
