import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Globe, Plus, Trash2, User, Users } from 'lucide-react';
import type { FsNode, FsRecipients, FsShareInput, FsSharesResponse } from '@eduline/api';
import { TEAMS } from '../../shared/teams';
import { api } from '../api';
import { useFilesT } from '../filesText';
import { useT } from '../i18n';
import { Badge, Callout, ErrorBox, Modal, Skeleton, useToast } from './ui';

export function FileShareModal({ node, onClose }: { node: FsNode; onClose: () => void }) {
  const ft = useFilesT();
  const { lang } = useT();
  const qc = useQueryClient();
  const toast = useToast();
  const canEdit = node.access === 'owner';

  const sharesQ = useQuery({
    queryKey: ['files', 'shares', node.id],
    queryFn: () => api.get<FsSharesResponse>(`/api/files/nodes/${encodeURIComponent(node.id)}/shares`),
  });
  const recipientsQ = useQuery({
    queryKey: ['files', 'recipients'],
    queryFn: () => api.get<FsRecipients>('/api/files/recipients'),
    staleTime: 5 * 60_000,
  });

  const [draft, setDraft] = useState<FsShareInput[] | null>(null);
  const [kind, setKind] = useState<'team' | 'user' | 'all'>('team');
  const [teamId, setTeamId] = useState('');
  const [userSearch, setUserSearch] = useState('');
  const [userId, setUserId] = useState('');
  const [access, setAccess] = useState<'view' | 'edit'>('view');

  const items: FsShareInput[] = useMemo(() => {
    if (draft !== null) return draft;
    return (sharesQ.data?.items || []).map((s) => ({ targetKind: s.targetKind, targetId: s.targetId, access: s.access }));
  }, [draft, sharesQ.data]);

  const userMap = useMemo(() => {
    const m = new Map<string, { name: string; email: string }>();
    for (const u of recipientsQ.data?.users || []) m.set(u.id, { name: u.name, email: u.email });
    for (const s of sharesQ.data?.items || []) {
      if (s.targetKind === 'user' && s.targetName && !m.has(s.targetId)) m.set(s.targetId, { name: s.targetName, email: '' });
    }
    return m;
  }, [recipientsQ.data, sharesQ.data]);

  const filteredUsers = useMemo(() => {
    const q = userSearch.trim().toLowerCase();
    const used = new Set(items.filter((i) => i.targetKind === 'user').map((i) => i.targetId));
    return (recipientsQ.data?.users || [])
      .filter((u) => u.id !== node.ownerId && !used.has(u.id))
      .filter((u) => !q || u.name.toLowerCase().includes(q) || u.email.toLowerCase().includes(q));
  }, [recipientsQ.data, items, node.ownerId, userSearch]);

  const saveM = useMutation({
    mutationFn: (next: FsShareInput[]) => api.put<FsSharesResponse>(`/api/files/nodes/${encodeURIComponent(node.id)}/shares`, { items: next }),
    onSuccess: () => {
      toast(ft.saved);
      qc.invalidateQueries({ queryKey: ['files'] });
      onClose();
    },
    onError: (e) => toast((e as Error).message, 'error'),
  });

  const validUserId = filteredUsers.some((u) => u.id === userId) ? userId : '';

  const addItem = () => {
    const targetId = kind === 'all' ? '*' : kind === 'team' ? teamId : validUserId;
    if (!targetId) return;
    if (items.some((x) => x.targetKind === kind && x.targetId === targetId)) return;
    setDraft([...items, { targetKind: kind, targetId, access }]);
    if (kind === 'team') setTeamId('');
    if (kind === 'user') { setUserId(''); setUserSearch(''); }
  };

  const labelFor = (s: FsShareInput) => {
    if (s.targetKind === 'all') return ft.shareAll;
    if (s.targetKind === 'team') return TEAMS.find((t) => t.id === s.targetId)?.name[lang] || s.targetId;
    const u = userMap.get(s.targetId);
    return u ? (u.email ? `${u.name} (${u.email})` : u.name) : s.targetId;
  };

  const iconFor = (s: FsShareInput) =>
    s.targetKind === 'all' ? <Globe size={15} /> : s.targetKind === 'team' ? <Users size={15} /> : <User size={15} />;

  return (
    <Modal
      size="md"
      title={ft.shareTitle(node.name)}
      onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>{ft.cancel}</button>
          {canEdit && (
            <button
              type="button"
              className="btn btn-primary"
              disabled={saveM.isPending || sharesQ.isLoading || sharesQ.isError || !sharesQ.data}
              onClick={() => saveM.mutate(items)}
            >
              {ft.save}
            </button>
          )}
        </>
      }
    >
      {sharesQ.isLoading && <Skeleton lines={3} height={40} />}
      {sharesQ.error && <ErrorBox error={sharesQ.error} onRetry={() => void sharesQ.refetch()} />}
      {!sharesQ.isLoading && !sharesQ.error && (
        <div className="fs-share-stack">
          {!canEdit && <Callout tone="info">{ft.shareReadOnly}</Callout>}

          {canEdit && (
            <div className="fs-share-add">
              <div className="fs-share-row">
                <select value={kind} onChange={(e) => setKind(e.target.value as 'team' | 'user' | 'all')} aria-label={ft.shareTargetKind}>
                  <option value="team">{ft.shareTeam}</option>
                  <option value="user">{ft.shareUser}</option>
                  <option value="all">{ft.shareAll}</option>
                </select>

                {kind === 'team' && (
                  <select value={teamId} onChange={(e) => setTeamId(e.target.value)} aria-label={ft.shareTeam}>
                    <option value="">{ft.pickTeam}</option>
                    {TEAMS.filter((t) => !items.some((x) => x.targetKind === 'team' && x.targetId === t.id)).map((t) => (
                      <option key={t.id} value={t.id}>{t.name[lang]}</option>
                    ))}
                  </select>
                )}

                {kind === 'user' && (
                  <div className="fs-share-user-pick">
                    <input
                      value={userSearch}
                      onChange={(e) => { setUserSearch(e.target.value); setUserId(''); }}
                      placeholder={ft.pickUser}
                      aria-label={ft.pickUser}
                    />
                    <select value={validUserId} onChange={(e) => setUserId(e.target.value)} aria-label={ft.shareUser}>
                      <option value="">{ft.pickUser}</option>
                      {filteredUsers.map((u) => (
                        <option key={u.id} value={u.id}>{u.name} · {u.email}</option>
                      ))}
                    </select>
                  </div>
                )}

                {kind === 'all' && <div className="fs-share-all-label">{ft.shareAll}</div>}

                <select value={access} onChange={(e) => setAccess(e.target.value as 'view' | 'edit')} aria-label={ft.shareAccess}>
                  <option value="view">{ft.accessView}</option>
                  <option value="edit">{ft.accessEdit}</option>
                </select>
                <button
                  type="button"
                  className="btn btn-sm"
                  disabled={(kind === 'team' && !teamId) || (kind === 'user' && !validUserId) || (kind === 'all' && items.some((x) => x.targetKind === 'all'))}
                  onClick={addItem}
                >
                  <Plus size={15} /> {ft.shareAdd}
                </button>
              </div>
            </div>
          )}

          {items.length === 0 ? (
            <div className="muted small">{ft.shareEmpty}</div>
          ) : (
            <ul className="fs-share-list">
              {items.map((s) => (
                <li key={`${s.targetKind}:${s.targetId}`} className="fs-share-item">
                  <span className="fs-share-target">{iconFor(s)} <span>{labelFor(s)}</span></span>
                  <div className="fs-share-controls">
                    {canEdit ? (
                      <>
                        <select
                          value={s.access}
                          aria-label={ft.shareAccessFor(labelFor(s))}
                          onChange={(e) => setDraft(items.map((x) => x.targetKind === s.targetKind && x.targetId === s.targetId ? { ...x, access: e.target.value as 'view' | 'edit' } : x))}
                        >
                          <option value="view">{ft.accessView}</option>
                          <option value="edit">{ft.accessEdit}</option>
                        </select>
                        <button
                          type="button"
                          className="icon-btn"
                          aria-label={ft.del}
                          onClick={() => setDraft(items.filter((x) => !(x.targetKind === s.targetKind && x.targetId === s.targetId)))}
                        >
                          <Trash2 size={15} />
                        </button>
                      </>
                    ) : (
                      <Badge tone={s.access === 'edit' ? 'brand' : 'neutral'}>{s.access === 'edit' ? ft.accessEdit : ft.accessView}</Badge>
                    )}
                  </div>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </Modal>
  );
}
