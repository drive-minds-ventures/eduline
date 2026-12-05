// "How do I use this?" in three steps, what each page is for, and the short tour again.
import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router';
import { RotateCcw } from 'lucide-react';
import { useUX } from '../uxText';
import { Card, Modal, PageHeader } from '../components/ui';

const TOUR_KEY = 'et_tour_done';
const TOUR_EVENT = 'et-tour';

export const replayTour = () => {
  try { localStorage.removeItem(TOUR_KEY); } catch { /* ignore */ }
  window.dispatchEvent(new Event(TOUR_EVENT));
};

/** Three short cards on the first visit; never again unless replayed from Help. */
export function FirstVisitTour() {
  const ux = useUX();
  const seen = () => { try { return localStorage.getItem(TOUR_KEY) === '1'; } catch { return true; } };
  const [open, setOpen] = useState(() => !seen());
  const [i, setI] = useState(0);
  useEffect(() => {
    const again = () => { setI(0); setOpen(true); };
    window.addEventListener(TOUR_EVENT, again);
    return () => window.removeEventListener(TOUR_EVENT, again);
  }, []);
  if (!open) return null;
  const done = () => { try { localStorage.setItem(TOUR_KEY, '1'); } catch { /* ignore */ } setOpen(false); };
  const steps = ux.helpSteps;
  const last = i === steps.length - 1;
  return (
    <Modal title={steps[i].title} onClose={done} size="sm"
      footer={<>
        <span className="tour-step muted small">{ux.tourStep(i + 1, steps.length)}</span>
        {!last && <button className="btn btn-ghost" onClick={done}>{ux.tourSkip}</button>}
        <button className="btn btn-primary" autoFocus onClick={() => (last ? done() : setI(i + 1))}>{last ? ux.tourDone : ux.tourNext}</button>
      </>}>
      <div className="tour-body">
        <span className="tour-n" aria-hidden>{i + 1}</span>
        <p>{steps[i].body}</p>
      </div>
    </Modal>
  );
}

export function HelpScreen() {
  const ux = useUX();
  const nav = useNavigate();
  return (
    <div className="page home-focus">
      <PageHeader title={ux.helpTitle} subtitle={ux.helpLead}
        actions={<button className="btn" onClick={() => { nav('/'); replayTour(); }}><RotateCcw size={15} /> {ux.helpReplay}</button>} />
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
