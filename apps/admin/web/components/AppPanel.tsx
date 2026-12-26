// The app side of a student: shared bits for the "Апп" screens, and the panel inside a student's card that shows
// whether the student uses the mobile app and lets their consultant chat with them there.
import { useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ClipboardList, Check, Construction, ExternalLink, FileText, Paperclip, PlugZap, Send, Smartphone, X } from 'lucide-react';
import { api, ApiError, qs } from '../api';
import { goPath } from '../backend';
import { AdvisorForms } from './AdvisorForms';
import { materialCards, studentBase } from '../studentActions';
import { useChatSocket } from '../useChatSocket';
import { useAppT } from '../appText';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { Avatar, Badge, Callout, EmptyState, ErrorBox, Skeleton, useToast } from './ui';
import { MatchQuestion } from './MatchQuestion';
import { DocumentScreening } from './DocumentScreening';
import { ParentConsent } from './ParentConsent';
import type { StaffDocument, Checklist, StudentChecklists, DocumentBox, SchoolChoice, StudentForm, LanguageSchoolChoice } from '@eduline/api';
import type { AppStudent, AppAccess, AppConversation, AppLink, AppMessage, BitrixLinkStatus, KtLine, Page } from '../../shared/appapi';
import { useKtT } from '../ktText';
import { localNumber, visitText } from '../kt';

export type AccessInfo = AppAccess & { configured: boolean; demo: boolean };
export const useAppAccess = () => useQuery({ queryKey: ['app', 'access'], queryFn: () => api.get<AccessInfo>('/api/app/access'), staleTime: 10 * 60_000 });

/** How many chats have messages this person hasn't read: the count on the chat bubble and its students' tab.
 *  Under ['app', 'convs'], so a new message (useChatAlerts), a reply or opening a chat refreshes it at once; the
 *  poll is only the fallback. 100 means "99+". */
