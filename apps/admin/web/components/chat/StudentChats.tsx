// The students' app chats, as the messenger shows them: the list with its search and filters, one open chat, and the
// short facts beside it on the full-size page.
import { useEffect, useState, type ReactNode } from 'react';
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, IdCard, Search } from 'lucide-react';
import type { AppConversation, AppGroup, AppMessage, AppStudent, Page } from '../../../shared/appapi';
import { nice } from '../../../shared/text';
import { api, ApiError, qs } from '../../api';
import { useAppT } from '../../appText';
import { useT } from '../../i18n';
import { shortDate } from '../../lib';
import { useLooking, useOnScreen } from '../../messenger';
import { useMessengerT } from '../../messengerText';
import { shortTime } from '../../screens/TeamChat';
import { useChatSocket } from '../../useChatSocket';
import { AppError, ChatThread, postChatMessage } from '../AppPanel';
import { useOpenRecord } from '../RecordView';
import { Avatar, EmptyState, Skeleton, plainStage, useToast } from '../ui';
import { ChatFilters, emptyFilter, filterQuery, type ChatFilter } from './ChatFilters';

export const useGroups = () => useQuery({ queryKey: ['app', 'groups'], queryFn: () => api.get<AppGroup[]>('/api/app/groups'), staleTime: 10 * 60_000 });

/** Where the student is in their journey, on each chat of the list (null when no deal is behind the chat). */
export interface ChatContext {
  phase: 'deal' | 'spa'; stageId: string; stageName: string; schoolId: string | null; schoolName: string | null; picked: boolean; dealId: number;
}
const contextOf = (c: AppConversation | undefined) => (c as { context?: ChatContext | null } | undefined)?.context ?? null;
const stageLabel = (x: ChatContext) => plainStage(nice(x.stageName));

/** A last message for the list: a request card is its title without the link, a message without words is a file. */
export const lastLine = (c: Pick<AppConversation, 'lastMessage' | 'lastMessageAt'>, file: string) =>
  c.lastMessage?.trim().split('\n')[0] || (c.lastMessageAt ? file : '');

// What was searched and filtered, kept while the window is closed or the person is on another tab
let kept: { text: string; unread: boolean; filter: ChatFilter } = { text: '', unread: false, filter: emptyFilter };

