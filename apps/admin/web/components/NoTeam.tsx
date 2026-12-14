import { useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { RefreshCw, UserX } from 'lucide-react';
import { useT } from '../i18n';
import { EmptyState } from './ui';
import type { Me } from '../lib';

/**
 * The home page of someone the dashboard has no team for. Students, queues and pages all come through a team, so
 * without one there is nothing to show; this says why and what to do instead of an empty page.
 * - An admin viewing as someone with no team: pick a team in View as (the strip above has Back to me).
 * - The API gave a team this page doesn't know: the page is older than the API, so reload it.
 * - Otherwise (most often a first Bitrix24 sign-in, which adds the person with no team): ask an admin, who sees
 *   them flagged under Тохиргоо → Ажилтнууд. Check again picks up the new team without signing in again.
 */
export function NoTeam({ me }: { me: Me }) {
  const { t } = useT();
  const qc = useQueryClient();
  const [checking, setChecking] = useState(false);
  const recheck = async () => {
    setChecking(true);
    try { await qc.invalidateQueries(); } finally { setChecking(false); }
  };
  if (me.persona.viewAs) {
    return <div className="page"><EmptyState icon={<UserX size={22} />} title={t.noTeamViewAs}>{t.noTeamViewAsText}</EmptyState></div>;
  }
  if (me.teams.length > 0) {
    return (
      <div className="page">
        <EmptyState icon={<RefreshCw size={22} />} title={t.teamUnknown}
          action={<button className="btn btn-primary" onClick={() => window.location.reload()}>{t.reload}</button>}>
          {t.teamUnknownText}
        </EmptyState>
      </div>
    );
  }
  const who = me.actual.email || me.actual.name;
  return (
    <div className="page">
      <EmptyState icon={<UserX size={22} />} title={t.noTeamTitle}
        action={<button className="btn" onClick={() => void recheck()} disabled={checking}><RefreshCw size={15} /> {t.checkAgain}</button>}>
        {t.noTeamText}{who && <> <b>{who}</b></>}
      </EmptyState>
    </div>
  );
}
