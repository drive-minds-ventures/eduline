// Settings → Automation: Bitrix24's robots run by our app (backend crm/bizproc.go), one switch per pipeline.
// The list stays short: a pipeline's stages and its last steps open only when the row is opened.
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ChevronDown, ChevronRight } from 'lucide-react';
import type { Automation, AutomationStep } from '@eduline/api';
import { api, qs } from '../api';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { nice } from '../../shared/text';
import { useAutomationText } from '../automationText';
import { Skeleton, ErrorBox, EmptyState, useToast, Card, Callout, Badge, Segmented } from '../components/ui';
import { useOpenRecord } from '../components/RecordView';

type Mode = 'off' | 'preview' | 'on';
type Pipeline = Automation['pipelines'][number];

export function AutomationScreen() {
  const a = useAutomationText();
  const q = useQuery({ queryKey: ['automation'], queryFn: () => api.get<Automation>('/api/automation') });
  const [open, setOpen] = useState<string | null>(null);
  if (q.isLoading) return <Skeleton lines={6} />;
  if (q.error) return <ErrorBox error={q.error} onRetry={() => q.refetch()} />;
  const { engine, pipelines } = q.data!;
  return (
    <div className="stack-lg">
      <p className="page-sub">{a.intro}</p>
      {engine === '' && <Callout tone="warning">{a.engineOff}</Callout>}
      {engine === 'test' && <Callout>{a.engineTest}</Callout>}
      <Card flush>
        <ul className="wlist">
          {pipelines.map((p) => <PipelineRow key={p.pipeline} p={p} canOn={engine === 'all'} open={open === p.pipeline} onToggle={() => setOpen(open === p.pipeline ? null : p.pipeline)} />)}
        </ul>
      </Card>
    </div>
  );
}

function PipelineRow({ p, canOn, open, onToggle }: { p: Pipeline; canOn: boolean; open: boolean; onToggle: () => void }) {
  const a = useAutomationText();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const here = p.stages.filter((s) => s.runsHere).length;
  const sw = useMutation({
    mutationFn: (mode: Mode) => api.put<{ mode: string }>(`/api/automation/${encodeURIComponent(p.pipeline)}`, { mode }),
    onSuccess: () => { toast(a.switched); qc.invalidateQueries({ queryKey: ['automation'] }); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const pick = (mode: Mode) => {
    if (mode === p.mode) return;
    if (mode === 'on' && !window.confirm(a.confirmOn(nice(p.name)))) return;
    sw.mutate(mode);
  };
  const hint = p.mode === 'on' ? a.onHint : p.mode === 'preview' ? a.previewHint : a.offHint;
  return (
    <li className="automation-row">
      <div className="wrow">
        <button type="button" className="icon-btn" onClick={onToggle} aria-expanded={open} aria-label={nice(p.name)}>
          {open ? <ChevronDown size={18} /> : <ChevronRight size={18} />}
        </button>
        <div className="wrow-who">
          <button type="button" className="wrow-name" onClick={onToggle}>{nice(p.name)}</button>
          <div className="wrow-sub muted small">
            {a.stagesHere(here, p.stages.length)}
            {(p.lastWeek.done || p.lastWeek.would || p.lastWeek.failed) ? ` · ${a.lastWeek(p.lastWeek.done || 0, p.lastWeek.would || 0, p.lastWeek.failed || 0)}` : ''}
          </div>
        </div>
        <div className="wrow-stage" title={hint}>
          {here === 0 ? <Badge>{a.stays}</Badge> : (
            <Segmented<Mode> size="sm" value={p.mode} onChange={pick}
              options={[{ value: 'off' as Mode, label: a.off, title: a.offHint }, { value: 'preview' as Mode, label: a.preview, title: a.previewHint },
                ...(canOn || p.mode === 'on' ? [{ value: 'on' as Mode, label: a.on, title: a.onHint }] : [])]} />
          )}
        </div>
      </div>
      {open && (
        <div className="automation-detail stack">
          <p className="muted small">{hint}{p.since && p.changedBy ? ` ${a.since(p.changedBy, shortDate(p.since, lang))}` : ''}</p>
          <table className="table">
            <tbody>
              {p.stages.map((s) => (
                <tr key={s.templateId}>
                  <td>{nice(s.stageName || s.stage)}</td>
                  <td className="muted small">{a.steps(s.steps)}</td>
                  <td>{s.runsHere ? <Badge tone="success">{a.runsHere}</Badge> : <><Badge>{a.stays}</Badge> <span className="muted small">{s.stays.join('; ')}</span></>}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {p.mode !== 'off' && <RecentSteps pipeline={p.pipeline} />}
        </div>
      )}
    </li>
  );
}

function RecentSteps({ pipeline }: { pipeline: string }) {
  const a = useAutomationText();
  const { lang } = useT();
  const openRec = useOpenRecord();
  const q = useQuery({ queryKey: ['automation-log', pipeline], queryFn: () => api.get<AutomationStep[]>(`/api/automation/log${qs({ pipeline })}`), refetchInterval: 60_000 });
  if (q.isLoading) return <Skeleton lines={3} />;
  if (q.error) return <ErrorBox error={q.error} />;
  if (!q.data!.length) return <EmptyState title={a.noSteps} />;
  const tone = (s: string) => (s === 'failed' ? 'danger' : s === 'done' ? 'success' : s === 'waiting' ? 'warning' : 'neutral') as 'danger' | 'success' | 'warning' | 'neutral';
  return (
    <Card title={a.recent} flush>
      <table className="table">
        <thead><tr><th>{a.when}</th><th>{a.record}</th><th>{a.status}</th><th>{a.step}</th></tr></thead>
        <tbody>
          {q.data!.map((x) => (
            <tr key={`${x.at}:${x.step}:${x.itemId}`}>
              <td className="nowrap">{shortDate(x.at, lang)} {x.at.slice(11, 16)}</td>
              <td><button className="link-btn" onClick={() => openRec({ entityTypeId: x.entityTypeId, id: x.itemId })}>{x.title || `#${x.itemId}`}</button></td>
              <td><Badge tone={tone(x.status)}>{a.statuses[x.status] || x.status}</Badge></td>
              <td className="small">{x.status === 'waiting' && x.dueAt ? `→ ${shortDate(x.dueAt, lang)} ${x.dueAt.slice(11, 16)}` : x.note}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Card>
  );
}
