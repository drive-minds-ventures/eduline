// One Facebook or Instagram chat: what was written, how long there is to answer, and the reply. The same in the customer
// centre and on the student's card.
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { FileText, Paperclip, Send, Trash2, X } from 'lucide-react';
import type { SocialMessage, SocialThread as Thread } from '@eduline/api';
import { api, ApiError } from '../../api';
import { useT } from '../../i18n';
import { shortDate } from '../../lib';
import { FILE_KINDS, fileHref, fileProblem, newClientId, overLimit, sendSocial, timeLeft, useSocialThread } from '../../social';
import { useSocialText, type SocialText } from '../../socialText';
import { Avatar, Callout, ErrorBox, HelpTip, Skeleton, useToast } from '../ui';

const clock = (iso: string) => new Date(iso).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' });

export function SocialThread({ id, onDeleted }: { id: number; onDeleted?: () => void }) {
  const x = useSocialText();
  const q = useSocialThread(id);
  const [older, setOlder] = useState<{ messages: SocialMessage[]; older: number | null }>();
  const more = useMutation({
    mutationFn: (before: number) => api.get<Thread>(`/api/social/threads/${id}?before=${before}`),
    onSuccess: (page) => setOlder((now) => ({ messages: [...page.messages, ...(now?.messages || q.data!.messages)], older: page.older ?? null })),
  });
  const box = useRef<HTMLDivElement>(null);
  const follow = useRef(true);
  const latest = q.data?.messages.at(-1)?.id;
  useEffect(() => { if (box.current && follow.current) box.current.scrollTop = box.current.scrollHeight; }, [latest]);
  if (q.isLoading) return <Skeleton lines={4} />;
  if (!q.data) return <ErrorBox error={q.error} onRetry={() => q.refetch()} />;
  const list = [...new Map([...(older?.messages || []), ...q.data.messages].map((m) => [m.id, m])).values()].sort((a, b) => a.sentAt.localeCompare(b.sentAt) || a.id - b.id);
  const earlier = older ? older.older : q.data.older;
  return (
    <div className="app-thread social-thread">
      <div className="app-msgs" role="log" tabIndex={0} aria-label={x.messages} ref={box} onScroll={(e) => { const b = e.currentTarget; follow.current = b.scrollHeight - b.scrollTop - b.clientHeight < 48; }}>
        {earlier && <button type="button" className="btn btn-ghost btn-sm social-older" disabled={more.isPending} onClick={() => { follow.current = false; more.mutate(earlier); }}>{x.older}</button>}
        {!list.length && <p className="muted small app-msgs-empty">{x.empty}</p>}
        {list.map((m, i) => <Bubble key={m.id} m={m} thread={q.data.thread} previous={list[i - 1]} x={x} />)}
      </div>
      <Reply data={q.data} x={x} onSent={() => { follow.current = true; }} />
      {(q.data.demo || q.data.canDelete) && <Extras data={q.data} x={x} onDeleted={onDeleted} />}
    </div>
  );
}

function Bubble({ m, thread, previous, x }: { m: SocialMessage; thread: Thread['thread']; previous?: SocialMessage; x: SocialText }) {
  const { lang } = useT();
  const who = (y: SocialMessage) => (y.fromPerson ? thread.name || thread.username || x.channel[thread.channel] : y.sender || x.page);
  const name = who(m);
  const starts = !previous || previous.fromPerson !== m.fromPerson || who(previous) !== name || Date.parse(m.sentAt) - Date.parse(previous.sentAt) > 5 * 60_000;
  const bad = m.status === 'failed' || m.status === 'unknown';
  return (
    <div className={`app-msg ${m.fromPerson ? 'them' : 'us'}`}>
      {starts && <div className="app-msg-sender"><Avatar name={name} size={26} /><span>{name}{m.elsewhere && ` · ${x.elsewhere}`}</span></div>}
      {m.deleted ? <div className="app-bubble social-gone">{x.deleted}</div> : (
        <>
          {!!m.body && <div className="app-bubble" dir="auto">{m.body}</div>}
          {m.attachments.map((a) => <Attached key={a.id} a={a} thread={thread.id} x={x} />)}
        </>
      )}
      <div className={`app-meta ${bad ? 'social-bad' : ''}`} role={bad ? 'alert' : undefined}>
        {m.status === 'failed' ? `${x.failed}. ${x.problems[m.problem] || x.problems.refused}` : m.status === 'unknown' ? x.unknown : m.status === 'sending' ? x.sending
          : <>{shortDate(m.sentAt, lang)} {clock(m.sentAt)}</>}
      </div>
    </div>
  );
}

function Attached({ a, thread, x }: { a: SocialMessage['attachments'][number]; thread: number; x: SocialText }) {
  if (a.state !== 'ready') return <div className="app-bubble social-gone">{{ pending: x.pending, refused: x.refused, lost: x.lost, other: x.other }[a.state]}</div>;
  const href = fileHref(thread, a.id);
  if (a.mime.startsWith('image/')) return <a className="social-image" href={href} target="_blank" rel="noopener noreferrer"><img src={href} alt={a.name || x.image} loading="lazy" /></a>;
  return <a className="app-chat-file" href={href} target="_blank" rel="noopener noreferrer"><FileText size={16} aria-hidden /> <span>{a.name || x.file}</span></a>;
}

