// PLACEHOLDER until the chat filters' branch is joined: same name, same exports, drawn with plain selects. The real one
// replaces this file.
import { useQuery } from '@tanstack/react-query';
import { X } from 'lucide-react';
import { api } from '../../api';

export interface ChatFilter { stage: string[]; phase: '' | 'deal' | 'spa'; picked: '' | 'yes' | 'no'; school: string; program: string }
export const emptyFilter: ChatFilter = { stage: [], phase: '', picked: '', school: '', program: '' };

export function filterQuery(f: ChatFilter): string {
  const q = new URLSearchParams();
  f.stage.forEach((s) => q.append('stage', s));
  if (f.phase) q.set('phase', f.phase);
  if (f.picked) q.set('picked', f.picked);
  if (f.school) q.set('school', f.school);
  if (f.program) q.set('program', f.program);
  return q.toString();
}

interface Option { id: string; name: string; count: number }
interface Filters { stages: Option[]; schools: Option[]; picked: { yes: number; no: number }; programs: Option[]; unread: number }

export function ChatFilters({ value, onChange }: { value: ChatFilter; onChange: (f: ChatFilter) => void; compact?: boolean }) {
  const d = useQuery({ queryKey: ['app', 'convs', 'filters'], retry: false, queryFn: () => api.get<Filters>('/admin/v1/chat/filters') }).data;
  if (!d) return null;
  const stage = d.stages.find((s) => s.id === value.stage[0]);
  const school = d.schools.find((s) => s.id === value.school);
  return (
    <div className="stack-sm">
      <div className="row-actions">
        <select aria-label="Шат" value={value.stage[0] ?? ''} onChange={(e) => onChange({ ...value, stage: e.target.value ? [e.target.value] : [] })}>
          <option value="">Шат</option>{d.stages.map((s) => <option key={s.id} value={s.id}>{s.name} ({s.count})</option>)}
        </select>
        <select aria-label="Сургууль" value={value.school} onChange={(e) => onChange({ ...value, school: e.target.value })}>
          <option value="">Сургууль</option>{d.schools.map((s) => <option key={s.id} value={s.id}>{s.name} ({s.count})</option>)}
        </select>
      </div>
      {(stage || school) && (
        <div className="chips-pick">
          {stage && <button type="button" className="chip chip-on" onClick={() => onChange({ ...value, stage: [] })}>{stage.name}<X size={13} /></button>}
          {school && <button type="button" className="chip chip-on" onClick={() => onChange({ ...value, school: '' })}>{school.name}<X size={13} /></button>}
        </div>
      )}
    </div>
  );
}
