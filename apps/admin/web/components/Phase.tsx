// The two phases of a student's journey, shown the same way everywhere: ① Deals (talk → contract) and ② SPA (after signing).
import { Link } from 'react-router';
import { MessagesSquare, GraduationCap, ArrowRight } from 'lucide-react';
import { useT } from '../i18n';
import { useUX } from '../uxText';
import { useMode } from './ui';
import { phaseOf, type Phase } from '../../shared/flows';

export const PhaseIcon = ({ phase, size = 15 }: { phase: Phase; size?: number }) =>
  phase === 'deal' ? <MessagesSquare size={size} /> : <GraduationCap size={size} />;

/** "① Deals" / "② SPA" as a small coloured tag. */
export function PhaseTag({ phase, long, sub }: { phase: Phase; long?: boolean; sub?: string }) {
  const { t } = useT();
  const ux = useUX();
  // Simple view: plain words instead of the Bitrix24 terms "Deals" and "SPA"
  if (useMode().mode === 'simple') {
    return (
      <span className={`phase-tag phase-${phase}`} title={phase === 'deal' ? t.phaseDealHint : t.phaseSpaHint}>
        <b>{phase === 'deal' ? 1 : 2}</b>{phase === 'deal' ? ux.beforeContract : ux.afterContract}
        {sub && <span className="phase-tag-sub">{sub}</span>}
      </span>
    );
  }
  return (
    <span className={`phase-tag phase-${phase}`} title={phase === 'deal' ? t.phaseDealHint : t.phaseSpaHint}>
      <b>{phase === 'deal' ? 1 : 2}</b>{phase === 'deal' ? t.phaseDeal : t.phaseSpa}{long && <span className="phase-tag-long"> · {phase === 'deal' ? t.phaseDealLong : t.phaseSpaLong}</span>}
      {sub && <span className="phase-tag-sub">{sub}</span>}
    </span>
  );
}

export const recordPhase = (entityTypeId: number) => phaseOf(entityTypeId);

/** The journey as two big steps: ① Deals → ② SPA. Used at the top of the phase pages. */
export function JourneyTabs({ current, counts, to, labels }: {
  current?: Phase;
  counts?: Partial<Record<Phase, number>>;
  to: (p: Phase) => string;
  labels?: Record<Phase, { title: string; hint: string }>;
}) {
  const { t } = useT();
  const tab = (p: Phase) => {
    const title = labels?.[p].title ?? (p === 'deal' ? `${t.phaseDeal} · ${t.phaseDealLong}` : `${t.phaseSpa} · ${t.phaseSpaLong}`);
    const hint = labels?.[p].hint ?? (p === 'deal' ? t.phaseDealHint : t.phaseSpaHint);
    return (
      <Link to={to(p)} className={`jtab jtab-${p} ${current === p ? 'on' : ''}`} aria-current={current === p ? 'page' : undefined}>
        <span className="jtab-n">{p === 'deal' ? 1 : 2}</span>
        <span className="jtab-text">
          <span className="jtab-title"><PhaseIcon phase={p} size={15} /> {title}</span>
          <span className="jtab-hint">{hint}</span>
        </span>
        {counts?.[p] !== undefined && <span className="jtab-count tnum">{counts[p]}</span>}
      </Link>
    );
  };
  return <nav className="jtabs" aria-label={t.journey}>{tab('deal')}<ArrowRight size={18} className="jtabs-arrow" />{tab('spa')}</nav>;
}
