// KT → Chat: the KT agents' shared inbox. Students write from the KT screen of the app; any agent can answer, and a
// chat a colleague answered stops being new for everyone. ?c= opens one chat (a desktop alert, the deal drawer).
import { useEffect, useState } from 'react';
import { useSearchParams } from 'react-router';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { IdCard, MessageCircle, PenLine, Search } from 'lucide-react';
import { api } from '../api';
import { ChatThread, postChatMessage } from '../components/AppPanel';
import { Avatar, EmptyState, Modal, Skeleton, useToast } from '../components/ui';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { useKtT } from '../ktText';
import { useChatSocket } from '../useChatSocket';
import { K, localNumber, useKtChat, useKtChats, type KtConversation, type KtMe } from '../kt';
import { KtError, OneStudent, StatusBadge, StudentInfo } from './Kt';

/** Opens (or starts) a student's KT chat and answers its id. */
export const openKtChat = (studentId: string) => api.post<KtConversation>(`${K}/chats`, { studentId });

export function ChatTab({ me }: { me: KtMe }) {
  const k = useKtT();
  const { lang } = useT();
  const qc = useQueryClient();
  const toast = useToast();
  const [about, setAbout] = useState<string | null>(null);
  const [params, setParams] = useSearchParams();
  const picked = params.get('c');
  const pick = (id: string) => setParams({ c: id }, { replace: true });
  const [text, setText] = useState('');
  const [q, setQ] = useState('');
  useEffect(() => { const h = setTimeout(() => setQ(text.trim()), 300); return () => clearTimeout(h); }, [text]);
  const [waiting, setWaiting] = useState(false);
  const [starting, setStarting] = useState(false);
  const chats = useKtChats(q, waiting);
  const items = [...new Map((chats.data?.pages.flatMap((p) => p.items) ?? []).map((c) => [c.id, c])).values()];
  // Nothing opens by itself: opening a chat marks it read.
  const live = useChatSocket(picked, undefined, undefined, true);
  const chat = useKtChat(picked, live);
  const cur = chat.data?.conversation;
  const work = me.can.work;
  // Opening a chat reads it, so the counts change.
  const readTo = chat.data?.items.at(-1)?.id;
  useEffect(() => {
    if (!readTo) return;
    void qc.invalidateQueries({ queryKey: ['kt', 'chats'] });
    void qc.invalidateQueries({ queryKey: ['kt', 'me'] });
  }, [qc, picked, readTo]);
  const send = useMutation({
    mutationFn: ({ body, file, clientMessageId }: { body: string; file?: File; clientMessageId: string }) => postChatMessage(`${K}/chats/${picked}`, body, file, clientMessageId),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['kt', 'chat', picked] });
      void qc.invalidateQueries({ queryKey: ['kt', 'chats'] });
    },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  if (chats.error && !chats.data) return <KtError error={chats.error} onRetry={() => chats.refetch()} />;
  return (
    <div className="app-chat card card-flush">
      <div className="app-convs-col">
        <div className="app-convs-tools">
          <label className="app-search app-search-sm"><Search size={15} /><input value={text} onChange={(e) => setText(e.target.value)} placeholder={k.search} aria-label={k.search} /></label>
          <div className="row-actions">
            <button type="button" className={`chip ${waiting ? 'chip-on' : ''}`} aria-pressed={waiting} onClick={() => setWaiting(!waiting)}>{k.chatUnread}</button>
            <span className="grow" />
            {work && <button type="button" className="btn btn-sm" onClick={() => setStarting(true)}><PenLine size={14} />{k.chatNew}</button>}
          </div>
        </div>
        <ul className="app-convs">
          {chats.isLoading && <li><Skeleton lines={3} /></li>}
          {!chats.isLoading && items.length === 0 && <li className="muted small app-convs-none">{q || waiting ? k.chatNoneFound : k.chatNone}</li>}
          {items.map((c) => (
            <li key={c.id}>
              <button className={`app-conv ${c.id === picked ? 'on' : ''} ${c.unread ? 'app-conv-unread' : ''}`} onClick={() => pick(c.id)}>
                <Avatar name={c.studentName || '?'} size={34} />
                <span className="app-conv-main"><b>{c.studentName || '-'}</b><small>{c.lastMessage || ''}</small></span>
                <span className="app-conv-side">
                  <small className="muted">{shortDate(c.lastMessageAt, lang)}</small>
                  {c.unread > 0 && <span className="app-unread" aria-label={k.chatUnreadN(c.unread)}>{c.unread}</span>}
                  {!c.unread && c.unanswered && <small className="muted">{k.chatUnread}</small>}
                </span>
              </button>
            </li>
          ))}
          {chats.hasNextPage && <li><button type="button" className="btn btn-ghost" disabled={chats.isFetching} onClick={() => { void chats.fetchNextPage(); }}>{k.chatMore}</button></li>}
        </ul>
      </div>
      <div className="app-chat-pane">
        {!picked ? <EmptyState icon={<MessageCircle size={22} />} title={k.chatPick}>{k.chatPickHint}</EmptyState>
          : chat.isLoading ? <Skeleton lines={4} /> : chat.error || !cur ? <KtError error={chat.error} onRetry={() => chat.refetch()} /> : (
            <>
              <div className="app-chat-head">
                <Avatar name={cur.studentName || '?'} size={38} />
                <div className="app-chat-who">
                  <b>{cur.studentName || '-'}</b>
                  <span className="row-actions">
                    {cur.dealStatus ? <StatusBadge status={cur.dealStatus} /> : <small className="muted">{k.chatNoNumber}</small>}
                    {cur.koreanNumber && <small className="muted tnum">{localNumber(cur.koreanNumber)}</small>}
                  </span>
                </div>
                <button className="btn btn-sm" onClick={() => setAbout(cur.studentId)}><IdCard size={15} /> {k.openStudent}</button>
              </div>
              <ChatThread key={picked} cards={false} messages={chat.data?.items || []} studentName={cur.studentName} canWrite={work}
                basePath={`${K}/chats/${picked}`} nextCursor={chat.data?.nextCursor} sending={send.isPending} emptyText={k.chatEmpty}
                onSend={(body, file, clientMessageId) => send.mutateAsync({ body, file, clientMessageId })} />
            </>
          )}
      </div>
      {about && <StudentInfo studentId={about} admin={me.canEditSettings} onClose={() => setAbout(null)} />}
      {starting && <StartChat onClose={() => setStarting(false)} onOpen={(id) => { setStarting(false); pick(id); }} />}
    </div>
  );
}

function StartChat({ onClose, onOpen }: { onClose: () => void; onOpen: (id: string) => void }) {
  const k = useKtT();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const start = async (s: { id: string } | null) => {
    if (!s || busy) return;
    setBusy(true); setErr(null);
    try { onOpen((await openKtChat(s.id)).id); } catch (e) { setErr(e); setBusy(false); }
  };
  return (
    <Modal title={k.chatNewTitle} onClose={onClose}>
      <div className="stack">
        <OneStudent value={null} onChange={(s) => { void start(s); }} />
        {!!err && <KtError error={err} />}
      </div>
    </Modal>
  );
}
