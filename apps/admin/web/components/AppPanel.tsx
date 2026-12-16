import { AdvisorForms } from './AdvisorForms';
import { availableActions, chatActionUrls, chatBody, type ActionProfile } from '../chatActions';
// The app side of a student: shared bits for the "Апп" screens, and the panel inside a student's card that shows
// whether the student uses the mobile app and lets their consultant chat with them there.
import { useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowRight, ChevronRight, ChevronDown, CircleCheck, GraduationCap, ClipboardList, FolderUp, Construction, ExternalLink, FileText, Paperclip, PlugZap, Send, Smartphone, X } from 'lucide-react';
import { api, ApiError, qs } from '../api';
import { goPath } from '../backend';
import { useChatSocket } from '../useChatSocket';
import { useAppT } from '../appText';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { Popover, Avatar, Badge, Callout, EmptyState, ErrorBox, Skeleton, useToast } from './ui';
import type { SchoolChoice } from '@eduline/api';
import type { AppAccess, AppConversation, AppLink, AppMessage, BitrixLinkStatus, Page } from '../../shared/appapi';

export type AccessInfo = AppAccess & { configured: boolean; demo: boolean };
export const useAppAccess = () => useQuery({ queryKey: ['app', 'access'], queryFn: () => api.get<AccessInfo>('/api/app/access'), staleTime: 10 * 60_000 });

/** How many chats have messages this person hasn't read: the red count on the sidebar's Апп and the Чат tab.
 *  Under ['app', 'convs'], so a new message (useChatAlerts), a reply or opening a chat refreshes it at once; the
 *  minute's poll is only the fallback. 100 means "99+". */
export function useUnreadChats(enabled: boolean) {
  const q = useQuery({
    queryKey: ['app', 'convs', 'unread-count'], enabled, retry: false, refetchInterval: 60_000,
    queryFn: () => api.get<Page<AppConversation>>(`/api/app/conversations?${qs({ unread: true, limit: 100 })}`),
  });
  return q.data?.items.length ?? 0;
}

/** "3", or "99+". */
export const countLabel = (n: number) => (n > 99 ? '99+' : String(n));

