// "Апп": admin for the students' mobile app. Data comes from the app backend through /api/app (worker/routes/app.ts).
// Simple by default: one list and one main button per tab; filters appear in Дэлгэрэнгүй (advanced) mode.
import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { NavLink, Navigate, Route, Routes } from 'react-router';
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Users, MessageCircle, Newspaper, BellRing, School, Boxes, GraduationCap, Plus, Send, RefreshCw, ExternalLink, Archive, Eye, EyeOff, Search, Trash2, Pencil, ImagePlus,
} from 'lucide-react';
import { api, ApiError, qs } from '../api';
import { GO } from '../backend';
import { useAppT } from '../appText';
import { Avatar, Badge, Callout, Card, EmptyState, ErrorBox, Modal, PageHeader, Progress, Segmented, Skeleton, useMode, useToast } from '../components/ui';
import { useOpenRecord } from '../components/RecordView';
import { AppError, ChatThread, useAppAccess } from '../components/AppPanel';
import { shortDate, type Me } from '../lib';
import { useT } from '../i18n';
import type {
  TrainingClass, TrainingDetail, TrainingEnrollment, TrainingOverview, AttendanceDay, AttendanceMark, ClassFees,
  AppAnnouncement, AppConversation, AppGroup, AppMessage, AppPost, AppSchool, AppStudent, BitrixLinkStatus, CoverUpload, Page, PostInput, PostKind,
} from '../../shared/appapi';

const useGroups = () => useQuery({ queryKey: ['app', 'groups'], queryFn: () => api.get<AppGroup[]>('/api/app/groups'), staleTime: 10 * 60_000 });

const LINK_TONE: Record<BitrixLinkStatus, 'success' | 'warning' | 'danger' | 'neutral' | 'brand'> = {
  matched: 'success', created: 'brand', pending: 'warning', skipped: 'neutral', error: 'danger',
};

export function MobileAppScreen({ me }: { me: Me }) {
  const a = useAppT();
  const access = useAppAccess();
  if (access.isLoading) return <div className="page"><Skeleton lines={4} /></div>;
  if (access.error) return <div className="page"><ErrorBox error={access.error} /></div>;
  const x = access.data!;
  const tabs: { to: string; label: string; icon: ReactNode; on: boolean; el: ReactNode }[] = [
    { to: 'users', label: a.tabs.users, icon: <Users size={15} />, on: x.users, el: <AppUsers /> },
    { to: 'chat', label: a.tabs.chat, icon: <MessageCircle size={15} />, on: x.chatInbox, el: <ChatInbox /> },
    { to: 'posts', label: a.tabs.posts, icon: <Newspaper size={15} />, on: x.posts, el: <Posts /> },
    { to: 'announce', label: a.tabs.announce, icon: <BellRing size={15} />, on: x.announce, el: <Announcements /> },
    { to: 'training', label: a.tabs.training, icon: <GraduationCap size={15} />, on: x.training, el: <Training /> },
    { to: 'schools', label: a.tabs.schools, icon: <School size={15} />, on: x.schools, el: <Schools /> },
    { to: 'groups', label: a.tabs.groups, icon: <Boxes size={15} />, on: x.groups, el: <Groups /> },
  ].filter((t) => t.on);
  void me;
  return (
    <div className="page">
      <PageHeader title={a.title} subtitle={a.subtitle} />
      {!x.configured && <Callout tone="warning" title={a.notConfiguredTitle}>{a.notConfiguredBody}</Callout>}
      <div className="tabs tabs-nav">
        {tabs.map((t) => <NavLink key={t.to} to={`/app/${t.to}`}>{t.icon} {t.label}</NavLink>)}
      </div>
      <Routes>
        <Route index element={tabs[0] ? <Navigate to={`/app/${tabs[0].to}`} replace /> : <EmptyState />} />
        {tabs.map((t) => <Route key={t.to} path={t.to} element={t.el} />)}
      </Routes>
    </div>
  );
}

/* ───────────── Users ───────────── */

/** Schools for the editor. The Worker answers with `full`; on the Go API the admin list (with hidden schools) may
 *  not exist yet, so fall back to the app's own public list, as the Worker did. */
async function loadSchools(q: string): Promise<Page<AppSchool> & { full: boolean }> {
  if (!GO) return api.get(`/api/app/schools?${qs({ q })}`);
  try {
    return { ...(await api.get<Page<AppSchool>>(`/api/app/schools?${qs({ q })}`)), full: true };
  } catch (e) {
    if (!(e instanceof ApiError) || ![404, 405, 501].includes(e.status) && e.code !== 'app_not_ready') throw e;
    return { ...(await api.get<Page<AppSchool>>(`/v1/schools?${qs({ q, limit: 200 })}`)), full: false };
  }
}