export function StudentChatList({ picked, onPick }: { picked: string | null; onPick: (id: string) => void }) {
  const a = useAppT();
  const t = useMessengerT();
  const { lang } = useT();
  const [text, setText] = useState(kept.text);
  const [unread, setUnread] = useState(kept.unread);
  const [filter, setFilter] = useState(kept.filter);
  kept = { text, unread, filter };
  const [search, setSearch] = useState(text.trim());
  useEffect(() => { const h = window.setTimeout(() => setSearch(text.trim()), 250); return () => window.clearTimeout(h); }, [text]);
  const extra = filterQuery(filter).replace(/^[?&]+/, '');
  const convs = useInfiniteQuery({
    queryKey: ['app', 'convs', 'list', search, unread, extra],
    initialPageParam: '',
    queryFn: ({ pageParam }) => api.get<Page<AppConversation>>(`/api/app/conversations?${[qs({ cursor: pageParam, q: search, unread, limit: 50 }), extra].filter(Boolean).join('&')}`),
    getNextPageParam: (page) => page.nextCursor || undefined,
    placeholderData: (old) => old,
    refetchInterval: 60_000, // useChatAlerts refreshes it when a message comes; this is the fallback
    staleTime: 5_000,
  });
  // A student in two programs has a chat per program: the tag says which program a chat is for. Everyone else has one.
  const groups = useGroups();
  const items = [...new Map((convs.data?.pages.flatMap((p) => p.items) ?? []).map((c) => [c.id, c])).values()];
  const twoChats = new Set(items.filter((c, i) => items.findIndex((o) => o.studentId === c.studentId) !== i).map((c) => c.studentId));
  const narrowed = !!search || unread || !!extra;
  if (convs.error && !convs.data) return <AppError error={convs.error} onRetry={() => void convs.refetch()} />;
  return (
    <>
      <div className="app-convs-tools">
        <label className="app-search app-search-sm"><Search size={15} /><input value={text} onChange={(e) => setText(e.target.value)} placeholder={t.find} aria-label={t.find} /></label>
        <div className="msgr-chips">
          <button type="button" className={`chip ${unread ? '' : 'chip-on'}`} aria-pressed={!unread} onClick={() => setUnread(false)}>{t.all}</button>
          <button type="button" className={`chip ${unread ? 'chip-on' : ''}`} aria-pressed={unread} onClick={() => setUnread(true)}>{t.unread}</button>
        </div>
        <ChatFilters value={filter} onChange={setFilter} compact />
      </div>
      <ul className="app-convs" aria-busy={convs.isPlaceholderData}>
        {convs.isLoading && <li><Skeleton lines={3} /></li>}
        {!convs.isLoading && items.length === 0 && (
          <li className="app-convs-none">
            <EmptyState title={narrowed ? t.noneFound : t.none}
              action={narrowed ? <button type="button" className="btn btn-sm" onClick={() => { setText(''); setSearch(''); setUnread(false); setFilter(emptyFilter); }}>{t.clear}</button> : undefined}>
              {narrowed ? undefined : t.noneHint}
            </EmptyState>
          </li>
        )}
        {items.map((c) => (
          <li key={c.id}>
            <button type="button" className={`app-conv ${c.id === picked ? 'on' : ''} ${c.unread ? 'app-conv-unread' : ''}`} aria-current={c.id === picked || undefined} onClick={() => onPick(c.id)}>
              <Avatar name={c.studentName || '?'} size={34} />
              <span className="app-conv-main">
                <b>{c.studentName || '-'}{c.program && twoChats.has(c.studentId) && <span className="xtag">{groups.data?.find((g) => g.id === c.program)?.name || c.program}</span>}</b>
                <small>{lastLine(c, t.file)}</small>
              </span>
              <span className="app-conv-side">
                <small className="muted">{shortTime(c.lastMessageAt, lang)}</small>
                {c.unread > 0 && <span className="app-unread" aria-label={a.x.newMsgs(c.unread)}>{c.unread}</span>}
              </span>
            </button>
          </li>
        ))}
        {convs.hasNextPage && <li><button type="button" className="btn btn-ghost" disabled={convs.isFetching} onClick={() => { void convs.fetchNextPage(); }}>{a.more}</button></li>}
      </ul>
    </>
  );
}

/** One chat, whoever opened it: a chat from a link or a notification may not be in the list's first pages, so its
 *  student comes from their own first message. */
function useStudentChat(id: string) {
  // Only while the person is here: reading the messages marks them read (messenger.ts)
  const here = useLooking();
  const connected = useChatSocket(here ? id : null);
  const msgs = useQuery({
    queryKey: ['app', 'msgs', id], enabled: here, refetchInterval: connected ? false : 15_000,
    queryFn: () => api.get<Page<AppMessage>>(`/api/app/conversations/${id}/messages`),
  });
  const qc = useQueryClient();
  const listed = qc.getQueriesData<{ pages: Page<AppConversation>[] }>({ queryKey: ['app', 'convs', 'list'] })
    .flatMap(([, d]) => d?.pages.flatMap((p) => p.items) ?? []).find((c) => c.id === id);
  const first = msgs.data?.items.find((m) => m.fromStudent);
  const studentId = listed?.studentId ?? first?.senderId ?? undefined;
  const own = useQuery({
    queryKey: ['app', 'convs', 'of', studentId], enabled: !!studentId, staleTime: 5_000,
    queryFn: () => api.get<Page<AppConversation>>(`/api/app/conversations?${qs({ studentId })}`),
  }).data?.items;
  const chat = own?.find((c) => c.id === id) ?? listed;
  const student = useQuery({
    queryKey: ['app', 'chat-student', studentId], enabled: !!studentId, retry: false,
    queryFn: () => api.get<AppStudent>(`/api/app/students/${encodeURIComponent(studentId!)}`),
  }).data;
  const context = contextOf(chat);
  return { msgs, chat, context, student, studentId, name: chat?.studentName || first?.senderName || '', program: (own?.length ?? 0) > 1 ? chat?.program : undefined, dealId: context?.dealId || student?.bitrixDealId };
}

