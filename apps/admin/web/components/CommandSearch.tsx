import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import { Loader2, Search } from 'lucide-react';
import type { AdminTrainingClass, Page, TrainingStudentOption } from '../../shared/appapi';
import type { PageItem } from '../pages';
import type { Team } from '../../shared/teams';
import { api } from '../api';
import { useT } from '../i18n';
import { stageInfo, usePortal, type Me, type Row } from '../lib';
import { trainingPerms } from '../screens/trainingHelpers';
import { useTrainingT } from '../trainingText';
import { useOpenRecord } from './RecordView';
import { useOpenTraining } from './TrainingDrawerHost';
import { Avatar, Badge, StageBadge, useMode } from './ui';

/** Search from anywhere: results appear as you type; Enter opens the first one. Ctrl/⌘ K focuses it. */
export function CommandSearch({ me, team, trainingMenu }: { me: Me; team?: Team; trainingMenu: boolean; pages: PageItem[] }) {
  const { t } = useT();
  const tr = useTrainingT();
  const { mode } = useMode();
  const portal = usePortal().data;
  const open = useOpenRecord();
  const { openClass, openStudent } = useOpenTraining();
  const nav = useNavigate();
  const ref = useRef<HTMLInputElement>(null);
  const [q, setQ] = useState('');
  const [debounced, setDebounced] = useState('');
  const [focus, setFocus] = useState(false);
  const [sel, setSel] = useState(0);
  const { canManage, canViewAll } = trainingPerms(me);
  const isTrainingSearch = team?.id === 'surgalt' && trainingMenu;
  const showCrmSearch = !isTrainingSearch || (mode === 'advanced' && canManage);
  useEffect(() => { const h = setTimeout(() => setDebounced(q.trim()), 220); return () => clearTimeout(h); }, [q]);
  useEffect(() => setSel(0), [debounced]);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); ref.current?.focus(); ref.current?.select(); } };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);
  const res = useQuery({
    queryKey: ['search', debounced],
    enabled: showCrmSearch && debounced.length >= 2,
    queryFn: () => api.get<{ rows: Row[] }>(`/api/search?q=${encodeURIComponent(debounced)}`),
  });
  const trStudentsQ = useQuery({
    queryKey: ['training', 'students', 'cmd', canViewAll ? 'all' : 'mine', debounced],
    enabled: isTrainingSearch && debounced.length >= 2,
    queryFn: () => api.get<Page<TrainingStudentOption>>(
      `/api/app/training/students?q=${encodeURIComponent(debounced)}&limit=6${canViewAll ? '' : '&mine=1'}`,
    ),
  });
  const trClassesQ = useQuery({
    queryKey: ['training', 'classes'],
    enabled: isTrainingSearch && focus,
    queryFn: () => api.get<Page<AdminTrainingClass>>('/api/app/training/classes'),
  });
  const needle = debounced.toLowerCase();
  const trStudents = isTrainingSearch && debounced.length >= 2 ? (trStudentsQ.data?.items || []) : [];
  const trClasses = isTrainingSearch && debounced.length >= 2
    ? (trClassesQ.data?.items || [])
      .filter((c) => canViewAll || c.isMine || !c.teacherId)
      .filter((c) => `${c.name} ${c.levelCode || ''} ${c.teacherName || ''}`.toLowerCase().includes(needle))
      .slice(0, 5)
    : [];
  const crmRows = showCrmSearch ? (res.data?.rows || []).slice(0, 6) : [];

  type CmdItem =
    | { kind: 'tr-student'; key: string; s: TrainingStudentOption }
    | { kind: 'tr-class'; key: string; c: AdminTrainingClass }
    | { kind: 'crm'; key: string; r: Row };
  const items: CmdItem[] = [
    ...trStudents.map((s) => ({ kind: 'tr-student' as const, key: `ts:${s.accountId}`, s })),
    ...trClasses.map((c) => ({ kind: 'tr-class' as const, key: `tc:${c.id}`, c })),
    ...crmRows.map((r) => ({ kind: 'crm' as const, key: r.key, r })),
  ];

  const pick = (item: CmdItem) => {
    if (item.kind === 'tr-student') openStudent(item.s.accountId, item.s.activeClassId || undefined);
    else if (item.kind === 'tr-class') openClass(item.c.id);
    else open(item.r);
    setFocus(false);
    ref.current?.blur();
  };
  const show = focus && q.trim().length > 0;
  const fetching = (isTrainingSearch && trStudentsQ.isFetching && !trStudentsQ.data) || (showCrmSearch && res.isFetching && !res.data);

  return (
    <div className="cmd" data-tour="search">
      <Search size={17} className="cmd-icon" />
      <input ref={ref} value={q} placeholder={isTrainingSearch ? tr.ws.cmdPlaceholder : t.searchPlaceholder} aria-label={t.search}
        onChange={(e) => setQ(e.target.value)} onFocus={() => setFocus(true)} onBlur={() => setTimeout(() => setFocus(false), 150)}
        onKeyDown={(e) => {
          if (e.key === 'ArrowDown') { e.preventDefault(); setSel((s) => Math.min(s + 1, Math.max(0, items.length - 1))); }
          if (e.key === 'ArrowUp') { e.preventDefault(); setSel((s) => Math.max(s - 1, 0)); }
          if (e.key === 'Enter') {
            if (items[sel]) pick(items[sel]);
            else if (showCrmSearch && q.trim()) nav(`/search?q=${encodeURIComponent(q.trim())}`);
          }
          if (e.key === 'Escape') ref.current?.blur();
        }} />
      <kbd className="cmd-kbd">Ctrl K</kbd>
      {show && (
        <div className="cmd-results">
          {q.trim().length < 2 ? <div className="cmd-empty">{t.typeMore}</div>
            : fetching ? <div className="cmd-empty"><Loader2 size={15} className="spin" /> {t.searching}</div>
              : items.length === 0 ? <div className="cmd-empty">{t.noResults}</div>
                : items.map((item, i) => (
                  <button key={item.key} className={`cmd-row ${i === sel ? 'sel' : ''}`} onMouseEnter={() => setSel(i)} onMouseDown={(e) => { e.preventDefault(); pick(item); }}>
                    {item.kind === 'tr-student' ? (
                      <>
                        <Avatar name={item.s.fullName} size={28} />
                        <span className="cmd-row-main">
                          <b>{item.s.fullName}</b>
                          <small>{[tr.ws.cmdStudents, item.s.eligibleLevelCode || tr.unplacedLabel, item.s.activeClassName].filter(Boolean).join(' · ')}</small>
                        </span>
                        <Badge tone={item.s.eligibleLevelCode ? 'brand' : 'warning'}>{item.s.eligibleLevelCode || tr.unplacedLabel}</Badge>
                      </>
                    ) : item.kind === 'tr-class' ? (
                      <>
                        <span className="team-tile team-tile-sm">{item.c.levelCode || '–'}</span>
                        <span className="cmd-row-main">
                          <b>{item.c.name}</b>
                          <small>{[tr.ws.cmdClasses, item.c.teacherName].filter(Boolean).join(' · ')}</small>
                        </span>
                        <Badge tone="neutral">{item.c.seatsTaken}{item.c.seats ? `/${item.c.seats}` : ''}</Badge>
                      </>
                    ) : (
                      <>
                        <Avatar name={item.r.contact?.name || item.r.title} size={28} />
                        <span className="cmd-row-main"><b>{item.r.contact?.name || item.r.title}</b><small>{item.r.contact?.phone || item.r.title}</small></span>
                        <StageBadge info={stageInfo(portal, item.r.stageId)} />
                      </>
                    )}
                  </button>
                ))}
          {showCrmSearch && debounced.length >= 2 && <button className="cmd-all" onMouseDown={(e) => { e.preventDefault(); nav(`/search?q=${encodeURIComponent(q.trim())}`); }}>{t.searchAll} →</button>}
        </div>
      )}
    </div>
  );
}