/** The app server's "not built yet" and "not connected" answers get a calm explanation instead of an error box. */
export function AppError({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const a = useAppT();
  const e = error as ApiError;
  if (e instanceof ApiError && e.code === 'app_not_ready') {
    return <EmptyState icon={<Construction size={22} />} title={a.notReadyTitle}>{a.notReadyBody(e.data?.owner)}</EmptyState>;
  }
  if (e instanceof ApiError && e.code === 'app_not_configured') {
    return <EmptyState icon={<PlugZap size={22} />} title={a.notConfiguredTitle}>{a.notConfiguredBody}</EmptyState>;
  }
  return <ErrorBox error={error} onRetry={onRetry} />;
}


const chatDownloadPath = (base: string, id: string) => {
  const path = `${base}/attachments/${encodeURIComponent(id)}`;
  return goPath(path);
};

const chatLinkPattern = /(https?:\/\/[^\s<>]+)/gi;

export function useActionLabels(profile?: ActionProfile) {
  const a = useAppT();
  const actionLabels: Record<string, string> = {
    ...Object.fromEntries(Object.entries(a.advisorTitles).map(([key, title]) =>
      ['https://student.eduline.mn/advisor-form?key=' + key, title])),
    [chatActionUrls.training]: a.chatTraining,
    [chatActionUrls.choose]: profile?.group === 'language' ? a.chatLanguage : profile?.group === 'higher'
      ? profile.degree === 'ba' ? a.chatUndergrad : a.chatGraduate
      : a.chooseAction,
    [chatActionUrls.schools]: a.chatSchools,
    [chatActionUrls.form]: a.chatForm,
    [chatActionUrls.documents]: a.chatDocuments,
  };
  return actionLabels;
}

function ActionPicker({ profile, actionUrl, setActionUrl, sending, noteLength }: {
  profile: ActionProfile; actionUrl: string; setActionUrl: (value: string) => void; sending: boolean; noteLength: number;
}) {
  const a = useAppT();
  const actionLabels = useActionLabels(profile);
  return (
    <div className="app-reply-status app-actions" role="group" aria-label={a.chatAction}>
      {availableActions(profile).map((url) => {
        const label = actionLabels[url];
        const Icon = url === chatActionUrls.form ? ClipboardList : url === chatActionUrls.documents ? FolderUp : GraduationCap;
        const selected = actionUrl === url;
        return <button key={url} type="button" aria-pressed={selected}
          disabled={sending || (!selected && noteLength + 1 + url.length > 4000)}
          onClick={() => setActionUrl(selected ? '' : url)}>
          <Icon size={16} />{label}{selected && <X size={14} />}
        </button>;
      })}
    </div>
  );
}

export function ChatThread({ messages, canWrite, onSend, sending, emptyText, basePath, nextCursor, studentName, profile }: {
  messages: AppMessage[]; canWrite: boolean; onSend: (body: string, file: File | undefined, clientMessageId: string) => Promise<unknown>; sending: boolean; emptyText: string; basePath: string; nextCursor?: string | null;
  studentName?: string; profile?: ActionProfile;
}) {
  const a = useAppT();
  const { lang } = useT();
  const toast = useToast();
  const [older, setOlder] = useState<Page<AppMessage>>();
  const [loadingOlder, setLoadingOlder] = useState(false);
  const [draft, setDraft] = useState('');
  const [actionUrl, setActionUrl] = useState('');
  const actionLabels = useActionLabels(profile);
  const [file, setFile] = useState<File>();
  const [fileError, setFileError] = useState(false);
  const thread = useRef<HTMLDivElement>(null);
  const follow = useRef(true);
  const pending = useRef(false);
  const attempt = useRef<{ body: string; file?: File; id: string }>(undefined);
  const latest = messages.at(-1)?.id;
  const earlierCursor = older ? older.nextCursor : nextCursor;
  const allMessages = [...new Map([...(older?.items ?? []), ...messages].map((message) => [message.id, message])).values()]
    .sort((a, b) => a.id - b.id);

  const loadOlder = async () => {
    if (!earlierCursor || loadingOlder) return;
    setLoadingOlder(true);
    const list = thread.current;
    const height = list?.scrollHeight ?? 0;
    follow.current = false;
    try {
      const page = await api.get<Page<AppMessage>>(`${basePath}/messages?cursor=${encodeURIComponent(earlierCursor)}`);
      setOlder((current) => ({ items: [...page.items, ...(current?.items ?? []), ...messages], nextCursor: page.nextCursor }));
      requestAnimationFrame(() => {
        if (list) list.scrollTop += list.scrollHeight - height;
      });
    } catch (error) {
      toast((error as Error).message, 'error');
    } finally {
      setLoadingOlder(false);
    }
  };
  useEffect(() => {
    const list = thread.current;
    if (list && follow.current) list.scrollTop = list.scrollHeight;
  }, [latest]);

  const send = async () => {
    if (actionUrl && !availableActions(profile).some(url => url === actionUrl)) return;
    const body = chatBody(draft, actionUrl);
    if ((!body && !file) || body.length > 4000 || sending || pending.current) return;
    pending.current = true;
    follow.current = true;
    if (!attempt.current || attempt.current.body !== body || attempt.current.file !== file) {
      attempt.current = { body, file, id: `${Date.now()}-${Math.random().toString(36).slice(2)}-${Math.random().toString(36).slice(2)}` };
    }
    try {
      await onSend(body, file, attempt.current.id);
      attempt.current = undefined;
      setActionUrl('');
      setFile(undefined);
      setDraft((current) => current === draft ? '' : current);
    } catch {
      // The mutation displays the error. Keep the draft available for retry.
    } finally {
      pending.current = false;
    }
  };
  return (
    <div className="app-thread">
      <div className="app-msgs" role="log" aria-label={a.chatTitle} ref={thread}
        onScroll={(event) => {
          const list = event.currentTarget;
          follow.current = list.scrollHeight - list.scrollTop - list.clientHeight < 48;
        }}>
        {messages.length === 0 && <p className="muted small app-msgs-empty">{emptyText}</p>}
        {earlierCursor && <button type="button" className="btn btn-ghost app-chat-history" disabled={loadingOlder} onClick={() => { void loadOlder(); }}>{a.more}</button>}
        {allMessages.map((m, index) => {
          const name = m.senderName?.trim() || (m.fromStudent ? studentName || a.chatStudent : a.chatStaff);
          const lastLine = m.body?.split('\n').at(-1);
          const card = !m.fromStudent && m.senderId && lastLine && Object.hasOwn(actionLabels, lastLine) ? lastLine : null;
          const note = card ? m.body.slice(0, -card.length).trimEnd() : m.body;
          const previous = allMessages[index - 1];
          const startsGroup = !previous || previous.senderId !== m.senderId || previous.fromStudent !== m.fromStudent
            || Date.parse(m.createdAt) - Date.parse(previous.createdAt) >= 5 * 60_000;
          return (
            <div key={m.id} className={`app-msg ${m.fromStudent ? 'them' : 'us'}`}>
              {startsGroup && <div className="app-msg-sender"><Avatar name={name} size={26} /><span>{name}</span></div>}
              {!!note && <div className="app-bubble" dir="auto">
                {note.split(chatLinkPattern).map((part, index) => index % 2 === 0 ? part : (
                  <a key={index} href={part} target="_blank" rel="noopener noreferrer">{part}</a>
                ))}
              </div>}
              {card && <div className="app-action-sent"><Smartphone size={17} />{actionLabels[card]}</div>}
              {m.attachments?.filter((file) => !!file?.id).map((file) => (
                <a className="app-chat-file" key={file.id} href={chatDownloadPath(basePath, file.id)} target="_blank" rel="noopener noreferrer">
                  <FileText size={16} /> <span>{file.name}</span>
                </a>
              ))}
              <div className="app-meta">{shortDate(m.createdAt, lang)} {new Date(m.createdAt).toLocaleTimeString(lang, { hour: '2-digit', minute: '2-digit' })}</div>
            </div>
          );
        })}
      </div>
      {canWrite ? (
        <form className="app-reply" onSubmit={(event) => { event.preventDefault(); void send(); }}>
          {profile && availableActions(profile).length > 0 && <ActionPicker profile={profile} actionUrl={actionUrl} setActionUrl={setActionUrl} sending={sending} noteLength={draft.trim().length} />}
          {fileError && <small className="app-reply-status" role="alert">{a.chatAttachmentError}</small>}
          {file && <div className="app-chat-file app-reply-status"><FileText size={16} /><span>{file.name}</span>
            <button type="button" className="btn btn-ghost" disabled={sending}
              aria-label={a.chatRemoveFile} onClick={() => setFile(undefined)}><X size={14} /></button>
          </div>}
          <label className="btn app-chat-picker" aria-label={a.chatAttach}>
            <Paperclip size={16} />
            <input type="file" aria-label={a.chatAttach} accept="application/pdf,image/jpeg,image/png,image/gif,image/webp"
              disabled={sending} onChange={(event) => {
                const picked = event.currentTarget.files?.[0];
                event.currentTarget.value = '';
                if (!picked) return;
                const invalid = picked.size > 10 * 1024 * 1024
                  || !['application/pdf', 'image/jpeg', 'image/png', 'image/gif', 'image/webp'].includes(picked.type);
                setFileError(invalid);
                if (!invalid) setFile(picked);
              }} />
          </label>
          <textarea rows={1} maxLength={actionUrl ? 3999 - actionUrl.length : 4000} value={draft} placeholder={a.reply} aria-label={a.reply}
            onChange={(event) => setDraft(event.target.value)}
            onKeyDown={(event) => {
              if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing || event.keyCode === 229) return;
              event.preventDefault();
              if (!event.repeat) void send();
            }} />
          <button type="submit" className="btn btn-primary" disabled={sending || (!draft.trim() && !file && !actionUrl)}><Send size={15} /> {a.send}</button>
          <small className="muted app-reply-hint">{a.chatKeyboardHint}</small>
        </form>
      ) : <p className="muted small">{a.readOnlyChat}</p>}
    </div>
  );
}