export function StudentThread({ id, onBack }: { id: string; onBack: () => void }) {
  const a = useAppT();
  const t = useMessengerT();
  const toast = useToast();
  const qc = useQueryClient();
  const openRecord = useOpenRecord();
  const groups = useGroups();
  useOnScreen('students', id);
  const { msgs, context, student, studentId, name, program, dealId } = useStudentChat(id);
  // Opening a chat reads it, so the counts change
  const readTo = msgs.data?.items.at(-1)?.id;
  useEffect(() => { if (readTo) void qc.invalidateQueries({ queryKey: ['app', 'convs'] }); }, [qc, id, readTo]);
  const send = useMutation({
    mutationFn: ({ body, file, clientMessageId }: { body: string; file?: File; clientMessageId: string }) => postChatMessage(`/api/app/conversations/${id}`, body, file, clientMessageId),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ['app', 'msgs', id] }); void qc.invalidateQueries({ queryKey: ['app', 'convs'] }); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const gone = msgs.error instanceof ApiError && msgs.error.status === 404;
  const programName = program && (groups.data?.find((g) => g.id === program)?.name || program);
  const school = context && (context.schoolName ? nice(context.schoolName) : context.picked ? '' : `${t.school}: ${t.noSchool.toLowerCase()}`);
  const sub = context ? [stageLabel(context), school, programName].filter(Boolean).join(' · ') : [programName, student && !dealId && t.noCard].filter(Boolean).join(' · ');
  return (
    <div className="app-chat-pane">
      <div className="app-chat-head">
        <button type="button" className="icon-btn tc-back" onClick={onBack} aria-label={t.back}><ArrowLeft size={18} /></button>
        {!gone && <Avatar name={name || '?'} size={38} />}
        <div className="app-chat-who">
          <b>{name || (gone ? '' : '…')}</b>
          {sub && <small className={`msgr-sub ${context ? `msgr-sub-${context.phase}` : ''}`} title={context ? `${t.phase[context.phase]}: ${sub}` : undefined}>{sub}</small>}
        </div>
        {!!dealId && <button type="button" className="btn btn-sm" title={t.openCard} onClick={() => openRecord({ entityTypeId: 2, id: dealId })}><IdCard size={15} /> {t.card}</button>}
      </div>
      {gone ? <EmptyState title={t.gone} action={<button type="button" className="btn btn-sm" onClick={onBack}>{t.back}</button>} />
        : msgs.error && !msgs.data ? <AppError error={msgs.error} onRetry={() => void msgs.refetch()} />
        : !msgs.data ? <Skeleton lines={3} /> : (
          <ChatThread studentId={studentId} key={id} messages={msgs.data.items} studentName={name} canWrite basePath={`/api/app/conversations/${id}`} nextCursor={msgs.data.nextCursor}
            onSend={(body, file, clientMessageId) => send.mutateAsync({ body, file, clientMessageId })} sending={send.isPending} emptyText={a.noMessages} />
        )}
    </div>
  );
}

/** Beside the open chat on the full-size page: who the student is and where they are in their journey. */
export function StudentFacts({ id }: { id: string }) {
  const t = useMessengerT();
  const { lang } = useT();
  const groups = useGroups();
  const { msgs, chat, context, student, name } = useStudentChat(id);
  if (msgs.error && !msgs.data) return null;
  if (!name) return <aside className="msgr-facts" aria-label={t.facts}><Skeleton lines={3} /></aside>;
  const programs = student?.programs?.length ? student.programs : chat?.program ? [chat.program] : [];
  const rows: [string, ReactNode][] = [
    [t.stage, context && <>{stageLabel(context)}<small className={`msgr-sub-${context.phase}`}>{t.phase[context.phase]}</small></>],
    [t.school, context && (context.schoolName ? nice(context.schoolName) : context.picked ? null : t.noSchool)],
    [t.program, programs.map((p) => groups.data?.find((g) => g.id === p)?.name || p).join(', ')],
    [t.phone, student?.phone && <a href={`tel:${student.phone}`}>{student.phone}</a>],
    [t.email, student?.email],
    [t.seen, student?.lastSeenAt && shortDate(student.lastSeenAt, lang)],
  ];
  return (
    <aside className="msgr-facts" aria-label={t.facts}>
      <Avatar name={name} size={64} />
      <b className="msgr-facts-name">{name}</b>
      <dl>{rows.filter(([, v]) => v).map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>
    </aside>
  );
}
