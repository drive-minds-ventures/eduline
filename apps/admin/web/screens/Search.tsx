// The full search page: the same groups as the box in the top bar with more of each, one type at a time by the chips,
// and every record (deal, school application) of the students with its stage and owner.
import { useEffect, useMemo, useRef, useState } from 'react';
import { useSearchParams } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import { Loader2, Search as SearchIcon } from 'lucide-react';
import { api } from '../api';
import { useT } from '../i18n';
import { useMe, type Me, type Row } from '../lib';
import { ownOnly } from '../../shared/perms';
import type { Team } from '../../shared/teams';
import { isGroup, useSearch, type Found } from '../search';
import { parse } from '../searchMatch';
import { useMenu, type CatalogItem } from '../searchCatalog';
import { useSearchT, type GroupId } from '../searchText';
import { HitLine, useOpenHit } from '../components/SearchHits';
import { WorkList, WorkRow } from '../components/WorkList';
import { Callout, Card, EmptyState, ErrorBox, PageHeader, Skeleton, useMode } from '../components/ui';

const RECORDS = 'records';

export function SearchScreen() {
  const me = useMe().data;
  const menu = useMenu();
  return me && menu ? <SearchPage me={me} team={menu.team} /> : <div className="page page-narrow"><Skeleton lines={5} /></div>;
}

function SearchPage({ me, team }: { me: Me; team?: Team }) {
  const { t } = useT();
  const s = useSearchT();
  const advanced = useMode().mode === 'advanced';
  const [params, setParams] = useSearchParams();
  const q = (params.get('q') || '').trim();
  const asked = params.get('kind') || '';
  const kind: GroupId | '' = isGroup(asked) ? asked : '';
  const onlyRecords = asked === RECORDS;
  const [text, setText] = useState(q);
  const sent = useRef(q);
  useEffect(() => { if (q !== sent.current) { sent.current = q; setText(q); } }, [q]);
  const put = (change: Record<string, string>, replace = true) => {
    const next = new URLSearchParams(params);
    for (const [k, v] of Object.entries(change)) if (v) next.set(k, v); else next.delete(k);
    setParams(next, { replace });
  };
  const send = () => { const v = text.trim(); if (v !== q) { sent.current = v; put({ q: v }); } };
  useEffect(() => { const h = setTimeout(send, 300); return () => clearTimeout(h); }, [text]); // eslint-disable-line react-hooks/exhaustive-deps

  const { open, windows } = useOpenHit(me, team);
  const query = useMemo(() => parse(q), [q]);
  const found = useSearch(q, { kind, limit: kind ? 50 : 6, on: !onlyRecords });
  const [kinds, setKinds] = useState<GroupId[]>([]);
  useEffect(() => { if (!kind && !onlyRecords) setKinds(found.groups.map((g) => g.id)); }, [kind, onlyRecords, found.groups]);
  const shownKinds = kind && !kinds.includes(kind) ? [kind, ...kinds] : kinds;

  // Every record: for those who work with the pipelines, and when no student was found (a caller only Bitrix24 knows)
  const noStudent = !found.loading && !found.groups.some((g) => g.id === 'students');
  const showRecords = q.length >= 2 && (onlyRecords || (!kind && (advanced || (noStudent && !found.groups.length))));
  const res = useQuery({ queryKey: ['search', q], enabled: showRecords, queryFn: () => api.get<{ rows: Row[] }>(`/api/search?q=${encodeURIComponent(q)}`) });
  const rows = res.data?.rows ?? [];
  const own = ownOnly(me.persona, team);
  const waiting = found.loading || (showRecords && res.isLoading);
  const nothing = q.length >= 2 && !waiting && !found.groups.length && !rows.length && !res.error && found.failed !== 'all';
  const chip = (k: string, label: string) => <button key={k} type="button" className={`chip ${asked === k ? 'chip-on' : ''}`} aria-pressed={asked === k} onClick={() => put({ kind: k })}>{label}</button>;
  return (
    <div className="page page-narrow">
      <PageHeader title={t.search} />
      <form className="bigsearch" role="search" onSubmit={(e) => { e.preventDefault(); send(); }}>
        <SearchIcon size={20} aria-hidden />
        <input autoFocus value={text} maxLength={100} onChange={(e) => setText(e.target.value)} placeholder={s.placeholder} aria-label={s.inputLabel} />
        <button className="btn btn-primary">{t.search}</button>
      </form>
      {q.length < 2 ? <p className="muted search-hint">{s.hint}{own && ` ${s.ownHint}`}</p> : (
        <div className="find-kinds find-kinds-page" role="group" aria-label={s.only}>
          {chip('', s.all)}{shownKinds.map((k) => chip(k, s.groups[k]))}{chip(RECORDS, s.records)}
        </div>
      )}
      {!onlyRecords && found.groups.map((g) => (
        <Card key={g.id} title={s.groups[g.id]} flush actions={g.more && !kind ? <button type="button" className="btn btn-sm" onClick={() => put({ kind: g.id }, false)} aria-label={s.showAllOf(s.groups[g.id])}>{s.showAll}</button> : undefined}>
          <ul className="find-page">
            {g.items.map((hit: Found & Pick<CatalogItem, 'icon'>) => <li key={hit.id}><button type="button" className="find-row" onClick={() => open(hit)}><HitLine hit={hit} query={query} typed={q} /></button></li>)}
          </ul>
        </Card>
      ))}
      {q.length >= 2 && waiting && <p className="find-note" role="status"><Loader2 size={15} className="spin" aria-hidden /> {s.looking}</p>}
      {!onlyRecords && !found.loading && found.failed === 'all' && <Callout tone="warning" action={<button className="btn btn-sm" onClick={found.retry}>{s.retry}</button>}>{s.failedAll}</Callout>}
      {Array.isArray(found.failed) && found.failed.length > 0 && <Callout tone="warning">{s.failed(found.failed.map((g) => s.groups[g]).join(', '))}</Callout>}
      {showRecords && res.error && <ErrorBox error={res.error} onRetry={() => res.refetch()} />}
      {showRecords && res.data && (rows.length > 0 || onlyRecords) && (
        <Card title={s.records} count={rows.length} flush>
          <p className="muted small card-note">{s.recordsHint}</p>
          <WorkList rows={rows} render={(r) => <WorkRow key={r.key} r={r} showPipeline />}
            empty={<EmptyState icon={<SearchIcon size={22} />} title={s.none(q)}>{s.noneTip}{own && ` ${s.ownHint}`}</EmptyState>} />
        </Card>
      )}
      {nothing && kind && <EmptyState icon={<SearchIcon size={22} />} title={s.noneIn(s.groups[kind], q)} action={<button type="button" className="btn btn-sm" onClick={() => put({ kind: '' })}>{s.everywhere}</button>} />}
      {nothing && !kind && !onlyRecords && <EmptyState icon={<SearchIcon size={22} />} title={s.none(q)}>{s.noneTip}{own && ` ${s.ownHint}`}</EmptyState>}
      {windows}
    </div>
  );
}