export function postChatMessage(path: string, body: string, file: File | undefined, clientMessageId: string) {
  if (!file) return api.post<AppMessage>(`${path}/messages`, { body, clientMessageId });
  const form = new FormData();
  form.append('body', body);
  form.append('clientMessageId', clientMessageId);
  form.append('file', file);
  return api.post<AppMessage>(`${path}/attachments`, form);
}

const LINK_TONE: Record<BitrixLinkStatus, 'success' | 'warning' | 'danger' | 'neutral' | 'brand'> = {
  matched: 'success', created: 'brand', pending: 'warning', skipped: 'neutral', error: 'danger',
};

type LinkInfo = AppLink & { configured: boolean; canWrite?: boolean };

/** Whether this Bitrix24 record's student uses the app (null while unknown or when the app server isn't connected). */
export function useAppLink(et: number, id: number, enabled = true) {
  return useQuery({
    queryKey: ['app', 'link', et, id], enabled, staleTime: 60_000, retry: false,
    refetchInterval: (query) => query.state.data?.student && !query.state.data.conversation ? 20_000 : 30_000,
    queryFn: () => api.get<LinkInfo>(`/api/app/record/${et}/${id}`),
  });
}

/** Send a student task through the linked conversation, independently of CRM stage changes. */
export function RecordActions({ et, id, studentId, profile, recipient, conversationId }: {
  et: number; id: number; studentId: string; profile: ActionProfile; recipient: string; conversationId?: string;
}) {
  const a = useAppT();
  const labels = useActionLabels(profile);
  const options: readonly string[] = availableActions(profile);
  const qc = useQueryClient();
  const [actionUrl, setActionUrl] = useState('');
  const [note, setNote] = useState('');
  const [menu, setMenu] = useState(false);
  const [expanded, setExpanded] = useState(false);
  const attempt = useRef<{ body: string; id: string }>(undefined);
  const send = useMutation({
    mutationFn: (message: { body: string; id: string }) =>
      postChatMessage(`/api/app/record/${et}/${id}`, message.body, undefined, message.id),
    onSuccess: () => {
      attempt.current = undefined;
      setActionUrl('');
      setNote('');
      setExpanded(false);
      for (const queryKey of [['app', 'cardmsgs', et, id], ['app', 'link', et, id], ['app', 'convs']]) {
        void qc.invalidateQueries({ queryKey });
      }
      if (conversationId) void qc.invalidateQueries({ queryKey: ['app', 'msgs', conversationId] });
    },
  });
  const body = chatBody(note, actionUrl);
  const submit = () => {
    if (!options.includes(actionUrl) || send.isPending || body.length > 4000) return;
    if (attempt.current?.body !== body) attempt.current = { body, id: crypto.randomUUID() };
    send.mutate(attempt.current);
  };
  if (!options.length) return null;
  return (
    <section className="nextstep record-actions" aria-label={a.recordAction}>
      <header className="nextstep-head">
        <div>
          <div className="eyebrow eyebrow-brand">{a.recordAction}</div>
          {actionUrl && <h2 className="nextstep-target"><ArrowRight size={18} />{labels[actionUrl]}</h2>}
          <div className="record-recipient"><Smartphone size={15} />{a.chatTitle} · <strong>{recipient}</strong></div>
        </div>
        <Popover open={menu} setOpen={setMenu} align="right" width={260}
          trigger={<button type="button" className={actionUrl ? 'btn btn-ghost btn-sm' : 'btn btn-primary'} aria-expanded={menu} disabled={send.isPending}
            onClick={() => setMenu(!menu)}>{actionUrl ? a.changeAction : a.chooseAction}<ChevronDown size={14} /></button>}>
          <div className="menu">
            {options.map((url) => {
              const label = labels[url];
              const Icon = url === chatActionUrls.form ? ClipboardList : url === chatActionUrls.documents ? FolderUp : GraduationCap;
              return <button type="button" className="menu-item" key={url} aria-pressed={actionUrl === url}
                onClick={() => { setActionUrl(url); setMenu(false); send.reset(); }}>
                <Icon size={16} />{label}{actionUrl === url && <CircleCheck size={14} />}
              </button>;
            })}
          </div>
        </Popover>
      </header>
      {send.isSuccess && <div className="nextstep-progress" role="status"><CircleCheck size={16} />{a.actionSent}</div>}
      {actionUrl && <>
        <button type="button" className="link-btn" aria-expanded={expanded} onClick={() => setExpanded(!expanded)}>
          {expanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}{a.actionNote}{note.trim() && !expanded && ' •'}
        </button>
        {expanded && <textarea className="input" rows={2} aria-label={a.actionNote} placeholder={a.actionNote} value={note}
          disabled={send.isPending} maxLength={3999 - Math.max(...Object.keys(labels).map(url => url.length))}
          onChange={e => setNote(e.target.value)} />}
        <div className="nextstep-actions">
          <button type="button" className="btn btn-primary btn-lg" disabled={send.isPending || body.length > 4000}
            onClick={submit}>
            {a.sendAction}<ArrowRight size={17} />
          </button>
          <button type="button" className="btn btn-ghost" disabled={send.isPending}
            onClick={() => { setActionUrl(''); setNote(''); setExpanded(false); send.reset(); }}>{a.cancel}</button>
        </div>
      </>}
      {send.error && <div role="alert">{(send.error as Error).message}</div>}
      {!actionUrl && <AdvisorForms et={et} id={id} studentId={studentId} />}
    </section>
  );
}

