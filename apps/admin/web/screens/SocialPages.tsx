// Settings → Facebook, Instagram (admins): connect a page, say whose it is and where its chats come from, and see
// whether it works. Shown only when the server is set up for it (me.config.social).
import { useState, type FormEvent } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Copy, Plus, RefreshCw, Unplug } from 'lucide-react';
import type { SocialPages } from '@eduline/api';
import { api, ApiError } from '../api';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { useCustomersText } from '../customersText';
import { useSocialPages } from '../social';
import { useSocialText } from '../socialText';
import { Badge, Callout, Card, EmptyState, ErrorBox, Modal, Segmented, Skeleton, useToast } from '../components/ui';

type Page = SocialPages['pages'][number];
type Side = Page['side'];
const TONE = { ok: 'success', expired: 'danger', error: 'danger', off: 'neutral' } as const;

function useSay() {
  const x = useSocialText().s;
  return (e: Error) => (e instanceof ApiError && e.code === 'meta_refused' ? `${x.errors.meta_refused} ${e.message}` : (e instanceof ApiError && x.errors[e.code]) || e.message);
}

export function SocialPagesScreen() {
  const x = useSocialText().s;
  const toast = useToast();
  const q = useSocialPages();
  const [adding, setAdding] = useState<{ side: Side } | null>(null);
  if (q.isLoading) return <Skeleton lines={4} />;
  if (!q.data) return <ErrorBox error={q.error} onRetry={() => q.refetch()} />;
  const { pages, webhook } = q.data;
  return (
    <div className="stack-lg">
      <div className="social-top"><p className="page-sub">{x.intro}</p><button className="btn btn-primary" onClick={() => setAdding({ side: 'mn' })}><Plus size={16} aria-hidden /> {x.add}</button></div>
      {!pages.length && <EmptyState title={x.none}>{x.noneSub}</EmptyState>}
      {pages.map((p) => <PageCard key={p.id} p={p} sources={q.data.sources} onNewKey={() => setAdding({ side: p.side })} />)}
      <div className="social-hook">
        <span className="form-label" id="social-hook">{x.webhook}</span>
        <code aria-labelledby="social-hook">{webhook}</code>
        <button className="btn btn-sm" onClick={() => navigator.clipboard.writeText(webhook).then(() => toast(x.copied), () => undefined)}><Copy size={14} aria-hidden /> {x.copy}</button>
      </div>
      {adding && <ConnectPage first={adding.side} onClose={() => setAdding(null)} />}
    </div>
  );
}

