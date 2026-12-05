// Seoul (D2 Korea) follow-ups on the home page: students who need a decision (every school answered, none chosen)
// and the contact-later list with the date to get back in touch. Both open the student's card, where the buttons are.
import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { ChevronDown, ChevronUp, PhoneForwarded, Split } from 'lucide-react';
import { api } from '../api';
import { useFT } from '../flowText';
import { useT } from '../i18n';
import { shortDate, type Row } from '../lib';
import { Badge } from './ui';
import { useOpenRecord } from './RecordView';

interface Followups {
  decisions: (Row & { kind: 'rejected' | 'declined' })[];
  later: (Row & { date: string | null; reason: string | null })[];
}

const todayIso = () => new Date().toISOString().slice(0, 10);
const inDays = (n: number) => new Date(Date.now() + n * 864e5).toISOString().slice(0, 10);

export function KrFollowups({ teamId, viewKey }: { teamId: string; viewKey?: string }) {
  const ft = useFT();
  const { t, lang } = useT();
  const open = useOpenRecord();
  const [all, setAll] = useState(false);
  const q = useQuery({ queryKey: ['kr-followups', viewKey], enabled: teamId === 'd2kr', queryFn: () => api.get<Followups>('/api/flow/kr/followups'), refetchInterval: 300_000 });
  if (teamId !== 'd2kr' || !q.data) return null;
  const { decisions, later } = q.data;
  // Due (today or earlier) and the coming week first; the rest folded
  // Only the dates that have come; the coming week is one click away
  const soon = later.filter((x) => !x.date || x.date <= todayIso());
  const shown = all ? later : soon;
  if (!decisions.length && !later.length) return null;
  const name = (r: Row) => r.contact?.name || r.title.split(' — ')[0];
  return (
    <>
      {decisions.length > 0 && (
        <section className="home-sec" aria-labelledby="sec-kr-decide">
          <header className="home-sec-head"><h2 id="sec-kr-decide"><Split size={16} /> {ft.needsDecision} <span className="count">{decisions.length}</span></h2><p>{ft.needsDecisionHint}</p></header>
          <div className="home-sec-body">
            {decisions.map((r) => (
              <div key={r.key} className="fu-row">
                <div className="fu-main"><button type="button" className="fu-name" onClick={() => open(r)}>{name(r)}</button></div>
                <Badge tone="warning">{ft.decisionTitle[r.kind]}</Badge>
                <button className="btn btn-sm" onClick={() => open(r)}>{t.open}</button>
              </div>
            ))}
          </div>
        </section>
      )}
      {later.length > 0 && (
        <section className="home-sec" aria-labelledby="sec-kr-later">
          <header className="home-sec-head"><h2 id="sec-kr-later"><PhoneForwarded size={16} /> {ft.contactAgain} <span className="count">{later.length}</span></h2><p>{ft.contactAgainHint}</p></header>
          <div className="home-sec-body">
            {shown.map((r) => {
              const due = !!r.date && r.date <= todayIso();
              return (
                <div key={r.key} className="fu-row">
                  <div className="fu-main">
                    <button type="button" className="fu-name" onClick={() => open(r)}>{name(r)}</button>
                    {r.reason && <span className="muted small" title={r.reason}>{r.reason}</span>}
                  </div>
                  {due ? <Badge tone="danger">{ft.dueNow} · {shortDate(r.date!, lang)}</Badge>
                    : <span className="fu-date muted small">{r.date ? shortDate(r.date, lang) : ft.noDate}</span>}
                  <button className="btn btn-sm" onClick={() => open(r)}>{t.open}</button>
                </div>
              );
            })}
            {later.length > soon.length && (
              <button type="button" className="wrow-more" aria-expanded={all} onClick={() => setAll(!all)}>
                {all ? <ChevronUp size={14} /> : <ChevronDown size={14} />} {all ? ft.less : ft.showAllLater(later.length)}
              </button>
            )}
          </div>
        </section>
      )}
    </>
  );
}
