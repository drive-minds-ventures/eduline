// Ажилтны чат: the staff's own chats. Left, the person's chats (their team's is there by itself); right, the open one
// (?c=). Everything beyond reading and writing (people, name, mute, pin) is behind the chat's menu.
import { useEffect, useLayoutEffect, useRef, useState, type FormEvent } from 'react';
import { useSearchParams } from 'react-router';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import {
  ArrowLeft, BellOff, Check, CornerUpLeft, DoorOpen, EllipsisVertical, FileText, MessagesSquare, Paperclip, Pencil, PenLine, Pin, Search, Send, Trash2, UserPlus, Users, X, XCircle,
} from 'lucide-react';
import type { TeamChat, TeamChatFile, TeamChatMessage, TeamChatPerson } from '@eduline/api';
import { api, ApiError } from '../api';
import { countLabel } from '../components/AppPanel';
import { FilePreviewModal, formatBytes, type PreviewItem } from '../components/FilePreviewModal';
import { Avatar, EmptyState, ErrorBox, Modal, PageHeader, Popover, Skeleton, useToast } from '../components/ui';
import { useT, type Lang } from '../i18n';
import { shortDate } from '../lib';
import {
  chatName, dayOf, eventText, MAX_FILE, newId, previewText, sameRun, seenBy, TC, teamName, useOutbox, useReadOnReturn, useTeamChats, useTeamPeople, useTeamThread,
  type ChatList, type Outgoing,
} from '../teamChat';
import { useTeamChatT, type TeamChatText } from '../teamChatText';

