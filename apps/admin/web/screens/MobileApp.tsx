import { useExport } from '../exports';
import { StudentInvoices } from './StudentInvoices';
import { useChatSocket } from '../useChatSocket';
// "Апп": admin for the students' mobile app. Data comes from the Go API's /admin/v1 routes (see web/backend.ts).
// Simple by default: one list and one main button per tab; filters appear in Дэлгэрэнгүй (advanced) mode.
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { Link, NavLink, Navigate, Route, Routes, useNavigate, useSearchParams } from 'react-router';
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Users, MessageCircle, Newspaper, BellRing, School, Boxes, Plus, Send, RefreshCw, Archive, Eye, EyeOff, Search, Trash2, Pencil, ImagePlus,
  ChevronDown, Check, Copy, IdCard, BookOpen, GraduationCap, HeartHandshake, Smartphone, ArrowLeft, ArrowRight, X, CalendarClock, Undo2, Download, FileUp,
} from 'lucide-react';
import { api, ApiError, qs } from '../api';
import { useAppT } from '../appText';
import { useSchoolT } from '../schoolText';
import { useKtT } from '../ktText';
import { Avatar, Badge, Callout, EmptyState, ErrorBox, Modal, PageHeader, Segmented, Skeleton, useMode, useToast } from '../components/ui';
import { useOpenRecord } from '../components/RecordView';
import { AppError, ChatThread, countLabel, postChatMessage, useAppAccess, useUnreadChats } from '../components/AppPanel';
import { BirthDateEdit } from '../components/BirthDateEdit';
import { ParentConsent } from '../components/ParentConsent';
import { MatchQuestion } from '../components/MatchQuestion';
import { shortDate, shortDateTime, type Me } from '../lib';
import { useTyped } from '../searchShow';
import { useT } from '../i18n';
import { MarkdownField, MarkdownPreview } from './postBody';
import { blanksIn } from './postTemplates';
import { StudentGuardians } from './appGuardians';
import { AddSchool } from './appSchools';
import { SchoolEditor } from './SchoolEditor';
import { SchoolImport } from './SchoolImport';
import { useSchoolInfoT } from '../schoolInfoText';
import { ImportCard, PublishConfirm, PublishOptions, startChoice, validAt, type PublishChoice } from './postExtras';
import type {
  AppAnnouncement, AppConversation, AppGroup, AppMessage, AppPost, AppSchool, AppStudent, BitrixLinkStatus, CoverUpload, Page, PostInput, PostKind, PostShowTo,
} from '../../shared/appapi';

const useGroups = () => useQuery({ queryKey: ['app', 'groups'], queryFn: () => api.get<AppGroup[]>('/api/app/groups'), staleTime: 10 * 60_000 });

const LINK_TONE: Record<BitrixLinkStatus, 'success' | 'warning' | 'danger' | 'neutral' | 'brand'> = {
  matched: 'success', created: 'brand', pending: 'warning', skipped: 'neutral', error: 'danger',
};

export function MobileAppScreen({ me }: { me: Me }) {
  const a = useAppT();
  const { t } = useT();
  const access = useAppAccess();
  // Small counts on the tabs: unread chats, drafts waiting to be published (the same queries the tabs use)
  const posts = useQuery({ queryKey: ['app', 'posts', ''], enabled: !!access.data?.posts, retry: false, queryFn: () => api.get<Page<AppPost>>('/api/app/posts') });
  const unread = useUnreadChats(!!access.data?.chatInbox);
  const drafts = (posts.data?.items || []).filter((p) => p.status === 'draft').length;
  if (access.isLoading) return <div className="page"><Skeleton lines={4} /></div>;
  if (access.error) return <div className="page"><ErrorBox error={access.error} /></div>;
  const x = access.data!;
  const canManagePrograms =
    me.actual.appRole === 'admin' ||
    (me.actual.appRole === 'consultant' && (me.actual.role === 'manager' || me.actual.role === 'admin'));
  const tabs: { to: string; label: string; icon: ReactNode; on: boolean; el: ReactNode; badge?: number; alert?: boolean }[] = [
    { to: 'users', label: a.tabs.users, icon: <Users size={15} />, on: x.users, el: <AppUsers canManagePrograms={canManagePrograms} /> },
    { to: 'chat', label: a.tabs.chat, icon: <MessageCircle size={15} />, on: x.chatInbox, el: <ChatInbox />, badge: unread, alert: true },
    { to: 'posts', label: a.tabs.posts, icon: <Newspaper size={15} />, on: x.posts, el: <Posts />, badge: drafts },
    { to: 'announce', label: a.tabs.announce, icon: <BellRing size={15} />, on: x.announce, el: <Announcements /> },
    { to: 'schools', label: a.tabs.schools, icon: <School size={15} />, on: x.schools, el: <Schools /> },
    { to: 'groups', label: a.tabs.groups, icon: <Boxes size={15} />, on: x.groups, el: <Groups /> },
  ].filter((t) => t.on);
  if (tabs.length === 0) {
    return (
      <div className="page">
        <Routes>
          <Route path="training/*" element={<Navigate to="/training" replace />} />
          <Route path="*" element={<EmptyState title={t.errForbidden.title}>{t.notInYourTeam}</EmptyState>} />
        </Routes>
      </div>
    );
  }
  return (
    <div className="page">
      <PageHeader title={a.title} subtitle={a.subtitle} />
      {!x.configured && <Callout tone="warning" title={a.notConfiguredTitle}>{a.notConfiguredBody}</Callout>}
      <div className="tabs tabs-nav">
        {tabs.map((t) => <NavLink key={t.to} to={`/app/${t.to}`}>{t.icon} {t.label}{t.badge ? <span className={`xtab-badge ${t.alert ? 'xtab-badge-alert' : ''}`}>{countLabel(t.badge)}</span> : null}</NavLink>)}
      </div>
      <Routes>
        <Route index element={<Navigate to={`/app/${tabs[0].to}`} replace />} />
        <Route path="training/*" element={<Navigate to="/training" replace />} />
        {tabs.map((t) => <Route key={t.to} path={t.to} element={t.el} />)}
        {x.schools && <Route path="schools/:id" element={<SchoolEditor canEdit={['admin', 'editor'].includes(me.actual.appRole ?? '')} />} />}
        <Route path="*" element={<Navigate to={`/app/${tabs[0].to}`} replace />} />
      </Routes>
    </div>
  );
}

/* ───────────── Shared pieces ───────────── */

/** A card that folds: a title line with a count and a hint, the body only when open. */
function FoldCard({ title, count, hint, tone, defaultOpen = true, actions, children }: {
  title: ReactNode; count?: number; hint?: ReactNode; tone?: 'warning' | 'brand' | 'neutral'; defaultOpen?: boolean; actions?: ReactNode; children: ReactNode;
}) {
  const [open, setOpen] = useState(defaultOpen);
  return (
    <section className={`xfold ${open ? 'xfold-open' : ''} ${tone ? `xfold-${tone}` : ''}`}>
      <div className="xfold-head">
        <button type="button" className="xfold-toggle" aria-expanded={open} onClick={() => setOpen(!open)}>
          <ChevronDown size={17} className="xfold-chev" />
          <span className="xfold-title">{title}</span>
          {count !== undefined && <span className="xfold-count">{count}</span>}
          {hint && <span className="xfold-hint">{hint}</span>}
        </button>
        {actions && <div className="xfold-actions">{actions}</div>}
      </div>
      {open && <div className="xfold-body">{children}</div>}
    </section>
  );
}

/** Filter chips with counts: the simple way to narrow a list. */
function Chips<T extends string>({ value, onChange, options }: { value: T; onChange: (v: T) => void; options: { value: T; label: string; count?: number | string; tone?: 'warning' }[] }) {
  return (
    <div className="xchips" role="tablist">
      {options.map((o) => (
        <button key={o.value} type="button" role="tab" aria-selected={value === o.value}
          className={`chip ${value === o.value ? 'chip-on' : ''} ${o.tone === 'warning' && value !== o.value ? 'xchip-warn' : ''}`} onClick={() => onChange(o.value)}>
          {o.label}{o.count !== undefined && <span className="chip-n">{o.count}</span>}
        </button>
      ))}
    </div>
  );
}

/** Opens a student's Bitrix24 card from their app account (the deal it is linked to). */
function useOpenStudent() {
  const openRec = useOpenRecord();
  const toast = useToast();
  const a = useAppT();
  return async (studentId: string, known?: AppStudent | null) => {
    try {
      const s = known ?? await api.get<AppStudent>(`/api/app/students/${encodeURIComponent(studentId)}`);
      if (s.bitrixDealId) openRec({ entityTypeId: 2, id: s.bitrixDealId });
      else toast(a.x.notLinked, 'error');
    } catch (e) {
      toast((e as Error).message, 'error');
    }
  };
}

const isProblem = (s: AppStudent) => s.bitrixStatus === 'error' || s.bitrixStatus === 'skipped' || s.bitrixStatus === 'pending';

