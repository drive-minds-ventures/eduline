import { useState } from 'react';
import { NavLink, Route, Routes, useNavigate } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Eye, FlaskConical, Users, History, Activity, Tag, Bot, Link2, Plus, Trash2, RefreshCw, CircleCheck, CircleAlert, Circle } from 'lucide-react';
import { api } from '../api';
import { useT } from '../i18n';
import { usePortal, useUsers, stageInfo, type Me } from '../lib';
import { Skeleton, ErrorBox, EmptyState, Modal, useToast, StageBadge, PageHeader, Card, Avatar, Badge, Callout } from '../components/ui';
import { useOpenRecord } from '../components/RecordView';
import { TEAMS, ROLES, type Role } from '../../shared/teams';
import { nice } from '../../shared/text';
import { useStaff, needsTeam, APP_ROLES, type StaffRow, type AppRole } from '../staff';
import { PricesScreen } from './Prices';
import { usePrices } from '../pricesText';
import { AutomationScreen } from './Automation';
import { useAutomationText } from '../automationText';
import { FormLinksScreen } from './FormLinks';
import { useFormLinksText } from '../formLinksText';

const Loading = () => <Skeleton lines={4} />;
const Empty = ({ children }: { children?: React.ReactNode }) => <EmptyState title={children} />;

export function AdminScreen({ me }: { me: Me }) {
  const { t } = useT();
  const waiting = (useStaff().data?.staff || []).filter(needsTeam).length;
  const prices = usePrices();
  const automation = useAutomationText();
  const formLinks = useFormLinksText();
  return (
    <div className="page">
      <PageHeader title={t.settings} />
      <div className="tabs tabs-nav">
        <NavLink to="/settings" end><Eye size={15} /> {t.viewAs}</NavLink>
        <NavLink to="/settings/test"><FlaskConical size={15} /> {t.testStudents}</NavLink>
        <NavLink to="/settings/staff"><Users size={15} /> {t.staff}{waiting > 0 && <> <Badge tone="warning" title={t.noTeamCallout(waiting)}>{waiting}</Badge></>}</NavLink>
        <NavLink to="/settings/prices"><Tag size={15} /> {prices.nav}</NavLink>
        <NavLink to="/settings/automation"><Bot size={15} /> {automation.nav}</NavLink>
        <NavLink to="/settings/form-links"><Link2 size={15} /> {formLinks.nav}</NavLink>
        <NavLink to="/settings/log"><History size={15} /> {t.log}</NavLink>
        <NavLink to="/settings/health"><Activity size={15} /> {t.health}</NavLink>
      </div>
      <Routes>
        <Route index element={<ViewAs me={me} />} />
        <Route path="view-as" element={<ViewAs me={me} />} />
        <Route path="test" element={<TestLab me={me} />} />
        <Route path="staff" element={<Staff />} />
        <Route path="prices" element={<PricesScreen />} />
        <Route path="automation" element={<AutomationScreen />} />
        <Route path="form-links" element={<FormLinksScreen />} />
        <Route path="log" element={<Log />} />
        <Route path="health" element={<Health />} />
      </Routes>
    </div>
  );
}

// ---------------- View as
function ViewAs({ me }: { me: Me }) {
  const { t, lang } = useT();
  const users = useUsers();
  const qc = useQueryClient();
  const nav = useNavigate();
  const [bitrixUserId, setBitrixUserId] = useState<string>('');
  const start = async (teams: string[], role: Role, label: string) => {
    const uid = bitrixUserId ? Number(bitrixUserId) : null;
    const who = uid ? users.data?.find((u) => u.id === uid)?.name : '';
    await api.post('/api/admin/view-as', { teams, role, bitrixUserId: uid, label: who ? `${label} · ${who}` : label });
    qc.invalidateQueries();
    nav('/');
  };
  return (
    <div className="stack-lg">
      <p className="page-sub">{t.viewAsIntro}</p>
      {me.persona.viewAs && <Callout tone="warning">{t.viewingAs(me.persona.viewAs.label)}</Callout>}
      <label className="form-row narrow">
        <span className="form-label">{t.viewAsUser}</span>
        <select value={bitrixUserId} onChange={(e) => setBitrixUserId(e.target.value)}>
          <option value="">-</option>
          {(users.data || []).map((u) => <option key={u.id} value={u.id}>{u.name} ({u.email})</option>)}
        </select>
      </label>
      <div className="viewas-grid">
        {TEAMS.map((tm) => (
          <div key={tm.id} className="card viewas-card">
            <div className="viewas-head"><span className="team-tile">{tm.name.en.slice(0, 2).toUpperCase()}</span><b>{tm.name[lang]}</b></div>
            <div className="row-actions">
              {tm.roles.map((role) => (
                <button key={role} className="btn btn-sm" onClick={() => start([tm.id], role, `${tm.name[lang]} · ${t.roles[role]}`)}>{t.roles[role]}</button>
              ))}
            </div>
          </div>
        ))}
        <div className="card viewas-card">
          <div className="viewas-head"><span className="team-tile">SE</span><b>{t.seoulManager}</b></div>
          <p className="muted small">D2 Солонгос + Customer Center</p>
          <div className="row-actions"><button className="btn btn-sm" onClick={() => start(['d2kr', 'cc'], 'manager', `${t.seoulManager}`)}>{t.roles.manager}</button></div>
        </div>
      </div>
    </div>
  );
}

