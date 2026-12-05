import { useEffect, useState } from 'react';
import { useSearchParams } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import { Search as SearchIcon } from 'lucide-react';
import { api } from '../api';
import { useT } from '../i18n';
import { useMe, type Row } from '../lib';
import { isManager } from '../../shared/perms';
import { WorkList, WorkRow } from '../components/WorkList';
import { Card, PageHeader, Skeleton, ErrorBox, EmptyState } from '../components/ui';

export function SearchScreen() {
  const { t } = useT();
  const me = useMe().data;
  const ownOnly = !!me && !isManager(me.persona) && me.teams.some((x) => x.kind === 'consultant');
  const [params, setParams] = useSearchParams();
  const q = params.get('q') || '';
  const [text, setText] = useState(q);
  useEffect(() => setText(q), [q]);
  const res = useQuery({ queryKey: ['search', q], enabled: q.length >= 2, queryFn: () => api.get<{ rows: Row[] }>(`/api/search?q=${encodeURIComponent(q)}`) });
  return (
    <div className="page page-narrow">
      <PageHeader title={t.search} />
      <form className="bigsearch" onSubmit={(e) => { e.preventDefault(); params.set('q', text.trim()); setParams(params); }}>
        <SearchIcon size={20} />
        <input autoFocus value={text} onChange={(e) => setText(e.target.value)} placeholder={t.searchPlaceholder} aria-label={t.search} />
        <button className="btn btn-primary">{t.search}</button>
      </form>
      {res.isLoading && <Skeleton lines={5} />}
      {res.error && <ErrorBox error={res.error} onRetry={() => res.refetch()} />}
      {q.length < 2 && <p className="muted search-hint">{t.searchHint}{ownOnly && <> {t.searchOwnHint}</>}</p>}
      {res.data && (
        <Card title={t.resultsFor(q)} count={res.data.rows.length} flush>
          <WorkList rows={res.data.rows} render={(r) => <WorkRow key={r.key} r={r} showPipeline />}
            empty={<EmptyState icon={<SearchIcon size={22} />} title={t.noResultsFor(q)}>{t.searchHint}{ownOnly && <> {t.searchOwnHint}</>}</EmptyState>} />
        </Card>
      )}
    </div>
  );
}
