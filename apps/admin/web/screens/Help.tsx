// Help: the guided tours (components/Tour.tsx) to take or take again, how the site works in three steps, and what
// each page is for.
import { Check, Play, RotateCcw } from 'lucide-react';
import { useUX } from '../uxText';
import { useTourT } from '../tourText';
import { Card, PageHeader } from '../components/ui';
import { startTour, toursFor, useToursDone } from '../components/Tour';
import type { TourCtx } from '../tour';

export function HelpScreen({ ctx }: { ctx: TourCtx }) {
  const ux = useUX();
  const tt = useTourT();
  const done = useToursDone();
  const tours = toursFor(ctx);
  return (
    <div className="page home-focus">
      <PageHeader title={ux.helpTitle} subtitle={ux.helpLead} />
      <section className="guides" aria-label={tt.ui.guidesTitle}>
        <h2 className="guides-title">{tt.ui.guidesTitle}</h2>
        <p className="muted guides-lead">{tt.ui.guidesLead}</p>
        <ol className="guide-list">
          {tours.map((tour, i) => {
            const seen = done.has(tour.id);
            return (
              <li key={tour.id} className={`guide ${seen ? 'guide-done' : ''}`}>
                <span className="guide-n" aria-hidden>{seen ? <Check size={18} /> : i + 1}</span>
                <div className="guide-text">
                  <b>{tt.tours[tour.id].title}</b>
                  <p>{tt.tours[tour.id].summary}</p>
                  {seen && <small className="guide-seen">{tt.ui.finished}</small>}
                </div>
                <button className={`btn btn-sm ${seen ? '' : 'btn-primary'}`} onClick={() => startTour(tour.id)}>
                  {seen ? <><RotateCcw size={14} /> {tt.ui.again}</> : <><Play size={14} /> {tt.ui.start}</>}
                </button>
              </li>
            );
          })}
        </ol>
      </section>
      <ol className="help-steps">
        {ux.helpSteps.map((s, i) => (
          <li key={s.title} className="help-step">
            <span className="today-n" aria-hidden>{i + 1}</span>
            <div><b>{s.title}</b><p>{s.body}</p></div>
          </li>
        ))}
      </ol>
      <Card title={ux.helpScreens}>
        <dl className="help-screens">
          {ux.helpScreenList.map((s) => <div key={s.title}><dt>{s.title}</dt><dd>{s.body}</dd></div>)}
        </dl>
      </Card>
    </div>
  );
}
