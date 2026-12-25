// The universities' exam fees by degree (the Seoul team's sheet, page 전형료). A manager brings them over from the
// spreadsheet's Excel file and corrects them here. Our own fee is the contract's (Settings → Prices): the list's service
// column is kept only to show beside a school the contract has no price for.
import { useMemo, useState } from 'react';
import { useMutation, useQueries, useQueryClient } from '@tanstack/react-query';
import { FileUp, Plus, Trash2 } from 'lucide-react';
import { api } from '../api';
import { useT } from '../i18n';
import { usePortal } from '../lib';
import { usePriceList, type PriceList } from '../sheetLines';
import { readPrices } from '../sheetCompare';
import { readXlsx } from '../xlsxRead';
import { universityKey } from '../university';
import { guessSchool } from '../../shared/schoolKo';
import { D } from '../../shared/sheetTabs';
import { isOtherOption } from '../../shared/fieldmeta';
import type { SheetPrice } from '../../shared/sheetMoney';
import { SettingLines } from './SettingLines';
import { Callout, ErrorBox, Modal, Skeleton, useToast } from './ui';

const words = {
  mn: { title: 'Шалгалтын хураамж', what: 'Сургуулийн шалгалтын хураамжийг эндээс авна. Нүдэнд гараар бичсэн дүн хэвээр үлдэнэ.', ours: 'Манай хураамж', from: 'Excel файлаас авах', fromHint: 'Google Sheet → Файл → Татах → Microsoft Excel (.xlsx). Файл таны компьютерээс гарахгүй.',
    ko: 'Хүснэгт дэх нэр', school: 'Манай жагсаалт', exam: 'Шалгалтын хураамж', ug: 'Коллеж, бакалавр', grad: 'Магистр, доктор', pick: 'Сонгоно уу', add: 'Сургууль нэмэх', save: 'Хадгалах', saved: 'Хадгаллаа',
    oursHint: 'Гэрээнийхтэй ижил: «Тохиргоо → Үнэ» болон доорх дүрмээр бодогдоно.', noPage: 'Энэ файлд 전형료 хуудас алга.', unmatched: (n: number) => `${n} сургуулийг манай жагсаалттай холбоогүй. Холбоогүй мөр хадгалагдахгүй.`, onlyOpen: 'Зөвхөн холбоогүйг харах', all: 'Бүгдийг харах', bad: 'Файлыг уншиж чадсангүй. .xlsx эсэхийг шалгана уу.', del: 'Хасах', dup: 'Нэг сургууль хоёр удаа байна: ' },
  en: { title: 'Exam fees', what: 'The payments tab takes the universities\' exam fees from here. An amount typed in a cell stays.', ours: 'Our fee', from: 'Take from an Excel file', fromHint: 'Google Sheet → File → Download → Microsoft Excel (.xlsx). The file does not leave your computer.',
    ko: 'Name in the sheet', school: 'Our list', exam: 'Exam fee', ug: 'College, bachelor', grad: 'Master, doctor', pick: 'Choose', add: 'Add a university', save: 'Save', saved: 'Saved',
    oursHint: 'The same as in the contract: worked out from Settings → Prices and the rules below.', noPage: 'This file has no 전형료 page.', unmatched: (n: number) => `${n} universities are not linked to our list. Rows without a link are not saved.`, onlyOpen: 'Show only those', all: 'Show all', bad: 'The file could not be read. Check that it is an .xlsx file.', del: 'Remove', dup: 'The same university twice: ' },
  ko: { title: '전형료', what: '학교 전형료를 이 목록에서 가져옵니다. 직접 입력한 금액은 그대로 유지됩니다.', ours: '서비스비용', from: 'Excel 파일에서 가져오기', fromHint: 'Google 시트 → 파일 → 다운로드 → Microsoft Excel(.xlsx). 파일은 컴퓨터 밖으로 나가지 않습니다.',
    ko: '시트의 이름', school: '우리 목록', exam: '전형료', ug: '전문대·학사', grad: '석사·박사', pick: '선택', add: '학교 추가', save: '저장', saved: '저장했습니다',
    oursHint: '계약서와 같습니다: 설정 → 가격과 아래 규칙으로 계산됩니다.', noPage: '이 파일에는 전형료 시트가 없습니다.', unmatched: (n: number) => `${n}개 학교가 연결되지 않았습니다. 연결되지 않은 행은 저장되지 않습니다.`, onlyOpen: '연결 안 된 것만', all: '모두 보기', bad: '파일을 읽을 수 없습니다. .xlsx 파일인지 확인하세요.', del: '삭제', dup: '같은 학교가 두 번 있습니다: ' },
};