/* ───────────── Users ───────────── */

/** Schools for the editor: the admin list (with hidden schools), or the app's own public list where the API
 *  doesn't have the admin list (full: false). */
async function loadSchools(q: string): Promise<Page<AppSchool> & { full: boolean }> {
  try {
    return { ...(await api.get<Page<AppSchool>>(`/api/app/schools?${qs({ q })}`)), full: true };
  } catch (e) {
    if (!(e instanceof ApiError) || ![404, 405, 501].includes(e.status) && e.code !== 'app_not_ready') throw e;
    return { ...(await api.get<Page<AppSchool>>(`/v1/schools?${qs({ q, limit: 200 })}`)), full: false };
  }
}

/**
 * App users, simple first: the ones who need attention (not linked to Bitrix24) in their own fold at the top, then
 * everyone. A row shows who, which group and whether they are linked, with one button; a click unfolds the details.
 */
type AddableProgram = 'academy' | 'language' | 'higher';
const programsOf = (s: AppStudent) => (s.programs?.length ? s.programs : s.group ? [s.group] : []);

function AppUsers({ canManagePrograms }: { canManagePrograms: boolean }) {
  const a = useAppT();
  const { mode } = useMode();
  const groups = useGroups().data || [];
  const [text, setText] = useState('');
  const [q, setQ] = useState('');
  const [group, setGroup] = useState('');
  const [status, setStatus] = useState<'' | BitrixLinkStatus>('');
  useTyped(setText); // from the search
  useEffect(() => { const h = setTimeout(() => setQ(text.trim()), 300); return () => clearTimeout(h); }, [text]);
  const list = useInfiniteQuery({
    queryKey: ['app', 'students', q, group, status],
    initialPageParam: '',
    queryFn: ({ pageParam }) => api.get<Page<AppStudent>>(`/api/app/students?${qs({ q, group, status, cursor: pageParam })}`),
    getNextPageParam: (p) => p.nextCursor || undefined,
  });
  const rows = list.data?.pages.flatMap((p) => p.items) || [];
  const more = list.hasNextPage ? '+' : '';
  const problems = rows.filter(isProblem);
  const ok = rows.filter((s) => !isProblem(s));
  const byGroup = (id: string) => rows.filter((s) => programsOf(s).includes(id)).length;
  return (
    <div className="stack">
      <div className="xbar">
        <label className="app-search"><Search size={16} /><input value={text} onChange={(e) => setText(e.target.value)} placeholder={a.search} aria-label={a.search} /></label>
        {mode === 'advanced' && (
          <select value={status} onChange={(e) => setStatus(e.target.value as BitrixLinkStatus)} aria-label={a.allStatuses}>
            <option value="">{a.allStatuses}</option>
            {(Object.keys(a.link) as BitrixLinkStatus[]).map((s) => <option key={s} value={s}>{a.link[s]}</option>)}
          </select>
        )}
      </div>
      {groups.length > 0 && (
        <Chips value={group} onChange={setGroup} options={[
          { value: '', label: a.x.all, count: list.data ? `${rows.length}${more}` : undefined },
          ...groups.map((g) => ({ value: g.id, label: g.name, count: list.data && !group ? byGroup(g.id) : undefined })),
        ]} />
      )}
      <StudentInvoices rows={rows} />
      {list.isLoading && <Skeleton lines={5} />}
      {list.error && <AppError error={list.error} onRetry={() => list.refetch()} />}
      {list.data && rows.length === 0 && <EmptyState icon={<Users size={22} />} title={a.noUsers} />}
      {list.data && problems.length > 0 && (
        <FoldCard title={a.x.attention} count={problems.length} hint={a.x.attentionHint} tone="warning">
          <ul className="xlist">{problems.map((s) => <UserRow key={s.id} s={s} groups={groups} canManagePrograms={canManagePrograms} />)}</ul>
        </FoldCard>
      )}
      {list.data && ok.length > 0 && (
        <FoldCard title={a.x.linked} count={ok.length}>
          <ul className="xlist">{ok.map((s) => <UserRow key={s.id} s={s} groups={groups} canManagePrograms={canManagePrograms} />)}</ul>
          {list.hasNextPage && <div className="wlist-more"><button className="btn btn-sm" disabled={list.isFetchingNextPage} onClick={() => list.fetchNextPage()}>{a.more}</button></div>}
        </FoldCard>
      )}
    </div>
  );
}

