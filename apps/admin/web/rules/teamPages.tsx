// The editor of "which team sees which page" (Settings → Rules → Access; backend crm/team_pages.go). The default names
// the teams a page may be given to, so only those are offered.
import { TEAMS } from '../../shared/teams';
import { useT } from '../i18n';
import { TEAM_PAGES_WORDS, useTeamPagesText } from '../teamPagesText';
import type { RuleEditor } from './editors';

type Who = '' | 'all' | 'managers';
export type TeamPages = Record<string, Record<string, Who>>;

/** The page a team's own work is: it stays on its menu. Mirrors ownPage in crm/team_pages.go. */
const OWN: Record<string, string> = { customers: 'cc', kt: 'kt' };
const ORDER = Object.keys(TEAM_PAGES_WORDS.mn.pages);
const inOrder = (v: TeamPages) => ORDER.filter((p) => v[p]);

/** What was saved, with the default for what it leaves out: a page added to the dashboard later. */
export const fullPages = (saved: TeamPages, fallback: TeamPages): TeamPages =>
  Object.fromEntries(Object.entries(fallback).map(([page, teams]) => [page, { ...teams, ...saved[page] }]));

export const teamPages: RuleEditor = {
  wide: true,
  show: (value, lang) => {
    const w = TEAM_PAGES_WORDS[lang as 'mn'] || TEAM_PAGES_WORDS.en; const v = value as TeamPages;
    return <ul className="rule-lines">{inOrder(v).map((p) => {
      const on = TEAMS.filter((t) => v[p][t.id]);
      return <li key={p}><b>{w.pages[p][0]}</b> {on.map((t) => `${t.name[lang as 'mn'] || t.name.en}${v[p][t.id] === 'managers' ? ` (${w.managerTag})` : ''}`).join(' · ') || <span className="muted">{w.nobody}</span>}</li>;
    })}</ul>;
  },
  Form: ({ setting, value, onChange }) => {
    const w = useTeamPagesText(); const { lang } = useT();
    const v = fullPages(value as TeamPages, setting.default as TeamPages);
    const set = (page: string, team: string, who: Who) => onChange({ ...v, [page]: { ...v[page], [team]: who } });
    return (
      <div className="tp">
        {inOrder(v).map((p) => (
          <fieldset key={p} className="tp-page">
            <legend>{w.pages[p][0]}</legend>
            <p className="muted small">{w.pages[p][1]}</p>
            <div className="tp-teams">{TEAMS.filter((t) => t.id in v[p]).map((t) => {
              const who = v[p][t.id]; const own = OWN[p] === t.id;
              return (
                <div key={t.id} className={`tp-team ${who ? 'on' : ''}`}>
                  <label className="check"><input type="checkbox" checked={!!who} disabled={own} onChange={(e) => set(p, t.id, e.target.checked ? 'all' : '')} />{t.name[lang]}</label>
                  {own ? <span className="muted small">{w.always}</span> : who && (
                    <select aria-label={w.whoOf(t.name[lang])} value={who} onChange={(e) => set(p, t.id, e.target.value as Who)}><option value="all">{w.all}</option><option value="managers">{w.managers}</option></select>
                  )}
                </div>
              );
            })}</div>
          </fieldset>
        ))}
      </div>
    );
  },
};
