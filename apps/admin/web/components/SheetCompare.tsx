// "Is our table the same as the Google Sheet?" A manager picks the sheet's Excel file; it is read in the browser and laid
// against the dashboard's own rows. Every difference is listed by student, and taking the sheet's value is one click.
import { useMemo, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { ArrowRight, FileUp } from 'lucide-react';
import { api } from '../api';
import { useT } from '../i18n';
import { useLocalState, useUsers, type Row } from '../lib';
import { changesFor, compare, readBook, sheetId, GENDER, type Pair, type SheetBook } from '../sheetCompare';
import { usePriceList, useLines, withLines } from '../sheetLines';
import { readXlsx } from '../xlsxRead';
import { D } from '../../shared/sheetTabs';
import { HIDE } from '../../shared/ownFields';
import type { Portal } from '../../shared/portal';
import { useDealSchools, PriceListDialog } from './SheetPrices';
import { useOpenRecord } from './RecordView';
import { Callout, Modal, Progress, Segmented, useToast } from './ui';

const words = {
  mn: { title: 'Google Sheet-тэй тулгах', what: 'Багийн хүснэгтийг Excel файлаар нь нээвэл манайхтай нүд бүрээр нь тулгана.', pick: 'Excel файл сонгох', hint: 'Google Sheet → Файл → Татах → Microsoft Excel (.xlsx). Файл таны компьютерээс гарахгүй.',
    bad: 'Энэ файлыг уншиж чадсангүй. "전체 등록" хуудастай .xlsx файл сонгоно уу.', prices: 'Эхлээд шалгалтын хураамжийн жагсаалтаа оруулна уу. Сургуулийн нэр, хураамжийг түүгээр тулгана.', openPrices: 'Жагсаалт нээх', people: 'Хүснэгт дэх зөвлөх хэн бэ?', nobody: 'Алгасах',
    same: 'Яг таарсан', differ: 'Зөрсөн', onlySheet: 'Манайд алга', onlyOurs: 'Хүснэгтэд алга', due: 'Нийт төлөх', got: 'Нийт орсон', sheet: 'Хүснэгт', ours: 'Манайх', take: 'Хүснэгтийн утгыг авах', takeAll: (n: number) => `Бүгдийг хүснэгтээс авах (${n})`,
    takeWhat: 'Сурагчийн картад өөр утга бичигдсэн байвал бөөнөөр нь солихгүй. Тэднийг нэг нэгээр нь шалгаад авна уу.', clash: 'Картад өөр утгатай', notRead: 'Ойлгоогүй нүд', link: 'Сурагчтай холбох', linkPick: 'Нэр эсвэл утас', add: 'Манайд бүртгэлгүй бол "Шинэ сурагч" товчоор нэмээд дахин тулгана уу.', hide: 'Хүснэгтээс нуух', hideAll: 'Бүгдийг нуух', hideWhat: 'Нуусан сурагч зөвхөн эдгээр хуудаснаас алга болно. Карт нь хэвээр үлдэнэ.',
    done: (n: number) => `${n} сурагчийг зассан`, failed: (n: number) => `${n} сурагчийг засаж чадсангүй`, none: 'Энд юу ч алга.', all: 'Бүх нүд таарч байна.', empty: 'хоосон', more: (n: number) => `Дараагийн ${n}` },
  en: { title: 'Compare with Google Sheet', what: 'Open the team’s sheet as an Excel file and every cell is compared with ours.', pick: 'Choose the Excel file', hint: 'Google Sheet → File → Download → Microsoft Excel (.xlsx). The file does not leave your computer.',
    bad: 'This file could not be read. Choose an .xlsx file with the page "전체 등록".', prices: 'Bring in the exam fee list first. Schools and fees are compared through it.', openPrices: 'Open the list', people: 'Who are the consultants in the sheet?', nobody: 'Skip',
    same: 'Exactly the same', differ: 'Different', onlySheet: 'Not in ours', onlyOurs: 'Not in the sheet', due: 'Total to pay', got: 'Total received', sheet: 'Sheet', ours: 'Ours', take: 'Take the sheet’s values', takeAll: (n: number) => `Take all from the sheet (${n})`,
    takeWhat: 'Where the student’s card already says something else, it is not changed in bulk. Check and take those one by one.', clash: 'The card says otherwise', notRead: 'Cells we could not read', link: 'Link to a student', linkPick: 'Name or phone', add: 'If they are not registered, add them with “New student” and compare again.', hide: 'Leave out', hideAll: 'Leave all out', hideWhat: 'They only disappear from these tabs. Their cards stay.',
    done: (n: number) => `${n} students corrected`, failed: (n: number) => `${n} students could not be corrected`, none: 'Nothing here.', all: 'Every cell is the same.', empty: 'empty', more: (n: number) => `Next ${n}` },
  ko: { title: 'Google 시트와 비교', what: '팀 시트를 Excel 파일로 열면 모든 칸을 우리 표와 비교합니다.', pick: 'Excel 파일 선택', hint: 'Google 시트 → 파일 → 다운로드 → Microsoft Excel(.xlsx). 파일은 컴퓨터 밖으로 나가지 않습니다.',
    bad: '파일을 읽을 수 없습니다. "전체 등록" 시트가 있는 .xlsx 파일을 선택하세요.', prices: '먼저 전형료 목록을 가져오세요. 학교와 비용을 그 목록으로 비교합니다.', openPrices: '전형료 열기', people: '시트의 담당자는 누구인가요?', nobody: '건너뛰기',
    same: '일치', differ: '다름', onlySheet: '우리 쪽에 없음', onlyOurs: '시트에 없음', due: '비용 합계', got: '수령 합계', sheet: '시트', ours: '우리', take: '시트 값 가져오기', takeAll: (n: number) => `모두 시트에서 가져오기 (${n})`,
    takeWhat: '학생 카드에 다른 값이 있으면 일괄 변경하지 않습니다. 하나씩 확인 후 가져오세요.', clash: '카드 값과 다름', notRead: '읽지 못한 칸', link: '학생과 연결', linkPick: '이름 또는 전화', add: '등록되지 않은 학생은 "새 학생"으로 추가한 뒤 다시 비교하세요.', hide: '숨기기', hideAll: '모두 숨기기', hideWhat: '이 탭에서만 사라지고 카드는 그대로 남습니다.',
    done: (n: number) => `${n}명 수정됨`, failed: (n: number) => `${n}명 수정 실패`, none: '항목이 없습니다.', all: '모든 칸이 일치합니다.', empty: '빈칸', more: (n: number) => `다음 ${n}` },
};
type Tab = 'differ' | 'onlySheet' | 'onlyOurs';
const PAGE = 40;
const GRAD_KO: [RegExp, RegExp][] = [[/전문/, /коллеж|college/i], [/학사/, /бакалавр|bachelor/i], [/석사/, /магистр|master/i], [/박사/, /доктор|doctor|phd/i]];

export function CompareDialog({ rows, truncated, portal, query, onClose }: { truncated: boolean; /** The table's own rows, whatever it is filtered by */ rows: Row[]; portal?: Portal; query: unknown[]; onClose: () => void }) {
  const { t, lang } = useT();
  const w = words[lang];
  const toast = useToast();
  const qc = useQueryClient();
  const open = useOpenRecord();
  const users = useUsers().data;
  const prices = usePriceList(true).data;
  const lines = useLines(portal, true);
  const schools = useDealSchools(true);
  const [book, setBook] = useState<SheetBook | null>(null);
  const [error, setError] = useState('');
  const [people, setPeople] = useLocalState<Record<string, string>>('et_sheet_people', {});
  const [links, setLinks] = useState<Record<string, number>>({});
  const [tab, setTab] = useState<Tab>('differ');
  const [page, setPage] = useState(0);
  const [done, setDone] = useState<{ n: number; of: number } | null>(null);
  const [priceList, setPriceList] = useState(false);

  const deals = useMemo(() => (lines ? withLines(rows, lines, false) : rows).filter((r) => r.entityTypeId === 2 && r.categoryId === 9 && r.own?.[HIDE] !== 'Y'), [rows, lines]);
  const programs = lines?.names.get(portal?.fields['2']?.[D.program]?.iblockId ?? 0);
  const result = useMemo(() => (book && prices ? compare(book, deals, {
    prices: prices.prices, people, links, peopleNames: Object.fromEntries((users || []).map((u) => [String(u.id), u.name])), schoolIds: schools.slots,
    programId: (ko) => { const re = GRAD_KO.find(([k]) => k.test(ko))?.[1]; return re && [...(programs || [])].find(([, name]) => re.test(name))?.[0]; },
    programName: (id) => programs?.get(id) || id,
    genderId: (v) => portal?.fields['3']?.[GENDER]?.items?.find((o) => (/여|эм|female|^f$/i.test(v) ? /эм|female/i : /эр|^male/i).test(o.value))?.id,
  }) : null), [book, prices, deals, people, links, users, schools, programs, portal]);

  const read = async (f?: File) => {
    if (!f) return;
    setError('');
    try { const b = readBook(readXlsx(new Uint8Array(await f.arrayBuffer()))); if (b) setBook(b); else setError(w.bad); } catch { setError(w.bad); }
  };
  /** Four students at a time; the table is read again once at the end. */
  const run = async (jobs: (() => Promise<unknown>)[]) => {
    let next = 0, n = 0; const bad: string[] = [];
    setDone({ n: 0, of: jobs.length });
    await Promise.all(Array.from({ length: 4 }, async () => { while (next < jobs.length) { const job = jobs[next++]; try { await job(); } catch (e) { bad.push((e as Error).message); } setDone({ n: ++n, of: jobs.length }); } }));
    await qc.invalidateQueries({ queryKey: query });
    setDone(null);
    if (jobs.length > bad.length) toast(w.done(jobs.length - bad.length));
    if (bad.length) toast(`${w.failed(bad.length)}: ${[...new Set(bad)].slice(0, 2).join(' · ')}`, 'error');
  };
  const takeJob = (p: Pair, clashes: boolean) => async () => { for (const c of changesFor(p, clashes)) await api.patch(c.path, { fields: c.fields }); };
  const bulk = result?.differ.filter((p) => changesFor(p, false).length > 0) || [];
  const hide = (list: Row[]) => run(list.map((r) => () => api.patch(`/api/own/${r.id}`, { fields: { [HIDE]: 'Y' } })));
  const money = (n: number) => `₩${Math.round(n).toLocaleString('en-US')}`;
  const seen = <T,>(list: T[]) => list.slice(0, (page + 1) * PAGE);
  const moreBtn = (n: number) => n > (page + 1) * PAGE && <button className="btn btn-sm" onClick={() => setPage(page + 1)}>{w.more(Math.min(PAGE, n - (page + 1) * PAGE))}</button>;

  if (priceList) return <PriceListDialog onClose={() => setPriceList(false)} />;
  return (
    <Modal title={w.title} onClose={onClose} size="xl">
      <div className="stack compare">
        {truncated && <Callout tone="warning">{t.tooMany}</Callout>}
        {!result ? <>
          <p>{w.what}</p>
          {prices && !prices.prices.length ? <Callout tone="warning">{w.prices} <button className="link-btn" onClick={() => setPriceList(true)}>{w.openPrices}</button></Callout>
            : <div className="row-actions"><label className="btn btn-primary"><FileUp size={15} /> {w.pick}<input type="file" accept=".xlsx" hidden onChange={(e) => { void read(e.target.files?.[0]); e.target.value = ''; }} /></label></div>}
          <p className="muted small">{w.hint}</p>
          {error && <Callout tone="danger">{error}</Callout>}
        </> : <>
          <table className="table compare-sums"><thead><tr><th /><th>{w.sheet}</th><th>{w.ours}</th></tr></thead><tbody>
            {([[w.due, book!.totals.due, result.money.due], [w.got, book!.totals.received, result.money.received]] as const).map(([label, a, b]) => <tr key={label}><td>{label}</td><td className="tnum">{money(a)}</td><td className={`tnum ${Math.round(a) === Math.round(b) ? 'text-success' : 'text-danger'}`}>{money(b)}</td></tr>)}
          </tbody></table>
          {book!.consultants.some((c) => !(c in people)) && <Callout tone="info" title={w.people}>
            <div className="form-grid">{book!.consultants.map((c) => <label key={c} className="form-row"><span className="form-label">{c}</span>
              <select value={people[c] ?? ''} onChange={(e) => setPeople({ ...people, [c]: e.target.value })}><option value="">{w.nobody}</option>{(users || []).map((u) => <option key={u.id} value={u.id}>{u.name}</option>)}</select></label>)}</div>
          </Callout>}
          <div className="row-actions"><b className="text-success">{w.same}: {result.same}</b>
            <Segmented<Tab> size="sm" value={tab} onChange={(v) => { setTab(v); setPage(0); }} options={[{ value: 'differ', label: `${w.differ} (${result.differ.length})` }, { value: 'onlySheet', label: `${w.onlySheet} (${result.onlySheet.length})` }, { value: 'onlyOurs', label: `${w.onlyOurs} (${result.onlyOurs.length})` }]} /></div>
          {done && <Progress value={done.n} total={done.of} />}
          {tab === 'differ' && <>
            {bulk.length > 0 && <div className="row-actions"><button className="btn btn-primary" disabled={!!done} onClick={() => run(bulk.map((p) => takeJob(p, false)))}>{w.takeAll(bulk.length)}</button><span className="muted small">{w.takeWhat}</span></div>}
            {!result.differ.length && <p className="muted">{w.all}</p>}
            <ul className="compare-list">{seen(result.differ).map((p) => <li key={p.row.key}>
              <div className="row-actions"><button className="link-btn" onClick={() => open(p.row)}><b>{p.row.contact?.name || p.row.title}</b></button><span className="muted small">{[p.sheet.code, p.sheet.name].filter(Boolean).join(' · ')}</span><span className="grow" />
                {p.diffs.length > 0 && <button className="btn btn-sm" disabled={!!done} onClick={() => run([takeJob(p, true)])}>{w.take}</button>}</div>
              <dl>{p.diffs.filter((d) => d.ours !== d.sheet).map((d) => <div key={d.key}><dt>{d.label}</dt><dd><s>{d.ours || w.empty}</s> <ArrowRight size={12} /> <b>{d.sheet || w.empty}</b>{d.clash && <span className="suggest-tag">{w.clash}</span>}</dd></div>)}</dl>
              {p.notes.length > 0 && <p className="muted small">{w.notRead}: {p.notes.map((n) => `${n.label}: ${n.text}`).join(' · ')}</p>}
            </li>)}</ul>{moreBtn(result.differ.length)}
          </>}
          {tab === 'onlySheet' && (result.onlySheet.length ? <><p className="muted small">{w.add}</p>
            <ul className="compare-list">{seen(result.onlySheet).map((s, i) => <li key={`${sheetId(s)}${i}`}><div className="row-actions"><b>{s.name}</b><span className="muted small">{[s.code, s.number, s.phone, s.consultant].filter(Boolean).join(' · ')}</span><span className="grow" />
              <LinkTo rows={result.onlyOurs.concat(deals.filter((d) => !result.onlyOurs.includes(d) && !result.differ.some((p) => p.row === d)))} label={w.link} hint={w.linkPick} onPick={(id) => setLinks({ ...links, [sheetId(s)]: id })} /></div></li>)}</ul>{moreBtn(result.onlySheet.length)}</> : <p className="muted">{w.none}</p>)}
          {tab === 'onlyOurs' && (result.onlyOurs.length ? <><div className="row-actions"><button className="btn btn-sm" disabled={!!done} onClick={() => window.confirm(`${w.hideAll} (${result.onlyOurs.length})?`) && hide(result.onlyOurs)}>{w.hideAll}</button><span className="muted small">{w.hideWhat}</span></div>
            <ul className="compare-list">{seen(result.onlyOurs).map((r) => <li key={r.key}><div className="row-actions"><button className="link-btn" onClick={() => open(r)}><b>{r.contact?.name || r.title}</b></button><span className="muted small">{r.contact?.phone}</span><span className="grow" />
              <button className="btn btn-sm" disabled={!!done} onClick={() => hide([r])}>{w.hide}</button></div></li>)}</ul>{moreBtn(result.onlyOurs.length)}</> : <p className="muted">{w.none}</p>)}
          <div><button className="btn btn-sm" onClick={() => { setBook(null); setPage(0); }}>{t.back}</button></div>
        </>}
      </div>
    </Modal>
  );
}

/** Finds the student a sheet row is about, when neither code, phone nor name gave them away. */
function LinkTo({ rows, label, hint, onPick }: { rows: Row[]; label: string; hint: string; onPick: (id: number) => void }) {
  const [q, setQ] = useState<string | null>(null);
  if (q === null) return <button className="btn btn-sm" onClick={() => setQ('')}>{label}</button>;
  const needle = q.trim().toLowerCase();
  const hits = needle.length < 2 ? [] : rows.filter((r) => `${r.contact?.name || ''} ${r.title} ${r.contact?.phone || ''}`.toLowerCase().includes(needle)).slice(0, 6);
  return <span className="compare-link"><input autoFocus value={q} placeholder={hint} aria-label={hint} onChange={(e) => setQ(e.target.value)} />
    {hits.map((r) => <button key={r.key} className="btn btn-sm" onClick={() => onPick(r.id)}>{r.contact?.name || r.title} {r.contact?.phone}</button>)}</span>;
}
