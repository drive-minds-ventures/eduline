// The numbers block: the standard four, or the ones the person chose, as plain numbers, bars or rings. A bar or a ring
// shows the share of all active students.
import { AlarmClock, CalendarPlus, ChevronsRight, FileSignature, GraduationCap, Hourglass, PhoneOff, Sparkles, TrendingUp, Users } from 'lucide-react';
import type { ReactNode } from 'react';
import { useT } from '../i18n';
import type { Row } from '../lib';
import { Stat } from '../components/ui';
import type { Placed } from '../prefs/home';
import { countNumber, numbersOf } from './numbers';
import { useHomeText } from './text';

type Tone = 'neutral' | 'brand' | 'success' | 'warning';
const ICONS: Record<string, ReactNode> = {
  active: <Users size={18} />, fresh: <Sparkles size={18} />, moved: <TrendingUp size={18} />, stale: <AlarmClock size={18} />, deal: <FileSignature size={18} />, spa: <GraduationCap size={18} />,
  fresh30: <CalendarPlus size={18} />, movedDay: <ChevronsRight size={18} />, noPhone: <PhoneOff size={18} />, oldest: <Hourglass size={18} />,
};
const TONES: Record<string, Tone> = { fresh: 'brand', fresh30: 'brand', moved: 'success', movedDay: 'success', stale: 'warning', oldest: 'warning' };

export function Numbers({ rows, loading, standard, chosen, shape = 'number' }: { rows: Row[]; loading?: boolean; standard: Record<string, number>; chosen?: string[]; shape?: Placed['shape'] }) {
  const { t } = useT();
  const h = useHomeText();
  const words: Record<string, [string, string]> = { active: [t.active, t.activeHint], fresh: [t.newThisWeek, t.newHint], moved: [t.movedThisWeek, t.movedHint], stale: [t.attention, t.dealStaleHint] };
  const ids = numbersOf(chosen);
  return (
    <div className={`stats ${ids.length % 4 && chosen ? `stats-n stats-n${ids.length}` : ''}`}>
      {ids.map((id) => {
        const n = standard[id] ?? countNumber(id, rows);
        const [label, hint] = words[id] || h.numbers[id];
        const value = loading ? '…' : id === 'oldest' ? t.days(n) : n;
        const tone = TONES[id] || 'neutral';
        // Days are not a share of the students, and all of them are always 100%
        if (shape === 'number' || loading || id === 'oldest' || id === 'active') return <Stat key={id} label={label} value={value} hint={hint} tone={tone} icon={ICONS[id]} />;
        const share = standard.active ? Math.min(1, n / standard.active) : 0;
        const pct = Math.round(share * 100);
        return (
          <div key={id} className={`stat stat-${tone} stat-${shape}`} title={hint}>
            <div className="stat-top"><span className="stat-label">{label}</span>{shape === 'bar' && <span className="stat-icon">{ICONS[id]}</span>}</div>
            {shape === 'ring' ? (
              <div className="stat-ringed">
                <svg viewBox="0 0 64 64" role="img" aria-label={h.ofAll(pct)}><circle cx="32" cy="32" r="27" className="ring-back" /><circle cx="32" cy="32" r="27" className="ring-fill" pathLength={100} strokeDasharray={`${pct} 100`} transform="rotate(-90 32 32)" /></svg>
                <span className="stat-value">{value}</span>
              </div>
            ) : <><div className="stat-value">{value}</div><span className="stat-track" role="img" aria-label={h.ofAll(pct)}><i style={{ transform: `scaleX(${share})` }} /></span></>}
            <div className="stat-hint">{h.ofAll(pct)}</div>
          </div>
        );
      })}
    </div>
  );
}
