// The app side of a student: shared bits for the "Апп" screens, and the panel inside a student's card that shows
// whether the student uses the mobile app and lets their consultant chat with them there.
import { useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Construction, ExternalLink, FileText, PlugZap, Send, Smartphone } from 'lucide-react';
import { api, ApiError } from '../api';
import { GO } from '../backend';
import { useAppT } from '../appText';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { Badge, EmptyState, ErrorBox, Skeleton, useToast } from './ui';
import type { AppAccess, AppLink, AppMessage, BitrixLinkStatus, Page } from '../../shared/appapi';

export type AccessInfo = AppAccess & { configured: boolean; demo: boolean };
export const useAppAccess = () => useQuery({ queryKey: ['app', 'access'], queryFn: () => api.get<AccessInfo>('/api/app/access'), staleTime: 10 * 60_000 });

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


export function ChatThread({ messages, canWrite, onSend, sending, emptyText }: {
  messages: AppMessage[]; canWrite: boolean; onSend: (body: string) => Promise<unknown>; sending: boolean; emptyText: string;
}) {
  const a = useAppT();
  const { lang } = useT();
  const [draft, setDraft] = useState('');
  const end = useRef<HTMLDivElement>(null);
  useEffect(() => { end.current?.scrollIntoView({ block: 'end' }); }, [messages.length]);
  const send = async () => { const b = draft.trim(); if (!b) return; await onSend(b); setDraft(''); };
  return (
    <div className="app-thread">
      <div className="app-msgs">
        {messages.length === 0 && <p className="muted small app-msgs-empty">{emptyText}</p>}
        {messages.map((m) => (
          <div key={m.id} className={`app-msg ${m.fromStudent ? 'them' : 'us'}`}>
            <div className="app-bubble">{m.body}</div>
            <div className="app-meta">{m.fromStudent ? '' : `${m.senderName || a.you} · `}{shortDate(m.createdAt, lang)} {new Date(m.createdAt).toLocaleTimeString(lang, { hour: '2-digit', minute: '2-digit' })}</div>
          </div>
        ))}
        <div ref={end} />
      </div>
      {canWrite ? (
        <div className="app-reply">
          <textarea rows={2} value={draft} placeholder={a.reply} aria-label={a.reply} onChange={(e) => setDraft(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); void send(); } }} />
          <button className="btn btn-primary" disabled={sending || !draft.trim()} onClick={() => void send()}><Send size={15} /> {a.send}</button>
        </div>
      ) : <p className="muted small">{a.readOnlyChat}</p>}
    </div>
  );
}


const LINK_TONE: Record<BitrixLinkStatus, 'success' | 'warning' | 'danger' | 'neutral' | 'brand'> = {
  matched: 'success', created: 'brand', pending: 'warning', skipped: 'neutral', error: 'danger',
};

type LinkInfo = AppLink & { configured: boolean; canWrite?: boolean };

/** Whether this Bitrix24 record's student uses the app (null while unknown or when the app server isn't connected). */
export function useAppLink(et: number, id: number, enabled = true) {
  return useQuery({
    // On the Go API the card's unread count comes from here, so it refreshes while the card is open.
    queryKey: ['app', 'link', et, id], enabled, staleTime: 60_000, retry: false, refetchInterval: GO ? 30_000 : false,
    queryFn: () => api.get<LinkInfo>(`/api/app/record/${et}/${id}`),
  });
}

/** The "Апп" tab of a student card. */
export function AppPanel({ et, id }: { et: number; id: number }) {
  const a = useAppT();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const link = useAppLink(et, id);
  const hasStudent = !!link.data?.student;
  const msgs = useQuery({
    // Polls while the chat is on screen: every 5 seconds on the Go API (the app gets staff messages live).
    queryKey: ['app', 'cardmsgs', et, id], enabled: hasStudent, refetchInterval: GO ? 5_000 : 20_000,
    queryFn: () => api.get<Page<AppMessage>>(`/api/app/record/${et}/${id}/messages`),
  });
  const send = useMutation({
    mutationFn: (body: string) => api.post<AppMessage>(`/api/app/record/${et}/${id}/messages`, { body }),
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
      <div className="app-panel-head">
        <Smartphone size={18} />
        <b>{a.inApp}</b>
        <Badge tone={LINK_TONE[s.bitrixStatus]}>{a.link[s.bitrixStatus]}</Badge>
        <span className="muted small">{a.signedUp} {shortDate(s.createdAt, lang)}{s.lastSeenAt ? ` · ${a.lastSeen} ${shortDate(s.lastSeenAt, lang)}` : ''}</span>
      </div>
      {GO && <StudentDocuments et={et} id={id} />}
      <div className="app-panel-chat">
        <div className="form-label">{a.chatTitle}</div>
        {msgs.error ? <AppError error={msgs.error} /> : msgs.isLoading ? <Skeleton lines={2} /> : (
          <ChatThread messages={msgs.data?.items || []} canWrite={!!d.canWrite} sending={send.isPending} emptyText={a.noMessages} onSend={(b) => send.mutateAsync(b)} />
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