function UserRow({ s, groups, canManagePrograms }: { s: AppStudent; groups: AppGroup[]; canManagePrograms: boolean }) {
  const a = useAppT();
  const { t, lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const openStudent = useOpenStudent();
  const openRec = useOpenRecord();
  const [open, setOpen] = useState(false);
  const relink = useMutation({
    mutationFn: () => api.post<AppStudent>(`/api/app/students/${s.id}/relink`),
    onSuccess: () => { toast(a.relinked); qc.invalidateQueries({ queryKey: ['app', 'students'] }); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  // The add dialog: which program, and for a degree where the student applies from (it picks the Bitrix24 pipeline).
  const [adding, setAdding] = useState<null | { group: AddableProgram; applyFrom: 'mn' | 'kr'; degree: string }>(null);
  const programError = (e: unknown) =>
    toast((e instanceof ApiError && a.programErrors[e.code]) || (e as Error).message, 'error');
  const addProgram = useMutation({
    mutationFn: (v: { group: AddableProgram; applyFrom: 'mn' | 'kr'; degree: string }) =>
      api.post<AppStudent>(`/api/app/students/${s.id}/programs`,
        v.group === 'higher' ? { group: v.group, applyFrom: v.applyFrom, degree: v.degree } : { group: v.group }),
    onSuccess: () => { setAdding(null); toast(a.programAdded); qc.invalidateQueries({ queryKey: ['app', 'students'] }); },
    onError: programError,
  });
  const removeProgram = useMutation({
    mutationFn: (group: string) => api.del<AppStudent>(`/api/app/students/${s.id}/programs/${encodeURIComponent(group)}`),
    onSuccess: () => { toast(a.programRemoved); qc.invalidateQueries({ queryKey: ['app', 'students'] }); },
    onError: programError,
  });
  const name = `${s.lastName} ${s.firstName}`.trim() || s.email || s.phone || '-';
  const linked = !!s.bitrixDealId;
  const programIds = programsOf(s);
  const g = groups.find((x) => x.id === s.group);
  const pkg = g?.packages.find((p) => p.id === s.packageId);
  const hasAbroad = programIds.includes('language') || programIds.includes('higher');
  const addable = (['academy', 'language', 'higher'] as const).filter((id) =>
    id === 'academy' ? !programIds.includes('academy') : !hasAbroad,
  );
  const labelOf = (id: string) => groups.find((x) => x.id === id)?.name || id;
  const busyProg = addProgram.isPending || removeProgram.isPending;
  const copy = (v: string) => navigator.clipboard?.writeText(v).then(() => toast(`${a.x.copied}: ${v}`));
  return (
    <li className={`xrow-wrap ${open ? 'xrow-open' : ''}`}>
      <div className="xrow">
        <button type="button" className="xrow-main" aria-expanded={open} onClick={() => setOpen(!open)}>
          <Avatar name={name} size={36} />
          <span className="xrow-text">
            <span className="xrow-name">{name}{s.isMinor && <span className="xtag xtag-warn">{a.x.minor}</span>}</span>
            <span className="xrow-sub">
              {programIds.map((pid) => <span key={pid} className="xtag">{labelOf(pid)}</span>)}
              {s.contractSignedAt ? <span className="xtag xtag-ok"><Check size={12} /> {a.contract}</span> : null}
              {s.appContract === 'pending_guardian' ? <span className="xtag xtag-warn">{a.appContractPending}</span> : null}
              <span>{a.signedUp} {shortDate(s.createdAt, lang)}</span>
            </span>
          </span>
          {!s.matchContactId && <Badge tone={LINK_TONE[s.bitrixStatus]}>{a.link[s.bitrixStatus]}</Badge>}
          <ChevronDown size={16} className="xrow-chev" />
        </button>
        <div className="xrow-act">
          {linked
            ? <button className="btn btn-sm" onClick={() => openStudent(s.id, s)}><IdCard size={15} /> {a.openCard}</button>
            : s.matchContactId ? !open && <button className="btn btn-sm btn-primary" onClick={() => setOpen(true)}><Eye size={14} /> {a.match.badge}</button>
            : <button className="btn btn-sm btn-primary" disabled={relink.isPending} onClick={() => relink.mutate()}><RefreshCw size={14} /> {a.relink}</button>}
        </div>
      </div>
      {open && (
        <div className="xrow-more">
          {s.matchContactId ? (
            <MatchQuestion studentId={s.id} action={s.matchDealId && (
              <button type="button" className="btn btn-sm" onClick={() => openRec({ entityTypeId: 2, id: s.matchDealId! })}><IdCard size={14} /> {a.match.seeCard}</button>
            )} />
          ) : <p className={`xrow-why ${isProblem(s) ? 'text-warning' : ''}`}>{a.x.linkHelp[s.bitrixStatus]}{s.bitrixError ? ` (${s.bitrixError})` : ''}</p>}
          <dl className="xkv">
            {s.phone && <><dt>{a.x.phone}</dt><dd><button className="xcopy" onClick={() => copy(s.phone!)} title={a.x.copy}>{s.phone} <Copy size={12} /></button></dd></>}
            {s.email && <><dt>{a.x.email}</dt><dd><button className="xcopy" onClick={() => copy(s.email!)} title={a.x.copy}>{s.email} <Copy size={12} /></button></dd></>}
            <dt>{a.birthDate.label}</dt><dd><BirthDateEdit key={s.birthDate} s={s} /></dd>
            <dt>{a.x.group}</dt>
            <dd style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              <span>{[programIds.map(labelOf).join(' · ') || '-', pkg?.name].filter(Boolean).join(' · ')}</span>
              {canManagePrograms && (
                <span style={{ display: 'flex', flexWrap: 'wrap', gap: 6, alignItems: 'center' }}>
                  {programIds.length > 1 && programIds.map((pid) => (
                    <button key={pid} type="button" className="btn btn-sm" disabled={busyProg} onClick={() => {
                      if (window.confirm(`${labelOf(pid)}: ${a.removeProgram}?`)) removeProgram.mutate(pid);
                    }}>
                      <X size={13} /> {labelOf(pid)} ({a.removeProgram})
                    </button>
                  ))}
                  {addable.map((pid) => (
                    <button key={pid} type="button" className="btn btn-sm" disabled={busyProg}
                      onClick={() => setAdding({ group: pid, applyFrom: s.applyFrom, degree: s.degree || 'ba' })}>
                      <Plus size={13} /> {labelOf(pid)}
                    </button>
                  ))}
                </span>
              )}
            </dd>
            <dt>{a.x.applyFrom}</dt><dd>{a.x.from[s.applyFrom] || s.applyFrom} · {a.x.degrees[s.degree] || s.degree}</dd>
            <dt>{a.contract}</dt><dd>{s.contractSignedAt ? shortDate(s.contractSignedAt, lang) : a.noContract}</dd>
            <dt>{a.appContract}</dt><dd className={s.appContract === 'pending_guardian' ? 'text-warning' : undefined}>
              {s.appContract === 'pending_guardian' ? a.appContractPending : s.appContract === 'signed' ? a.appContractSigned : a.appContractNone}
            </dd>
          </dl>
          <ParentConsent studentId={s.id} birthDate={s.birthDate} />
          <StudentGuardians studentId={s.id} />
        </div>
      )}
      {adding && (
        <Modal title={a.addProgramTitle(labelOf(adding.group))} onClose={() => !addProgram.isPending && setAdding(null)} size="sm"
          footer={<>
            <button type="button" className="btn" disabled={addProgram.isPending} onClick={() => setAdding(null)}>{t.cancel}</button>
            <button type="button" className="btn btn-primary" disabled={addProgram.isPending} onClick={() => addProgram.mutate(adding)}>
              <Plus size={14} /> {a.addProgram}
            </button>
          </>}>
          {adding.group === 'higher' && (
            <>
              <div className="form-row">
                <span className="form-label">{a.x.applyFrom}</span>
                <Segmented value={adding.applyFrom} onChange={(v) => setAdding({ ...adding, applyFrom: v })}
                  options={(['mn', 'kr'] as const).map((v) => ({ value: v, label: a.x.from[v] }))} />
              </div>
              <div className="form-row">
                <span className="form-label">{a.x.degree}</span>
                <Segmented value={adding.degree} onChange={(v) => setAdding({ ...adding, degree: v })}
                  options={['ba', 'ma', 'phd'].map((v) => ({ value: v, label: a.x.degrees[v] }))} />
              </div>
            </>
          )}
          <p className="muted small">{a.addProgramBody}</p>
        </Modal>
      )}
    </li>
  );
}

/* ───────────── Chat ───────────── */

/** Every app chat: unread first, a search, and the student's name opens their card. */
function ChatInbox() {
  const a = useAppT();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const openStudent = useOpenStudent();
  const [selected, setSelected] = useState<AppConversation>();
  // ?c=<conversation id>: a desktop alert's click opens that chat (useChatAlerts.ts).
  const [params, setParams] = useSearchParams();
  const linked = params.get('c');
  useEffect(() => {
    if (!linked) return;
    setSelected({ id: linked } as AppConversation);
    params.delete('c');
    setParams(params, { replace: true });
  }, [linked]); // eslint-disable-line react-hooks/exhaustive-deps
  const [text, setText] = useState('');
  const [filter, setFilter] = useState<'' | 'unread'>('');
  const [search, setSearch] = useState('');
  useEffect(() => {
    const delay = window.setTimeout(() => setSearch(text.trim()), 250);
    return () => window.clearTimeout(delay);
  }, [text]);
  const convs = useInfiniteQuery({
    queryKey: ['app', 'convs', search, filter],
    initialPageParam: '',
    queryFn: ({ pageParam }) => api.get<Page<AppConversation>>(`/api/app/conversations?${qs({ cursor: pageParam, q: search, unread: filter === 'unread', limit: 50 })}`),
    getNextPageParam: (page) => page.nextCursor || undefined,
    refetchInterval: 30_000,
    staleTime: 5_000,
  });
  // A student in two programs has a chat per program: the tag says which program a chat is for.
  const groups = useGroups();
  const programName = (p?: string) => (p ? groups.data?.find((g) => g.id === p)?.name || p : '');
  const threads = convs.data?.pages.flatMap((page) => page.items) ?? [];
  const items = [...new Map(threads.map((thread) => [thread.id, thread])).values()];
  // Only students with two chats on the list get the tag: everyone else has just the one.
  const twoChats = new Set(items.filter((c, i) => items.findIndex((o) => o.studentId === c.studentId) !== i).map((c) => c.studentId));
  const cur = items.find((thread) => thread.id === selected?.id)
    ?? (filter === 'unread' ? selected : items[0]);
  const id = cur?.id;
  const connected = useChatSocket(id ?? null);
  const msgs = useQuery({
    queryKey: ['app', 'msgs', id], enabled: !!id, refetchInterval: connected ? false : 15_000,
    queryFn: () => api.get<Page<AppMessage>>(`/api/app/conversations/${id}/messages`),
  });
  const send = useMutation({
    mutationFn: ({ body, file, clientMessageId }: { body: string; file?: File; clientMessageId: string }) => postChatMessage(`/api/app/conversations/${id}`, body, file, clientMessageId),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['app', 'msgs', id] }); qc.invalidateQueries({ queryKey: ['app', 'convs'] }); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  if (convs.error && !convs.data) return <AppError error={convs.error} onRetry={() => convs.refetch()} />;
  return (
    <div className="app-chat card card-flush">
      <div className="app-convs-col">
        <div className="app-convs-tools">
          <label className="app-search app-search-sm"><Search size={15} /><input value={text} onChange={(e) => setText(e.target.value)} placeholder={a.x.searchChats} aria-label={a.x.searchChats} /></label>
          <Chips value={filter} onChange={setFilter} options={[{ value: '', label: a.x.all }, { value: 'unread', label: a.x.onlyUnread }]} />
        </div>
        <ul className="app-convs">
          {convs.isLoading && <li><Skeleton lines={3} /></li>}
          {!convs.isLoading && items.length === 0 && <li className="muted small app-convs-none">{a.x.noChatsFound}</li>}
          {items.map((c) => (
            <li key={c.id}>
              <button className={`app-conv ${c.id === id ? 'on' : ''} ${c.unread ? 'app-conv-unread' : ''}`} onClick={() => setSelected(c)}>
                <Avatar name={c.studentName || '?'} size={34} />
                <span className="app-conv-main">
                  <b>{c.studentName || '-'}{c.program && twoChats.has(c.studentId) && <span className="xtag">{programName(c.program)}</span>}</b>
                  <small>{c.lastMessage || ''}</small>
                </span>
                <span className="app-conv-side">
                  <small className="muted">{shortDate(c.lastMessageAt, lang)}</small>
                  {c.unread > 0 && <span className="app-unread" aria-label={a.x.newMsgs(c.unread)}>{c.unread}</span>}
                </span>
              </button>
            </li>
          ))}
          {convs.hasNextPage && <li><button type="button" className="btn btn-ghost" disabled={convs.isFetching} onClick={() => { void convs.fetchNextPage(); }}>{a.more}</button></li>}
        </ul>
      </div>
      <div className="app-chat-pane">
        {!cur ? <EmptyState title={a.pickChat} /> : (
          <>
            <div className="app-chat-head">
              <Avatar name={cur.studentName || '?'} size={38} />
              <div className="app-chat-who">
                <button className="app-chat-name" onClick={() => openStudent(cur.studentId)} title={a.x.studentCard}>{cur.studentName || '-'}</button>
                <small className="muted">{[twoChats.has(cur.studentId) && programName(cur.program), cur.bitrixContactId ? a.inApp : a.x.notLinked].filter(Boolean).join(' · ')}</small>
              </div>
              <button className="btn btn-sm" onClick={() => openStudent(cur.studentId)}><IdCard size={15} /> {a.x.studentCard}</button>
            </div>
            {msgs.error ? <AppError error={msgs.error} /> : msgs.isLoading ? <Skeleton lines={3} /> : (
              <ChatThread studentId={cur.studentId} key={id} messages={msgs.data?.items || []} studentName={cur.studentName} canWrite basePath={`/api/app/conversations/${id}`} nextCursor={msgs.data?.nextCursor} onSend={(body, file, clientMessageId) => send.mutateAsync({ body, file, clientMessageId })} sending={send.isPending} emptyText={a.noMessages} />
            )}
          </>
        )}
      </div>
    </div>
  );
}

/* ───────────── Posts ───────────── */

const SHOW_TO: PostShowTo[] = ['all', 'students', 'guardians'];
const SHOW_ICON: Record<PostShowTo, ReactNode> = { all: <Users size={14} />, students: <GraduationCap size={14} />, guardians: <HeartHandshake size={14} /> };
const showLabel = (a: ReturnType<typeof useAppT>, k: PostShowTo) =>
  ({ all: a.x.post.showAll, students: a.x.post.showStudents, guardians: a.x.post.showGuardians })[k];

const EMPTY_POST: PostInput = { kind: 'news', title: '', summary: '', body: '', groupIds: [], requiresContract: false, showTo: 'all' };
const KIND_ICON: Record<string, ReactNode> = { news: <Newspaper size={16} />, blog: <BookOpen size={16} />, kt: <Smartphone size={16} /> };

function GroupPicker({ value, onChange, noAll, allLabel }: { value: string[]; onChange: (v: string[]) => void; noAll?: boolean; allLabel?: string }) {
  const a = useAppT();
  const groups = useGroups().data || [];
  const toggle = (id: string) => onChange(value.includes(id) ? value.filter((x) => x !== id) : [...value, id]);
  return (
    <div className="xpick" role="group">
      {!noAll && (
        <button type="button" className={`xpick-opt ${value.length === 0 ? 'on' : ''}`} aria-pressed={value.length === 0} onClick={() => onChange([])}>
          <Users size={16} /> <span>{allLabel ?? a.x.allStudents}</span>{value.length === 0 && <Check size={15} className="xpick-check" />}
        </button>
      )}
      {groups.map((g) => (
        <button key={g.id} type="button" className={`xpick-opt ${value.includes(g.id) ? 'on' : ''}`} aria-pressed={value.includes(g.id)} onClick={() => toggle(g.id)}>
          <span className="xpick-emoji" aria-hidden>{g.mascot || '•'}</span> <span>{g.name}</span>{value.includes(g.id) && <Check size={15} className="xpick-check" />}
        </button>
      ))}
    </div>
  );
}

const COVER_MAX = 5 * 1024 * 1024;

/** Cover image: the browser PUTs the file straight to storage (presigned URL), then the post keeps its key. */
function CoverField({ url, onChange }: { url: string | null; onChange: (key: string, preview: string | null) => void }) {
  const a = useAppT();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const pick = async (file: File | undefined) => {
    if (!file) return;
    if (file.size > COVER_MAX) return toast(a.coverTooBig, 'error');
    setBusy(true);
    try {
      const up = await api.post<CoverUpload>('/api/app/posts/uploads', { filename: file.name });
      const res = await fetch(up.url, { method: 'PUT', body: file, headers: { 'content-type': file.type || 'application/octet-stream' } });
      if (!res.ok) throw new Error(`Upload failed (${res.status})`);
      onChange(up.key, URL.createObjectURL(file));
    } catch (e) {
      toast((e as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="stack-sm">
      {url ? <img src={url} alt="" className="app-cover" /> : (
        <label className={`xdrop ${busy ? 'xdrop-busy' : ''}`}>
          <ImagePlus size={22} /><b>{busy ? a.uploading : a.addCover}</b><small>{a.coverHint}</small>
          <input type="file" accept="image/jpeg,image/png,image/webp" hidden disabled={busy} onChange={(e) => { pick(e.target.files?.[0]); e.target.value = ''; }} />
        </label>
      )}
      {url && (
        <div className="row-actions">
          <label className="btn btn-sm" style={busy ? { opacity: 0.6, pointerEvents: 'none' } : undefined}>
            <ImagePlus size={15} /> {busy ? a.uploading : a.changeCover}
            <input type="file" accept="image/jpeg,image/png,image/webp" hidden disabled={busy} onChange={(e) => { pick(e.target.files?.[0]); e.target.value = ''; }} />
          </label>
          {!busy && <button type="button" className="btn btn-sm btn-ghost" onClick={() => onChange('', null)}>{a.removeCover}</button>}
        </div>
      )}
    </div>
  );
}

/** A numbered step of a form: its number (a tick when done), its title, and its fields. */
function Step({ n, title, done, optional, children }: { n: number; title: string; done?: boolean; optional?: boolean; children: ReactNode }) {
  const a = useAppT();
  return (
    <section className="xstep">
      <header className="xstep-head">
        <span className={`xstep-n ${done ? 'xstep-done' : ''}`}>{done ? <Check size={14} /> : n}</span>
        <b>{title}</b>{optional && <span className="muted small">· {a.x.optional}</span>}
      </header>
      <div className="xstep-body">{children}</div>
    </section>
  );
}

/** What the post looks like in the app's news feed: kind, cover, title, summary, then the text. */
function PostPreview({ d, cover, groupNames, files }: { d: PostInput; cover: string | null; groupNames: string; files: Record<string, string> }) {
  const a = useAppT();
  return (
    <div className="xphone" aria-label={a.x.preview}>
      <div className="xphone-notch" />
      <div className="xphone-screen">
        {cover ? <img src={cover} alt="" className="xphone-cover" /> : <div className="xphone-cover xphone-cover-empty">{KIND_ICON[d.kind]}</div>}
        <div className="xphone-body">
          <span className="app-kind">{a.kinds[d.kind]}</span>
          <h4>{d.title || a.x.untitled}</h4>
          {d.summary && <p className="xphone-summary">{d.summary}</p>}
          {d.body && <MarkdownPreview markdown={d.body} files={files} />}
        </div>
      </div>
      <div className="xphone-who"><Users size={13} /> {groupNames}{d.requiresContract ? ` · ${a.x.contractShort}` : ''}{d.showTo && d.showTo !== 'all' ? ` · ${showLabel(a, d.showTo)}` : ''}</div>
    </div>
  );
}

/** Who a post is for, in one line: students or parents, their groups, and "signed contract only". */
const audienceText = (a: ReturnType<typeof useAppT>, d: Pick<PostInput, 'showTo' | 'requiresContract'>, groups: string) =>
  [showLabel(a, d.showTo ?? 'all'), groups, d.requiresContract ? a.x.contractShort : ''].filter(Boolean).join(' · ');

function PostEditor({ post, onClose }: { post: AppPost | null; onClose: () => void }) {
  const a = useAppT();
  const toast = useToast();
  const qc = useQueryClient();
  const groups = useGroups().data || [];
  const [d, setD] = useState<PostInput>(post ? { kind: post.kind, title: post.title, summary: post.summary, body: post.body, groupIds: post.groupIds, requiresContract: post.requiresContract, showTo: post.showTo } : EMPTY_POST);
  const set = <K extends keyof PostInput>(k: K, v: PostInput[K]) => setD((x) => ({ ...x, [k]: v }));
  const [coverPreview, setCoverPreview] = useState<string | null>(post?.coverUrl ?? null);
  // Links for the images and PDFs in the body: those the post came with, plus the ones uploaded now.
  const [files, setFiles] = useState<Record<string, string>>(post?.files ?? {});
  const { lang } = useT();
  const fmt = (iso: string) => shortDateTime(iso, lang);
  // Push when it goes live (off until someone ticks it), and now or at a set time (a scheduled post keeps its time).
  const [choice, setChoice] = useState<PublishChoice>(() => startChoice(post));
  const [asking, setAsking] = useState(false);
  const save = useMutation({
    mutationFn: async (publish: boolean) => {
      const body = post?.notifiedAt ? d : { ...d, notify: choice.notify };
      const saved = post ? await api.patch<AppPost>(`/api/app/posts/${post.id}`, body) : await api.post<AppPost>('/api/app/posts', body);
      if (publish) {
        await api.post(`/api/app/posts/${saved.id}/publish`, { notify: body.notify, ...(choice.at ? { publishAt: new Date(choice.at).toISOString() } : {}) });
      }
      return publish ? (choice.at ? 'scheduled' : 'published') : 'saved';
    },
    onSuccess: (what) => {
      toast(what === 'scheduled' ? a.x.post.scheduledToast : what === 'published' ? a.published : a.saved);
      qc.invalidateQueries({ queryKey: ['app', 'posts'] });
      onClose();
    },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const names = d.groupIds.length ? d.groupIds.map((id) => groups.find((g) => g.id === id)?.name || id).join(', ') : a.x.allGroups;
  // A draft, or a post planned for later (its time can still change), can be published from here.
  const canPublish = !post || post.status === 'draft' || post.scheduled;
  // Students never see a template's blank: neither by publishing, nor by saving a post that is live or planned.
  const blanks = blanksIn(d);
  const visible = post?.status === 'published';
  const ready = () => { if (blanks.length) toast(a.x.post.blanksLeft(blanks.join(', ')), 'error'); return !blanks.length; };
  const keep = () => { if (!visible || ready()) save.mutate(false); };
  // Closing by Esc, the backdrop or Cancel asks first when something was typed and not saved.
  const [start] = useState(() => JSON.stringify(d));
  const dirty = JSON.stringify(d) !== start;
  const close = () => { if (!dirty || save.isPending || confirm(a.x.md.discardQ)) onClose(); };
  // ⌘/Ctrl+S saves (as a draft when the post is one), like any editor.
  const saveRef = useRef(() => {});
  saveRef.current = () => { if (d.title.trim() && !save.isPending) keep(); };
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') { e.preventDefault(); saveRef.current(); }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);
  return (
    <Modal title={post ? a.edit : a.newPost} onClose={close} size="lg"
      footer={<>
        <span className="muted small" style={{ marginRight: 'auto' }}>{a.x.md.saveHint}</span>
        <button className="btn" onClick={close}>{a.cancel}</button>
        <button className={`btn ${canPublish ? '' : 'btn-primary'}`} disabled={!d.title.trim() || save.isPending} onClick={keep}>{canPublish ? a.x.saveDraft : a.save}</button>
        {canPublish && <button className="btn btn-primary" disabled={!d.title.trim() || save.isPending || !validAt(choice.at)} onClick={() => { if (ready()) setAsking(true); }}>
          {choice.at ? <><CalendarClock size={15} /> {a.x.post.schedule}</> : <><Send size={15} /> {a.x.saveAndPublish}</>}</button>}
      </>}>
      <div className="xeditor">
        <div className="xeditor-form">
          <Step n={1} title={a.x.stepContent} done={!!d.title.trim() && !!d.body.trim()}>
            <ImportCard onImported={(r) => {
              if (d.body.trim() && !confirm(a.x.post.importReplaceQ)) return;
              setFiles((m) => ({ ...m, ...r.files }));
              setD((x) => ({ ...x, title: x.title.trim() ? x.title : r.title.slice(0, 160), summary: x.summary.trim() ? x.summary : r.summary.slice(0, 300), body: r.body }));
              if (r.cover && !coverPreview) { set('coverKey', r.cover); setCoverPreview(r.files[r.cover] ?? null); }
            }} />
            <Segmented value={d.kind} onChange={(v) => set('kind', v as PostKind)} options={(['news', 'blog', 'kt'] as PostKind[]).map((k) => ({ value: k, label: <>{KIND_ICON[k]} {a.kinds[k]}</> }))} />
            <label className="form-row"><span className="form-label">{a.postTitle} <span className="muted small">{a.x.chars(d.title.length, 160)}</span></span><input value={d.title} onChange={(e) => set('title', e.target.value)} maxLength={160} placeholder={a.x.titlePh} autoFocus /></label>
            <label className="form-row"><span className="form-label">{a.summary} <span className="muted small">{a.x.chars(d.summary.length, 300)}</span></span><input value={d.summary} onChange={(e) => set('summary', e.target.value)} maxLength={300} placeholder={a.x.summaryPh} /></label>
            <div className="form-row"><span className="form-label">{a.body}</span>
              <MarkdownField value={d.body} onChange={(v) => set('body', v)} placeholder={a.x.bodyPh} files={files}
                onFile={(key, preview) => setFiles((m) => ({ ...m, [key]: preview }))}
                onTemplate={(tpl) => setD((x) => ({ ...x, kind: x.title.trim() ? x.kind : tpl.kind, title: x.title.trim() ? x.title : tpl.title,
                  summary: x.summary.trim() ? x.summary : tpl.summary, body: tpl.body }))} />
            </div>
          </Step>
          <Step n={2} title={a.x.stepCover} done={!!coverPreview} optional>
            <CoverField url={coverPreview} onChange={(key, preview) => { set('coverKey', key); setCoverPreview(preview); }} />
          </Step>
          <Step n={3} title={a.x.stepAudience} done>
            <Segmented value={d.showTo ?? 'all'} onChange={(v) => set('showTo', v as PostShowTo)} options={SHOW_TO.map((k) => ({ value: k, label: <>{SHOW_ICON[k]} {showLabel(a, k)}</> }))} />
            <p className="muted small">{a.x.post.showHint}</p>
            <GroupPicker value={d.groupIds} onChange={(v) => set('groupIds', v)} allLabel={a.x.allGroups} />
            <label className="app-check"><input type="checkbox" checked={d.requiresContract} onChange={(e) => set('requiresContract', e.target.checked)} /> {a.contractOnly}</label>
          </Step>
          <Step n={4} title={a.x.post.stepPublish} done={!!post && post.status === 'published'}>
            {blanks.length > 0 && <Callout tone="warning">{a.x.post.blanksLeft(blanks.join(', '))}</Callout>}
            <PublishOptions value={choice} onChange={setChoice} audience={post?.audience} notifiedAt={post?.notifiedAt} canSchedule={canPublish} fmt={fmt} />
          </Step>
        </div>
        <aside className="xeditor-preview">
          <div className="form-label">{a.x.preview}</div>
          <PostPreview d={d} cover={coverPreview} groupNames={names} files={files} />
        </aside>
      </div>
      {asking && <PublishConfirm title={d.title} who={audienceText(a, d, names)} push={choice.notify && !post?.notifiedAt} when={choice.at && fmt(choice.at)} busy={save.isPending}
        onNo={() => setAsking(false)} onYes={() => { setAsking(false); save.mutate(true); }} />}
    </Modal>
  );
}

/** Posts in three folds: drafts to finish, what students see now, and the archive (closed). */
function Posts() {
  const a = useAppT();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const groups = useGroups().data || [];
  const [editing, setEditing] = useState<AppPost | 'new' | null>(null);
  const [publishing, setPublishing] = useState<AppPost | null>(null);
  const list = useQuery({ queryKey: ['app', 'posts', ''], queryFn: () => api.get<Page<AppPost>>('/api/app/posts') });
  const act = useMutation({
    mutationFn: ({ p, what }: { p: AppPost; what: 'publish' | 'archive' | 'unschedule' }) =>
      what === 'publish' ? api.post(`/api/app/posts/${p.id}/publish`)
        : what === 'unschedule' ? api.patch(`/api/app/posts/${p.id}`, { status: 'draft' })
          : api.del(`/api/app/posts/${p.id}`),
    onSuccess: (_r, v) => {
      toast(v.what === 'publish' ? a.published : v.what === 'unschedule' ? a.x.post.unscheduled : a.archived);
      qc.invalidateQueries({ queryKey: ['app', 'posts'] });
    },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const all = list.data?.items || [];
  const names = (ids: string[]) => (ids.length ? ids.map((id) => groups.find((g) => g.id === id)?.name || id).join(', ') : a.x.allGroups);
  const when = (iso: string) => shortDateTime(iso, lang);
  const row = (p: AppPost) => (
    <li key={p.id} className="xpost">
      <button type="button" className="xpost-main" onClick={() => setEditing(p)}>
        {p.coverUrl ? <img src={p.coverUrl} alt="" className="xpost-thumb" /> : <span className={`xpost-thumb xpost-icon xpost-${p.kind}`}>{KIND_ICON[p.kind]}</span>}
        <span className="xrow-text">
          <span className="xrow-name">{p.title}</span>
          <span className="xpost-summary">{p.summary}</span>
          <span className="xrow-sub">
            <span className="app-kind">{a.kinds[p.kind]}</span>
            <span className="xtag"><Users size={12} /> {names(p.groupIds)}</span>
            {p.requiresContract && <span className="xtag">{a.x.contractShort}</span>}
            {p.showTo !== 'all' && <span className="xtag">{SHOW_ICON[p.showTo]} {showLabel(a, p.showTo)}</span>}
            {p.scheduled && p.publishedAt
              ? <span className="xtag xtag-plan"><CalendarClock size={12} /> {a.x.post.scheduleFor(when(p.publishedAt))}</span>
              : <span>{shortDate(p.publishedAt || p.updatedAt, lang)}</span>}
            {(p.notify || p.notifiedAt) && <span className="xtag" title={p.notifiedAt ? a.x.post.notified(when(p.notifiedAt)) : a.x.post.notify}><BellRing size={12} /> {a.x.post.push}</span>}
            {p.status === 'published' && !p.scheduled && <span className="xtag"><Eye size={12} /> {a.x.post.reads(p.reads, p.audience)}</span>}
          </span>
        </span>
      </button>
      <div className="xrow-act">
        {p.status === 'draft' && <button className="btn btn-sm btn-primary" disabled={act.isPending} onClick={() => { const left = blanksIn(p); if (left.length) toast(a.x.post.blanksLeft(left.join(', ')), 'error'); else setPublishing(p); }}><Send size={14} /> {a.publish}</button>}
        <button className="btn btn-sm btn-ghost" onClick={() => setEditing(p)}><Pencil size={14} /> {a.edit}</button>
        {p.scheduled && <button className="btn btn-sm btn-ghost" disabled={act.isPending} onClick={() => act.mutate({ p, what: 'unschedule' })}><Undo2 size={14} /> {a.x.post.unschedule}</button>}
        {p.status === 'published' && !p.scheduled && <button className="btn btn-sm btn-ghost" disabled={act.isPending}
          onClick={() => { if (confirm(a.archiveConfirm(p.title))) act.mutate({ p, what: 'archive' }); }}><Archive size={14} /> {a.archive}</button>}
      </div>
    </li>
  );
  const drafts = all.filter((p) => p.status === 'draft');
  const planned = all.filter((p) => p.status === 'published' && p.scheduled);
  const live = all.filter((p) => p.status === 'published' && !p.scheduled);
  const old = all.filter((p) => p.status === 'archived');
  return (
    <div className="stack">
      <div className="xbar">
        <p className="xbar-text">{a.intro.posts}</p>
        <button className="btn btn-primary" onClick={() => setEditing('new')}><Plus size={16} /> {a.newPost}</button>
      </div>
      {list.isLoading && <Skeleton lines={4} />}
      {list.error && <AppError error={list.error} onRetry={() => list.refetch()} />}
      {list.data && all.length === 0 && <EmptyState icon={<Newspaper size={22} />} title={a.noPosts} action={<button className="btn btn-primary" onClick={() => setEditing('new')}><Plus size={16} /> {a.newPost}</button>} />}
      {drafts.length > 0 && <FoldCard title={a.x.drafts} count={drafts.length} hint={a.x.draftsHint} tone="warning"><ul className="xlist">{drafts.map(row)}</ul></FoldCard>}
      {planned.length > 0 && <FoldCard title={a.x.post.scheduled} count={planned.length} hint={a.x.post.scheduledHint} tone="neutral"><ul className="xlist">{planned.map(row)}</ul></FoldCard>}
      {live.length > 0 && <FoldCard title={a.x.live} count={live.length} hint={a.x.liveHint} tone="brand"><ul className="xlist">{live.map(row)}</ul></FoldCard>}
      {old.length > 0 && <FoldCard title={a.x.archive} count={old.length} hint={a.x.archiveHint} defaultOpen={false}><ul className="xlist">{old.map(row)}</ul></FoldCard>}
      {publishing && <PublishConfirm title={publishing.title} who={audienceText(a, publishing, names(publishing.groupIds))} push={publishing.notify && !publishing.notifiedAt} when={null}
        onNo={() => setPublishing(null)} onYes={() => { act.mutate({ p: publishing, what: 'publish' }); setPublishing(null); }} />}
      {editing && <PostEditor post={editing === 'new' ? null : editing} onClose={() => setEditing(null)} />}
    </div>
  );
}

/* ───────────── Announcements ───────────── */

const ANN_TITLE_MAX = 120;
const ANN_BODY_MAX = 1000;
const ANN_STUDENTS_MAX = 500; // the API's limit; more than that is a group

type Audience = 'all' | 'groups' | 'students';
interface PickedStudent { id: string; name: string }

const studentName = (s: Pick<AppStudent, 'firstName' | 'lastName' | 'email' | 'phone'>) =>
  `${s.lastName} ${s.firstName}`.trim() || s.email || s.phone || '-';

/** "Bat, Saraa +3": a few names, then how many more. */
function namesShort(names: string[], max = 3) {
  return names.length <= max ? names.join(', ') : `${names.slice(0, max).join(', ')} +${names.length - max}`;
}

/** Students picked by name: search the app's accounts (name, e-mail, phone), click to add, × to remove. */
function StudentPicker({ value, onChange }: { value: PickedStudent[]; onChange: (v: PickedStudent[]) => void }) {
  const a = useAppT();
  const groups = useGroups().data || [];
  const [text, setText] = useState('');
  const [q, setQ] = useState('');
  useEffect(() => { const h = setTimeout(() => setQ(text.trim()), 300); return () => clearTimeout(h); }, [text]);
  const found = useQuery({
    queryKey: ['app', 'students', 'pick', q],
    queryFn: () => api.get<Page<AppStudent>>(`/api/app/students?${qs({ q, limit: 20 })}`),
    enabled: q.length > 0,
  });
  const picked = new Set(value.map((s) => s.id));
  const toggle = (s: AppStudent) => onChange(picked.has(s.id) ? value.filter((x) => x.id !== s.id) : [...value, { id: s.id, name: studentName(s) }]);
  const full = value.length >= ANN_STUDENTS_MAX;
  return (
    <div className="stack xstudents">
      {value.length > 0 && (
        <div className="chips-row" aria-label={a.x.pickedN(value.length)}>
          {value.map((s) => (
            <span key={s.id} className="chip chip-on xchip">
              {s.name}
              <button type="button" aria-label={a.x.removeStudent(s.name)} onClick={() => onChange(value.filter((x) => x.id !== s.id))}><X size={13} /></button>
            </span>
          ))}
        </div>
      )}
      <label className="xsearch">
        <Search size={15} aria-hidden />
        <input value={text} onChange={(e) => setText(e.target.value)} placeholder={a.x.searchStudents} aria-label={a.x.searchStudents} autoFocus />
      </label>
      {q && found.isLoading && <Skeleton lines={2} />}
      {q && found.error && <AppError error={found.error} onRetry={() => found.refetch()} />}
      {q && found.data && (found.data.items.length === 0
        ? <p className="muted small">{a.x.noStudentsFound}</p>
        : (
          <ul className="xlist xpick-list">
            {found.data.items.map((s) => {
              const on = picked.has(s.id);
              const g = groups.find((x) => x.id === s.group);
              return (
                <li key={s.id}>
                  <button type="button" className={`xpick-row ${on ? 'on' : ''}`} aria-pressed={on} disabled={!on && full} onClick={() => toggle(s)}>
                    <Avatar name={studentName(s)} size={28} />
                    <span className="xrow-text">
                      <span className="xrow-name">{studentName(s)}</span>
                      <span className="xrow-sub">{[g?.name, s.phone || s.email].filter(Boolean).join(' · ')}</span>
                    </span>
                    {on ? <Check size={16} className="xpick-check" /> : <Plus size={16} className="muted" />}
                  </button>
                </li>
              );
            })}
          </ul>
        ))}
      {!q && value.length === 0 && <p className="muted small">{a.x.searchStudentsHint}</p>}
      {full && <p className="muted small">{a.x.tooManyStudents(ANN_STUDENTS_MAX)}</p>}
    </div>
  );
}

/** A push notification in three steps: what it says (with the phone's lock-screen preview), who gets it, then a
 *  last look before it goes out, because it can't be taken back. */
function Composer({ onClose }: { onClose: () => void }) {
  const a = useAppT();
  const toast = useToast();
  const qc = useQueryClient();
  const groups = useGroups().data || [];
  const [step, setStep] = useState(1);
  const [title, setTitle] = useState('');
  const [body, setBody] = useState('');
  const [audience, setAudience] = useState<Audience>('all');
  const [groupIds, setGroupIds] = useState<string[]>([]);
  const [students, setStudents] = useState<PickedStudent[]>([]);
  const [route, setRoute] = useState('');
  const who = audience === 'groups' ? groupIds.map((id) => groups.find((g) => g.id === id)?.name || id).join(', ')
    : audience === 'students' ? namesShort(students.map((s) => s.name))
      : a.x.allStudents;
  const send = useMutation({
    mutationFn: () => api.post<AppAnnouncement>('/api/app/announcements', {
      title, body, route,
      groupIds: audience === 'groups' ? groupIds : [],
      studentIds: audience === 'students' ? students.map((s) => s.id) : [],
    }),
    onSuccess: (x) => { toast(a.sentTo(x.recipients)); qc.invalidateQueries({ queryKey: ['app', 'announcements'] }); onClose(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const ready = !!title.trim() && !!body.trim();
  const whoReady = audience === 'all' || (audience === 'groups' ? groupIds.length > 0 : students.length > 0);
  const canGo = (n: number) => n <= 1 || (ready && (n <= 2 || whoReady));
  const steps = [a.x.stepWhat, a.x.stepWho, a.x.stepCheck];
  const preview = (
    <div className="xlock" aria-label={a.x.lockPreview}>
      <div className="xlock-note">
        <div className="xlock-app"><span className="xlock-icon">E</span> Eduline <span className="muted">· {a.x.now}</span></div>
        <b>{title || a.annTitle}</b>
        <p>{body || a.annBody}</p>
      </div>
    </div>
  );
  return (
    <Modal title={a.newAnnouncement} onClose={onClose} size="lg"
      footer={<>
        {step > 1 ? <button className="btn" onClick={() => setStep(step - 1)}><ArrowLeft size={15} /> {a.x.back}</button> : <button className="btn" onClick={onClose}>{a.cancel}</button>}
        {step < 3
          ? <button className="btn btn-primary" disabled={!canGo(step + 1)} onClick={() => setStep(step + 1)}>{a.x.next} <ArrowRight size={15} /></button>
          : <button className="btn btn-primary" disabled={!canGo(3) || send.isPending} onClick={() => send.mutate()}><Send size={15} /> {a.x.sendNow(who)}</button>}
      </>}>
      <ol className="xsteps">
        {steps.map((s, i) => (
          <li key={s} className={i + 1 === step ? 'on' : i + 1 < step ? 'done' : ''}>
            <button type="button" disabled={i + 1 > step && !canGo(i + 1)} onClick={() => setStep(i + 1)}>
              <span className="xstep-n">{i + 1 < step ? <Check size={13} /> : i + 1}</span> {s}
            </button>
          </li>
        ))}
      </ol>
      <div className="xcompose">
        <div className="stack">
          {step === 1 && (
            <>
              <label className="form-row"><span className="form-label">{a.annTitle} <span className="muted small">{a.x.chars(title.length, ANN_TITLE_MAX)}</span></span>
                <input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={ANN_TITLE_MAX} autoFocus /></label>
              <label className="form-row"><span className="form-label">{a.annBody} <span className="muted small">{a.x.chars(body.length, ANN_BODY_MAX)}</span></span>
                <textarea rows={5} value={body} onChange={(e) => setBody(e.target.value)} maxLength={ANN_BODY_MAX} /></label>
            </>
          )}
          {step === 2 && (
            <>
              <div className="form-row"><span className="form-label">{a.sendTo}</span>
                <Segmented value={audience} onChange={setAudience} options={[
                  { value: 'all', label: <><Users size={15} /> {a.x.allStudents}</> },
                  { value: 'groups', label: <><Boxes size={15} /> {a.x.byGroup}</> },
                  { value: 'students', label: <><GraduationCap size={15} /> {a.x.pickStudents}</> },
                ]} />
              </div>
              {audience === 'all' && <p className="muted small">{a.x.allStudentsHint}</p>}
              {audience === 'groups' && <GroupPicker value={groupIds} onChange={setGroupIds} noAll />}
              {audience === 'students' && <StudentPicker value={students} onChange={setStudents} />}
              <label className="form-row narrow"><span className="form-label">{a.opens}</span>
                <select value={route} onChange={(e) => setRoute(e.target.value)} aria-describedby="ann-opens-hint">
                  {Object.entries(a.routes).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
                </select>
                <span id="ann-opens-hint" className="muted small">{a.opensHint}</span>
              </label>
            </>
          )}
          {step === 3 && (
            <>
              <dl className="xkv xkv-big">
                <dt>{a.sendTo}</dt><dd><b>{audience === 'students' ? students.map((s) => s.name).join(', ') : who}</b>
                  {audience === 'students' && <span className="muted"> · {a.recipients(students.length)}</span>}</dd>
                <dt>{a.opens}</dt><dd>{a.routes[route] || route}</dd>
              </dl>
              <Callout tone="warning" icon={<BellRing size={18} />} title={a.x.cantUndo}>{a.sendConfirm(who)}</Callout>
            </>
          )}
        </div>
        <aside><div className="form-label">{a.x.lockPreview}</div>{preview}</aside>
      </div>
    </Modal>
  );
}

function Announcements() {
  const a = useAppT();
  const { lang } = useT();
  const groups = useGroups().data || [];
  const [open, setOpen] = useState(false);
  const [expanded, setExpanded] = useState<string | null>(null);
  const list = useQuery({ queryKey: ['app', 'announcements'], queryFn: () => api.get<Page<AppAnnouncement>>('/api/app/announcements') });
  const kt = useKtT();
  // A KT offer (sent from the KT workspace) goes to students with a KT number, not to "all students".
  const names = (x: AppAnnouncement) => (x.ktPlanIds ? `KT · ${x.ktPlanIds.length ? `${kt.oAudiencePlans} (${x.ktPlanIds.length})` : kt.oAudienceAll}`
    : x.students?.length ? namesShort(x.students.map((s) => s.name))
    : x.groupIds.length ? x.groupIds.map((id) => groups.find((g) => g.id === id)?.name || id).join(', ') : a.x.allStudents);
  const items = list.data?.items || [];
  const startOfDay = new Date(); startOfDay.setHours(0, 0, 0, 0);
  const t0 = startOfDay.getTime();
  const when = (iso: string) => { const t = Date.parse(iso); return t >= t0 ? 'today' : t >= t0 - 6 * 864e5 ? 'week' : 'earlier'; };
  const buckets: [string, string, boolean][] = [['today', a.x.today, true], ['week', a.x.thisWeek, true], ['earlier', a.x.earlier, false]];
  return (
    <div className="stack">
      <div className="xbar">
        <p className="xbar-text">{a.intro.announce}</p>
        <button className="btn btn-primary" onClick={() => setOpen(true)}><BellRing size={16} /> {a.newAnnouncement}</button>
      </div>
      {list.isLoading && <Skeleton lines={3} />}
      {list.error && <AppError error={list.error} onRetry={() => list.refetch()} />}
      {list.data && items.length === 0 && <EmptyState icon={<BellRing size={22} />} title={a.noAnnouncements} action={<button className="btn btn-primary" onClick={() => setOpen(true)}><BellRing size={16} /> {a.newAnnouncement}</button>} />}
      {buckets.map(([k, label, def]) => {
        const rows = items.filter((x) => when(x.createdAt) === k);
        if (!rows.length) return null;
        return (
          <FoldCard key={k} title={label} count={rows.length} defaultOpen={def || !items.some((x) => when(x.createdAt) !== 'earlier')}>
            <ul className="xlist">
              {rows.map((x) => (
                <li key={x.id} className={`xrow-wrap ${expanded === x.id ? 'xrow-open' : ''}`}>
                  <button type="button" className="xrow-main xann" aria-expanded={expanded === x.id} onClick={() => setExpanded(expanded === x.id ? null : x.id)}>
                    <span className="xann-icon"><BellRing size={16} /></span>
                    <span className="xrow-text">
                      <span className="xrow-name">{x.title}</span>
                      <span className={expanded === x.id ? 'xann-body' : 'xpost-summary'}>{x.body}</span>
                      <span className="xrow-sub">
                        <span className="xtag" title={x.students?.length ? x.students.map((s) => s.name).join(', ') : undefined}>{x.students?.length ? <GraduationCap size={12} /> : <Users size={12} />} {names(x)}</span>
                        {x.data?.route ? <span className="xtag">{a.x.opensIn(a.routes[x.data.route] || x.data.route)}</span> : null}
                        {x.recipients > 0 && <span className="xtag">{a.opened(x.read, x.recipients)}</span>}
                        <span>{shortDate(x.createdAt, lang)}</span>
                      </span>
                    </span>
                    <span className="xann-count"><b>{x.recipients}</b><small>{a.recipients(x.recipients).replace(String(x.recipients), '').trim()}</small></span>
                  </button>
                </li>
              ))}
            </ul>
          </FoldCard>
        );
      })}
      {open && <Composer onClose={() => setOpen(false)} />}
    </div>
  );
}

/* ───────────── Schools ───────────── */

/** The app's schools: shown or hidden, one switch each. */
function Schools() {
  const a = useAppT();
  const toast = useToast();
  const qc = useQueryClient();
  const [text, setText] = useState('');
  const [q, setQ] = useState('');
  const [show, setShow] = useState<'' | 'shown' | 'hidden'>('');
  const [kind, setKind] = useState<'' | 'degree' | 'language'>('');
  const [adding, setAdding] = useState(false);
  const [importing, setImporting] = useState(false);
  const nav = useNavigate();
  const st = useSchoolT();
  const si = useSchoolInfoT();
  useEffect(() => { const h = setTimeout(() => setQ(text.trim()), 300); return () => clearTimeout(h); }, [text]);
  const list = useQuery({ queryKey: ['app', 'schools', q], queryFn: () => loadSchools(q) });
  const toggle = useMutation({
    mutationFn: (s: AppSchool) => api.patch<AppSchool>(`/api/app/schools/${s.id}`, { published: s.published === false }),
    onSuccess: (s) => { toast(s.published === false ? a.hidden : a.visible); qc.invalidateQueries({ queryKey: ['app', 'schools'] }); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  // Language centres are another list in the app: counted apart, "shown" is the number a student sees
  const file = useExport(); // the server writes this one down itself
  const isLang = (s: AppSchool) => s.kind === 'language_school';
  const every = list.data?.items || [];
  const langN = every.filter(isLang).length;
  const all = every.filter((s) => !kind || (kind === 'language') === isLang(s));
  const shownN = all.filter((s) => s.published !== false).length;
  const items = all.filter((s) => !show || (show === 'shown') === (s.published !== false));
  return (
    <div className="stack">
      <div className="xbar">
        <label className="app-search"><Search size={16} /><input value={text} onChange={(e) => setText(e.target.value)} placeholder={a.x.searchSchools} aria-label={a.x.searchSchools} /></label>
        {list.data?.full && <button className="btn btn-primary" onClick={() => setAdding(true)}><Plus size={16} /> {a.schoolEdit.add}</button>}
        {list.data?.full && file.allowed && <a className="btn" href="/admin/v1/schools/export" download title={st.exportHint}><Download size={16} /> {st.export}</a>}
        {list.data?.full && <button className="btn" onClick={() => setImporting(true)}><FileUp size={16} /> {si.imp.button}</button>}
        {list.data?.full && <Link className="btn btn-ghost" to="/schools">{si.nav}</Link>}
      </div>
      {importing && <SchoolImport onClose={() => setImporting(false)} />}
      {adding && <AddSchool onClose={() => setAdding(false)} onCreated={(id) => nav(`/app/schools/${id}`)} />}
      {list.data && <Chips value={kind} onChange={setKind} options={[
        { value: '', label: a.x.all, count: every.length }, { value: 'degree', label: a.x.degreeSchools, count: every.length - langN },
        { value: 'language', label: a.x.languageSchools, count: langN },
      ]} />}
      {list.data && <Chips value={show} onChange={setShow} options={[
        { value: '', label: a.x.all, count: all.length }, { value: 'shown', label: a.x.shownN(shownN).replace(/\s*\d+$/, ''), count: shownN },
        { value: 'hidden', label: a.x.hiddenN(all.length - shownN).replace(/\s*\d+$/, ''), count: all.length - shownN },
      ]} />}
      {list.data && !list.data.full && <Callout tone="info">{a.schoolsPartial}</Callout>}
      {list.isLoading && <Skeleton lines={4} />}
      {list.error && <AppError error={list.error} onRetry={() => list.refetch()} />}
      {list.data && (items.length === 0 ? <EmptyState icon={<School size={22} />} title={a.noSchools} /> : (
        <div className="card card-flush">
          <ul className="xlist">
            {items.map((s) => {
              const shown = s.published !== false;
              return (
                <li key={s.id} className={`xrow ${shown ? '' : 'xrow-dim'}`}>
                  <span className="xrow-main xrow-static">
                    <span className="xpost-thumb xpost-icon"><School size={16} /></span>
                    <span className="xrow-text">
                      <span className="xrow-name">{s.name}</span>
                      <span className="xrow-sub">
                        {s.city && <span>{s.city}</span>}
                        {s.degrees.length > 0 && <span className="xtag">{s.degrees.join(', ').toUpperCase()}</span>}
                        {s.hasScholarship && <span className="xtag xtag-ok">{a.scholarship}</span>}
                        {s.hasDorm && <span className="xtag">{a.dorm}</span>}
                        {!!s.missing?.length && <span className="xrow-missing">{a.x.missing(s.missing.map((k) => a.schoolEdit.details[k] || k).join(', '))}</span>}
                      </span>
                    </span>
                  </span>
                  {list.data!.full && <Link className="btn btn-sm" to={`/app/schools/${s.id}`}><Pencil size={14} /> {a.schoolEdit.edit}</Link>}
                  <label className="xswitch" title={shown ? a.hide : a.show}>
                    <input type="checkbox" role="switch" checked={shown} disabled={toggle.isPending || !list.data!.full} onChange={() => toggle.mutate(s)} />
                    <span className="xswitch-track"><span className="xswitch-dot" /></span>
                    <span className="xswitch-label">{shown ? <><Eye size={14} /> {a.x.inApp}</> : <><EyeOff size={14} /> {a.hidden}</>}</span>
                  </label>
                </li>
              );
            })}
          </ul>
        </div>
      ))}
    </div>
  );
}

/* ───────────── Groups & packages ───────────── */

/** Groups as cards: rename in place, packages listed, add or remove a package without leaving the card. */
function Groups() {
  const a = useAppT();
  const groups = useGroups();
  if (groups.isLoading) return <Skeleton lines={3} />;
  if (groups.error) return <AppError error={groups.error} onRetry={() => groups.refetch()} />;
  return (
    <div className="stack">
      <p className="xbar-text">{a.intro.groups}</p>
      <div className="app-groups">{(groups.data || []).map((g) => <GroupCard key={g.id} g={g} />)}</div>
    </div>
  );
}

function GroupCard({ g }: { g: AppGroup }) {
  const a = useAppT();
  const toast = useToast();
  const qc = useQueryClient();
  const [renaming, setRenaming] = useState<string | null>(null);
  const [adding, setAdding] = useState(false);
  const [name, setName] = useState('');
  const [desc, setDesc] = useState('');
  const [asking, setAsking] = useState<string | null>(null);
  const done = () => { toast(a.saved); qc.invalidateQueries({ queryKey: ['app', 'groups'] }); };
  const fail = (e: unknown) => toast((e as Error).message, 'error');
  const rename = useMutation({ mutationFn: (v: string) => api.patch(`/api/app/groups/${g.id}`, { name: v }), onSuccess: () => { done(); setRenaming(null); }, onError: fail });
  const add = useMutation({
    mutationFn: () => api.post('/api/app/packages', { groupId: g.id, name, description: desc }),
    onSuccess: () => { done(); setAdding(false); setName(''); setDesc(''); }, onError: fail,
  });
  const remove = useMutation({ mutationFn: (id: string) => api.patch(`/api/app/packages/${id}`, { active: false }), onSuccess: () => { done(); setAsking(null); }, onError: fail });
  return (
    <section className="card xgroup">
      <header className="xgroup-head">
        <span className="xgroup-mascot" aria-hidden>{g.mascot || <Boxes size={18} />}</span>
        {renaming === null ? (
          <>
            <h3>{g.name}</h3>
            <button className="icon-btn" title={a.rename} aria-label={a.rename} onClick={() => setRenaming(g.name)}><Pencil size={15} /></button>
          </>
        ) : (
          <form className="xinline" onSubmit={(e) => { e.preventDefault(); const v = renaming.trim(); if (v && v !== g.name) rename.mutate(v); else setRenaming(null); }}>
            <input value={renaming} onChange={(e) => setRenaming(e.target.value)} autoFocus aria-label={a.rename} />
            <button className="icon-btn" type="submit" title={a.save} aria-label={a.save} disabled={rename.isPending}><Check size={16} /></button>
            <button className="icon-btn" type="button" title={a.cancel} aria-label={a.cancel} onClick={() => setRenaming(null)}><X size={16} /></button>
          </form>
        )}
        <span className="xfold-count">{g.packages.length}</span>
      </header>
      {g.packages.length === 0 ? <p className="muted small">{a.x.noPackages}</p> : (
        <ul className="xpkgs">
          {g.packages.map((p) => (
            <li key={p.id}>
              <span className="xpkg-text"><b>{p.name}</b>{p.description && <small className="muted">{p.description}</small>}</span>
              {asking === p.id ? (
                <span className="xconfirm">{a.x.removeQ}
                  <button className="btn btn-sm btn-danger" disabled={remove.isPending} onClick={() => remove.mutate(p.id)}>{a.x.yes}</button>
                  <button className="btn btn-sm btn-ghost" onClick={() => setAsking(null)}>{a.x.no}</button>
                </span>
              ) : <button className="icon-btn" title={a.remove} aria-label={a.remove} onClick={() => setAsking(p.id)}><Trash2 size={15} /></button>}
            </li>
          ))}
        </ul>
      )}
      {adding ? (
        <form className="xadd" onSubmit={(e) => { e.preventDefault(); if (name.trim()) add.mutate(); }}>
          <input value={name} onChange={(e) => setName(e.target.value)} placeholder={a.name} aria-label={a.name} autoFocus />
          <input value={desc} onChange={(e) => setDesc(e.target.value)} placeholder={a.description} aria-label={a.description} />
          <div className="row-actions">
            <button type="button" className="btn btn-sm btn-ghost" onClick={() => setAdding(false)}>{a.cancel}</button>
            <button type="submit" className="btn btn-sm btn-primary" disabled={!name.trim() || add.isPending}>{a.save}</button>
          </div>
        </form>
      ) : <button className="btn btn-sm xgroup-add" onClick={() => setAdding(true)}><Plus size={14} /> {a.addPackage}</button>}
    </section>
  );
}
