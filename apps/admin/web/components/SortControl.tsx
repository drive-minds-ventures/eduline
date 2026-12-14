// "Sort by" for the student lists: what to sort by, and a button that flips the direction.
import { ArrowDownWideNarrow, ArrowUpNarrowWide } from 'lucide-react';
import { useT } from '../i18n';
import { SORT_KIND, type SortDir, type SortKey } from '../listSort';

export function SortControl({ keys, sort, dir, onChange }: { keys: SortKey[]; sort: SortKey; dir: SortDir; onChange: (sort: SortKey, dir: SortDir) => void }) {
  const { t } = useT();
  const kind = SORT_KIND[sort];
  const flip: SortDir = dir === 'asc' ? 'desc' : 'asc';
  const dirLabel = t.sortDir[kind][dir];
  return (
    <div className="sort-ctl">
      <select value={sort} aria-label={t.sortBy} onChange={(e) => {
        const k = e.target.value as SortKey;
        // Dates start newest first, names A to Z, amounts largest first; "time in stage" starts with the longest wait
        onChange(k, k === 'moved' ? 'asc' : SORT_KIND[k] === 'text' ? 'asc' : 'desc');
      }}>
        {keys.map((k) => <option key={k} value={k}>{t.sortKeys[k]}</option>)}
      </select>
      <button type="button" className="btn btn-ghost btn-sm sort-dir" onClick={() => onChange(sort, flip)}
        title={t.sortFlip} aria-label={`${t.sortFlip}: ${dirLabel}`}>
        {dir === 'asc' ? <ArrowUpNarrowWide size={15} /> : <ArrowDownWideNarrow size={15} />} {dirLabel}
      </button>
    </div>
  );
}
