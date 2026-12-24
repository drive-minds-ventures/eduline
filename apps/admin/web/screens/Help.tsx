// Help: the guided tours (components/Tour.tsx) to take or take again, how the site works in three steps, and what
// each page is for.
import { useEffect, useState } from 'react';
import { Check, CircleHelp, Play, RotateCcw } from 'lucide-react';
import { useUX } from '../uxText';
import { useTourT } from '../tourText';
import { Card, PageHeader } from '../components/ui';
import { pageToursFor, startTour, toursFor, useToursAuto, useToursDone } from '../components/Tour';
import type { TourCtx, TourDef } from '../tour';

export function HelpScreen({ ctx }: { ctx: TourCtx }) {
  const ux = useUX();
  const tt = useTourT();
  const done = useToursDone();
  const tours = toursFor(ctx);
  const [auto, setAuto] = useToursAuto();
  // The page guides follow the menu, which is on the screen once this page is
  const [pages, setPages] = useState<TourDef[]>([]);
  useEffect(() => { setPages(pageToursFor(ctx)); }, [ctx.home, ctx.journey, ctx.training]); // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <div className="page home-focus">
      <PageHeader title={ux.helpTitle} subtitle={ux.helpLead} />
      <section className="guides" aria-label={tt.ui.guidesTitle} data-tour="guides">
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
      <section className="guides" aria-label={tt.ui.pagesTitle}>
        <div className="guides-head">
          <div>
            <h2 className="guides-title">{tt.ui.pagesTitle}</h2>
            <p className="muted guides-lead">{tt.ui.pagesLead}</p>
          </div>
          <label className="check guide-auto" data-tour="guide-auto">
            <input type="checkbox" checked={auto} onChange={(e) => setAuto(e.target.checked)} /> {tt.ui.autoLabel}
          </label>
        </div>
        <ul className="page-guides" data-tour="page-guides">
          {pages.map((tour) => (
            <li key={tour.id}>
              <button className="page-guide" onClick={() => startTour(tour.id)}>
                <CircleHelp size={16} aria-hidden className="muted" />
                <span><b>{tt.tours[tour.id]?.title}</b><small className="muted">{tt.tours[tour.id]?.summary}</small></span>
                {done.has(tour.id) && <Check size={15} className="guide-seen" aria-label={tt.ui.finished} />}
              </button>
            </li>
          ))}
        </ul>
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
