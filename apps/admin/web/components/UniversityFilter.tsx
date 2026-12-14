// "Which university?" for lists of university applications: a plain select, since a team can have 80+ schools.
import { GraduationCap } from 'lucide-react';
import { useT } from '../i18n';

export interface UniversityOption { key: string; name: string; n: number }

export function UniversityFilter({ options, value, onChange }: { options: UniversityOption[]; value: string; onChange: (key: string) => void }) {
  const { t } = useT();
  // A university picked earlier (e.g. from a link) that has no students now still shows, so the choice is visible
  const list = value && !options.some((o) => o.key === value) ? [...options, { key: value, name: value, n: 0 }] : options;
  if (!list.length) return null;
  return (
    <label className={`uni-filter ${value ? 'uni-filter-on' : ''}`}>
      <GraduationCap size={15} aria-hidden />
      <select value={value} onChange={(e) => onChange(e.target.value)} aria-label={t.university}>
        <option value="">{t.allUniversities}</option>
        {list.map((o) => <option key={o.key} value={o.key}>{o.name} · {t.nStudents(o.n)}</option>)}
      </select>
    </label>
  );
}