/** The "Апп" tab of a student card. */
export function AppPanel({ et, id, inline = false }: { et: number; id: number; inline?: boolean }) {
  const a = useAppT();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const link = useAppLink(et, id);
  const hasStudent = !!link.data?.student;
  const live = useChatSocket(link.data?.conversation?.id ?? null, et, id);
  const msgs = useQuery({
    queryKey: ['app', 'cardmsgs', et, id], enabled: hasStudent, refetchInterval: live ? false : 5_000,
    queryFn: () => api.get<Page<AppMessage>>(`/api/app/record/${et}/${id}/messages`),
  });
  const send = useMutation({
    mutationFn: ({ body, file, clientMessageId }: { body: string; file?: File; clientMessageId: string }) => postChatMessage(`/api/app/record/${et}/${id}`, body, file, clientMessageId),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['app', 'cardmsgs', et, id] }); qc.invalidateQueries({ queryKey: ['app', 'link', et, id] }); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  if (link.isLoading) return <Skeleton lines={2} />;
  if (link.error) return <AppError error={link.error} onRetry={() => link.refetch()} />;
  const d = link.data!;
  if (!d.configured) return <EmptyState icon={<PlugZap size={22} />} title={a.notConfiguredTitle} />;
  if (!d.student) return <EmptyState icon={<Smartphone size={22} />} title={a.notInApp}>{a.notInAppHint}</EmptyState>;
  const s = d.student;
  return (
    <div className="stack app-panel">
      {!inline && <div className="app-panel-head">
        <Smartphone size={18} />
        <b>{a.inApp}</b>
        <Badge tone={LINK_TONE[s.bitrixStatus]}>{a.link[s.bitrixStatus]}</Badge>
        <span className="muted small">{a.signedUp} {shortDate(s.createdAt, lang)}{s.lastSeenAt ? ` · ${a.lastSeen} ${shortDate(s.lastSeenAt, lang)}` : ''}</span>
      </div>}
      {!inline && <StudentSchoolChoices et={et} id={id} />}
      {!inline && <StudentDocuments et={et} id={id} />}
      <div className="app-panel-chat">
        <div className="app-chat-label"><span className="form-label">{a.chatTitle}</span>{live && <Badge tone="success">{a.chatLive}</Badge>}</div>
        {msgs.error ? <AppError error={msgs.error} /> : msgs.isLoading ? <Skeleton lines={2} /> : (
          <ChatThread key={`${et}/${id}`} messages={msgs.data?.items || []} nextCursor={msgs.data?.nextCursor} canWrite={!!d.canWrite} sending={send.isPending} emptyText={a.noMessages} basePath={`/api/app/record/${et}/${id}`} onSend={(body, file, clientMessageId) => send.mutateAsync({ body, file, clientMessageId })} />
        )}
      </div>
    </div>
  );
}