type Line = Omit<SheetPrice, 'name'> & { id: number };
const AMOUNTS = ['examUg', 'examGrad'] as const;
let nextId = 1;

/** The universities a Seoul deal can choose, each once (every slot has a list of its own), with their id per slot. */
export function useDealSchools(on: boolean) {
  const portal = usePortal().data;
  const ids = D.schools.map((c) => portal?.fields['2']?.[c]?.iblockId);
  const lists = useQueries({ queries: ids.map((id) => ({ queryKey: ['list-options', id], enabled: on && !!id, staleTime: 3600_000, queryFn: () => api.get<{ id: string; value: string }[]>(`/api/list-options/${id}`) })) });
  const stamp = lists.map((q) => q.dataUpdatedAt).join();
  return useMemo(() => {
    const names = new Map<string, string>();
    const slots = lists.map((q) => new Map((q.data || []).filter((o) => !isOtherOption(o.value)).map((o) => { const key = universityKey(o.value); if (!names.has(key)) names.set(key, o.value.trim()); return [key, String(o.id)] as const; })));
    return { slots, names, options: [...names].map(([key, name]) => ({ key, name })).sort((a, b) => a.name.localeCompare(b.name)) };
  }, [stamp]); // eslint-disable-line react-hooks/exhaustive-deps
}

export function PriceListDialog({ onClose }: { onClose: () => void }) {
  const { lang } = useT();
  const w = words[lang];
  const list = usePriceList(true);
  return (
    <>{list.data ? <Editor list={list.data} onClose={onClose} /> : <Modal title={w.title} onClose={onClose} size="xl">{list.error ? <ErrorBox error={list.error} /> : <Skeleton lines={6} />}</Modal>}</>
  );
}