export function useUnreadChats(enabled: boolean) {
  const q = useQuery({
    queryKey: ['app', 'convs', 'unread-count'], enabled, retry: false, refetchInterval: 3 * 60_000,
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

// A full stop, comma or bracket after a link is the sentence's, not the link's.
const chatLinkPattern = /(https?:\/\/[^\s<>]*[^\s<>.,;:!?)\]}'"»”])/gi;

type ActionCard = (typeof materialCards)[number];

export function useChecklists(et: number, id: number, studentId?: string) {
  return useQuery({
    queryKey: ['checklists', et, id, studentId], enabled: !!studentId, retry: false, refetchInterval: 15000,
    queryFn: () => api.get<StudentChecklists>(`/api/record/${et}/${id}/checklists`),
  });
}

type ChatRecord = { et: number; id: number; studentId: string; canWrite: boolean };

function SentChecklist({ title, list, failed }: { title: string; list?: Checklist; failed: boolean }) {
  const [expanded, setExpanded] = useState(false);
  const rows = list?.rows;
  return <section className="sent-checklist">
    <small>Зөвлөхийн хүсэлт</small>
    <strong className="sent-action"><ClipboardList size={16}/>{title}
      {list && <span>{list.done}/{list.total}</span>}
    </strong>
    {failed ? <small>Жагсаалт харах боломжгүй</small> : !rows ? <small>Уншиж байна…</small>
      : !rows.length ? <small>Одоогоор шаардлагатай зүйл алга</small>
      : <>
        <ul>{rows.slice(0, expanded ? rows.length : 3).map(row =>
          <li key={row.id}><span>{row.done ? '✓' : '○'}</span>{row.title}</li>)}</ul>
        {rows.length > 3 && <button type="button" className="btn btn-sm" aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}>{expanded ? 'Хураах' : `Бүгдийг харах (${rows.length})`}</button>}
      </>}
  </section>;
}

/** What was being written in each chat, and the file picked for it, kept while the person looks at something else. */
const drafts = new Map<string, { text: string; file?: File }>();

export function ChatThread({ record, studentId, messages, canWrite, onSend, sending, emptyText, basePath, nextCursor, studentName, cards = true }: {
  messages: AppMessage[]; canWrite: boolean; onSend: (body: string, file: File | undefined, clientMessageId: string) => Promise<unknown>; sending: boolean; emptyText: string; basePath: string; nextCursor?: string | null;
  studentName?: string; record?: ChatRecord; studentId?: string;
  /** The consultant's quick requests (documents, forms); the KT agent's chat has none. */
  cards?: boolean;
}) {
  const a = useAppT();
  const { lang } = useT();
  const toast = useToast();
  const [older, setOlder] = useState<Page<AppMessage>>();
  const [loadingOlder, setLoadingOlder] = useState(false);
  const [draft, setDraft] = useState(() => drafts.get(basePath)?.text ?? '');
  const [file, setFile] = useState(() => drafts.get(basePath)?.file);
  useEffect(() => { if (draft || file) drafts.set(basePath, { text: draft, file }); else drafts.delete(basePath); }, [basePath, draft, file]);
  const disabled = sending || (!draft.trim() && !file) || draft.trim().length > 4000;
  const [fileError, setFileError] = useState(false);
  const thread = useRef<HTMLDivElement>(null);
  const follow = useRef(true);
  const pending = useRef(false);
  const attempt = useRef<{ body: string; file?: File; id: string }>(undefined);
  const latest = messages.at(-1)?.id;
  const earlierCursor = older ? older.nextCursor : nextCursor;
  const allMessages = [...new Map([...(older?.items ?? []), ...messages].map((message) => [message.id, message])).values()]
    .sort((a, b) => a.id - b.id);

  const inboxStudent = useQuery({
    queryKey: ['app', 'chat-student', studentId], enabled: !!studentId && !record, retry: false,
    queryFn: () => api.get<AppStudent>(`/api/app/students/${encodeURIComponent(studentId!)}`),
  });
  const et = record?.et ?? 2;
  const id = record?.id ?? inboxStudent.data?.bitrixDealId ?? 0;
  const link = useAppLink(et, id, !record && !!id);
  const matched = record || (!!studentId && link.data?.student?.id === studentId);
  const allowForms = record?.canWrite ?? !!link.data?.canWrite;
  const lists = useChecklists(et, id, matched && allowForms ? record?.studentId ?? studentId : undefined);
  const unavailable = !matched && !inboxStudent.isLoading && !link.isLoading;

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
  }, [latest, lists.data]);

  const send = async (card?: ActionCard) => {
    if (pending.current || sending || (!card && disabled)) return;
    const body = card ? [card.title, card.url].join('\n') : draft.trim();
    const attachment = card ? undefined : file;
    pending.current = true;
    follow.current = true;
    if (!attempt.current || attempt.current.body !== body || attempt.current.file !== attachment) {
      attempt.current = { body, file: attachment, id: `${Date.now()}-${Math.random().toString(36).slice(2)}-${Math.random().toString(36).slice(2)}` };
    }
    try {
      await onSend(body, attachment, attempt.current.id);
      attempt.current = undefined;
      if (!card) {
        setFile(undefined);
        setDraft((current) => current === draft ? '' : current);
      }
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
          const previous = allMessages[index - 1];
          const parts = m.body?.split('\n') ?? [];
          const destination = parts.at(-1) ?? '';
          const sentCard = !m.fromStudent && destination?.startsWith(studentBase + '/')
            && /^(?:advisor-forms|advisor-form[?]key=[a-z0-9_-]+|step3\/documents|documents(?:[?]requirement=[^&\s]+)?|step3\/form(?:[?]part=visa)?|training\/register|choose|my-schools)$/.test(destination.slice(studentBase.length + 1));
          const isMaterial = sentCard && destination.includes('/documents');
          const isForm = sentCard && (destination.includes('/advisor-form') || destination.includes('/step3/form'));
          const messageText = sentCard ? parts.slice(0, -2).join('\n') : m.body;
          const startsGroup = !previous || previous.senderId !== m.senderId || previous.fromStudent !== m.fromStudent
            || Date.parse(m.createdAt) - Date.parse(previous.createdAt) >= 5 * 60_000;
          return (
            <div key={m.id} className={`app-msg ${m.fromStudent ? 'them' : 'us'}`}>
              {startsGroup && <div className="app-msg-sender"><Avatar name={name} size={26} /><span>{name}</span></div>}
              {!!m.body && <div className={isMaterial || isForm ? "app-bubble action-bubble" : "app-bubble"} dir="auto">
                {messageText.split(chatLinkPattern).map((part, index) => index % 2 === 0 ? part : (
                  <a key={index} href={part} target="_blank" rel="noopener noreferrer">{part}</a>
                ))}
                {isMaterial || isForm ? <SentChecklist
                  title={parts.at(-2) || (isMaterial ? 'Материал бөглөх' : 'Форм бөглөх')}
                  list={matched && allowForms ? (isMaterial ? lists.data?.materials : lists.data?.forms) : undefined}
                  failed={unavailable || (!!matched && !allowForms) || lists.isError}
                /> : sentCard && <strong className="sent-action"><ClipboardList size={16}/>
                  {parts.at(-2) || (destination.endsWith('/choose') ? 'Сургууль сонгох'
                    : destination.endsWith('/my-schools') ? 'Сонголтоо харах' : 'Бүртгүүлэх')}</strong>}
              </div>}
              {m.attachments?.filter((file) => !!file?.id).map((file) => (
                <a className="app-chat-file" key={file.id} href={chatDownloadPath(basePath, file.id)} target="_blank" rel="noopener noreferrer">
                  <FileText size={16} /> <span>{file.name}</span>
                </a>
              ))}
              <div className="app-meta">{shortDate(m.createdAt, lang)} {new Date(m.createdAt).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })}</div>
            </div>
          );
        })}
      </div>
      {canWrite ? (
        <form className="app-reply" onSubmit={(event) => { event.preventDefault(); void send(); }}>
          {cards && <div className="app-reply-status chat-actions">
            {materialCards.map(card => <button type="button" className="btn btn-sm" key={card.url}
              disabled={sending} onClick={() => void send(card)}>{card.title}</button>)}
          </div>}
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
          <textarea rows={1} maxLength={4000} value={draft} placeholder={a.reply} aria-label={a.reply}
            onChange={(event) => setDraft(event.target.value)}
            onKeyDown={(event) => {
              if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing || event.keyCode === 229) return;
              event.preventDefault();
              if (!event.repeat) void send();
            }} />
          <button type="submit" className="btn btn-primary" disabled={disabled}><Send size={15} /> {a.send}</button>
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

const APP_PLATFORM = { ios: 'iPhone', android: 'Android', web: 'Web' } as const;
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

/** The "Апп" tab of a student card. */
export function AppPanel({ et, id, inline = false, hideChat, paused }: { et: number; id: number; inline?: boolean; hideChat?: boolean; paused?: boolean }) {
  const a = useAppT();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const link = useAppLink(et, id);
  const hasStudent = !paused && !hideChat && !!link.data?.student;
  const live = useChatSocket(paused || hideChat ? null : link.data?.conversation?.id ?? null, et, id);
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
  if (!d.student && d.match) {
    return (
      <MatchQuestion studentId={d.match.id}>
        <p><b>{a.match.account}:</b> {[d.match.name, d.match.phone, d.match.email].filter(Boolean).join(' · ')} · {shortDate(d.match.createdAt, lang)}</p>
      </MatchQuestion>
    );
  }
  if (!d.student) return <EmptyState icon={<Smartphone size={22} />} title={a.notInApp}>{a.notInAppHint}</EmptyState>;
  const s = d.student;
  return (
    <div className="stack app-panel">
      {!inline && <div className="app-panel-head">
        <Smartphone size={18} />
        <b>{a.inApp}</b>
        <Badge tone={LINK_TONE[s.bitrixStatus]}>{a.link[s.bitrixStatus]}</Badge>
        <span className="muted small">{a.signedUp} {shortDate(s.createdAt, lang)}{s.lastSeenAt ? ` · ${a.lastSeen} ${shortDate(s.lastSeenAt, lang)}` : ''}{s.appVersion ? ` · ${a.appBuild(APP_PLATFORM[s.appPlatform ?? 'web'], s.appVersion)}` : ''}</span>
      </div>}
      {!inline && <ParentConsent studentId={s.id} />}
      {!inline && d.kt && <KtLineView kt={d.kt} />}
      {!inline && <StudentSchoolChoices et={et} id={id} hideEmpty={s.group === 'language'} />}
      {!inline && <StudentLanguageSchool et={et} id={id} />}
      {!inline && <StudentFormAnswers et={et} id={id} />}
      {!inline && <StudentDocuments et={et} id={id} />}
      {!inline && d.canWrite && <AdvisorForms et={et} id={id} studentId={s.id} />}
      {!hideChat && <div className="app-panel-chat">
        <div className="app-chat-label"><span className="form-label">{inline && d.conversation?.studentName || a.chatTitle}</span>{live && <Badge tone="success">{a.chatLive}</Badge>}</div>
        {msgs.error ? <AppError error={msgs.error} /> : msgs.isLoading ? <Skeleton lines={2} /> : (
          <ChatThread record={{ et, id, studentId: s.id, canWrite: !!d.canWrite }} key={`${et}/${id}`} messages={msgs.data?.items || []} nextCursor={msgs.data?.nextCursor} canWrite={!!d.canWrite} sending={send.isPending} emptyText={a.noMessages} basePath={`/api/app/record/${et}/${id}`} onSend={(body, file, clientMessageId) => send.mutateAsync({ body, file, clientMessageId })} />
        )}
      </div>}
    </div>
  );
}

/** The step 3 form the student filled in the app, section by section, each answer under its question as the
 *  student saw it (the app sends the questions with the answers). */
function StudentFormAnswers({ et, id }: { et: number; id: number }) {
  const a = useAppT();
  const { lang } = useT();
  const q = useQuery({
    queryKey: ['app', 'form', et, id], staleTime: 30_000,
    queryFn: () => api.get<{ inApp: boolean; form: StudentForm | null }>(`/api/record/${et}/${id}/form`),
  });
  if (q.isLoading) return <Skeleton lines={2} />;
  if (q.error) return <AppError error={q.error} onRetry={() => q.refetch()} />;
  const f = q.data!.form;
  if (!q.data!.inApp) return null;
  const show = (v: StudentForm['answers'][string] | undefined) => (Array.isArray(v) ? v.join(', ') : v) || a.formEmpty;
  return (
    <div className="app-panel-docs">
      <div className="form-label">{a.formTitle}</div>
      {!f?.started ? <p className="muted small">{a.formNone}</p> : (
        <>
          <p className="muted small">{f.submittedAt ? a.formSent(shortDate(f.submittedAt, lang)) : a.formDraft}</p>
          {/* done holds indexes into the full list, so sections without questions are skipped here, not filtered out */}
          {f.sections.map((s, i) => s.fields.length > 0 && (
            <dl key={i} className="form-answers">
              <dt className="form-answers-title">{s.title}{f.done.includes(i) && <Check size={14} aria-hidden />}</dt>
              {s.fields.map((fl) => (
                <div key={fl.key} className="form-answers-row"><dt className="muted">{fl.label}</dt><dd>{show(f.answers[fl.key])}</dd></div>
              ))}
            </dl>
          ))}
        </>
      )}
    </div>
  );
}

/** The student's KT number at a glance: read-only, with no bank details, amounts or commission. */
function KtLineView({ kt }: { kt: KtLine }) {
  const k = useKtT();
  const { lang } = useT();
  const tone = kt.status === 'sim_handed' || kt.status === 'signed' ? 'success' : kt.status === 'visit_booked' ? 'info'
    : kt.status === 'requested' ? 'warning' : 'neutral';
  return (
    <div className="stack-sm">
      <div className="app-chat-label"><span className="form-label">{k.title}</span><Badge tone={tone}>{k.status[kt.status] || kt.status}</Badge></div>
      <dl className="fin-dl">
        {kt.plan && <><dt>{k.fPlan}</dt><dd>{kt.plan}</dd></>}
        {kt.koreanNumber && <><dt>{k.fNumber}</dt><dd className="tnum">{localNumber(kt.koreanNumber)}</dd></>}
        {kt.visitAt && kt.status === 'visit_booked' && <><dt>{k.fVisit}</dt><dd>{visitText(kt.visitAt, lang)}</dd></>}
        {kt.simHandedOn && <><dt>{k.fHanded}</dt><dd>{kt.simHandedOn}</dd></>}
        {kt.contractEndsOn && <><dt>{k.fEnds}</dt><dd>{kt.contractEndsOn}</dd></>}
        {kt.bill && <><dt>{k.tabs.bills}</dt><dd>{kt.bill.month} · {k.billState[kt.bill.state]}{kt.bill.dueOn ? ` · ${k.colDue} ${kt.bill.dueOn}` : ''}</dd></>}
      </dl>
    </div>
  );
}


const kb = (n: number | null) => (n == null ? '' : n < 1024 * 1024 ? `${Math.max(1, Math.round(n / 1024))} KB` : `${(n / 1024 / 1024).toFixed(1)} MB`);

export function useStudentDocs(et: number, id: number, enabled = true) {
  return useQuery({
    queryKey: ['app', 'docs', et, id], retry: false, refetchInterval: 15000, enabled,
    queryFn: () => api.get<{ inApp: boolean; items: StaffDocument[]; box?: DocumentBox | null }>(`/api/record/${et}/${id}/documents`),
  });
}

/** Opens a student's uploaded file in a new tab: a fresh 5-minute link from the API. The tab is opened first (a pop-up
 *  blocker allows it only straight from the click), then pointed at the file. */
export async function openStudentDoc(et: number, id: number, docId: string, onError: (message: string) => void) {
  const w = window.open('', '_blank');
  try {
    const { url } = await api.get<{ url: string }>(`/api/record/${et}/${id}/documents/${docId}/file`);
    if (w) { w.opener = null; w.location.href = url; } else window.location.assign(url);
  } catch (e) {
    w?.close();
    onError((e as Error).message);
  }
}

/** The student's document box as they see it in the app (groups, what each line is for, its status), with the
 *  files under their lines. Each "Open" asks the API for a fresh 5-minute link. Without the box (Bitrix24 down)
 *  the files alone. */
export function StudentDocuments({ et, id }: { et: number; id: number }) {
  const a = useAppT();
  const { lang } = useT();
  const toast = useToast();
  const q = useStudentDocs(et, id);
  const link = useAppLink(et, id);
  const qc = useQueryClient();
  const verify = useMutation({
    mutationFn: (docId: string) => api.post(`/api/record/${et}/${id}/documents/${docId}/verify`, {}),
    onSuccess: () => Promise.all([['app', 'docs'], ['checklists'], ['records']].map(queryKey => qc.invalidateQueries({ queryKey }))),
    onError: (e: Error) => toast(e.message, 'error'),
  });
  const ask = useMutation({
    mutationFn: (requirement: string) => api.post(`/api/record/${et}/${id}/documents/request`, { requirement }),
    onSuccess: () => { toast(a.box.asked, 'ok'); void qc.invalidateQueries({ queryKey: ['app'] }); },
    onError: (e: Error) => toast(e.message, 'error'),
  });
  const open = (docId: string) => openStudentDoc(et, id, docId, (m) => toast(m, 'error'));
  const byId = new Map(q.data?.items.map(file => [file.id, file]));
  const fileRow = (f: { verified?: boolean; id: string; filename: string; sizeBytes: number | null; uploadedAt: string | null }, label?: string) => (
    <li key={f.id}>
      <FileText size={16} aria-hidden />
      <span className="doc-name">{label && <b>{label}</b>}<small className="muted">{f.filename}{f.sizeBytes != null ? ` · ${kb(f.sizeBytes)}` : ''}{f.uploadedAt ? ` · ${shortDate(f.uploadedAt, lang)}` : ''}</small><DocumentScreening file={byId.get(f.id)} lang={lang} /></span>
      {f.verified === false && link.data?.canWrite && <button className="btn btn-sm" disabled={verify.isPending}
        onClick={() => verify.mutate(f.id)}><Check size={14}/> {{ mn: 'Батлах', en: 'Verify', ko: '확인' }[lang]}</button>}
      <button className="btn btn-sm" onClick={() => void open(f.id)}><ExternalLink size={14} /> {a.openDoc}</button>
    </li>
  );
  if (q.isLoading) return <div className="app-panel-docs"><div className="form-label">{a.docsTitle}</div><Skeleton lines={2} /></div>;
  if (q.error) return <div className="app-panel-docs"><div className="form-label">{a.docsTitle}</div><AppError error={q.error} onRetry={() => q.refetch()} /></div>;
  const { items, box } = q.data!;
  if (!box) {
    return (
      <div className="app-panel-docs">
        <div className="form-label">{a.docsTitle}</div>
        {!items.length ? <p className="muted small">{a.noDocs}</p> : <ul className="doc-list">{items.map((d) => fileRow(d, d.label))}</ul>}
        {items.length > 0 && <p className="muted small">{a.docsHint}</p>}
      </div>
    );
  }
  const flagged = items.filter(f => f.ocrReason && !['pending', 'date_ok'].includes(f.ocrReason));
  const progress = box.checklist;
  const onList = new Set(box.groups.flatMap((g) => g.items.flatMap((l) => l.files.map((f) => f.id))));
  const other = items.filter((d) => !onList.has(d.id));
  return (
    <div className="app-panel-docs">
      <div className="form-label">
        {a.box.title} <Badge>{progress.done}/{progress.total}</Badge>
      </div>
      {flagged.length > 0 && <section className="box-group" aria-live="polite">
        <div className="box-group-head"><b>{{ mn: 'Гараар шалгах материал', en: 'Files for manual review', ko: '수동 검토 서류' }[lang]}</b>
          <Badge tone="warning">{flagged.length}</Badge></div>
        <ul className="doc-list">{flagged.map(f => fileRow(f, f.label))}</ul>
      </section>}
      {!box.groups.length && !other.length && <p className="muted small">{a.box.none}</p>}
      {box.groups.map((g) => (
        <div key={g.id} className={`box-group${g.later || g.past ? ' is-later' : ''}`}>
          <div className="box-group-head"><b>{g.title}</b><small className="muted">{g.past ? a.box.past : g.later ? a.box.later : g.hint || g.stage}</small></div>
          <ul className="doc-list">
            {g.items.map((l) => {
              const status = l.received ? 'received' : l.files.length ? 'reviewing' : g.past ? 'past' : l.optional ? 'optional' : g.later ? 'later' : 'due';
              const tone = status === 'received' ? 'success' : status === 'reviewing' ? 'warning' : status === 'due' ? 'danger' : 'neutral';
              return (
                <li key={l.id} className="box-line">
                  <span className="doc-name">
                    <b>{l.label}</b>
                    {l.neededFor.length > 0 && <small className="muted">{l.neededFor.join(' · ')}</small>}
                  </span>
                  {l.requested ? <Badge tone="warning">{a.box.requested}</Badge> : <Badge tone={tone}>{a.box[status]}</Badge>}
                  {!l.received && link.data?.canWrite && <button className="btn btn-sm" disabled={ask.isPending}
                    aria-label={`${l.label}: ${l.requested ? a.box.askAgain : a.box.ask}`} onClick={() => ask.mutate(l.id)}>{l.requested ? a.box.askAgain : a.box.ask}</button>}
                  {l.files.length > 0 && <ul className="doc-list box-files">{l.files.map((f) => fileRow(f))}</ul>}
                </li>
              );
            })}
          </ul>
        </div>
      ))}
      {other.length > 0 && (
        <div className="box-group">
          <div className="box-group-head"><b>{a.box.other}</b></div>
          <ul className="doc-list">{other.map((d) => fileRow(d, d.label))}</ul>
        </div>
      )}
      <p className="muted small">{a.docsHint}</p>
    </div>
  );
}

interface CardLanguageSchool {
  inApp: boolean;
  choice: LanguageSchoolChoice | null;
  deal: { id: number; school: string } | null;
}

/** The language centre a D4 student picked in the app (MU-4), next to the D4 deal's school in Bitrix24. Shown only
 *  when there is either: degree students have the school choices above instead. */
function StudentLanguageSchool({ et, id }: { et: number; id: number }) {
  const a = useAppT().language;
  const { lang } = useT();
  const q = useQuery({ queryKey: ['app', 'language-school', et, id], staleTime: 30_000, queryFn: () => api.get<CardLanguageSchool>(`/api/record/${et}/${id}/language-school`) });
  if (q.isLoading) return <Skeleton lines={1} />;
  if (q.error) return <AppError error={q.error} onRetry={() => q.refetch()} />;
  const d = q.data!;
  if (!d.choice && !d.deal) return null;
  const c = d.choice;
  return (
    <div className="app-panel-docs">
      <div className="form-label">{a.title}</div>
      {!c ? <p className="muted small">{a.none}</p> : (
        <ul className="doc-list choice-list">
          <li>
            <span className="doc-name">
              <b>{c.school.name}</b>
              <small className="muted">{[c.school.city, c.intake ? a.intake(c.intake) : '', a.chosen(shortDate(c.chosenAt, lang))].filter(Boolean).join(' · ')}</small>
            </span>
          </li>
        </ul>
      )}
      {d.deal && <p className="small"><span className="muted">{a.deal}:</span> {d.deal.school || <span className="muted">{a.dealEmpty}</span>}</p>}
      {c && <p className="muted small">{a.hint}</p>}
    </div>
  );
}

interface CardChoices {
  inApp: boolean; max: number; choices: SchoolChoice[]; slots: { n: number; school: string; major: string }[];
  blocked: '' | 'no_deal' | 'read_only' | 'contract_started' | 'writes_off';
}

const CHOICE_TONE: Record<SchoolChoice['status'], 'warning' | 'success' | 'danger'> = { pending: 'warning', approved: 'success', declined: 'danger' };

/** The universities the student chose in the app. Approving writes one into a free school slot of the
 *  deal in Bitrix24 (the API picks the slot); declining keeps it in the app with the reason, which the student sees. */
export function StudentSchoolChoices({ et, id, hideEmpty }: { et: number; id: number; hideEmpty?: boolean }) {
  const a = useAppT().choices;
  const toast = useToast();
  const qc = useQueryClient();
  const key = ['app', 'choices', et, id];
  const q = useQuery({ queryKey: key, staleTime: 30_000, queryFn: () => api.get<CardChoices>(`/api/record/${et}/${id}/school-choices`) });
  const [declining, setDeclining] = useState<string>();
  const [reason, setReason] = useState('');
  const done = () => {
    for (const queryKey of [key, ['record', et, id], ['app', 'docs'], ['checklists'], ['advisor-forms'], ['contract-info', id]]) {
      void qc.invalidateQueries({ queryKey });
    }
  };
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
  if (hideEmpty && !d.choices.length) return null; // a language student picks a language centre instead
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