interface StudentDoc { id: string; requirement: string; label: string; filename: string; contentType: string; sizeBytes: number | null; uploadedAt: string | null }

const kb = (n: number | null) => (n == null ? '' : n < 1024 * 1024 ? `${Math.max(1, Math.round(n / 1024))} KB` : `${(n / 1024 / 1024).toFixed(1)} MB`);

/** The files the student sent from the app's document box. Each "Open" asks the API for a fresh 5-minute link. */
function StudentDocuments({ et, id }: { et: number; id: number }) {
  const a = useAppT();
  const { lang } = useT();
  const toast = useToast();
  const q = useQuery({
    queryKey: ['app', 'docs', et, id], staleTime: 30_000,
    queryFn: () => api.get<{ inApp: boolean; items: StudentDoc[] }>(`/api/record/${et}/${id}/documents`),
  });
  const open = async (d: StudentDoc) => {
    // Open the tab first (a pop-up blocker allows it only straight from the click), then point it at the file.
    const w = window.open('', '_blank');
    try {
      const { url } = await api.get<{ url: string }>(`/api/record/${et}/${id}/documents/${d.id}/file`);
      if (w) { w.opener = null; w.location.href = url; } else window.location.assign(url);
    } catch (e) {
      w?.close();
      toast((e as Error).message, 'error');
    }
  };
  return (
    <div className="app-panel-docs">
      <div className="form-label">{a.docsTitle}</div>
      {q.isLoading ? <Skeleton lines={2} /> : q.error ? <AppError error={q.error} onRetry={() => q.refetch()} /> : !q.data!.items.length ? (
        <p className="muted small">{a.noDocs}</p>
      ) : (
        <>
          <ul className="doc-list">
            {q.data!.items.map((d) => (
              <li key={d.id}>
                <FileText size={16} aria-hidden />
                <span className="doc-name"><b>{d.label}</b><small className="muted">{d.filename}{d.sizeBytes != null ? ` · ${kb(d.sizeBytes)}` : ''}{d.uploadedAt ? ` · ${shortDate(d.uploadedAt, lang)}` : ''}</small></span>
                <button className="btn btn-sm" onClick={() => void open(d)}><ExternalLink size={14} /> {a.openDoc}</button>
              </li>
            ))}
          </ul>
          <p className="muted small">{a.docsHint}</p>
        </>
      )}
    </div>
  );
}

