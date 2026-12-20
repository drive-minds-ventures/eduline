// Settings → Prices: the D2 registration fee our app puts into the contract at 4.1 (backend crm/prices.go).
// One simple list per pipeline; a row opens a small pop-up to change it.
import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Plus, Search } from 'lucide-react';
import type { PriceRow, PriceTable } from '@eduline/api';
import { api } from '../api';
import { money } from '../lib';
import { usePrices } from '../pricesText';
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
  const [adding, setAdding] = useState(false);
  const q = useQuery({ queryKey: ['prices', cat], queryFn: () => api.get<PriceTable>(`/api/prices?categoryId=${cat}`) });
  const rows = useMemo(() => {
    const all = q.data?.rows || [];
    const s = find.trim().toLowerCase();
    const shown = s ? all.filter((r) => r.schoolName.toLowerCase().includes(s)) : all;
    return [...shown].sort((a, b) => (a.schoolName || a.feeTypeName).localeCompare(b.schoolName || b.feeTypeName) || a.programName.localeCompare(b.programName));
  }, [q.data, find]);
  const currency = q.data?.currency || (cat === 9 ? 'KRW' : 'MNT');

  return (
    <div className="stack-lg">
      <p className="page-sub">{p.intro}</p>
      <div className="tabs" role="tablist">
        {([9, 7, 5, 3] as Cat[]).map((c) => (
          <button key={c} role="tab" aria-selected={cat === c} onClick={() => { setCat(c); setFind(''); }}>{c === 9 ? p.korea : c === 7 ? p.mongolia : c === 5 ? p.language : p.academy}</button>
        ))}
      </div>
      <Callout>{cat === 9 ? p.halfNote : cat === 7 ? p.mnNote : cat === 5 ? p.languageNote : p.academyNote}</Callout>
      {q.isLoading ? <Skeleton lines={6} /> : q.error ? <ErrorBox error={q.error} /> : (
        <Card
          title={cat === 9 ? p.school : cat === 3 ? p.classType : p.feeType}
          count={q.data!.rows.length}
          flush
          actions={cat === 9 && (
            <div className="row-actions">
              <label className="students-find">
                <Search size={16} aria-hidden />
                <input type="search" value={find} onChange={(e) => setFind(e.target.value)} placeholder={p.find} aria-label={p.find} />
              </label>
              <button className="btn btn-primary btn-sm" onClick={() => setAdding(true)}><Plus size={15} /> {p.add}</button>
            </div>
          )}
        >
          {rows.length === 0 ? <EmptyState title={find ? p.noMatch : p.empty} /> : (
            <table className="table">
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
                      : <><td>{rowName(r, 7)}</td><td>{fee(r, currency, p.free)}</td><td>{r.discount ? `${r.discount}%` : '—'}</td><td><b>{fee({ ...r, price: net(r) }, currency, p.free)}</b></td></>}
                    <td><button className="btn btn-ghost btn-sm" onClick={() => setEdit(r)}>{p.editTitle}</button></td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Card>
      )}
      {edit && <EditPrice row={edit} cat={cat} currency={currency} onClose={() => setEdit(null)} />}
      {adding && q.data && <AddPrice table={q.data} onClose={() => setAdding(false)} />}
    </div>
  );
}

function EditPrice({ row, cat, currency, onClose }: { row: PriceRow; cat: Cat; currency: string; onClose: () => void }) {
  const p = usePrices();
  const toast = useToast();
  const qc = useQueryClient();
  const [price, setPrice] = useState(String(row.price));
  const [discount, setDiscount] = useState(String(row.discount));
  const [confirm, setConfirm] = useState(false);
  const done = (msg: string) => { qc.invalidateQueries({ queryKey: ['prices'] }); toast(msg); onClose(); };
  const save = useMutation({
    mutationFn: () => api.patch(`/api/prices/${row.id}`, cat !== 9 ? { price: Number(price), discount: Number(discount) } : { price: Number(price) }),
    onSuccess: () => done(p.saved),
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const remove = useMutation({
    mutationFn: () => api.del(`/api/prices/${row.id}`),
    onSuccess: () => done(p.removed),
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const name = rowName(row, cat);
  const ok = price !== '' && Number(price) >= 0 && (cat === 9 || (discount !== '' && Number(discount) >= 0 && Number(discount) <= 100));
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
          <label className="form-row"><span className="form-label">{p.fee} ({currency})</span>
            <input type="number" min={0} step={1000} value={price} onChange={(e) => setPrice(e.target.value)} autoFocus />
          </label>
          {cat !== 9 && (
            <label className="form-row"><span className="form-label">{p.discount}</span>
              <input type="number" min={0} max={100} value={discount} onChange={(e) => setDiscount(e.target.value)} />
            </label>
          )}
          {row.updatedBy && <p className="muted small">{p.changedBy(row.updatedBy, new Date(row.updatedAt).toLocaleString())}</p>}
        </div>
      )}
    </Modal>
  );
}

function AddPrice({ table, onClose }: { table: PriceTable; onClose: () => void }) {
  const p = usePrices();
  const toast = useToast();
  const qc = useQueryClient();
  const [school, setSchool] = useState('');
  const [program, setProgram] = useState('*');
  const [price, setPrice] = useState('300000');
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
        </label>
      </div>
    </Modal>
  );
}
