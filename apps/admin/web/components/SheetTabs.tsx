// The tabs under the table (shared/sheetTabs.ts), where people look for them after years of Google Sheets, and the two
// choices that stand in for the spreadsheet's month pages and consultant pages.
import { useT } from '../i18n';
import { presetIcon } from './icons';
import type { SheetTab } from '../../shared/sheetTabs';

export function SheetTabs({ tabs, active, onPick }: { tabs: SheetTab[]; active: string | null; onPick: (t: SheetTab) => void }) {
  const { t, lang } = useT();
  if (!tabs.length) return null;
  return (
    <nav className="sheet-tabs" aria-label={t.sheetTabs}>
      {tabs.map((x) => {
        const I = presetIcon(x.icon);
        const on = x.id === active;
        return <button key={x.id} className={`sheet-tab ${on ? 'on' : ''}`} aria-current={on ? 'page' : undefined} onClick={() => onPick(x)}><I size={15} aria-hidden /> {x.name[lang]}</button>;
      })}
    </nav>
  );
}

/** One short choice in the toolbar: a month or a consultant. */
export function TabPick({ label, all, value, many, options, onChange }: {
  /** Several were ticked in the column's header: says so instead of naming one */
  many?: string; label: string; all: string; value: string; options: { key: string; name: string; n?: number }[]; onChange: (v: string) => void;
}) {
  return (
    <label className={`tab-pick ${value || many ? 'on' : ''}`}>
      <span>{label}</span>
      <select value={many ? '*' : value} onChange={(e) => onChange(e.target.value)}>
        <option value="">{all}</option>
        {many && <option value="*" disabled>{many}</option>}
        {options.map((o) => <option key={o.key} value={o.key}>{o.n === undefined ? o.name : `${o.name} (${o.n})`}</option>)}
      </select>
    </label>
  );
}
