// "Make it yours", the Share tab: send my look to a colleague, use one I was sent, and set the team's starting look.
import { useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { Send, Undo2, Users, X } from 'lucide-react';
import { api } from '../../api';
import { ErrorBox, Skeleton, useToast } from '../../components/ui';
import { useT } from '../../i18n';
import { useMe } from '../../lib';
import { TEAMS } from '../../../shared/teams';
import { useFaces } from '../faces';
import { Group } from '../kit';
import { useLookText } from '../lookText';
import { received, toSend, useLooks, type LookPart, type SentLook } from '../looks';
import { usePrefsStore } from '../store';
import type { Prefs } from '../types';
import { MiniPage } from './LookPanel';

const PARTS: LookPart[] = ['look', 'home', 'nav'];

export function SharePanel() {
  const s = useLookText();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const store = usePrefsStore();
  const me = useMe().data;
  const faces = useFaces();
  const looks = useLooks();
  const [to, setTo] = useState('');
  const [name, setName] = useState('');
  const [parts, setParts] = useState<LookPart[]>(PARTS);
  const [busy, setBusy] = useState<'' | 'to' | 'team'>('');
  const [before, setBefore] = useState<{ id: string; was: Partial<Prefs> } | null>(null);
  const [sure, setSure] = useState('');
  const teams = !me ? [] : me.actual.role === 'admin' ? TEAMS.map((t) => t.id) : me.actual.role === 'manager' ? me.teams.map((t) => t.id) : [];
  const [team, setTeam] = useState('');
  const teamName = (id: string) => TEAMS.find((t) => t.id === id)?.name[lang] || id;
  const look = toSend(store.mine, parts);
  const empty = !Object.keys(look).length;

  const send = async (kind: 'to' | 'team') => {
    setBusy(kind);
    try {
      await api.post('/api/looks', { name: name.trim() || (kind === 'team' ? teamName(team || teams[0]) : s.themes[store.mine.look.theme || 'eduline'] || 'Eduline'), look, ...(kind === 'to' ? { to } : { team: team || teams[0] }) });
      toast(kind === 'to' ? s.sent : s.teamSet);
      if (kind === 'to') { setTo(''); setName(''); }
      void qc.invalidateQueries({ queryKey: ['looks'] });
    } catch { toast(s.sendFailed, 'error'); }
    setBusy('');
  };
  const use = (l: SentLook) => {
    const next = received(l.look);
    const was: Partial<Prefs> = Object.fromEntries(Object.keys(next).map((a) => [a, store.mine[a as LookPart]]));
    setBefore((b) => ({ id: l.id, was: { ...was, ...(b?.was || {}) } })); // trying several: Undo goes back to the start
    store.setStandard(false);
    store.replace(next);
    toast(s.used);
  };
  const remove = async (id: string) => {
    setSure('');
    try { await api.del(`/api/looks/${id}`); void qc.invalidateQueries({ queryKey: ['looks'] }); } catch { toast(s.sendFailed, 'error'); }
  };
  const canRemove = (l: SentLook) => !l.team || teams.includes(l.team);
  const people = (faces.data || []).filter((f) => f.name && f.name !== me?.actual.name);

  return (
    <>
      <Group title={s.got}>
        {looks.isLoading ? <Skeleton lines={2} /> : looks.error ? <ErrorBox error={looks.error} onRetry={() => looks.refetch()} /> : !looks.data?.length ? <p className="muted">{s.gotNone}</p> : (
          <div>
            {looks.data.map((l) => (
              <div key={l.id} className="look-sent">
                <span className="look-swatch" aria-hidden><MiniPage look={received(l.look).look || {}} /></span>
                <span><b>{l.name}</b><small>{l.team ? s.ofTeam(teamName(l.team)) : l.mine ? s.mine : s.from(l.fromName)}</small></span>
                {sure === l.id ? <span className="look-row">{s.removeSure}<button type="button" className="btn btn-sm" onClick={() => remove(l.id)}>{s.yes}</button><button type="button" className="btn btn-sm btn-ghost" onClick={() => setSure('')}>{s.no}</button></span> : (
                  <>
                    {before?.id === l.id ? <button type="button" className="btn btn-sm" onClick={() => { store.replace(before.was); setBefore(null); toast(s.undone); }}><Undo2 size={14} /> {s.undo}</button>
                      : <button type="button" className="btn btn-sm" onClick={() => use(l)}>{s.use}</button>}
                    {canRemove(l) && <button type="button" className="icon-btn icon-btn-xs" title={s.remove} aria-label={`${s.remove}: ${l.name}`} onClick={() => setSure(l.id)}><X size={15} /></button>}
                  </>
                )}
              </div>
            ))}
          </div>
        )}
      </Group>

      <Group title={s.send} hint={s.sendHint}>
        <div className="cz-line"><span className="cz-line-text" id="cz-what">{s.what}</span>
          <span className="cz-pick" role="group" aria-labelledby="cz-what">{PARTS.map((p) => <button key={p} type="button" aria-pressed={parts.includes(p)} className={parts.includes(p) ? 'on' : ''} onClick={() => setParts((x) => (x.includes(p) ? x.filter((y) => y !== p) : [...x, p]))}>{s.whatList[p]}</button>)}</span>
        </div>
        <label className="cz-line"><span className="cz-line-text">{s.to}</span>
          <select className="cz-input" value={to} onChange={(e) => setTo(e.target.value)}><option value="">{s.pickPerson}</option>{people.map((f) => <option key={f.accountId} value={f.accountId}>{f.name}</option>)}</select>
        </label>
        <label className="cz-line"><span className="cz-line-text">{s.name}</span><input className="cz-input" maxLength={60} placeholder={s.nameHint} value={name} onChange={(e) => setName(e.target.value)} /></label>
        <div className="look-row"><button type="button" className="btn btn-primary" disabled={!to || empty || !!busy} onClick={() => send('to')}><Send size={15} /> {busy === 'to' ? s.sending : s.sendNow}</button>{empty && <span className="muted small">{s.nothing}</span>}</div>
      </Group>

      {teams.length > 0 && (
        <Group title={s.team} hint={s.teamHint}>
          <label className="cz-line"><span className="cz-line-text">{s.pickTeam}</span>
            <select className="cz-input" value={team || teams[0]} onChange={(e) => setTeam(e.target.value)}>{teams.map((id) => <option key={id} value={id}>{teamName(id)}</option>)}</select>
          </label>
          <div><button type="button" className="btn" disabled={empty || !!busy} onClick={() => send('team')}><Users size={15} /> {s.setTeam}</button></div>
        </Group>
      )}
    </>
  );
}