function AppUsers() {
  const a = useAppT();
  const { lang } = useT();
  const { mode } = useMode();
  const toast = useToast();
  const qc = useQueryClient();
  const openRec = useOpenRecord();
  const groups = useGroups().data || [];
  const [text, setText] = useState('');
  const [q, setQ] = useState('');
  const [group, setGroup] = useState('');
  const [status, setStatus] = useState<'' | BitrixLinkStatus>('');
  useEffect(() => { const h = setTimeout(() => setQ(text.trim()), 300); return () => clearTimeout(h); }, [text]);
  const list = useInfiniteQuery({
    queryKey: ['app', 'students', q, group, status],
    initialPageParam: '',
    queryFn: ({ pageParam }) => api.get<Page<AppStudent>>(`/api/app/students?${qs({ q, group, status, cursor: pageParam })}`),
    getNextPageParam: (p) => p.nextCursor || undefined,
  });
  const relink = useMutation({
    mutationFn: (id: string) => api.post<AppStudent>(`/api/app/students/${id}/relink`),
    onSuccess: () => { toast(a.relinked); qc.invalidateQueries({ queryKey: ['app', 'students'] }); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const rows = list.data?.pages.flatMap((p) => p.items) || [];
  const groupName = (id: string | null) => groups.find((g) => g.id === id)?.name || id || '—';
  return (
    <div className="stack">
      <p className="page-sub">{a.intro.users}</p>
      <div className="app-toolbar">
        <label className="app-search"><Search size={16} /><input value={text} onChange={(e) => setText(e.target.value)} placeholder={a.search} aria-label={a.search} /></label>
        {mode === 'advanced' && (
          <>
            <select value={group} onChange={(e) => setGroup(e.target.value)} aria-label={a.allGroups}>
              <option value="">{a.allGroups}</option>
              {groups.map((g) => <option key={g.id} value={g.id}>{g.name}</option>)}
            </select>
            <select value={status} onChange={(e) => setStatus(e.target.value as BitrixLinkStatus)} aria-label={a.allStatuses}>
              <option value="">{a.allStatuses}</option>
              {(Object.keys(a.link) as BitrixLinkStatus[]).map((s) => <option key={s} value={s}>{a.link[s]}</option>)}
            </select>
          </>
        )}
        {mode !== 'advanced' && <Segmented size="sm" value={status === 'error' ? 'error' : ''} onChange={(v) => setStatus(v as '' | 'error')}
          options={[{ value: '', label: a.allStatuses }, { value: 'error', label: a.onlyProblems }]} />}
      </div>
      {list.isLoading && <Skeleton lines={5} />}
      {list.error && <AppError error={list.error} onRetry={() => list.refetch()} />}
      {list.data && (rows.length === 0 ? <EmptyState title={a.noUsers} /> : (
        <Card flush>
          <ul className="wlist">
            {rows.map((s) => {
              const name = `${s.lastName} ${s.firstName}`.trim() || s.email || s.phone || '—';
              const card = s.bitrixDealId ? { entityTypeId: 2, id: s.bitrixDealId } : null;
              return (
                <li key={s.id} className="wrow-wrap">
                  <div className="wrow app-row" onClick={() => card && openRec(card)} style={{ cursor: card ? 'pointer' : 'default' }}>
                    <Avatar name={name} size={32} />
                    <div className="wrow-who">
                      <div className="wrow-name">{name}</div>
                      <div className="wrow-sub">{[s.phone, s.email].filter(Boolean).join(' · ')}</div>
                    </div>
                    <div className="wrow-stage">
                      <Badge tone={LINK_TONE[s.bitrixStatus]} title={s.bitrixError || undefined}>{a.link[s.bitrixStatus]}</Badge>
                      {mode === 'advanced' && s.bitrixError && <span className="wrow-days">{s.bitrixError}</span>}
                    </div>
                    <div className="wrow-aside">
                      <div className="wrow-tag">{groupName(s.group)}</div>
                      <div className="wrow-days">{a.signedUp} {shortDate(s.createdAt, lang)}{s.contractSignedAt ? ` · ${a.contract}` : ''}</div>
                    </div>
                    <div className="wrow-action">
                      {card ? <button className="icon-btn" title={a.openCard} aria-label={a.openCard} onClick={(e) => { e.stopPropagation(); openRec(card); }}><ExternalLink size={16} /></button>
                        : <button className="btn btn-sm" disabled={relink.isPending} onClick={(e) => { e.stopPropagation(); relink.mutate(s.id); }}><RefreshCw size={14} /> {a.relink}</button>}
                    </div>
                  </div>
                </li>
              );
            })}
          </ul>
          {list.hasNextPage && <div className="wlist-more"><button className="btn btn-sm" disabled={list.isFetchingNextPage} onClick={() => list.fetchNextPage()}>{a.more}</button></div>}
        </Card>
      ))}
    </div>
  );
}

/* ───────────── Chat ───────────── */

function ChatInbox() {
  const a = useAppT();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const [sel, setSel] = useState<string | null>(null);
  const convs = useQuery({ queryKey: ['app', 'convs'], queryFn: () => api.get<Page<AppConversation>>('/api/app/conversations'), refetchInterval: 30_000 });
  const msgs = useQuery({
    queryKey: ['app', 'msgs', sel], enabled: !!sel, refetchInterval: 15_000,
    queryFn: () => api.get<Page<AppMessage>>(`/api/app/conversations/${sel}/messages`),
  });
  const send = useMutation({
    mutationFn: (body: string) => api.post<AppMessage>(`/api/app/conversations/${sel}/messages`, { body }),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['app', 'msgs', sel] }); qc.invalidateQueries({ queryKey: ['app', 'convs'] }); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const first = convs.data?.items[0]?.id;
  useEffect(() => { if (!sel && first) setSel(first); }, [sel, first]);
  if (convs.isLoading) return <Skeleton lines={5} />;
  if (convs.error) return <AppError error={convs.error} onRetry={() => convs.refetch()} />;
  const items = convs.data!.items;
  if (!items.length) return <EmptyState icon={<MessageCircle size={22} />} title={a.chatEmpty} />;
  const cur = items.find((c) => c.id === sel);
  return (
    <div className="stack">
      <p className="page-sub">{a.intro.chat}</p>
      <div className="app-chat card card-flush">
        <ul className="app-convs">
          {items.map((c) => (
            <li key={c.id}>
              <button className={`app-conv ${c.id === sel ? 'on' : ''}`} onClick={() => { setSel(c.id); qc.invalidateQueries({ queryKey: ['app', 'convs'] }); }}>
                <Avatar name={c.studentName || '?'} size={30} />
                <span className="app-conv-main"><b>{c.studentName || '—'}</b><small>{c.lastMessage || ''}</small></span>
                <span className="app-conv-side">
                  <small className="muted">{shortDate(c.lastMessageAt, lang)}</small>
                  {c.unread > 0 && <Badge tone="brand">{a.unread(c.unread)}</Badge>}
                </span>
              </button>
            </li>
          ))}
        </ul>
        <div className="app-chat-pane">
          {!cur ? <EmptyState title={a.pickChat} /> : msgs.error ? <AppError error={msgs.error} /> : msgs.isLoading ? <Skeleton lines={3} /> : (
            <>
              <div className="app-chat-head"><b>{cur.studentName}</b></div>
              <ChatThread messages={msgs.data?.items || []} canWrite onSend={(b) => send.mutateAsync(b)} sending={send.isPending} emptyText={a.noMessages} />
            </>
          )}
        </div>
      </div>
    </div>
  );
}

/* ───────────── Posts ───────────── */

const EMPTY_POST: PostInput = { kind: 'news', title: '', summary: '', body: '', groupIds: [], requiresContract: false };

function GroupPicker({ value, onChange }: { value: string[]; onChange: (v: string[]) => void }) {
  const a = useAppT();
  const groups = useGroups().data || [];
  const toggle = (id: string) => onChange(value.includes(id) ? value.filter((x) => x !== id) : [...value, id]);
  return (
    <div className="row-actions" role="group">
      <button type="button" className={`btn btn-sm ${value.length === 0 ? 'btn-on' : ''}`} onClick={() => onChange([])}>{a.everyone}</button>
      {groups.map((g) => <button key={g.id} type="button" className={`btn btn-sm ${value.includes(g.id) ? 'btn-on' : ''}`} aria-pressed={value.includes(g.id)} onClick={() => toggle(g.id)}>{g.name}</button>)}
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
    <div className="form-row">
      <span className="form-label">{a.cover}</span>
      {url && <img src={url} alt="" className="app-cover" />}
      <div className="row-actions">
        <label className="btn btn-sm" style={busy ? { opacity: 0.6, pointerEvents: 'none' } : undefined}>
          <ImagePlus size={15} /> {busy ? a.uploading : url ? a.changeCover : a.addCover}
          <input type="file" accept="image/jpeg,image/png,image/webp" hidden disabled={busy} onChange={(e) => { pick(e.target.files?.[0]); e.target.value = ''; }} />
        </label>
        {url && !busy && <button type="button" className="btn btn-sm" onClick={() => onChange('', null)}>{a.removeCover}</button>}
      </div>
      <span className="muted" style={{ fontSize: 12 }}>{a.coverHint}</span>
    </div>
  );
}

function PostEditor({ post, onClose }: { post: AppPost | null; onClose: () => void }) {
  const a = useAppT();
  const toast = useToast();
  const qc = useQueryClient();
  const [d, setD] = useState<PostInput>(post ? { kind: post.kind, title: post.title, summary: post.summary, body: post.body, groupIds: post.groupIds, requiresContract: post.requiresContract } : EMPTY_POST);
  const set = <K extends keyof PostInput>(k: K, v: PostInput[K]) => setD((x) => ({ ...x, [k]: v }));
  const [coverPreview, setCoverPreview] = useState<string | null>(post?.coverUrl ?? null);
  const save = useMutation({
    mutationFn: () => (post ? api.patch<AppPost>(`/api/app/posts/${post.id}`, d) : api.post<AppPost>('/api/app/posts', d)),
    onSuccess: () => { toast(a.saved); qc.invalidateQueries({ queryKey: ['app', 'posts'] }); onClose(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  return (
    <Modal title={post ? a.edit : a.newPost} onClose={onClose} size="lg"
      footer={<><button className="btn" onClick={onClose}>{a.cancel}</button><button className="btn btn-primary" disabled={!d.title.trim() || save.isPending} onClick={() => save.mutate()}>{a.save}</button></>}>
      <div className="stack">
        <label className="form-row"><span className="form-label">{a.kind}</span>
          <Segmented value={d.kind} onChange={(v) => set('kind', v as PostKind)} options={(['news', 'blog', 'kt'] as PostKind[]).map((k) => ({ value: k, label: a.kinds[k] }))} />
        </label>
        <label className="form-row"><span className="form-label">{a.postTitle}</span><input value={d.title} onChange={(e) => set('title', e.target.value)} maxLength={160} autoFocus /></label>
        <label className="form-row"><span className="form-label">{a.summary}</span><input value={d.summary} onChange={(e) => set('summary', e.target.value)} maxLength={300} /></label>
        <label className="form-row"><span className="form-label">{a.body}</span><textarea rows={8} value={d.body} onChange={(e) => set('body', e.target.value)} /></label>
        <CoverField url={coverPreview} onChange={(key, preview) => { set('coverKey', key); setCoverPreview(preview); }} />
        <div className="form-row"><span className="form-label">{a.forGroups}</span><GroupPicker value={d.groupIds} onChange={(v) => set('groupIds', v)} /></div>
        <label className="app-check"><input type="checkbox" checked={d.requiresContract} onChange={(e) => set('requiresContract', e.target.checked)} /> {a.contractOnly}</label>
      </div>
    </Modal>
  );
}

function Posts() {
  const a = useAppT();
  const { lang } = useT();
  const { mode } = useMode();
  const toast = useToast();
  const qc = useQueryClient();
  const [status, setStatus] = useState<'' | 'draft' | 'published' | 'archived'>('');
  const [editing, setEditing] = useState<AppPost | 'new' | null>(null);
  const list = useQuery({ queryKey: ['app', 'posts', status], queryFn: () => api.get<Page<AppPost>>(`/api/app/posts?${qs({ status })}`) });
  const act = useMutation({
    mutationFn: ({ p, what }: { p: AppPost; what: 'publish' | 'archive' }) => (what === 'publish' ? api.post(`/api/app/posts/${p.id}/publish`) : api.del(`/api/app/posts/${p.id}`)),
    onSuccess: (_r, v) => { toast(v.what === 'publish' ? a.published : a.archived); qc.invalidateQueries({ queryKey: ['app', 'posts'] }); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const items = (list.data?.items || []).filter((p) => status || mode === 'advanced' || p.status !== 'archived');
  const tone = { draft: 'warning', published: 'success', archived: 'neutral' } as const;
  return (
    <div className="stack">
      <div className="app-toolbar">
        <p className="page-sub" style={{ margin: 0, flex: 1 }}>{a.intro.posts}</p>
        <button className="btn btn-primary" onClick={() => setEditing('new')}><Plus size={16} /> {a.newPost}</button>
      </div>
      {mode === 'advanced' && (
        <Segmented size="sm" value={status} onChange={(v) => setStatus(v)} options={[
          { value: '', label: a.allStatuses }, { value: 'draft', label: a.statuses.draft }, { value: 'published', label: a.statuses.published }, { value: 'archived', label: a.statuses.archived },
        ]} />
      )}
      {list.isLoading && <Skeleton lines={4} />}
      {list.error && <AppError error={list.error} onRetry={() => list.refetch()} />}
      {list.data && (items.length === 0 ? <EmptyState icon={<Newspaper size={22} />} title={a.noPosts} /> : (
        <Card flush>
          <ul className="wlist">
            {items.map((p) => (
              <li key={p.id} className="wrow-wrap">
                <div className="wrow app-row" onClick={() => setEditing(p)}>
                  <Newspaper size={18} className="muted" />
                  <div className="wrow-who"><div className="wrow-name">{p.title}</div><div className="wrow-sub"><span className="app-kind">{a.kinds[p.kind]}</span>{p.summary}</div></div>
                  <div className="wrow-stage"><Badge tone={tone[p.status]}>{a.statuses[p.status]}</Badge>{p.requiresContract && <span className="wrow-days">{a.contract}</span>}</div>
                  <div className="wrow-aside"><div className="wrow-days">{shortDate(p.publishedAt || p.updatedAt, lang)}</div></div>
                  <div className="wrow-action" onClick={(e) => e.stopPropagation()}>
                    {p.status === 'draft' && <button className="btn btn-sm btn-primary" disabled={act.isPending} onClick={() => act.mutate({ p, what: 'publish' })}>{a.publish}</button>}
                    {p.status === 'published' && <button className="icon-btn" title={a.archive} aria-label={a.archive} disabled={act.isPending}
                      onClick={() => { if (confirm(a.archiveConfirm(p.title))) act.mutate({ p, what: 'archive' }); }}><Archive size={16} /></button>}
                  </div>
                </div>
              </li>
            ))}
          </ul>
        </Card>
      ))}
      {editing && <PostEditor post={editing === 'new' ? null : editing} onClose={() => setEditing(null)} />}
    </div>
  );
}

/* ───────────── Announcements ───────────── */

function Composer({ onClose }: { onClose: () => void }) {
  const a = useAppT();
  const toast = useToast();
  const qc = useQueryClient();
  const groups = useGroups().data || [];
  const [title, setTitle] = useState('');
  const [body, setBody] = useState('');
  const [groupIds, setGroupIds] = useState<string[]>([]);
  const [route, setRoute] = useState('');
  const [confirming, setConfirming] = useState(false);
  const who = groupIds.length ? groupIds.map((id) => groups.find((g) => g.id === id)?.name || id).join(', ') : a.everyone.toLowerCase();
  const send = useMutation({
    mutationFn: () => api.post<AppAnnouncement>('/api/app/announcements', { title, body, groupIds, route }),
    onSuccess: (x) => { toast(a.sentTo(x.recipients)); qc.invalidateQueries({ queryKey: ['app', 'announcements'] }); onClose(); },
    onError: (e) => { setConfirming(false); toast((e as Error).message, 'error'); },
  });
  const ready = title.trim() && body.trim();
  return (
    <Modal title={a.newAnnouncement} onClose={onClose}
      footer={confirming
        ? <><button className="btn" onClick={() => setConfirming(false)}>{a.cancel}</button><button className="btn btn-primary" disabled={send.isPending} onClick={() => send.mutate()}><Send size={15} /> {a.send}</button></>
        : <><button className="btn" onClick={onClose}>{a.cancel}</button><button className="btn btn-primary" disabled={!ready} onClick={() => setConfirming(true)}>{a.send}…</button></>}>
      {confirming ? <Callout tone="warning" title={title}>{a.sendConfirm(who)}</Callout> : (
        <div className="stack">
          <label className="form-row"><span className="form-label">{a.annTitle}</span><input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={120} autoFocus /></label>
          <label className="form-row"><span className="form-label">{a.annBody}</span><textarea rows={4} value={body} onChange={(e) => setBody(e.target.value)} maxLength={1000} /></label>
          <div className="form-row"><span className="form-label">{a.sendTo}</span><GroupPicker value={groupIds} onChange={setGroupIds} /></div>
          <label className="form-row narrow"><span className="form-label">{a.opens}</span>
            <select value={route} onChange={(e) => setRoute(e.target.value)}>
              {Object.entries(a.routes).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
            </select>
          </label>
        </div>
      )}
    </Modal>
  );
}

function Announcements() {
  const a = useAppT();
  const { lang } = useT();
  const groups = useGroups().data || [];
  const [open, setOpen] = useState(false);
  const list = useQuery({ queryKey: ['app', 'announcements'], queryFn: () => api.get<Page<AppAnnouncement>>('/api/app/announcements') });
  const names = (ids: string[]) => (ids.length ? ids.map((id) => groups.find((g) => g.id === id)?.name || id).join(', ') : a.everyone);
  return (
    <div className="stack">
      <div className="app-toolbar">
        <p className="page-sub" style={{ margin: 0, flex: 1 }}>{a.intro.announce}</p>
        <button className="btn btn-primary" onClick={() => setOpen(true)}><BellRing size={16} /> {a.newAnnouncement}</button>
      </div>
      {list.isLoading && <Skeleton lines={3} />}
      {list.error && <AppError error={list.error} onRetry={() => list.refetch()} />}
      {list.data && (list.data.items.length === 0 ? <EmptyState icon={<BellRing size={22} />} title={a.noAnnouncements} /> : (
        <Card flush>
          <ul className="wlist">
            {list.data.items.map((x) => (
              <li key={x.id} className="wrow-wrap">
                <div className="wrow app-row" style={{ cursor: 'default' }}>
                  <BellRing size={18} className="muted" />
                  <div className="wrow-who"><div className="wrow-name">{x.title}</div><div className="wrow-sub">{x.body}</div></div>
                  <div className="wrow-stage"><span className="wrow-tag">{names(x.groupIds)}</span></div>
                  <div className="wrow-aside"><div className="wrow-days">{shortDate(x.createdAt, lang)} · {a.recipients(x.recipients)}</div></div>
                  <div />
                </div>
              </li>
            ))}
          </ul>
        </Card>
      ))}
      {open && <Composer onClose={() => setOpen(false)} />}
    </div>
  );
}

/* ───────────── Training centre ───────────── */

const CLASS_TONE: Record<string, 'success' | 'warning' | 'brand' | 'neutral' | 'danger'> = {
  open: 'success', full: 'warning', in_progress: 'brand', completed: 'neutral', cancelled: 'danger',
};

function Training() {
  const a = useAppT();
  const list = useQuery({ queryKey: ['app', 'training'], queryFn: () => api.get<TrainingOverview>('/api/app/training') });
  const [open, setOpen] = useState<string | null>(null);
  if (list.isLoading) return <Skeleton lines={4} />;
  if (list.error) return <AppError error={list.error} onRetry={() => list.refetch()} />;
  const items = list.data!.items;
  return (
    <div className="stack">
      <p className="page-sub">{a.intro.training}</p>
      {items.length === 0 ? <EmptyState icon={<GraduationCap size={22} />} title={a.noCourses} /> : (
        <Card flush>
          <ul className="wlist">
            {items.map((c) => (
              <li key={c.id} className="wrow-wrap">
                <div className="wrow app-row" onClick={() => setOpen(open === c.id ? null : c.id)} aria-expanded={open === c.id}>
                  <span className="app-level">{c.level ?? '–'}</span>
                  <div className="wrow-who"><div className="wrow-name">{c.title}</div><div className="wrow-sub">{c.description}</div></div>
                  <div className="wrow-stage">{c.mode && <span className="wrow-tag">{a.modes[c.mode] || c.mode}</span>}</div>
                  <div className="wrow-aside"><Badge tone={c.openClassCount ? 'success' : 'neutral'}>{a.openClasses(c.openClassCount)}</Badge></div>
                  <div />
                </div>
                {open === c.id && <CourseClasses id={c.id} />}
              </li>
            ))}
          </ul>
        </Card>
      )}
    </div>
  );
}

function CourseClasses({ id }: { id: string }) {
  const a = useAppT();
  const { lang } = useT();
  const q = useQuery({ queryKey: ['app', 'training', id], queryFn: () => api.get<TrainingDetail>(`/api/app/training/${id}`) });
  const [cls, setCls] = useState<TrainingClass | null>(null);
  if (q.isLoading) return <div className="app-classes"><Skeleton lines={2} /></div>;
  if (q.error) return <div className="app-classes"><AppError error={q.error} /></div>;
  const classes = q.data!.classes;
  return (
    <div className="app-classes">
      {classes.length === 0 ? <p className="muted small">{a.noClasses}</p> : classes.map((k) => (
        <button key={k.id} className="app-class" onClick={() => setCls(k)}>
          <span className="app-class-main"><b>{k.name}</b><small className="muted">{[k.teacherName && `${a.teacher}: ${k.teacherName}`, k.startsOn && `${a.starts} ${shortDate(k.startsOn, lang)}`].filter(Boolean).join(' · ')}</small></span>
          <span className="app-class-seats">
            {k.seats ? <Progress value={k.seatsTaken} total={k.seats} tone={k.seatsTaken >= k.seats ? 'warning' : 'brand'} label={a.seatsOf(k.seatsTaken, k.seats)} /> : null}
            <small>{a.seatsOf(k.seatsTaken, k.seats)}</small>
          </span>
          <Badge tone={CLASS_TONE[k.status] || 'neutral'}>{a.classStatus[k.status] || k.status}</Badge>
        </button>
      ))}
      {cls && <ClassRoster cls={cls} onClose={() => setCls(null)} />}
    </div>
  );
}

/** A class: who is in it, then (one click away) the day's attendance and the month's fees. */
function ClassRoster({ cls, onClose }: { cls: TrainingClass; onClose: () => void }) {
  const a = useAppT();
  const [tab, setTab] = useState<'people' | 'attendance' | 'fees'>('people');
  return (
    <Modal title={cls.name} onClose={onClose} size="lg">
      <div className="stack">
        <Segmented value={tab} onChange={setTab} options={[
          { value: 'people', label: a.tabPeople }, { value: 'attendance', label: a.tabAttendance }, { value: 'fees', label: a.tabFees },
        ]} />
        {tab === 'people' ? <ClassPeople cls={cls} /> : tab === 'attendance' ? <ClassAttendance cls={cls} /> : <ClassFeesView cls={cls} />}
      </div>
    </Modal>
  );
}

function ClassPeople({ cls }: { cls: TrainingClass }) {
  const a = useAppT();
  const { lang } = useT();
  const q = useQuery({ queryKey: ['app', 'roster', cls.id], queryFn: () => api.get<Page<TrainingEnrollment>>(`/api/app/training/classes/${cls.id}/enrollments`) });
  return (
    <>
      <div className="form-label">{a.whoIsIn} · {a.seatsOf(cls.seatsTaken, cls.seats)}</div>
      {q.isLoading ? <Skeleton lines={3} /> : q.error ? <AppError error={q.error} /> : q.data!.items.length === 0 ? <p className="muted">{a.nobodyYet}</p> : (
        <ul className="app-packages">
          {q.data!.items.map((e) => (
            <li key={e.accountId}>
              <span><b>{e.fullName}</b> <small className="muted">· {shortDate(e.enrolledAt, lang)}</small></span>
              <Badge tone={e.status === 'active' ? 'success' : e.status === 'pending' ? 'warning' : 'neutral'}>{a.enrollStatus[e.status] || e.status}</Badge>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

const LOW_RATE = 0.8;
const MARKS: AttendanceMark[] = ['present', 'late', 'absent', 'excused'];
const todayYmd = () => { const d = new Date(); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; };

/** One day's attendance: a mark per student (a reason when late or away), then one Save. */
function ClassAttendance({ cls }: { cls: TrainingClass }) {
  const a = useAppT();
  const toast = useToast();
  const qc = useQueryClient();
  const [date, setDate] = useState(todayYmd);
  const key = ['app', 'attendance', cls.id, date];
  const q = useQuery({ queryKey: key, queryFn: () => api.get<AttendanceDay>(`/api/app/training/classes/${cls.id}/attendance?${qs({ date })}`) });
  const [draft, setDraft] = useState<Record<string, { mark: AttendanceMark; reason: string }>>({});
  useEffect(() => { setDraft({}); }, [date]);
  const items = q.data?.items || [];
  const markOf = (id: string) => draft[id]?.mark ?? items.find((x) => x.accountId === id)?.mark ?? null;
  const reasonOf = (id: string) => draft[id]?.reason ?? items.find((x) => x.accountId === id)?.reason ?? '';
  const set = (id: string, patch: Partial<{ mark: AttendanceMark; reason: string }>) =>
    setDraft((d) => ({ ...d, [id]: { mark: patch.mark ?? markOf(id) ?? 'present', reason: patch.reason ?? reasonOf(id) } }));
  const save = useMutation({
    mutationFn: () => api.put<AttendanceDay>(`/api/app/training/classes/${cls.id}/attendance`, {
      date, marks: Object.entries(draft).map(([accountId, x]) => ({ accountId, mark: x.mark, reason: x.mark === 'present' ? null : x.reason || null })),
    }),
    onSuccess: (d) => { qc.setQueryData(key, d); setDraft({}); toast(a.attendanceSaved); },
    onError: (e) => toast(e instanceof Error ? e.message : String(e), 'error'),
  });
  const came = items.filter((x) => ['present', 'late'].includes(markOf(x.accountId) || '')).length;
  return (
    <>
      <div className="att-head">
        <label className="att-date"><span>{a.day}</span><input type="date" value={date} max={todayYmd()} onChange={(e) => e.target.value && setDate(e.target.value)} /></label>
        {items.length > 0 && <span className="muted small">{came}/{items.length}</span>}
        {items.length > 0 && <button type="button" className="btn btn-ghost btn-sm" onClick={() => items.forEach((x) => !markOf(x.accountId) && set(x.accountId, { mark: 'present' }))}>{a.allPresent}</button>}
      </div>
      {q.isLoading ? <Skeleton lines={4} /> : q.error ? <AppError error={q.error} onRetry={() => q.refetch()} /> : items.length === 0 ? <p className="muted">{a.nobodyYet}</p> : (
        <ul className="att-list">
          {items.map((x) => {
            const m = markOf(x.accountId);
            const low = x.rate !== null && x.rate < LOW_RATE;
            return (
              <li key={x.accountId} className="att-row">
                <span className="att-who">
                  <b>{x.fullName}</b>
                  {x.rate !== null && <small className={low ? 'text-danger' : 'muted'} title={low ? a.lowRate : undefined}>{a.rate(Math.round(x.rate * 100))}</small>}
                </span>
                <span className="att-marks" role="group" aria-label={x.fullName}>
                  {MARKS.map((k) => (
                    <button key={k} type="button" className={`chip att-${k} ${m === k ? 'chip-on' : ''}`} aria-pressed={m === k} onClick={() => set(x.accountId, { mark: k })}>{a.marks[k]}</button>
                  ))}
                </span>
                {m && m !== 'present' && (
                  <input className="input att-reason" value={reasonOf(x.accountId)} placeholder={a.reasonPh} aria-label={a.reason}
                    onChange={(e) => set(x.accountId, { reason: e.target.value })} />
                )}
              </li>
            );
          })}
        </ul>
      )}
      {Object.keys(draft).length > 0 && (
        <div className="row-actions att-save">
          <button className="btn btn-ghost" onClick={() => setDraft({})}>{a.cancel}</button>
          <button className="btn btn-primary" disabled={save.isPending} onClick={() => save.mutate()}>{a.saveAttendance}</button>
        </div>
      )}
    </>
  );
}

/** The month's fees: who paid, who hasn't, and when it is due. */
function ClassFeesView({ cls }: { cls: TrainingClass }) {
  const a = useAppT();
  const { lang } = useT();
  const [period, setPeriod] = useState(() => todayYmd().slice(0, 7));
  const q = useQuery({ queryKey: ['app', 'fees', cls.id, period], queryFn: () => api.get<ClassFees>(`/api/app/training/classes/${cls.id}/fees?${qs({ period })}`) });
  const items = [...(q.data?.items || [])].sort((x, y) => Number(!!x.paidAt) - Number(!!y.paidAt) || x.fullName.localeCompare(y.fullName));
  const paid = items.filter((x) => x.paidAt).length;
  return (
    <>
      <div className="att-head">
        <label className="att-date"><span>{a.month}</span><input type="month" value={period} onChange={(e) => e.target.value && setPeriod(e.target.value)} /></label>
        {items.length > 0 && <Badge tone={paid === items.length ? 'success' : 'warning'}>{a.feesSummary(paid, items.length)}</Badge>}
      </div>
      {q.isLoading ? <Skeleton lines={4} /> : q.error ? <AppError error={q.error} onRetry={() => q.refetch()} /> : items.length === 0 ? <p className="muted">{a.nobodyYet}</p> : (
        <ul className="app-packages">
          {items.map((x) => (
            <li key={x.accountId}>
              <span><b>{x.fullName}</b> <small className="muted">· {x.amount.toLocaleString('en-US')}₮ · {a.dueOn(shortDate(x.dueOn, lang))}</small></span>
              <Badge tone={x.paidAt ? 'success' : 'danger'}>{x.paidAt ? `${a.paid} ${shortDate(x.paidAt, lang)}` : a.unpaid}</Badge>
            </li>
          ))}
        </ul>
      )}
      <p className="muted small">{a.feesHint}</p>
    </>
  );
}

/* ───────────── Schools ───────────── */

function Schools() {
  const a = useAppT();
  const toast = useToast();
  const qc = useQueryClient();
  const [text, setText] = useState('');
  const [q, setQ] = useState('');
  useEffect(() => { const h = setTimeout(() => setQ(text.trim()), 300); return () => clearTimeout(h); }, [text]);
  const list = useQuery({ queryKey: ['app', 'schools', q], queryFn: () => loadSchools(q) });
  const toggle = useMutation({
    mutationFn: (s: AppSchool) => api.patch<AppSchool>(`/api/app/schools/${s.id}`, { published: s.published === false }),
    onSuccess: () => { toast(a.saved); qc.invalidateQueries({ queryKey: ['app', 'schools'] }); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  return (
    <div className="stack">
      <p className="page-sub">{a.intro.schools}</p>
      <label className="app-search"><Search size={16} /><input value={text} onChange={(e) => setText(e.target.value)} placeholder={a.search} aria-label={a.search} /></label>
      {list.data && !list.data.full && <Callout tone="info">{a.schoolsPartial}</Callout>}
      {list.isLoading && <Skeleton lines={4} />}
      {list.error && <AppError error={list.error} onRetry={() => list.refetch()} />}
      {list.data && (list.data.items.length === 0 ? <EmptyState icon={<School size={22} />} title={a.noSchools} /> : (
        <Card flush>
          <ul className="wlist">
            {list.data.items.map((s) => {
              const shown = s.published !== false;
              return (
                <li key={s.id} className="wrow-wrap">
                  <div className="wrow app-row" style={{ cursor: 'default' }}>
                    <School size={18} className="muted" />
                    <div className="wrow-who"><div className="wrow-name">{s.name}</div><div className="wrow-sub">{[s.city, s.degrees.join(', ').toUpperCase()].filter(Boolean).join(' · ')}</div></div>
                    <div className="wrow-stage"><Badge tone={shown ? 'success' : 'neutral'}>{shown ? a.visible : a.hidden}</Badge></div>
                    <div className="wrow-aside"><div className="wrow-days">{[s.hasScholarship && a.scholarship, s.hasDorm && a.dorm].filter(Boolean).join(' · ')}</div></div>
                    <div className="wrow-action">
                      <button className="icon-btn" title={shown ? a.hide : a.show} aria-label={shown ? a.hide : a.show} disabled={toggle.isPending} onClick={() => toggle.mutate(s)}>
                        {shown ? <EyeOff size={16} /> : <Eye size={16} />}
                      </button>
                    </div>
                  </div>
                </li>
              );
            })}
          </ul>
        </Card>
      ))}
    </div>
  );
}

/* ───────────── Groups & packages ───────────── */

function Groups() {
  const a = useAppT();
  const toast = useToast();
  const qc = useQueryClient();
  const groups = useGroups();
  const [adding, setAdding] = useState<string | null>(null);
  const [name, setName] = useState('');
  const [desc, setDesc] = useState('');
  const done = () => { toast(a.saved); qc.invalidateQueries({ queryKey: ['app', 'groups'] }); };
  const fail = (e: unknown) => toast((e as Error).message, 'error');
  const rename = useMutation({ mutationFn: (v: { id: string; name: string }) => api.patch(`/api/app/groups/${v.id}`, { name: v.name }), onSuccess: done, onError: fail });
  const add = useMutation({
    mutationFn: () => api.post('/api/app/packages', { groupId: adding, name, description: desc }),
    onSuccess: () => { done(); setAdding(null); setName(''); setDesc(''); }, onError: fail,
  });
  const remove = useMutation({ mutationFn: (id: string) => api.patch(`/api/app/packages/${id}`, { active: false }), onSuccess: done, onError: fail });
  const sorted = useMemo(() => groups.data || [], [groups.data]);
  if (groups.isLoading) return <Skeleton lines={3} />;
  if (groups.error) return <AppError error={groups.error} onRetry={() => groups.refetch()} />;
  return (
    <div className="stack">
      <p className="page-sub">{a.intro.groups}</p>
      <div className="app-groups">
        {sorted.map((g) => (
          <Card key={g.id} title={g.name} count={g.packages.length} actions={
            <button className="icon-btn" title={a.rename} aria-label={a.rename} onClick={() => { const v = prompt(a.rename, g.name); if (v && v.trim() && v !== g.name) rename.mutate({ id: g.id, name: v.trim() }); }}><Pencil size={15} /></button>
          }>
            <ul className="app-packages">
              {g.packages.map((p) => (
                <li key={p.id}>
                  <span><b>{p.name}</b>{p.description && <small className="muted"> · {p.description}</small>}</span>
                  <button className="icon-btn" title={a.remove} aria-label={a.remove} disabled={remove.isPending} onClick={() => remove.mutate(p.id)}><Trash2 size={15} /></button>
                </li>
              ))}
            </ul>
            <button className="btn btn-sm" onClick={() => setAdding(g.id)}><Plus size={14} /> {a.addPackage}</button>
          </Card>
        ))}
      </div>
      {adding && (
        <Modal title={a.addPackage} onClose={() => setAdding(null)} size="sm"
          footer={<><button className="btn" onClick={() => setAdding(null)}>{a.cancel}</button><button className="btn btn-primary" disabled={!name.trim() || add.isPending} onClick={() => add.mutate()}>{a.save}</button></>}>
          <div className="stack">
            <label className="form-row"><span className="form-label">{a.name}</span><input value={name} onChange={(e) => setName(e.target.value)} autoFocus /></label>
            <label className="form-row"><span className="form-label">{a.description}</span><input value={desc} onChange={(e) => setDesc(e.target.value)} /></label>
          </div>
        </Modal>
      )}
    </div>
  );
}
