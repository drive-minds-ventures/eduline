// Settings → Stages: which Bitrix24 stage starts the consultation, or opens the contract in the app
// (backend crm/stage_maps.go). A save asks first and says how many students it touches.
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { StageMap, StageMapInput } from '@eduline/api';
import { api } from '../api';
import { useStageMapsText } from '../stageMapsText';
import { stageImpact, stageMapProblem } from '../stageMaps';
import { Skeleton, ErrorBox, Modal, useToast, Card, Callout, Badge } from '../components/ui';

export { stageMapProblem };
export const useStageMaps = () => useQuery({ queryKey: ['stage-maps'], queryFn: () => api.get<StageMap[]>('/api/stage-maps') });

export function StageMapsScreen() {
  const w = useStageMapsText();
  const q = useStageMaps();
  const [cat, setCat] = useState<number>(9);
  if (q.isLoading) return <Skeleton lines={6} />;
  if (q.error) return <ErrorBox error={q.error} onRetry={() => q.refetch()} />;
  const names: Record<number, string> = { 9: w.korea, 7: w.mongolia, 5: w.language };
  const map = q.data!.find((m) => m.categoryId === cat);
  return (
    <div className="stack-lg">
      <p className="page-sub">{w.intro}</p>
      <div className="tabs" role="tablist">
        {[9, 7, 5].map((c) => {
          const bad = q.data!.some((m) => m.categoryId === c && stageMapProblem(m));
          return <button key={c} role="tab" aria-selected={cat === c} onClick={() => setCat(c)}>{names[c]}{bad && <> <Badge tone="warning">!</Badge></>}</button>;
        })}
      </div>
      {map && <StageMapForm key={`${cat}-${map.updatedAt}`} map={map} title={names[cat]} />}
    </div>
  );
}

function StageMapForm({ map, title }: { map: StageMap; title: string }) {
  const w = useStageMapsText();
  const toast = useToast();
  const qc = useQueryClient();
  const [v, setV] = useState<StageMapInput>({ consultStage: map.consultStage, contractStage: map.contractStage });
  const [confirm, setConfirm] = useState(false);
  const save = useMutation({
    mutationFn: () => api.put<StageMap>(`/api/stage-maps/${map.categoryId}`, v),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['stage-maps'] }); toast(w.saved); setConfirm(false); },
    onError: (e) => { toast((e as Error).message, 'error'); setConfirm(false); },
  });
  const steps = map.stages.filter((s) => s.semantics === 'process');
  const nameOf = (id: string) => map.stages.find((s) => s.id === id)?.name || id;
  const pos = (id: string) => map.stages.findIndex((s) => s.id === id);
  const known = pos(v.consultStage) >= 0 && pos(v.contractStage) >= 0;
  const ordered = !known || pos(v.contractStage) > pos(v.consultStage);
  const changed = v.consultStage !== map.consultStage || v.contractStage !== map.contractStage;
  const select = (label: string, hint: string, value: string, onPick: (id: string) => void) => (
    <label className="form-row"><span className="form-label">{label}</span>
      <select value={value} onChange={(e) => onPick(e.target.value)}>
        {pos(value) < 0 && <option value={value}>{w.gone}</option>}
        {steps.map((s) => <option key={s.id} value={s.id}>{s.name}{s.students ? ` (${w.students(s.students)})` : ''}</option>)}
      </select>
      <span className="muted small">{hint}</span>
    </label>
  );
  return (
    <>
      {map.consultInUse !== map.consultStage && <Callout tone="warning">{map.consultInUse ? w.consultFallback(nameOf(map.consultInUse)) : w.consultNone}</Callout>}
      {map.contractInUse !== map.contractStage && <Callout tone="warning">{map.contractInUse ? w.contractFallback(nameOf(map.contractInUse)) : w.contractNone}</Callout>}
      <Card title={title}>
        <div className="stack">
          {select(w.consult, w.consultHint, v.consultStage, (id) => setV({ ...v, consultStage: id }))}
          {select(w.contract, w.contractHint, v.contractStage, (id) => setV({ ...v, contractStage: id }))}
          {v.contractStage !== map.contractStage && <Callout tone="warning">{w.contractNote}</Callout>}
          {!ordered && <Callout tone="danger">{w.order}</Callout>}
          <div className="row-actions">
            <button className="btn btn-primary" disabled={!changed || !known || !ordered} onClick={() => setConfirm(true)}>{w.save}</button>
            {map.updatedBy && map.updatedAt && <span className="muted small">{w.changedBy(map.updatedBy, new Date(map.updatedAt).toLocaleString())}</span>}
          </div>
        </div>
      </Card>
      {confirm && (
        <Modal title={w.confirmTitle} size="sm" onClose={() => setConfirm(false)} footer={(
          <>
            <button className="btn" onClick={() => setConfirm(false)}>{w.cancel}</button>
            <button className="btn btn-primary" disabled={save.isPending} onClick={() => save.mutate()}>{w.save}</button>
          </>
        )}>
          <Impact map={map} next={v} />
        </Modal>
      )}
    </>
  );
}

function Impact({ map, next }: { map: StageMap; next: StageMapInput }) {
  const w = useStageMapsText();
  const n = stageImpact(map, next);
  if (!n) return <p>{w.unknown}</p>;
  const lines = [n.opens && w.opens(n.opens), n.closes && w.closes(n.closes)].filter(Boolean);
  if (!lines.length) return <p>{w.nobody}</p>;
  return <><p>{w.confirmNow}</p><ul>{lines.map((l) => <li key={String(l)}>{l}</li>)}</ul></>;
}
