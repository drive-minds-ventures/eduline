// The Сургууль tab's "add a school" dialog. Editing one is its own screen (SchoolEditor.tsx).

import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';

import type { AdminSchoolDetail } from '@eduline/api';

import { api } from '../api';
import { useAppT } from '../appText';
import { Callout, Modal, useToast } from '../components/ui';
import { REGIONS } from './SchoolEditor';

const KINDS = ['university', 'college', 'language_school', 'academy'];
const DEGREES = ['ba', 'ma', 'phd'];

/** Add a school: name, city, kind, degrees. It starts hidden; onCreated opens the editor. */
export function AddSchool({ onClose, onCreated }: { onClose: () => void; onCreated: (id: string) => void }) {
  const a = useAppT().schoolEdit;
  const toast = useToast();
  const qc = useQueryClient();
  const [name, setName] = useState('');
  const [nameKo, setNameKo] = useState('');
  const [kind, setKind] = useState('university');
  const [city, setCity] = useState('Seoul');
  const [degrees, setDegrees] = useState<string[]>(['ba']);
  const needsRegion = kind === 'university' || kind === 'college';
  const create = useMutation({
    mutationFn: () => api.post<AdminSchoolDetail>('/api/app/schools', {
      name: name.trim(), nameKo: nameKo.trim(), city: city.trim(), kind,
      degrees: kind === 'university' ? degrees : kind === 'college' ? ['college'] : kind === 'language_school' ? ['d4'] : [],
    }),
    onSuccess: (s) => { toast(a.created, 'ok'); void qc.invalidateQueries({ queryKey: ['app', 'schools'] }); onCreated(s.id); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const toggle = (d: string) => setDegrees((x) => (x.includes(d) ? x.filter((y) => y !== d) : [...x, d]));
  return (
    <Modal title={a.add} onClose={onClose} footer={
      <button className="btn btn-primary" disabled={!name.trim() || !city.trim() || create.isPending} onClick={() => create.mutate()}>{a.add}</button>
    }>
      <div className="stack">
        <label className="form-row"><span className="form-label">{a.name}</span><input value={name} maxLength={200} onChange={(e) => setName(e.target.value)} autoFocus /></label>
        <label className="form-row"><span className="form-label">{a.nameKo}</span><input value={nameKo} maxLength={200} onChange={(e) => setNameKo(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{a.kind}</span>
          <select value={kind} onChange={(e) => { setKind(e.target.value); if (e.target.value === 'language_school') setCity('Сөүл'); else if (!REGIONS.includes(city)) setCity('Seoul'); }}>
            {KINDS.map((k) => <option key={k} value={k}>{a.kinds[k]}</option>)}
          </select>
        </label>
        <label className="form-row"><span className="form-label">{a.city}</span>
          {needsRegion
            ? <select value={city} onChange={(e) => setCity(e.target.value)}>{REGIONS.map((r) => <option key={r} value={r}>{r}</option>)}</select>
            : <input value={city} onChange={(e) => setCity(e.target.value)} />}
        </label>
        {needsRegion && <p className="muted small">{a.cityHint}</p>}
        {kind === 'university' && (
          <div className="form-row"><span className="form-label">{a.degrees}</span>
            <span className="checks">{DEGREES.map((d) => (
              <label key={d} className="check"><input type="checkbox" checked={degrees.includes(d)} onChange={() => toggle(d)} /> {d.toUpperCase()}</label>
            ))}</span>
          </div>
        )}
        <Callout tone="info">{a.hiddenHint}</Callout>
      </div>
    </Modal>
  );
}
