import { useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { Bell as BellIcon } from 'lucide-react';
import type { StudentActivity } from '@eduline/api';
import { api } from '../api';
import { activityText, activityWords, BELL_TABS, inTab, type BellTab } from '../activity';
import { useT } from '../i18n';
import { shortDate, toLocalInput } from '../lib';
import { countLabel } from './AppPanel';
import { Avatar, Popover } from './ui';

/** The bell in the top bar: what the person's students did in the app, unread first seen here. Opening it marks the
 *  list read; the dots stay until it closes, so the person can still tell what was new. The tabs group it by the kind of work, each with how many are new. */
export function Bell({ list, open: openLine }: { list: StudentActivity[]; open: (x: StudentActivity) => void }) {
  const { lang } = useT();
  const w = activityWords(lang);
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [fresh, setFresh] = useState<Set<string>>(new Set());
  const [tab, setTab] = useState<BellTab>('all');
  const isNew = (x: StudentActivity) => fresh.has(x.id) || x.unread;
  const shown = list.filter((x) => inTab(x, tab));
  const unread = list.filter((x) => x.unread);
  const show = (on: boolean) => {
    setOpen(on);
    if (on) setTab('all');
    if (!on || !unread.length) { if (on) setFresh(new Set()); return; }
    setFresh(new Set(unread.map((x) => x.id)));
    // The list is newest first
    void api.post('/api/activity/seen', { at: list[0].at }).then(() => qc.invalidateQueries({ queryKey: ['activity'] }), () => undefined);
  };
  return (
    <Popover open={open} setOpen={show} align="right" width={420}
      trigger={
        <button type="button" className="icon-btn bell" onClick={() => show(!open)} aria-label={w.open(unread.length)} title={w.title} aria-expanded={open}>
          <BellIcon size={20} aria-hidden />
          {unread.length > 0 && <span className="bell-count" aria-hidden>{countLabel(unread.length)}</span>}
        </button>
      }>
      <div className="menu-label">{w.title}</div>
      {list.length > 0 && (
        <div className="bell-tabs" role="tablist" aria-label={w.title}>
          {BELL_TABS.map((k) => {
            const n = list.filter((x) => isNew(x) && inTab(x, k)).length;
            return (
              <button key={k} type="button" role="tab" aria-selected={tab === k} className={tab === k ? 'on' : ''} onClick={() => setTab(k)}>
                {w.tabs[k]}{n > 0 && <span className="bell-tab-n">{countLabel(n)}</span>}
              </button>
            );
          })}
        </div>
      )}
      {!shown.length ? <p className="bell-none muted small">{list.length ? w.noneHere : w.none}</p> : (
        <ul className="bell-list">
          {shown.map((x) => (
            <li key={x.id}>
              <button type="button" className={`bell-row ${isNew(x) ? 'bell-new' : ''}`} onClick={() => { show(false); openLine(x); }}>
                <Avatar name={x.studentName || w.student} size={32} />
                <span className="bell-text"><b>{x.studentName || w.student}</b><span>{activityText(x, lang)}</span></span>
                <span className="bell-when">{shortDate(x.at, lang)}<br />{toLocalInput(x.at).slice(11)}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </Popover>
  );
}