export function TeamChatScreen() {
  const t = useTeamChatT();
  const { lang } = useT();
  const [params, setParams] = useSearchParams();
  const picked = params.get('c');
  const pick = (id: string | null) => setParams(id ? { c: id } : {}, { replace: !!picked });
  const chats = useTeamChats();
  const [q, setQ] = useState('');
  const [making, setMaking] = useState(false);
  const list = chats.data;
  const needle = q.trim().toLowerCase();
  const items = (list?.items ?? []).filter((c) => !needle || chatName(c, lang, t).toLowerCase().includes(needle));

  if (!list) return <div className="page">{chats.error ? <ErrorBox error={chats.error} onRetry={() => void chats.refetch()} /> : <Skeleton lines={6} />}</div>;
  return (
    <div className="page tc-page">
      <PageHeader title={t.title} help={t.sub} actions={list.canWrite && (
        <button type="button" className="btn btn-primary tc-new" onClick={() => setMaking(true)}><PenLine size={16} />{t.newChat}</button>
      )} />
      <div className={`app-chat card card-flush tc ${picked ? 'tc-open' : ''}`}>
        <div className="app-convs-col">
          <div className="app-convs-tools">
            <label className="app-search app-search-sm"><Search size={15} /><input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t.search} aria-label={t.search} /></label>
          </div>
          <ul className="app-convs">
            {items.length === 0 && <li className="muted small app-convs-none">{needle ? t.noneFound : t.none}</li>}
            {items.map((c) => (
              <li key={c.id}>
                <button type="button" className={`app-conv ${c.id === picked ? 'on' : ''} ${c.unread ? 'app-conv-unread' : ''}`} aria-current={c.id === picked || undefined} onClick={() => pick(c.id)}>
                  <ChatIcon chat={c} lang={lang} t={t} />
                  <span className="app-conv-main"><b>{chatName(c, lang, t)}</b><small>{previewText(c.lastMessage, c.kind, list.me, t)}</small></span>
                  <span className="app-conv-side">
                    <small className="muted">{shortTime(c.lastMessageAt, lang)}</small>
                    <span className="tc-marks">
                      {c.muted && <BellOff size={13} aria-label={t.muted} />}
                      {c.pinned && <Pin size={13} aria-label={t.pinned} />}
                      {c.unread > 0 && <span className={`app-unread ${c.muted ? 'tc-quiet' : ''}`} aria-label={t.unread(c.unread)}>{countLabel(c.unread)}</span>}
                    </span>
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </div>
        {picked ? <OpenChat key={picked} id={picked} list={list} onBack={() => pick(null)} />
          : <div className="app-chat-pane"><EmptyState icon={<MessagesSquare size={22} />} title={t.pick}>{t.pickHint}</EmptyState></div>}
      </div>
      {making && <NewChat me={list.me} onClose={() => setMaking(false)} onOpen={(id) => { setMaking(false); setQ(''); pick(id); }} />}
    </div>
  );
}

/** Today's time, else the day. */
const clock = (iso: string) => new Date(iso).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' });
const shortTime = (iso: string | null, lang: Lang) => (!iso ? '' : dayOf(iso) === new Date().toDateString() ? clock(iso) : shortDate(iso, lang));

function dayText(iso: string, lang: Lang, t: TeamChatText) {
  const yesterday = new Date();
  yesterday.setDate(yesterday.getDate() - 1);
  return dayOf(iso) === new Date().toDateString() ? t.today : dayOf(iso) === yesterday.toDateString() ? t.yesterday : shortDate(iso, lang);
}

function ChatIcon({ chat, lang, t, size = 34 }: { chat: TeamChat; lang: Lang; t: TeamChatText; size?: number }) {
  if (chat.kind === 'direct') return <Avatar name={chatName(chat, lang, t)} size={size} />;
  if (chat.kind === 'team') return <span className="tc-icon tc-icon-team" style={{ width: size, height: size }} aria-hidden><Users size={size * 0.5} /></span>;
  return <span className="tc-icon" aria-hidden><Avatar name={chat.title.trim().split(/\s+/)[0]} size={size} /></span>;
}

/* ───────────── One chat ───────────── */

const drafts = new Map<string, string>(); // what was being written, kept while the person looks at another chat

function OpenChat({ id, list, onBack }: { id: string; list: ChatList; onBack: () => void }) {
  const t = useTeamChatT();
  const { lang } = useT();
  const qc = useQueryClient();
  const toast = useToast();
  const thread = useTeamThread(id);
  useReadOnReturn(id);
  const outbox = useOutbox(id);
  const me = list.me;
  const first = thread.data?.pages[0];
  const chat = first?.chat;
  const messages = [...(thread.data?.pages ?? [])].reverse().flatMap((p) => p.items);
  const last = messages.at(-1);
  const [replyTo, setReplyTo] = useState<TeamChatMessage | null>(null);
  const [editing, setEditing] = useState<TeamChatMessage | null>(null);
  const [deleting, setDeleting] = useState<TeamChatMessage | null>(null);
  const [preview, setPreview] = useState<PreviewItem | null>(null);
  const [files, setFiles] = useState<File[]>([]);
  const [over, setOver] = useState(false);

  // Reading the chat changes its count in the list and the menu
  const unreadInList = list.items.find((c) => c.id === id)?.unread ?? 0;
  useEffect(() => {
    if (last && chat && chat.unread === 0 && unreadInList > 0) void qc.invalidateQueries({ queryKey: ['team-chat', 'chats'] });
  }, [qc, last?.id, chat?.unread]); // eslint-disable-line react-hooks/exhaustive-deps

  // Stay at the newest message, unless the person has scrolled up; keep the place when older ones load above
  const box = useRef<HTMLDivElement>(null);
  const follow = useRef(true);
  const height = useRef(0);
  const firstId = messages[0]?.id;
  const seenFirst = useRef(firstId);
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    if (follow.current) el.scrollTop = el.scrollHeight;
    else if (seenFirst.current !== firstId) el.scrollTop += el.scrollHeight - height.current;
    seenFirst.current = firstId;
    height.current = el.scrollHeight;
  }, [firstId, last?.id, last?.body, outbox.items.length, !!first]); // eslint-disable-line react-hooks/exhaustive-deps

  const addFiles = (picked: Iterable<File>) => {
    const ok: File[] = [];
    for (const f of picked) {
      if (f.size > MAX_FILE) toast(t.tooBig(f.name), 'error');
      else if (!f.size) toast(t.emptyFile(f.name), 'error');
      else ok.push(f);
    }
    if (ok.length) { setEditing(null); setFiles((x) => [...x, ...ok]); }
  };
  const send = (body: string) => {
    follow.current = true;
    // One file per message; the text goes with the first
    const ms: Outgoing[] = files.length
      ? files.map((file, i) => ({ id: newId(), body: i ? '' : body, file, replyTo: i ? undefined : replyTo?.id }))
      : [{ id: newId(), body, replyTo: replyTo?.id }];
    outbox.send(ms);
    setFiles([]); setReplyTo(null);
  };
  const saveEdit = useMutation({
    mutationFn: (body: string) => api.patch(`${TC}/chats/${id}/messages/${editing!.id}`, { body }),
    onSuccess: () => { setEditing(null); void qc.invalidateQueries({ queryKey: ['team-chat', 'thread', id] }); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const remove = useMutation({
    mutationFn: (m: TeamChatMessage) => api.del(`${TC}/chats/${id}/messages/${m.id}`),
    onSuccess: () => { setDeleting(null); setReplyTo(null); setEditing(null); void qc.invalidateQueries({ queryKey: ['team-chat'] }); },
    onError: (e) => toast((e as Error).message, 'error'),
  });

  const gone = thread.error instanceof ApiError && thread.error.status === 404; // left, taken out, or closed
  useEffect(() => { if (gone) { void qc.invalidateQueries({ queryKey: ['team-chat', 'chats'] }); onBack(); } }, [gone]); // eslint-disable-line react-hooks/exhaustive-deps
  if (!chat || !first) {
    return <div className="app-chat-pane">{thread.error && !gone ? <ErrorBox error={thread.error} onRetry={() => void thread.refetch()} /> : <Skeleton lines={5} />}</div>;
  }
  const seen = outbox.items.length ? null : seenBy(last, first.people, me);
  return (
    <div className="app-chat-pane"
      onDragOver={(e) => { if (list.canWrite && e.dataTransfer.types.includes('Files')) { e.preventDefault(); setOver(true); } }}
      onDragLeave={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setOver(false); }}
      onDrop={(e) => { if (!list.canWrite) return; e.preventDefault(); setOver(false); addFiles(e.dataTransfer.files); }}>
      {over && <div className="tc-drop" aria-hidden><Paperclip size={22} />{t.dropHere}</div>}
      <ChatHead chat={chat} people={first.people} me={me} canWrite={list.canWrite} onBack={onBack} />
      <div className="app-thread">
        <div className="app-msgs" role="log" aria-label={chatName(chat, lang, t)} ref={box} tabIndex={0}
          onScroll={(e) => { const el = e.currentTarget; follow.current = el.scrollHeight - el.scrollTop - el.clientHeight < 60; }}>
          {thread.hasNextPage && (
            <button type="button" className="btn btn-ghost app-chat-history" disabled={thread.isFetchingNextPage} onClick={() => { follow.current = false; void thread.fetchNextPage(); }}>{t.earlier}</button>
          )}
          {messages.length === 0 && !outbox.items.length && <p className="muted small app-msgs-empty">{t.empty}</p>}
          {messages.map((m, i) => {
            const prev = messages[i - 1];
            return (
              <div key={m.id} className="tc-line">
                {(!prev || dayOf(prev.createdAt) !== dayOf(m.createdAt)) && <div className="tc-day">{dayText(m.createdAt, lang, t)}</div>}
                {m.event ? <div className="tc-event">{eventText(m.event, m.senderId === me ? t.you : m.senderName || t.gone, t)}</div> : (
                  <MessageRow m={m} mine={m.senderId === me} run={sameRun(prev, m)} names={chat.kind !== 'direct'} canWrite={list.canWrite}
                    onReply={() => { setEditing(null); setReplyTo(m); }} onEdit={() => { setReplyTo(null); setFiles([]); setEditing(m); }} onDelete={() => setDeleting(m)}
                    onOpen={(f) => setPreview(toPreview(m, f))} />
                )}
              </div>
            );
          })}
          {outbox.items.map((m) => (
            <div key={m.id} className={`app-msg us ${m.failed ? '' : 'tc-pending'}`}>
              {m.file && <span className="app-chat-file"><FileText size={16} /><span>{m.file.name}</span></span>}
              {m.body && <div className="app-bubble" dir="auto">{m.body}</div>}
              <div className="app-meta">{m.failed ? (
                <span className="tc-failed" role="alert">{t.failed}
                  <button type="button" className="btn btn-sm" onClick={() => outbox.retry(m.id)}>{t.retry}</button>
                  <button type="button" className="btn btn-sm btn-ghost" onClick={() => outbox.discard(m.id)}>{t.discard}</button>
                </span>
              ) : t.sending}</div>
            </div>
          ))}
          {seen && <div className="tc-seen">{seen.all && chat.kind !== 'direct' ? t.seenAll : t.seen(seen.names)}</div>}
        </div>
        {list.canWrite ? (
          <Composer key={editing ? `e${editing.id}` : 'new'} chatId={id} t={t} editing={editing} replyTo={replyTo} files={files} busy={saveEdit.isPending}
            onFiles={addFiles} onDropFile={(i) => setFiles((x) => x.filter((_, j) => j !== i))}
            onCancel={() => { setEditing(null); setReplyTo(null); }} onSend={(b) => (editing ? saveEdit.mutate(b) : send(b))} />
        ) : <p className="muted small">{t.readOnly}</p>}
      </div>
      {deleting && (
        <Ask title={t.del} text={t.deleteAsk} yes={t.del} busy={remove.isPending} onYes={() => remove.mutate(deleting)} onClose={() => setDeleting(null)} />
      )}
      {preview && <FilePreviewModal file={preview} files={messages.flatMap((m) => (m.file ? [toPreview(m, m.file)] : []))} onSelect={setPreview} onClose={() => setPreview(null)} />}
    </div>
  );
}

const fileUrl = (chat: string, id: string) => `${TC}/chats/${chat}/files/${id}`;
const toPreview = (m: TeamChatMessage, f: TeamChatFile): PreviewItem => ({
  id: f.id, name: f.name, contentType: f.mime, sizeBytes: f.size, previewKind: f.preview, contentUrl: fileUrl(m.chatId, f.id), createdByName: m.senderName, updatedAt: m.createdAt,
});

// A full stop, comma or bracket after a link is the sentence's, not the link's
const linkPattern = /(https?:\/\/[^\s<>]*[^\s<>.,;:!?)\]}'"»”])/gi;

function MessageRow({ m, mine, run, names, canWrite, onReply, onEdit, onDelete, onOpen }: {
  m: TeamChatMessage; mine: boolean; run: boolean; names: boolean; canWrite: boolean;
  onReply: () => void; onEdit: () => void; onDelete: () => void; onOpen: (f: TeamChatFile) => void;
}) {
  const t = useTeamChatT();
  const who = m.senderName || t.gone;
  const [broken, setBroken] = useState(false);
  return (
    <div className={`app-msg ${mine ? 'us' : 'them'} ${run ? 'tc-run' : ''}`}>
      {!run && !mine && names && <div className="app-msg-sender"><Avatar name={who} size={24} /><span>{who}</span></div>}
      <div className="tc-body">
        {m.deleted ? <div className="app-bubble tc-deleted">{t.deleted}</div> : (
          <div className="tc-stack">
            {m.replyTo && (
              <div className="tc-quote"><b>{m.replyTo.senderName || t.gone}</b><span>{m.replyTo.deleted ? t.deleted : m.replyTo.body || t.sentFile(m.replyTo.fileName)}</span></div>
            )}
            {m.file && (m.file.preview === 'image' && !broken ? (
              <button type="button" className="tc-image" onClick={() => onOpen(m.file!)} aria-label={m.file.name}>
                <img src={fileUrl(m.chatId, m.file.id)} alt={m.file.name} loading="lazy" onError={() => setBroken(true)} />
              </button>
            ) : (
              <button type="button" className="app-chat-file tc-file" onClick={() => onOpen(m.file!)}>
                <FileText size={18} /><span>{m.file.name}<small className="muted">{formatBytes(m.file.size)}</small></span>
              </button>
            ))}
            {m.body && (
              <div className="app-bubble" dir="auto">
                {m.body.split(linkPattern).map((part, i) => (i % 2 === 0 ? part : <a key={i} href={part} target="_blank" rel="noopener noreferrer">{part}</a>))}
              </div>
            )}
          </div>
        )}
        {canWrite && !m.deleted && (
          <span className="tc-acts">
            <button type="button" className="icon-btn icon-btn-xs" onClick={onReply} title={t.reply} aria-label={t.reply}><CornerUpLeft size={14} /></button>
            {mine && <button type="button" className="icon-btn icon-btn-xs" onClick={onEdit} title={t.edit} aria-label={t.edit}><Pencil size={14} /></button>}
            {mine && <button type="button" className="icon-btn icon-btn-xs" onClick={onDelete} title={t.del} aria-label={t.del}><Trash2 size={14} /></button>}
          </span>
        )}
      </div>
      <div className="app-meta">{clock(m.createdAt)}{m.editedAt && !m.deleted ? ` · ${t.edited}` : ''}</div>
    </div>
  );
}

function Composer({ chatId, t, editing, replyTo, files, busy, onFiles, onDropFile, onCancel, onSend }: {
  chatId: string; t: TeamChatText; editing: TeamChatMessage | null; replyTo: TeamChatMessage | null; files: File[]; busy: boolean;
  onFiles: (f: Iterable<File>) => void; onDropFile: (i: number) => void; onCancel: () => void; onSend: (body: string) => void;
}) {
  const [text, setText] = useState(() => (editing ? editing.body : drafts.get(chatId) ?? ''));
  const input = useRef<HTMLTextAreaElement>(null);
  useEffect(() => { input.current?.focus(); }, [replyTo?.id, files.length]);
  const change = (v: string) => { setText(v); if (!editing) drafts.set(chatId, v); };
  const body = text.trim();
  const ready = !busy && (!!body || files.length > 0 || !!editing?.file);
  const submit = (e?: FormEvent) => {
    e?.preventDefault();
    if (!ready) return;
    onSend(body);
    if (!editing) change('');
  };
  return (
    <form className="app-reply" onSubmit={submit}>
      {(editing || replyTo) && (
        <div className="app-reply-status tc-context">
          {editing ? <Pencil size={15} /> : <CornerUpLeft size={15} />}
          <span><b>{editing ? t.editing : t.replyingTo(replyTo!.senderName)}</b>{!editing && <small>{replyTo!.body || t.sentFile(replyTo!.file?.name ?? '')}</small>}</span>
          <button type="button" className="icon-btn icon-btn-xs" onClick={onCancel} aria-label={t.cancel} title={t.cancel}><X size={14} /></button>
        </div>
      )}
      {files.length > 0 && (
        <div className="app-reply-status tc-files">
          {files.map((f, i) => (
            <span className="app-chat-file" key={`${f.name}-${i}`}><FileText size={16} /><span>{f.name}</span>
              <button type="button" className="icon-btn icon-btn-xs" onClick={() => onDropFile(i)} aria-label={t.removeFile(f.name)}><X size={14} /></button>
            </span>
          ))}
        </div>
      )}
      <label className={`btn app-chat-picker ${editing ? 'tc-off' : ''}`} title={t.attach}>
        <Paperclip size={16} />
        <input type="file" multiple aria-label={t.attach} disabled={!!editing} onChange={(e) => { onFiles([...(e.currentTarget.files ?? [])]); e.currentTarget.value = ''; }} />
      </label>
      <textarea ref={input} rows={1} maxLength={4000} value={text} placeholder={t.write} aria-label={t.write} onChange={(e) => change(e.target.value)}
        onPaste={(e) => { const pasted = [...e.clipboardData.files]; if (pasted.length && !editing) { e.preventDefault(); onFiles(pasted); } }}
        onKeyDown={(e) => {
          if (e.key === 'Escape' && (editing || replyTo)) { e.preventDefault(); onCancel(); return; }
          if (e.key !== 'Enter' || e.shiftKey || e.nativeEvent.isComposing || e.keyCode === 229) return;
          e.preventDefault();
          if (!e.repeat) submit();
        }} />
      <button type="submit" className="btn btn-primary" disabled={!ready}>{editing ? <Check size={15} /> : <Send size={15} />} {editing ? t.save : t.send}</button>
      <small className="muted app-reply-hint">{t.hint}</small>
    </form>
  );
}

/* ───────────── The chat's name, people and menu ───────────── */

function ChatHead({ chat, people, me, canWrite, onBack }: { chat: TeamChat; people: TeamChatPerson[]; me: string; canWrite: boolean; onBack: () => void }) {
  const t = useTeamChatT();
  const { lang } = useT();
  const qc = useQueryClient();
  const toast = useToast();
  const [menu, setMenu] = useState(false);
  const [open, setOpen] = useState<'people' | 'add' | 'rename' | 'leave' | 'close' | null>(null);
  const name = chatName(chat, lang, t);
  const group = chat.kind === 'group';
  const refresh = () => qc.invalidateQueries({ queryKey: ['team-chat'] });
  const act = useMutation({
    mutationFn: (f: () => Promise<unknown>) => f(),
    onSuccess: () => { setOpen(null); void refresh(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const base = `${TC}/chats/${chat.id}`;
  const pref = (p: { muted?: boolean; pinned?: boolean }) => { setMenu(false); act.mutate(() => api.put(`${base}/prefs`, p)); };
  const go = (x: typeof open) => { setMenu(false); setOpen(x); };
  return (
    <div className="app-chat-head">
      <button type="button" className="icon-btn tc-back" onClick={onBack} aria-label={t.back}><ArrowLeft size={18} /></button>
      <ChatIcon chat={chat} lang={lang} t={t} size={38} />
      <div className="app-chat-who">
        <b>{name}</b>
        {chat.kind === 'direct' ? <small className="muted">{t.direct}</small>
          : <button type="button" className="tc-people-btn" onClick={() => setOpen('people')}>{t.people(chat.people)}</button>}
      </div>
      {canWrite && group && <button type="button" className="btn btn-sm tc-add" onClick={() => setOpen('add')}><UserPlus size={15} /><span>{t.addPeople}</span></button>}
      {canWrite && (
        <Popover open={menu} setOpen={setMenu} align="right" width={230}
          trigger={<button type="button" className="icon-btn" onClick={() => setMenu(!menu)} aria-label={t.more} title={t.more} aria-expanded={menu}><EllipsisVertical size={18} /></button>}>
          <div className="menu">
            <button type="button" className="menu-item" onClick={() => pref({ pinned: !chat.pinned })}><Pin size={15} />{chat.pinned ? t.unpin : t.pin}</button>
            <button type="button" className="menu-item" onClick={() => pref({ muted: !chat.muted })}><BellOff size={15} />{chat.muted ? t.unmute : t.mute}</button>
            {group && (
              <>
                <button type="button" className="menu-item" onClick={() => go('rename')}><Pencil size={15} />{t.rename}</button>
                <div className="menu-sep" />
                <button type="button" className="menu-item" onClick={() => go('leave')}><DoorOpen size={15} />{t.leave}</button>
                {chat.canManage && <button type="button" className="menu-item menu-danger" onClick={() => go('close')}><XCircle size={15} />{t.close}</button>}
              </>
            )}
          </div>
        </Popover>
      )}
      {open === 'people' && <PeopleModal chat={chat} people={people} me={me} canWrite={canWrite} onAdd={() => setOpen('add')} onClose={() => setOpen(null)} />}
      {open === 'add' && (
        <PickPeople title={t.addPeople} hint={t.addHint} me={me} already={people.map((p) => p.id)} yes={t.add} busy={act.isPending} onClose={() => setOpen(null)}
          onYes={(ids) => act.mutate(() => api.post(`${base}/people`, { people: ids }))} />
      )}
      {open === 'rename' && <Rename title={chat.title} busy={act.isPending} onClose={() => setOpen(null)} onSave={(title) => act.mutate(() => api.patch(base, { title }))} />}
      {open === 'leave' && <Ask title={t.leave} text={t.leaveAsk} yes={t.leave} busy={act.isPending} onClose={() => setOpen(null)} onYes={() => act.mutate(() => api.del(`${base}/people/${me}`).then(onBack))} />}
      {open === 'close' && <Ask title={t.close} text={t.closeAsk} yes={t.close} busy={act.isPending} onClose={() => setOpen(null)} onYes={() => act.mutate(() => api.del(base).then(onBack))} />}
    </div>
  );
}

function Ask({ title, text, yes, busy, onYes, onClose }: { title: string; text: string; yes: string; busy: boolean; onYes: () => void; onClose: () => void }) {
  const t = useTeamChatT();
  return (
    <Modal size="sm" title={title} onClose={onClose} footer={<>
      <button type="button" className="btn" onClick={onClose}>{t.cancel}</button>
      <button type="button" className="btn btn-danger" disabled={busy} onClick={onYes}>{yes}</button>
    </>}><p>{text}</p></Modal>
  );
}

function Rename({ title, busy, onSave, onClose }: { title: string; busy: boolean; onSave: (title: string) => void; onClose: () => void }) {
  const t = useTeamChatT();
  const [v, setV] = useState(title);
  return (
    <Modal size="sm" title={t.rename} onClose={onClose} footer={<>
      <button type="button" className="btn" onClick={onClose}>{t.cancel}</button>
      <button type="submit" form="tc-rename" className="btn btn-primary" disabled={busy || !v.trim()}>{t.save}</button>
    </>}>
      <form id="tc-rename" className="stack-sm" onSubmit={(e) => { e.preventDefault(); if (v.trim() && !busy) onSave(v); }}>
        <label className="stack-sm"><span className="form-label">{t.groupName}</span><input value={v} maxLength={80} autoFocus onChange={(e) => setV(e.target.value)} /></label>
      </form>
    </Modal>
  );
}

const teamsLine = (p: TeamChatPerson, lang: Lang) => p.teams.map((x) => teamName(x, lang)).join(', ');

function PeopleModal({ chat, people, me, canWrite, onAdd, onClose }: { chat: TeamChat; people: TeamChatPerson[]; me: string; canWrite: boolean; onAdd: () => void; onClose: () => void }) {
  const t = useTeamChatT();
  const { lang } = useT();
  const qc = useQueryClient();
  const toast = useToast();
  const [out, setOut] = useState<TeamChatPerson | null>(null);
  const takeOut = useMutation({
    mutationFn: (p: TeamChatPerson) => api.del(`${TC}/chats/${chat.id}/people/${p.id}`),
    onSuccess: () => { setOut(null); void qc.invalidateQueries({ queryKey: ['team-chat'] }); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  if (out) return <Ask title={t.takeOut(out.name)} text={t.takeOutAsk(out.name)} yes={t.takeOutYes} busy={takeOut.isPending} onYes={() => takeOut.mutate(out)} onClose={() => setOut(null)} />;
  return (
    <Modal size="sm" title={t.peopleTitle} onClose={onClose}
      footer={chat.kind === 'group' && canWrite ? <button type="button" className="btn" onClick={onAdd}><UserPlus size={15} />{t.addPeople}</button> : undefined}>
      {chat.kind === 'team' && <p className="muted small">{t.teamHint}</p>}
      <ul className="tc-people">
        {people.map((p) => (
          <li key={p.id} className="tc-person">
            <Avatar name={p.name} size={32} />
            <span className="tc-person-main"><b>{p.name}{p.id === me ? ` (${t.you})` : ''}</b><small className="muted">{teamsLine(p, lang)}</small></span>
            {chat.kind === 'group' && p.id === chat.ownerId && <small className="muted">{t.owner}</small>}
            {chat.canManage && canWrite && p.id !== me && <button type="button" className="icon-btn icon-btn-xs" onClick={() => setOut(p)} aria-label={t.takeOut(p.name)} title={t.takeOut(p.name)}><X size={15} /></button>}
          </li>
        ))}
      </ul>
    </Modal>
  );
}

/* ───────────── Picking people ───────────── */

function Picker({ me, already = [], chosen, setChosen }: { me: string; already?: string[]; chosen: string[]; setChosen: (ids: string[]) => void }) {
  const t = useTeamChatT();
  const { lang } = useT();
  const people = useTeamPeople();
  const [q, setQ] = useState('');
  if (!people.data) return people.error ? <ErrorBox error={people.error} onRetry={() => void people.refetch()} /> : <Skeleton lines={4} />;
  const all = people.data.filter((p) => p.id !== me && !already.includes(p.id));
  const needle = q.trim().toLowerCase();
  const shown = all.filter((p) => !needle || p.name.toLowerCase().includes(needle) || teamsLine(p, lang).toLowerCase().includes(needle));
  const teams = [...new Set(all.flatMap((p) => p.teams))];
  const inTeam = (x: string) => all.filter((p) => p.teams.includes(x)).map((p) => p.id);
  const toggle = (id: string) => setChosen(chosen.includes(id) ? chosen.filter((x) => x !== id) : [...chosen, id]);
  const toggleTeam = (x: string) => {
    const ids = inTeam(x);
    setChosen(ids.every((id) => chosen.includes(id)) ? chosen.filter((id) => !ids.includes(id)) : [...new Set([...chosen, ...ids])]);
  };
  return (
    <div className="stack-sm">
      <label className="app-search app-search-sm"><Search size={15} /><input value={q} autoFocus onChange={(e) => setQ(e.target.value)} placeholder={t.findPerson} aria-label={t.findPerson} /></label>
      {teams.length > 0 && !needle && (
        <div className="stack-sm">
          <span className="form-label">{t.wholeTeam}</span>
          <div className="chips-pick">
            {teams.map((x) => {
              const on = inTeam(x).every((id) => chosen.includes(id));
              return <button key={x} type="button" className={`chip ${on ? 'chip-on' : ''}`} aria-pressed={on} onClick={() => toggleTeam(x)}>{teamName(x, lang)}<span className="chip-n">{inTeam(x).length}</span></button>;
            })}
          </div>
        </div>
      )}
      <ul className="tc-people tc-pick">
        {shown.length === 0 && <li className="muted small app-convs-none">{t.nobody}</li>}
        {shown.map((p) => (
          <li key={p.id}>
            <label className="tc-person">
              <input type="checkbox" checked={chosen.includes(p.id)} onChange={() => toggle(p.id)} />
              <Avatar name={p.name} size={32} />
              <span className="tc-person-main"><b>{p.name}</b><small className="muted">{teamsLine(p, lang)}</small></span>
            </label>
          </li>
        ))}
      </ul>
    </div>
  );
}

function PickPeople({ title, hint, me, already, yes, busy, onYes, onClose }: {
  title: string; hint: string; me: string; already: string[]; yes: string; busy: boolean; onYes: (ids: string[]) => void; onClose: () => void;
}) {
  const t = useTeamChatT();
  const [chosen, setChosen] = useState<string[]>([]);
  return (
    <Modal title={title} onClose={onClose} footer={<>
      {chosen.length > 0 && <span className="muted small tc-count">{t.chosen(chosen.length)}</span>}
      <button type="button" className="btn" onClick={onClose}>{t.cancel}</button>
      <button type="button" className="btn btn-primary" disabled={busy || !chosen.length} onClick={() => onYes(chosen)}>{yes}</button>
    </>}>
      <div className="stack-sm"><p className="muted small">{hint}</p><Picker me={me} already={already} chosen={chosen} setChosen={setChosen} /></div>
    </Modal>
  );
}

/** One person and no name: the chat between the two. Otherwise a group, which needs a name. */
function NewChat({ me, onClose, onOpen }: { me: string; onClose: () => void; onOpen: (id: string) => void }) {
  const t = useTeamChatT();
  const qc = useQueryClient();
  const toast = useToast();
  const [chosen, setChosen] = useState<string[]>([]);
  const [title, setTitle] = useState('');
  const direct = chosen.length === 1 && !title.trim();
  const make = useMutation({
    mutationFn: () => api.post<TeamChat>(`${TC}/chats`, direct ? { kind: 'direct', people: chosen } : { kind: 'group', title, people: chosen }),
    onSuccess: async (c) => { await qc.invalidateQueries({ queryKey: ['team-chat', 'chats'] }); onOpen(c.id); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  return (
    <Modal title={t.who} onClose={onClose} footer={<>
      {chosen.length > 0 && <span className="muted small tc-count">{t.chosen(chosen.length)}</span>}
      <button type="button" className="btn" onClick={onClose}>{t.cancel}</button>
      <button type="submit" form="tc-new" className="btn btn-primary" disabled={make.isPending || !chosen.length || (!direct && !title.trim())}>{direct || !chosen.length ? t.start : t.makeGroup}</button>
    </>}>
      <form id="tc-new" className="stack" onSubmit={(e) => { e.preventDefault(); if (chosen.length && (direct || title.trim()) && !make.isPending) make.mutate(); }}>
        <Picker me={me} chosen={chosen} setChosen={setChosen} />
        {chosen.length > 0 && (
          <label className="stack-sm"><span className="form-label">{t.groupName}</span>
            <input value={title} maxLength={80} onChange={(e) => setTitle(e.target.value)} placeholder={t.groupNameEg} />
            {chosen.length === 1 && <small className="muted">{t.groupNameHint}</small>}
          </label>
        )}
      </form>
    </Modal>
  );
}