interface CardChoices {
  inApp: boolean; max: number; choices: SchoolChoice[]; slots: { n: number; school: string; major: string }[];
  blocked: '' | 'no_deal' | 'read_only' | 'contract_started' | 'writes_off';
}

const CHOICE_TONE: Record<SchoolChoice['status'], 'warning' | 'success' | 'danger'> = { pending: 'warning', approved: 'success', declined: 'danger' };

/** The universities the student chose in the app (up to five). Approving writes one into a free school slot of the
 *  deal in Bitrix24 (the API picks the slot); declining keeps it in the app with the reason, which the student sees. */
function StudentSchoolChoices({ et, id }: { et: number; id: number }) {
  const a = useAppT().choices;
  const toast = useToast();
  const qc = useQueryClient();
  const key = ['app', 'choices', et, id];
  const q = useQuery({ queryKey: key, staleTime: 30_000, queryFn: () => api.get<CardChoices>(`/api/record/${et}/${id}/school-choices`) });
  const [declining, setDeclining] = useState<string>();
  const [reason, setReason] = useState('');
  const done = () => { qc.invalidateQueries({ queryKey: key }); qc.invalidateQueries({ queryKey: ['record', et, id] }); };
  const approve = useMutation({
    mutationFn: (c: SchoolChoice) => api.post<{ slot: number }>(`/api/record/${et}/${id}/school-choices/${c.id}/approve`),
    onSuccess: (r) => { toast(a.approved(r.slot), 'ok'); done(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const decline = useMutation({
    mutationFn: (c: SchoolChoice) => api.post(`/api/record/${et}/${id}/school-choices/${c.id}/decline`, { reason }),
    onSuccess: () => { toast(a.declined, 'ok'); setDeclining(undefined); setReason(''); done(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  if (q.isLoading) return <Skeleton lines={2} />;
  if (q.error) return <AppError error={q.error} onRetry={() => q.refetch()} />;
  const d = q.data!;
  const busy = approve.isPending || decline.isPending;
  return (
    <div className="app-panel-docs">
      <div className="form-label">{a.title} · {d.choices.length}/{d.max}</div>
      {!d.choices.length ? <p className="muted small">{a.none}</p> : (
        <>
          {d.blocked && d.choices.some((c) => c.status === 'pending') && <Callout tone="warning">{a.blocked[d.blocked]}</Callout>}
          <ul className="doc-list choice-list">
            {d.choices.map((c) => (
              <li key={c.id}>
                <span className="choice-rank">{c.rank}</span>
                <span className="doc-name">
                  <b>{c.school.name}</b>
                  <small className="muted">{c.programName || a.noProgram}{c.slot ? ` · ${a.slot(c.slot)}` : ''}{c.decidedBy ? ` · ${c.decidedBy}` : ''}</small>
                  {c.status === 'declined' && c.declineReason && <small className="muted">{c.declineReason}</small>}
                  {declining === c.id && (
                    <span className="choice-decline">
                      <input className="input" value={reason} maxLength={1000} placeholder={a.reasonPh} onChange={(e) => setReason(e.target.value)} autoFocus />
                      <button className="btn btn-sm btn-danger" disabled={busy} onClick={() => decline.mutate(c)}>{a.confirmDecline}</button>
                      <button className="btn btn-sm" onClick={() => { setDeclining(undefined); setReason(''); }}><X size={14} /></button>
                    </span>
                  )}
                </span>
                <Badge tone={CHOICE_TONE[c.status]}>{a.status[c.status]}</Badge>
                {c.status !== 'approved' && declining !== c.id && (
                  <>
                    {d.blocked !== 'read_only' && c.status !== 'declined' && (
                      <button className="btn btn-sm" disabled={busy} onClick={() => setDeclining(c.id)}>{a.decline}</button>
                    )}
                    {!d.blocked && (
                      <button className="btn btn-sm btn-primary" disabled={busy} onClick={() => approve.mutate(c)}>{a.approve}</button>
                    )}
                  </>
                )}
              </li>
            ))}
          </ul>
          <p className="muted small">{a.hint}</p>
        </>
      )}
      {d.slots.length > 0 && (
        <details className="choice-slots">
          <summary className="muted small">{a.slotsTitle}</summary>
          <ol>
            {d.slots.map((s) => <li key={s.n}>{s.school ? <>{s.school}{s.major ? <span className="muted"> · {s.major}</span> : null}</> : <span className="muted">{a.free}</span>}</li>)}
          </ol>
        </details>
      )}
    </div>
  );
}