// ---------------- Test students
interface TestRow { id: number; item_id: number; entity_type_id: number; title: string; created_at: string; created_by: string; stageId: string | null; gone: boolean; children: { entityTypeId: number; id: number; title: string; stageId: string }[] }

function TestLab({ me }: { me: Me }) {
  const { t } = useT();
  const portal = usePortal().data;
  const toast = useToast();
  const qc = useQueryClient();
  const openRec = useOpenRecord();
  const list = useQuery({ queryKey: ['tests'], queryFn: () => api.get<TestRow[]>('/api/test/records') });
  const [categoryId, setCategoryId] = useState('9');
  const [email, setEmail] = useState(me.actual.email);
  const [phone, setPhone] = useState('');
  const create = useMutation({
    mutationFn: () => api.post<{ entityTypeId: number; id: number }>('/api/test/records', { categoryId: Number(categoryId), email, phone }),
    onSuccess: (r) => { qc.invalidateQueries({ queryKey: ['tests'] }); openRec(r); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const cleanup = useMutation({
    mutationFn: () => api.del<{ removed: number; problems: string[] }>('/api/test/records'),
    onSuccess: (r) => { toast(t.removed(r.removed)); if (r.problems.length) toast(r.problems.join('\n'), 'error'); qc.invalidateQueries(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const dealPipes = (portal?.pipelines || []).filter((p) => p.entityTypeId === 2 && p.categoryId !== 0);
  return (
    <div className="stack-lg">
      <p className="page-sub">{t.testIntro}</p>
      <div className="card">
        <div className="form-grid">
          <label className="form-row"><span className="form-label">{t.pipeline}</span>
            <select value={categoryId} onChange={(e) => setCategoryId(e.target.value)}>
              {dealPipes.map((p) => <option key={p.categoryId} value={p.categoryId}>{nice(p.name)}</option>)}
            </select>
          </label>
          <label className="form-row"><span className="form-label">{t.testEmail}</span><input type="email" value={email} onChange={(e) => setEmail(e.target.value)} /></label>
          <label className="form-row"><span className="form-label">{t.testPhone}</span><input value={phone} onChange={(e) => setPhone(e.target.value)} /></label>
        </div>
        <div className="row-actions">
          <button className="btn btn-primary" disabled={create.isPending} onClick={() => create.mutate()}><Plus size={16} /> {t.createTest}</button>
        </div>
      </div>
      {list.isLoading && <Loading />}
      {list.error && <ErrorBox error={list.error} />}
      {list.data && (list.data.length === 0 ? <Empty>{t.noTests}</Empty> : (
        <>
          <Card title={t.testStudents} count={list.data.length} flush>
            <ul className="wlist">
              {list.data.map((x) => (
                <li key={x.id} className="wrow wrow-test" onClick={() => openRec({ entityTypeId: x.entity_type_id, id: x.item_id })}>
                  <FlaskConical size={18} className="text-violet" />
                  <div className="wrow-who"><button type="button" className="wrow-name" onClick={(e) => { e.stopPropagation(); openRec({ entityTypeId: x.entity_type_id, id: x.item_id }); }}>{x.title}</button>
                    <div className="wrow-sub">{x.children.map((c) => <button type="button" key={`${c.entityTypeId}:${c.id}`} className="badge badge-btn" onClick={(e) => { e.stopPropagation(); openRec(c); }}>{nice(stageInfo(portal, c.stageId).name)}</button>)}</div></div>
                  <div className="wrow-stage">{x.gone ? <s className="muted">deleted</s> : <StageBadge info={stageInfo(portal, x.stageId || '')} showStep />}</div>
                </li>
              ))}
            </ul>
          </Card>
          <div className="row-actions">
            <button className="btn btn-danger-soft" disabled={cleanup.isPending} onClick={() => { if (window.confirm(t.cleanupConfirm)) cleanup.mutate(); }}><Trash2 size={15} /> {t.cleanup}</button>
          </div>
        </>
      ))}
    </div>
  );
}

// ---------------- Staff
/** Saves a person: an existing one by account id (so someone with no e-mail can be edited too), a new one by e-mail. */
function saveStaff(f: StaffRow & { teamList: string[] }) {
  const body = { name: f.name, teams: f.teamList, dashboardRole: f.role, role: f.appRole || 'viewer', active: !!f.active, lang: f.lang || '', bitrixUserId: f.bitrix_user_id };
  return f.id ? api.patch(`/api/admin/staff/${encodeURIComponent(f.id)}`, body) : api.post('/api/admin/staff', { ...body, email: f.email });
}

function Staff() {
  const { t, lang } = useT();
  const q = useStaff();
  const users = useUsers().data;
  const [edit, setEdit] = useState<StaffRow | null>(null);
  if (q.isLoading) return <Loading />;
  if (q.error) return <ErrorBox error={q.error} />;
  const teamName = (id: string) => TEAMS.find((x) => x.id === id)?.name[lang] || id;
  const all = q.data!.staff;
  // People who see nothing come first, so a new Bitrix24 sign-in is easy to find; the rest keep the API's order
  const rows = [...all.filter(needsTeam), ...all.filter((s) => !needsTeam(s))];
  const waiting = rows.filter(needsTeam).length;
  return (
    <div className="stack-lg">
      {waiting > 0 && <Callout tone="warning" title={t.noTeamCallout(waiting)}>{t.noTeamCalloutText}</Callout>}
      <Card title={t.staff} count={all.length} flush actions={<button className="btn btn-primary btn-sm" onClick={() => setEdit({ id: '', email: '', name: '', teams: '', role: 'staff', bitrix_user_id: null, active: 1, lang: 'mn', appRole: 'consultant' })}><Plus size={15} /> {t.addPerson}</button>}>
      {all.length === 0 ? <Empty /> : (
        <div>
          <table className="table">
            <thead><tr><th>{t.name}</th><th>{t.email}</th><th>{t.teams}</th><th>{t.role}</th><th>{t.bitrixUser}</th><th>{t.activeCol}</th><th /></tr></thead>
            <tbody>
              {rows.map((s) => (
                <tr key={s.id || s.email} className={s.active ? '' : 'muted'}>
                  <td><span className="person"><Avatar name={s.name} size={26} staff={s.id || true} />{s.name}</span></td>
                  <td>{s.email || <span className="muted">{t.noEmail}</span>}</td>
                  <td>{needsTeam(s) ? <Badge tone="warning">{t.noTeamBadge}</Badge> : s.teams.split(',').filter(Boolean).map((x) => <Badge key={x}>{teamName(x)}</Badge>)}</td>
                  <td>{t.roles[s.role]}{s.appRole === 'viewer' && <> <Badge tone="warning">{t.appRoles.viewer}</Badge></>}</td>
                  <td>{s.bitrix_user_id ? users?.find((u) => u.id === s.bitrix_user_id)?.name || `#${s.bitrix_user_id}` : '-'}</td>
                  <td>{s.active ? <Badge tone="success">{t.yes}</Badge> : <Badge>{t.no}</Badge>}</td>
                  <td><button className="btn btn-ghost btn-sm" onClick={() => setEdit(s)}>{t.edit}</button></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      </Card>
      {edit && <StaffForm row={edit} onClose={() => setEdit(null)} />}
    </div>
  );
}

function StaffForm({ row, onClose }: { row: StaffRow; onClose: () => void }) {
  const { t, lang } = useT();
  const users = useUsers().data;
  const qc = useQueryClient();
  const toast = useToast();
  const [f, setF] = useState({ ...row, teamList: row.teams.split(',').filter(Boolean) });
  const save = useMutation({
    mutationFn: () => saveStaff(f),
    onSuccess: () => { toast(t.saved); qc.invalidateQueries({ queryKey: ['staff'] }); onClose(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  return (
    <Modal title={row.id ? row.name : t.addPerson} onClose={onClose}
      footer={<><button className="btn" onClick={onClose}>{t.cancel}</button><button className="btn btn-primary" onClick={() => save.mutate()} disabled={save.isPending}>{t.save}</button></>}>
      <div className="form-grid">
        <label className="form-row"><span className="form-label">{t.email}</span><input type="email" value={f.email} placeholder={row.id && !row.email ? t.noEmail : undefined} disabled={!!row.id} onChange={(e) => setF({ ...f, email: e.target.value })} /></label>
        <label className="form-row"><span className="form-label">{t.name}</span><input value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} /></label>
        <div className="form-row"><span className="form-label">{t.teams}</span>
          <div className="checks checks-col">
            {TEAMS.map((tm) => (
              <label key={tm.id} className="check"><input type="checkbox" checked={f.teamList.includes(tm.id)} onChange={(e) => setF({ ...f, teamList: e.target.checked ? [...f.teamList, tm.id] : f.teamList.filter((x) => x !== tm.id) })} />{tm.name[lang]}</label>
            ))}
          </div>
        </div>
        <label className="form-row"><span className="form-label">{t.role}</span>
          <select value={f.role} onChange={(e) => setF({ ...f, role: e.target.value as Role })}>{ROLES.map((r) => <option key={r} value={r}>{t.roles[r]}</option>)}</select>
        </label>
        <label className="form-row"><span className="form-label">{t.appRole}</span>
          <select value={f.appRole || 'viewer'} onChange={(e) => setF({ ...f, appRole: e.target.value as AppRole })}>{APP_ROLES.map((r) => <option key={r} value={r}>{t.appRoles[r]}</option>)}</select>
          <span className="muted small">{t.appRoleHint}</span>
        </label>
        <label className="form-row"><span className="form-label">{t.bitrixUser}</span>
          <select value={f.bitrix_user_id ?? ''} onChange={(e) => setF({ ...f, bitrix_user_id: e.target.value ? Number(e.target.value) : null })}>
            <option value="">-</option>{(users || []).map((u) => <option key={u.id} value={u.id}>{u.name} ({u.email})</option>)}
          </select>
        </label>
        <label className="form-row"><span className="form-label">{t.language}</span>
          <select value={f.lang || 'mn'} onChange={(e) => setF({ ...f, lang: e.target.value })}><option value="mn">Монгол</option><option value="en">English</option><option value="ko">한국어</option></select>
        </label>
        <label className="switch"><input type="checkbox" checked={!!f.active} onChange={(e) => setF({ ...f, active: e.target.checked ? 1 : 0 })} /><span />{t.activeCol}</label>
      </div>
    </Modal>
  );
}

// ---------------- Log
function Log() {
  const { t } = useT();
  const openRec = useOpenRecord();
  const q = useQuery({ queryKey: ['log'], queryFn: () => api.get<any[]>('/api/log') });
  if (q.isLoading) return <Loading />;
  if (q.error) return <ErrorBox error={q.error} />;
  if (!q.data!.length) return <Empty />;
  return (
    <Card flush>
      <table className="table">
        <thead><tr><th>{t.when}</th><th>{t.who}</th><th>{t.what}</th><th>{t.record}</th><th>{t.changes}</th></tr></thead>
        <tbody>
          {q.data!.map((l) => (
            <tr key={l.id} className={l.ok ? '' : 'row-failed'}>
              <td className="nowrap">{l.at}</td>
              <td>{l.actor_name}{l.view_as && <div className="muted small">{l.view_as}</div>}</td>
              <td>{l.action}{l.via && <div className="muted small">{l.via}</div>}</td>
              <td>{l.item_id ? <button className="link-btn" onClick={() => openRec({ entityTypeId: l.entity_type_id, id: l.item_id })}>{l.title || l.item_id}</button> : l.title}</td>
              <td className="small">{(l.changes || []).map((c: any) => c.label).join(', ')}{l.error && <div className="warn">{l.error}</div>}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Card>
  );
}

// ---------------- Health
function Health() {
  const { t } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ['health'], queryFn: () => api.get<{ checks: { id: string; ok: boolean | null; detail: string }[] }>('/api/admin/health') });
  const refresh = useMutation({
    mutationFn: () => api.post<{ live: boolean; warnings: string[] }>('/api/admin/refresh-portal'),
    onSuccess: (r) => { toast(r.live ? 'OK' : r.warnings.join(' · '), r.live ? 'ok' : 'error'); qc.invalidateQueries(); },
  });
  if (q.isLoading) return <Loading />;
  if (q.error) return <ErrorBox error={q.error} />;
  return (
    <div className="stack-lg">
      <Card flush>
        <ul className="health">
          {q.data!.checks.map((c) => (
            <li key={c.id}>
              {c.ok === true ? <CircleCheck size={18} className="text-success" /> : c.ok === false ? <CircleAlert size={18} className="text-danger" /> : <Circle size={18} className="muted" />}
              <b>{c.id}</b><span>{c.detail}</span>
            </li>
          ))}
        </ul>
      </Card>
      <div className="row-actions"><button className="btn" onClick={() => refresh.mutate()} disabled={refresh.isPending}><RefreshCw size={15} /> {t.refreshPortal}</button></div>
    </div>
  );
}