function Editor({ list, onClose }: { list: PriceList; onClose: () => void }) {
  const { t, lang } = useT();
  const w = words[lang];
  const toast = useToast();
  const qc = useQueryClient();
  const schools = useDealSchools(true);
  const [lines, setLines] = useState<Line[]>(() => list.prices.map((p) => ({ ...p, id: nextId++ })));
  const [open, setOpen] = useState(false);
  const [error, setError] = useState('');
  const loose = lines.filter((l) => !l.key);
  const twice = lines.find((l, i) => l.key && lines.findIndex((x) => x.key === l.key) !== i);
  const save = useMutation({
    mutationFn: () => api.put('/api/sheet-prices', { prices: lines.filter((l) => l.key).map(({ id: _, ...l }) => ({ ...l, name: schools.names.get(l.key) || list.prices.find((p) => p.key === l.key)?.name || l.key })) }),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['sheet-prices'] }); toast(w.saved); onClose(); },
  });
  const read = async (f?: File) => {
    if (!f) return;
    setError('');
    try {
      const found = readPrices(readXlsx(new Uint8Array(await f.arrayBuffer())));
      if (!found.length) { setError(w.noPage); return; }
      const known = new Map(lines.filter((l) => l.nameKo && l.key).map((l) => [l.nameKo, l.key]));
      const got = found.map((p): Line => ({ ...p, id: nextId++, key: known.get(p.nameKo) || guessSchool(p.nameKo, schools.options) }));
      setLines([...got, ...lines.filter((l) => !got.some((g) => (g.key && g.key === l.key) || g.nameKo === l.nameKo))]);
      setOpen(got.some((g) => !g.key));
    } catch { setError(w.bad); }
  };
  const set = (id: number, c: Partial<Line>) => setLines((s) => s.map((l) => (l.id === id ? { ...l, ...c } : l)));
  const amount = (v: string) => { const n = Number(v.replace(/[,\s]/g, '')); return v.trim() === '' || Number.isNaN(n) || n < 0 ? null : n; };
  const box = (label: string, v: number | null, on: (n: number | null) => void) => <input className="input-num" inputMode="numeric" aria-label={label} defaultValue={v === null ? '' : v.toLocaleString('en-US')} onBlur={(e) => { const n = amount(e.target.value); on(n); e.target.value = n === null ? '' : n.toLocaleString('en-US'); }} />;
  return (
    <Modal title={w.title} onClose={onClose} size="xl" footer={<><button className="btn" onClick={onClose}>{t.cancel}</button>
      <button className="btn btn-primary" disabled={save.isPending || !!twice} onClick={() => save.mutate()}>{w.save}</button></>}>
      <div className="stack price-dialog">
        <p className="muted">{w.what}</p>
        <div className="row-actions">
          <label className="btn"><FileUp size={15} /> {w.from}<input type="file" accept=".xlsx" hidden onChange={(e) => { void read(e.target.files?.[0]); e.target.value = ''; }} /></label>
          <span className="muted small">{w.fromHint}</span>
        </div>
        {error && <Callout tone="danger">{error}</Callout>}
        {loose.length > 0 && <Callout tone="warning">{w.unmatched(loose.length)} <button className="link-btn" onClick={() => setOpen(!open)}>{open ? w.all : w.onlyOpen}</button></Callout>}
        {twice && <Callout tone="danger">{w.dup}{schools.names.get(twice.key)}</Callout>}
        {!!save.error && <ErrorBox error={save.error} />}
        {lines.length > 0 && <div className="table-scroll price-list"><table className="table">
          <thead><tr><th rowSpan={2}>{w.ko}</th><th rowSpan={2}>{w.school}</th><th colSpan={2}>{w.exam}</th><th rowSpan={2} /></tr>
            <tr><th>{w.ug}</th><th>{w.grad}</th></tr></thead>
          <tbody>{lines.filter((l) => !open || !l.key).map((l) => (
            <tr key={l.id}>
              <td><input aria-label={w.ko} value={l.nameKo} onChange={(e) => set(l.id, { nameKo: e.target.value })} /></td>
              <td><select aria-label={w.school} value={l.key} onChange={(e) => set(l.id, { key: e.target.value })}><option value="">{w.pick}</option>
                {l.key && !schools.names.has(l.key) && <option value={l.key}>{list.prices.find((p) => p.key === l.key)?.name || l.key}</option>}
                {schools.options.map((o) => <option key={o.key} value={o.key}>{o.name}</option>)}</select></td>
              {AMOUNTS.map((a) => <td key={a}>{box(`${w.exam}, ${a.endsWith('Ug') ? w.ug : w.grad}`, l[a], (n) => set(l.id, { [a]: n }))}</td>)}
              <td><button className="icon-btn icon-btn-sm" onClick={() => setLines((s) => s.filter((x) => x.id !== l.id))} title={w.del} aria-label={w.del}><Trash2 size={14} /></button></td>
            </tr>))}</tbody>
        </table></div>}
        <div><button className="btn btn-sm" onClick={() => { setOpen(false); setLines([{ id: nextId++, key: '', nameKo: '', examUg: null, examGrad: null, serviceUg: null, serviceGrad: null }, ...lines]); }}><Plus size={14} /> {w.add}</button></div>
        <section className="price-ours"><b>{w.ours}</b><p className="muted small">{w.oursHint}</p>
          <SettingLines keys={['fees.kr.missing_price', 'fees.kr.free_step', 'fees.kr.full_price', 'fees.kr.full_again', 'fees.kr.cancelled']} /></section>
      </div>
    </Modal>
  );
}