function PageCard({ p, sources, onNewKey }: { p: Page; sources: SocialPages['sources']; onNewKey: () => void }) {
  const x = useSocialText().s;
  const c = useCustomersText();
  const { lang } = useT();
  const toast = useToast();
  const say = useSay();
  const qc = useQueryClient();
  const done = () => qc.invalidateQueries({ queryKey: ['social', 'pages'] });
  const change = useMutation({ mutationFn: (body: Partial<Pick<Page, 'side' | 'chatsFrom' | 'bitrixSources' | 'humanAgent'>>) => api.patch(`/api/social/pages/${p.id}`, body), onSuccess: () => toast(x.saved), onError: (e) => toast(say(e), 'error'), onSettled: done });
  const test = useMutation({ mutationFn: () => api.post<{ status: Page['status'] }>(`/api/social/pages/${p.id}/check`, {}), onSuccess: (r) => toast(r.status === 'ok' ? x.testOk : x.testBad, r.status === 'ok' ? undefined : 'error'), onError: (e) => toast(say(e), 'error'), onSettled: done });
  const off = useMutation({ mutationFn: () => api.del(`/api/social/pages/${p.id}`), onError: (e) => toast(say(e), 'error'), onSettled: done });
  const busy = change.isPending || test.isPending || off.isPending;
  const quiet = p.status === 'ok' && p.quiet;
  const known = [...sources, ...p.bitrixSources.filter((s) => !sources.some((k) => k.source === s)).map((s) => ({ source: s, name: s, side: p.side }))].filter((s) => s.source !== 'CALL');
  return (
    <Card title={<>{p.name} <Badge tone={quiet ? 'warning' : TONE[p.status]}>{quiet ? x.status.quiet : x.status[p.status]}</Badge></>}
      actions={p.status === 'off' ? <button className="btn btn-primary btn-sm" onClick={onNewKey}>{x.newKey}</button> : <button className="btn btn-sm" disabled={busy} onClick={() => test.mutate()}><RefreshCw size={14} aria-hidden /> {x.test}</button>}>
      <div className="stack social-page">
        <p className="muted small">{[p.instagramName && `Instagram @${p.instagramName}`, p.lastEventAt ? x.last(shortDate(p.lastEventAt, lang)) : x.never, p.tokenEndsAt && x.ends(shortDate(p.tokenEndsAt, lang))].filter(Boolean).join(' · ')}</p>
        {p.status === 'expired' && <Callout tone="danger" action={<button className="btn btn-primary btn-sm" onClick={onNewKey}>{x.newKey}</button>}>{x.expiredHint}</Callout>}
        {p.status === 'error' && <Callout tone="danger">{x.errors.meta_refused} {p.problem}</Callout>}
        {quiet && <Callout tone="warning">{x.quietHint}</Callout>}
        <div className="form-row" role="group" aria-label={x.side}><span className="form-label">{x.side}</span>
          <Segmented value={p.side} onChange={(side) => { if (side !== p.side) change.mutate({ side }); }} options={(['mn', 'kr'] as Side[]).map((s) => ({ value: s, label: c.side[s] }))} /></div>
        {p.status !== 'off' && (
          <>
            <div className="form-row" role="group" aria-label={x.from}><span className="form-label">{x.from}</span>
              <Segmented value={p.chatsFrom} options={[{ value: 'bitrix', label: x.bitrix }, { value: 'direct', label: x.direct }]}
                onChange={(chatsFrom) => { if (chatsFrom !== p.chatsFrom && window.confirm(chatsFrom === 'direct' ? x.directAsk : x.bitrixAsk)) change.mutate({ chatsFrom }); }} />
              <small className="muted">{x.fromHint}</small></div>
            <fieldset className="form-row social-sources"><legend className="form-label">{x.sources}</legend>
              {known.map((s) => (
                <label key={s.source}><input type="checkbox" disabled={busy} checked={p.bitrixSources.includes(s.source)}
                  onChange={(e) => change.mutate({ bitrixSources: e.target.checked ? [...p.bitrixSources, s.source] : p.bitrixSources.filter((y) => y !== s.source) })} /> {s.name}{s.name !== s.source && <small className="muted"> {s.source}</small>}</label>
              ))}
              <small className="muted">{x.sourcesHint}</small></fieldset>
            <div className="form-row"><label className="social-check"><input type="checkbox" disabled={busy} checked={p.humanAgent} onChange={(e) => change.mutate({ humanAgent: e.target.checked })} /> {x.human}</label><small className="muted">{x.humanHint}</small></div>
            <div className="row-actions"><button className="btn btn-ghost btn-sm" disabled={busy} onClick={onNewKey}>{x.newKey}</button>
              <button className="btn btn-ghost btn-sm" disabled={busy} onClick={() => { if (window.confirm(x.offAsk(p.name))) off.mutate(); }}><Unplug size={14} aria-hidden /> {x.off}</button></div>
          </>
        )}
      </div>
    </Card>
  );
}

function ConnectPage({ first, onClose }: { first: Side; onClose: () => void }) {
  const x = useSocialText().s;
  const c = useCustomersText();
  const toast = useToast();
  const say = useSay();
  const qc = useQueryClient();
  const [side, setSide] = useState<Side>(first);
  const [token, setToken] = useState('');
  const save = useMutation({
    mutationFn: () => api.post('/api/social/pages', { token, side }),
    onSuccess: () => { toast(x.connected); qc.invalidateQueries({ queryKey: ['social', 'pages'] }); onClose(); },
  });
  return (
    <Modal title={x.add} size="sm" onClose={onClose} footer={<button className="btn btn-primary" type="submit" form="social-connect" disabled={!token.trim() || save.isPending}>{x.connect}</button>}>
      <form id="social-connect" className="stack" onSubmit={(e: FormEvent) => { e.preventDefault(); save.mutate(); }}>
        <label className="form-row"><span className="form-label">{x.token}</span><input type="password" autoComplete="off" autoFocus value={token} onChange={(e) => { setToken(e.target.value); save.reset(); }} /><small className="muted">{x.tokenHint}</small></label>
        <div className="form-row" role="group" aria-label={x.side}><span className="form-label">{x.side}</span><Segmented value={side} onChange={setSide} options={(['mn', 'kr'] as Side[]).map((s) => ({ value: s, label: c.side[s] }))} /></div>
        {save.error && <span className="form-error small" role="alert">{say(save.error)}</span>}
      </form>
    </Modal>
  );
}
