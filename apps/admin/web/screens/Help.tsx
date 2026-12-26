// Help: the guided tours (components/Tour.tsx) to take or take again, how the site works in three steps, and what
// each page is for.
import { useEffect, useRef, useState } from 'react';
import { useSearchParams } from 'react-router';
import Markdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { Check, CircleHelp, Play, RotateCcw } from 'lucide-react';
import { useUX } from '../uxText';
import { useTourT } from '../tourText';
import { Card, PageHeader } from '../components/ui';
import { pageToursFor, startTour, toursFor, useToursAuto, useToursDone } from '../components/Tour';
import type { TourCtx, TourDef } from '../tour';
import { useShown } from '../searchShow';
import { GUIDE, guideLink, guidePartsFor, guideTitle } from '../staffGuide';

export function HelpScreen({ ctx, teamId, role }: { ctx: TourCtx; teamId?: string; role?: string }) {
  const ux = useUX();
  const tt = useTourT();
  const done = useToursDone();
  const tours = toursFor(ctx);
  const [auto, setAuto] = useToursAuto();
  // The page guides follow the menu, whose last items (Санхүү, KT, Апп) come once the person's access is loaded
  const [pages, setPages] = useState<TourDef[]>([]);
  useEffect(() => {
    const readMenu = () => setPages((old) => {
      const now = pageToursFor(ctx);
      return now.length === old.length && now.every((t, i) => t === old[i]) ? old : now;
    });
    readMenu();
    const menu = document.querySelector('.sidebar .nav');
    if (!menu) return;
    const watch = new MutationObserver(readMenu);
    watch.observe(menu, { childList: true, subtree: true });
    return () => watch.disconnect();
  }, [ctx.home, ctx.journey, ctx.training]); // eslint-disable-line react-hooks/exhaustive-deps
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
      <TeamGuide teamId={teamId} role={role} />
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

/** The staff guide (../guide/*.md): the general part, the person's team, and any other team's on request. */
function TeamGuide({ teamId, role }: { teamId?: string; role?: string }) {
  const tt = useTourT();
  const mine = guidePartsFor(teamId, role);
  // The search opens a part (?part=) at one of its points (?show=)
  const wanted = useSearchParams()[0].get('part');
  const [part, setPart] = useState(wanted && GUIDE[wanted] ? wanted : mine[1] ?? mine[0]);
  useEffect(() => { if (wanted && GUIDE[wanted]) { setPart(wanted); article.current?.scrollIntoView({ block: 'start' }); } }, [wanted]);
  const article = useRef<HTMLElement>(null);
  useShown((title) => [...(article.current?.querySelectorAll('h2, h3, strong') ?? [])].find((x) => x.textContent?.replace(/[.:]$/, '').trim() === title)?.closest('li, h2, h3'), !wanted || part === wanted);
  const others = Object.keys(GUIDE).filter((p) => !mine.includes(p)).sort((x, y) => guideTitle(x).localeCompare(guideTitle(y)));
  return (
    <section className="guides" aria-label={tt.ui.teamGuide} data-tour="team-guide">
      <h2 className="guides-title">{tt.ui.teamGuide}</h2>
      <p className="muted guides-lead">{tt.ui.teamGuideLead}</p>
      <div className="guide-tabs">
        <div className="card-chips" role="tablist">
          {mine.map((p) => (
            <button key={p} role="tab" className={`chip ${part === p ? 'chip-on' : ''}`} aria-selected={part === p} onClick={() => setPart(p)}>{guideTitle(p)}</button>
          ))}
        </div>
        <select value={others.includes(part) ? part : ''} onChange={(e) => e.target.value && setPart(e.target.value)} aria-label={tt.ui.otherTeam}>
          <option value="">{tt.ui.otherTeam}</option>
          {others.map((p) => <option key={p} value={p}>{guideTitle(p)}</option>)}
        </select>
      </div>
      <article className="card guide-md" ref={article}>
        <Markdown remarkPlugins={[remarkGfm]} components={{
          // A link to another part opens it here; anything else opens in a new tab
          a: ({ href, children }) => {
            const to = guideLink(href);
            return to ? <a href={`#${to}`} onClick={(e) => { e.preventDefault(); setPart(to); }}>{children}</a>
              : <a href={href} target="_blank" rel="noreferrer">{children}</a>;
          },
        }}>{GUIDE[part] ?? ''}</Markdown>
      </article>
    </section>
  );
}