function Reply({ data, x, onSent }: { data: Thread; x: SocialText; onSent: () => void }) {
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const id = data.thread.id;
  const [text, setText] = useState('');
  const [file, setFile] = useState<File>();
  const [problem, setProblem] = useState('');
  // The same number until it is answered: pressing again after a lost connection doesn't send it twice
  const attempt = useRef<{ text: string; file?: File; id: string }>(undefined);
  const refresh = () => { qc.invalidateQueries({ queryKey: ['social', 'thread', id] }); qc.invalidateQueries({ queryKey: ['social', 'threads'] }); };
  const send = useMutation({
    mutationFn: () => {
      const a = attempt.current;
      if (!a || a.text !== text || a.file !== file) attempt.current = { text, file, id: newClientId() };
      return sendSocial(id, file ? '' : text, file, attempt.current!.id);
    },
    onSuccess: (m) => {
      attempt.current = undefined;
      onSent();
      refresh();
      // Refused by Facebook: the words stay in the box. Maybe it went: they don't, so nobody sends it twice by habit.
      if (m.status === 'failed') { setProblem(x.problems[m.problem] || x.problems.refused); return; }
      if (file) setFile(undefined); else setText('');
    },
    onError: (e) => {
      refresh();
      const code = e instanceof ApiError ? e.code : '';
      const why = x.why[code.replace('reply_', '')] || (code === 'unsupported_file' ? x.fileKind : code === 'file_too_large' ? x.fileBig : '');
      setProblem(why || x.notSent);
      if (!why) toast(x.notSent, 'error');
    },
  });
  const over = file ? 0 : overLimit(text, data.reply);
  const ready = !send.isPending && !over && (!!file || !!text.trim());
  const go = () => { if (ready) { setProblem(''); send.mutate(); } };
  if (!data.reply.can) return <Callout tone={data.reply.why === 'page' ? 'danger' : 'neutral'}>{x.why[data.reply.why]}</Callout>;
  const left = timeLeft(data.reply.until ?? null, Date.now());
  return (
    <form className="app-reply" onSubmit={(e: FormEvent) => { e.preventDefault(); go(); }}>
      {left && <div className={`app-reply-status social-until ${left.unit === 'min' || (left.unit === 'hour' && left.n < 3) ? 'soon' : ''}`}>
        <span>{x.until(x.left[left.unit](left.n), `${shortDate(data.reply.until!, lang)} ${clock(data.reply.until!)}`)}</span><HelpTip text={x.untilWhy} />
      </div>}
      {file && <div className="app-chat-file app-reply-status"><FileText size={16} aria-hidden /><span>{file.name}</span>
        <button type="button" className="icon-btn" disabled={send.isPending} aria-label={x.removeFile} title={x.removeFile} onClick={() => setFile(undefined)}><X size={16} /></button>
      </div>}
      {(problem || over > 0) && <small className="app-reply-status form-error" role="alert">{over ? x.over(over) : problem}</small>}
      <label className="btn app-chat-picker" title={x.attach}>
        <Paperclip size={16} aria-hidden />
        <input type="file" aria-label={x.attach} accept={FILE_KINDS.join(',')} disabled={send.isPending} onChange={(e) => {
          const picked = e.currentTarget.files?.[0];
          e.currentTarget.value = '';
          if (!picked) return;
          const why = fileProblem(picked, data.thread.channel);
          setProblem(why ? x[why] : '');
          if (!why) setFile(picked);
        }} />
      </label>
      <textarea rows={1} value={text} disabled={!!file} placeholder={x.write} aria-label={x.write} onChange={(e) => { setText(e.target.value); setProblem(''); }}
        onKeyDown={(e) => {
          if (e.key !== 'Enter' || e.shiftKey || e.nativeEvent.isComposing || e.keyCode === 229) return;
          e.preventDefault();
          if (!e.repeat) go();
        }} />
      <button type="submit" className="btn btn-primary" disabled={!ready} aria-label={x.send}><Send size={15} aria-hidden /> <span className="social-send">{send.isPending ? x.sending : x.send}</span></button>
    </form>
  );
}

/** What few people need: on a test server, writing as the other person; for an admin, deleting the chat when they ask. */
function Extras({ data, x, onDeleted }: { data: Thread; x: SocialText; onDeleted?: () => void }) {
  const toast = useToast();
  const qc = useQueryClient();
  const id = data.thread.id;
  const [as, setAs] = useState('');
  const demo = useMutation({
    mutationFn: () => api.post('/api/social/demo', { threadId: id, text: as }),
    onSuccess: () => { setAs(''); setTimeout(() => qc.invalidateQueries({ queryKey: ['social'] }), 1500); },
    onError: (e) => toast(e.message, 'error'),
  });
  const remove = useMutation({
    mutationFn: () => api.del(`/api/social/threads/${id}`),
    onSuccess: () => { toast(x.deletedDone); qc.invalidateQueries({ queryKey: ['social', 'threads'] }); qc.invalidateQueries({ queryKey: ['customers'] }); onDeleted?.(); },
    onError: (e) => toast(e.message, 'error'),
  });
  return (
    <div className="social-extras">
      {data.demo && (
        <form onSubmit={(e) => { e.preventDefault(); if (as.trim()) demo.mutate(); }}>
          <input value={as} placeholder={x.demoAs} aria-label={x.demoAs} title={x.demoHint} onChange={(e) => setAs(e.target.value)} />
          <button className="btn btn-sm" disabled={!as.trim() || demo.isPending}>{x.send}</button>
        </form>
      )}
      {data.canDelete && <button type="button" className="btn btn-ghost btn-sm" disabled={remove.isPending} onClick={() => { if (window.confirm(x.deleteAsk)) remove.mutate(); }}><Trash2 size={14} aria-hidden /> {x.delete}</button>}
    </div>
  );
}
