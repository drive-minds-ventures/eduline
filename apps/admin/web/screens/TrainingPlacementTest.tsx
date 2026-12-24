// Automated Placement Test Builder (inside /training/setup?sub=placement-test).
import { useEffect, useMemo, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  ArrowDown, ArrowUp, ChevronDown, ChevronRight, Copy, Eye, ImagePlus, Plus, Trash2, Upload, Volume2, X,
} from 'lucide-react';
import { api } from '../api';
import { useAppT } from '../appText';
import { useTrainingError, useTrainingT } from '../trainingText';
import { Badge, Callout, Card, EmptyState, Modal, Skeleton, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { TrainingConfirmModal } from '../components/TrainingConfirm';
import { autoFillPlacementBands, validatePlacementBands, validatePlacementDraft } from './trainingHelpers';
import type {
  AdminPlacementTest,
  PlacementTestBand,
  PlacementTestDraft,
  PlacementTestOption,
  PlacementTestQuestion,
  TrainingCourse,
  TrainingOverview,
} from '../../shared/appapi';

const IMAGE_MAX = 5 * 1024 * 1024;
const AUDIO_MAX = 10 * 1024 * 1024;

function newUUID(): string {
  return typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
    ? crypto.randomUUID()
    : 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
        const r = (Math.random() * 16) | 0;
        return (c === 'x' ? r : (r & 0x3) | 0x8).toString(16);
      });
}

function makeEmptyOption(isCorrect = false): PlacementTestOption {
  return { id: newUUID(), text: '', imageKey: null, imageUrl: null, isCorrect };
}

function makeEmptyQuestion(defaultCourseId?: string): PlacementTestQuestion {
  return {
    id: newUUID(),
    prompt: '',
    passage: '',
    points: 1,
    targetCourseId: defaultCourseId || null,
    imageKey: null,
    imageUrl: null,
    imageAlt: '',
    audioKey: null,
    audioUrl: null,
    maxAudioPlays: null,
    options: [makeEmptyOption(false), makeEmptyOption(false)],
  };
}

function stripUrls(draft: PlacementTestDraft) {
  return {
    title: draft.title,
    description: draft.description,
    timeLimitMinutes:
      draft.timeLimitMinutes != null && Number.isFinite(draft.timeLimitMinutes)
        ? Math.max(1, Math.min(180, Math.trunc(draft.timeLimitMinutes)))
        : null,
    scoringMode: 'score_bands' as const,
    questions: draft.questions.map((q) => ({
      id: q.id,
      prompt: q.prompt,
      passage: q.passage || '',
      points: Math.max(1, Math.min(100, Math.trunc(Number(q.points) || 1))),
      targetCourseId: q.targetCourseId || null,
      imageKey: q.imageKey || null,
      imageAlt: q.imageAlt || '',
      audioKey: q.audioKey || null,
      maxAudioPlays: q.maxAudioPlays ?? null,
      options: q.options.map((o) => ({
        id: o.id,
        text: o.text,
        imageKey: o.imageKey || null,
        isCorrect: o.isCorrect,
      })),
    })),
    bands: draft.bands.map((b) => ({
      minScore: Math.max(0, Math.trunc(Number(b.minScore) || 0)),
      maxScore: Math.max(0, Math.trunc(Number(b.maxScore) || 0)),
      courseId: b.courseId,
    })),
  };
}

function courseLabel(c: Pick<TrainingCourse, 'levelCode' | 'title'>): string {
  return c.levelCode ? `${c.levelCode} · ${c.title}` : c.title;
}

function renderInactiveFallbackOption(
  selectedId: string | null | undefined,
  activeCourses: TrainingCourse[],
  allCourses: TrainingCourse[],
  inactiveSuffix: string,
) {
  if (!selectedId || activeCourses.some((c) => c.id === selectedId)) return null;
  const known = allCourses.find((c) => c.id === selectedId);
  return (
    <option value={selectedId}>
      {known ? `${courseLabel(known)} (${inactiveSuffix})` : `${inactiveSuffix}`}
    </option>
  );
}

/** Accessible button wrapper around a visually-hidden file input so keyboard users can tab to upload. */
function FileUploadButton({
  accept,
  disabled,
  label,
  ariaLabel,
  className,
  icon,
  onFile,
}: {
  accept: string;
  disabled: boolean;
  label?: string;
  ariaLabel: string;
  className: string;
  icon: React.ReactNode;
  onFile: (file: File | undefined) => void;
}) {
  const inputRef = useRef<HTMLInputElement | null>(null);
  return (
    <>
      <input
        ref={inputRef}
        type="file"
        accept={accept}
        className="sr-only"
        tabIndex={-1}
        disabled={disabled}
        onChange={(e) => {
          onFile(e.target.files?.[0]);
          e.target.value = '';
        }}
      />
      <button
        type="button"
        className={className}
        disabled={disabled}
        aria-label={ariaLabel}
        title={label || ariaLabel}
        onClick={() => inputRef.current?.click()}
      >
        {icon}
        {label ? <> {label}</> : null}
      </button>
    </>
  );
}

export function PlacementTestTab({
  canManage,
  onDirtyChange,
}: {
  canManage: boolean;
  onDirtyChange?: (dirty: boolean) => void;
}) {
  const tr = useTrainingT();
  const pt = tr.placementTest;
  const a = useAppT();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();

  const testQ = useQuery({
    queryKey: ['training', 'placement-test'],
    queryFn: () => api.get<AdminPlacementTest>('/api/app/training/placement-test'),
  });
  const coursesQ = useQuery({
    queryKey: ['training', 'courses'],
    queryFn: () => api.get<TrainingOverview>('/api/app/training/courses'),
  });

  const [draft, setDraft] = useState<PlacementTestDraft | null>(null);
  const [beginnerCourseId, setBeginnerCourseId] = useState<string | null>(null);
  const [dirty, setDirty] = useState(false);
  const [uploadingKey, setUploadingKey] = useState<string | null>(null);
  const [showPreview, setShowPreview] = useState(false);
  const [confirmPublish, setConfirmPublish] = useState(false);
  const [confirmDeleteQ, setConfirmDeleteQ] = useState<{ id: string; index: number } | null>(null);
  const [expandedIds, setExpandedIds] = useState<Set<string>>(() => new Set());
  const [publishErrMsg, setPublishErrMsg] = useState<string | null>(null);
  const questionRefs = useRef<Map<string, HTMLDivElement>>(new Map());
  const blobUrlsRef = useRef<Set<string>>(new Set());
  const isMountedRef = useRef(true);

  const serverData = testQ.data;
  const allCourses = useMemo(() => coursesQ.data?.items || [], [coursesQ.data]);
  const activeCourses = useMemo(() => allCourses.filter((c) => c.active), [allCourses]);
  const activeCourseIds = useMemo(() => new Set(activeCourses.map((c) => c.id)), [activeCourses]);

  useEffect(() => {
    isMountedRef.current = true;
    const urls = blobUrlsRef.current;
    return () => {
      isMountedRef.current = false;
      for (const u of urls) {
        URL.revokeObjectURL(u);
      }
      urls.clear();
    };
  }, []);

  // Reconcile tracked blob: URLs against the current draft so duplicated questions never revoke a
  // shared preview and state updaters stay completely pure under React StrictMode.
  useEffect(() => {
    if (!draft) return;
    const live = new Set<string>();
    for (const q of draft.questions) {
      if (q.imageUrl?.startsWith('blob:')) live.add(q.imageUrl);
      if (q.audioUrl?.startsWith('blob:')) live.add(q.audioUrl);
      for (const o of q.options) {
        if (o.imageUrl?.startsWith('blob:')) live.add(o.imageUrl);
      }
    }
    for (const u of Array.from(blobUrlsRef.current)) {
      if (!live.has(u)) {
        URL.revokeObjectURL(u);
        blobUrlsRef.current.delete(u);
      }
    }
  }, [draft]);

  useEffect(() => {
    onDirtyChange?.(dirty);
  }, [dirty, onDirtyChange]);

  useEffect(() => () => onDirtyChange?.(false), [onDirtyChange]);

  useEffect(() => {
    if (!dirty) return;
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = '';
    };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [dirty]);

  useEffect(() => {
    if (serverData && !dirty) {
      setDraft(serverData.draft);
      setBeginnerCourseId(serverData.beginnerCourseId ?? null);
    }
  }, [serverData, dirty]);

  const patchConfigMut = useMutation({
    mutationFn: (body: { active?: boolean; beginnerCourseId?: string | null }) =>
      api.patch<AdminPlacementTest>('/api/app/training/placement-test', body),
    onSuccess: (res) => {
      qc.setQueryData(['training', 'placement-test'], res);
      toast(a.saved);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const saveDraftMut = useMutation({
    mutationFn: ({ d, beginner }: { d: PlacementTestDraft; beginner: string | null }) =>
      api.put<AdminPlacementTest>('/api/app/training/placement-test/draft', { ...stripUrls(d), beginnerCourseId: beginner }),
    onSuccess: (res) => {
      setDraft(res.draft);
      setBeginnerCourseId(res.beginnerCourseId ?? null);
      setDirty(false);
      setPublishErrMsg(null);
      qc.setQueryData(['training', 'placement-test'], res);
      toast(pt.draftSaved);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const publishMut = useMutation({
    mutationFn: ({ d, beginner }: { d: PlacementTestDraft; beginner: string | null }) =>
      api.post<AdminPlacementTest>('/api/app/training/placement-test/publish', { draft: stripUrls(d), beginnerCourseId: beginner }),
    onSuccess: (res) => {
      setDraft(res.draft);
      setBeginnerCourseId(res.beginnerCourseId ?? null);
      setDirty(false);
      setPublishErrMsg(null);
      qc.setQueryData(['training', 'placement-test'], res);
      toast(pt.publishedOk(res.publishedVersion || 1));
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  if (testQ.error) return <AppError error={testQ.error} onRetry={() => testQ.refetch()} />;
  if (coursesQ.error) return <AppError error={coursesQ.error} onRetry={() => coursesQ.refetch()} />;
  if (testQ.isLoading || coursesQ.isLoading || !draft) return <Skeleton lines={6} />;

  const maxScore = draft.questions.reduce((sum, q) => sum + (Number(q.points) || 0), 0);
  const bandCheck = validatePlacementBands(draft.bands, maxScore, activeCourseIds);
  const tooManyBandsForAutoFill = maxScore > 0 && draft.bands.length > maxScore + 1;
  const busy = saveDraftMut.isPending || publishMut.isPending || patchConfigMut.isPending || !!uploadingKey;

  const focusQuestion = (questionId: string) => {
    setExpandedIds((cur) => {
      const next = new Set(cur);
      next.add(questionId);
      return next;
    });
    window.setTimeout(() => {
      questionRefs.current.get(questionId)?.scrollIntoView({ behavior: 'smooth', block: 'center' });
    }, 60);
  };

  const toggleExpanded = (questionId: string) => {
    setExpandedIds((cur) => {
      const next = new Set(cur);
      if (next.has(questionId)) next.delete(questionId);
      else next.add(questionId);
      return next;
    });
  };

  const updateDraft = (updater: (cur: PlacementTestDraft) => PlacementTestDraft) => {
    setDraft((cur) => (cur ? updater(cur) : cur));
    setDirty(true);
    setPublishErrMsg(null);
  };

  const updateQuestionById = (questionId: string, updater: (q: PlacementTestQuestion) => PlacementTestQuestion) =>
    updateDraft((cur) => ({
      ...cur,
      questions: cur.questions.map((q) => (q.id === questionId ? updater(q) : q)),
    }));

  const updateQuestion = (questionId: string, patch: Partial<PlacementTestQuestion>) =>
    updateQuestionById(questionId, (q) => ({ ...q, ...patch }));

  const moveQuestion = (idx: number, dir: -1 | 1) =>
    updateDraft((cur) => {
      const target = idx + dir;
      if (target < 0 || target >= cur.questions.length) return cur;
      const next = [...cur.questions];
      [next[idx], next[target]] = [next[target], next[idx]];
      return { ...cur, questions: next };
    });

  const duplicateQuestion = (idx: number) => {
    const src = draft.questions[idx];
    const copy: PlacementTestQuestion = {
      ...src,
      id: newUUID(),
      options: src.options.map((o) => ({ ...o, id: newUUID() })),
    };
    updateDraft((cur) => {
      const next = [...cur.questions];
      next.splice(idx + 1, 0, copy);
      return { ...cur, questions: next };
    });
    focusQuestion(copy.id);
  };

  const addQuestion = () => {
    const created = makeEmptyQuestion();
    updateDraft((cur) => ({ ...cur, questions: [...cur.questions, created] }));
    focusQuestion(created.id);
  };

  const removeQuestion = (questionId: string) =>
    updateDraft((cur) => ({
      ...cur,
      questions: cur.questions.filter((q) => q.id !== questionId),
    }));

  const requestDeleteQuestion = (q: PlacementTestQuestion, idx: number) => {
    const hasContent = Boolean(
      q.prompt.trim() || q.passage?.trim() || q.imageKey || q.audioKey
      || q.options.some((o) => o.text.trim() || o.imageKey),
    );
    if (!hasContent) {
      removeQuestion(q.id);
      return;
    }
    setConfirmDeleteQ({ id: q.id, index: idx });
  };

  const handleUpload = async (
    slot: string,
    file: File | undefined,
    kind: 'image' | 'audio',
    onDone: (key: string, previewUrl: string) => void,
  ) => {
    if (!file) return;
    const max = kind === 'image' ? IMAGE_MAX : AUDIO_MAX;
    if (file.size > max) {
      toast(kind === 'image' ? pt.imageTooLarge : pt.audioTooLarge, 'error');
      return;
    }
    setUploadingKey(slot);
    try {
      const up = await api.post<{ key: string; url: string }>('/api/app/training/placement-test/uploads', {
        filename: file.name,
        kind,
        sizeBytes: file.size,
      });
      const res = await fetch(up.url, {
        method: 'PUT',
        body: file,
        headers: { 'content-type': file.type || 'application/octet-stream' },
      });
      if (!res.ok) {
        toast(pt.uploadFailed(res.status), 'error');
        return;
      }
      if (!isMountedRef.current) return;
      const previewUrl = URL.createObjectURL(file);
      blobUrlsRef.current.add(previewUrl);
      onDone(up.key, previewUrl);
    } catch (e) {
      toast(errText(e), 'error');
    } finally {
      setUploadingKey(null);
    }
  };

  const updateBand = (idx: number, patch: Partial<PlacementTestBand>) =>
    updateDraft((cur) => ({
      ...cur,
      bands: cur.bands.map((b, i) => (i === idx ? { ...b, ...patch } : b)),
    }));

  const triggerPublish = () => {
    const issue = validatePlacementDraft(draft, activeCourseIds);
    if (issue) {
      const n = (issue.questionIndex ?? 0) + 1;
      let msg = pt.draftInvalid.band_invalid;
      if (issue.code === 'band_invalid') {
        msg = pt.bandErrors[issue.bandReason || 'empty'] || pt.bandsHint;
      } else if (issue.code === 'missing_title' || issue.code === 'no_questions') {
        msg = pt.draftInvalid[issue.code];
      } else {
        msg = pt.draftInvalid[issue.code](n);
      }
      setPublishErrMsg(msg);
      toast(msg, 'error');
      if (issue.questionIndex != null && draft.questions[issue.questionIndex]) {
        focusQuestion(draft.questions[issue.questionIndex].id);
      }
      return;
    }
    setPublishErrMsg(null);
    if (serverData?.publishedVersion) setConfirmPublish(true);
    else publishMut.mutate({ d: draft, beginner: beginnerCourseId });
  };

  return (
    <div className="stack">
      {/* Header status & actions */}
      <div className="xbar" style={{ flexWrap: 'wrap', gap: 10 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
          <Badge tone={serverData?.active ? 'success' : 'neutral'}>
            {serverData?.active ? pt.statusActive : pt.statusPaused}
          </Badge>
          {serverData?.publishedVersion != null ? (
            <span className="xtag">v{serverData.publishedVersion}</span>
          ) : (
            <span className="xtag">{pt.neverPublished}</span>
          )}
          {dirty && <Badge tone="warning">{pt.unsavedChanges}</Badge>}
          {serverData && serverData.stats.submittedAttempts > 0 && (
            <span className="muted small">
              {pt.statsLine(serverData.stats.submittedAttempts, serverData.stats.avgScore)}
            </span>
          )}
        </div>
        <div className="row-actions" style={{ flexWrap: 'wrap' }}>
          <button
            type="button"
            className="btn btn-sm"
            disabled={draft.questions.length === 0}
            onClick={() => setShowPreview(true)}
          >
            <Eye size={14} aria-hidden="true" /> {pt.previewBtn}
          </button>
          {canManage && (
            <>
              <button
                type="button"
                className="btn btn-sm"
                disabled={!serverData?.publishedVersion || busy}
                onClick={() => patchConfigMut.mutate({ active: !serverData?.active })}
              >
                {serverData?.active ? pt.pauseBtn : pt.activateBtn}
              </button>
              <button
                type="button"
                className="btn btn-sm"
                disabled={busy}
                onClick={() => saveDraftMut.mutate({ d: draft, beginner: beginnerCourseId })}
              >
                {pt.saveDraftBtn}
              </button>
              <button
                type="button"
                className="btn btn-primary btn-sm"
                disabled={busy}
                onClick={triggerPublish}
              >
                <Upload size={14} aria-hidden="true" /> {pt.publishBtn}
              </button>
            </>
          )}
        </div>
      </div>

      {!canManage && <Callout tone="info">{pt.readOnlyNote}</Callout>}
      {publishErrMsg && <Callout tone="danger">{publishErrMsg}</Callout>}

      {/* Settings card */}
      <Card title={pt.settingsTitle}>
        <div className="stack">
          <div className="tr-grid-2">
            <label className="form-row">
              <span className="form-label">{pt.testTitle} *</span>
              <input
                className="input"
                value={draft.title}
                disabled={!canManage}
                placeholder={pt.testTitlePh}
                onChange={(e) => updateDraft((cur) => ({ ...cur, title: e.target.value }))}
              />
            </label>
            <label className="form-row">
              <span className="form-label">{pt.beginnerCourseLabel}</span>
              <select
                className="input"
                disabled={!canManage}
                value={beginnerCourseId || ''}
                onChange={(e) => {
                  setBeginnerCourseId(e.target.value || null);
                  setDirty(true);
                }}
              >
                <option value="">{pt.beginnerCourseAuto}</option>
                {renderInactiveFallbackOption(beginnerCourseId, activeCourses, allCourses, pt.inactiveCourseTag)}
                {activeCourses.map((c) => (
                  <option key={c.id} value={c.id}>{courseLabel(c)}</option>
                ))}
              </select>
            </label>
          </div>
          <div className="tr-grid-2">
            <label className="form-row">
              <span className="form-label">{pt.testDesc}</span>
              <textarea
                className="input"
                rows={2}
                disabled={!canManage}
                value={draft.description}
                placeholder={pt.testDescPh}
                onChange={(e) => updateDraft((cur) => ({ ...cur, description: e.target.value }))}
              />
            </label>
            <label className="form-row">
              <span className="form-label">{pt.timeLimitLabel}</span>
              <input
                className="input"
                type="number"
                min={1}
                max={180}
                step={1}
                disabled={!canManage}
                value={draft.timeLimitMinutes ?? ''}
                placeholder={pt.timeLimitPh}
                onChange={(e) => {
                  const raw = e.target.value.trim();
                  if (!raw) {
                    updateDraft((cur) => ({ ...cur, timeLimitMinutes: null }));
                    return;
                  }
                  const n = parseInt(raw, 10);
                  if (!Number.isNaN(n)) {
                    updateDraft((cur) => ({ ...cur, timeLimitMinutes: Math.max(1, Math.min(180, n)) }));
                  }
                }}
              />
            </label>
          </div>
        </div>
      </Card>

      {/* Score bands card */}
      <Card title={`${pt.bandsTitle} (${pt.totalPoints(maxScore)})`}>
        <div className="stack">
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 8 }}>
            <small className="muted">
              {tooManyBandsForAutoFill ? pt.autoFillTooManyBands : pt.bandsHint}
            </small>
            {canManage && (
              <div className="row-actions">
                <button
                  type="button"
                  className="btn btn-sm"
                  disabled={draft.bands.length === 0 || maxScore <= 0 || tooManyBandsForAutoFill}
                  onClick={() => updateDraft((cur) => ({ ...cur, bands: autoFillPlacementBands(cur.bands, maxScore) }))}
                >
                  {pt.autoFillBands}
                </button>
                <button
                  type="button"
                  className="btn btn-sm"
                  onClick={() => {
                    const last = draft.bands[draft.bands.length - 1];
                    const nextMin = last ? last.maxScore + 1 : 0;
                    const fallbackCourse = activeCourses[Math.min(draft.bands.length, activeCourses.length - 1)]?.id || '';
                    updateDraft((cur) => ({
                      ...cur,
                      bands: [...cur.bands, { minScore: nextMin, maxScore: Math.max(nextMin, maxScore), courseId: fallbackCourse }],
                    }));
                  }}
                >
                  <Plus size={14} aria-hidden="true" /> {pt.addBand}
                </button>
              </div>
            )}
          </div>
          {!bandCheck.ok && draft.questions.length > 0 && (
            <Callout tone="warning">{pt.bandErrors[bandCheck.reason || 'empty'] || pt.bandsHint}</Callout>
          )}
          {draft.bands.length === 0 ? (
            <p className="muted small" style={{ margin: 0 }}>{pt.noBands}</p>
          ) : (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
              {draft.bands.map((b, idx) => (
                <div
                  key={idx}
                  style={{ display: 'grid', gridTemplateColumns: '90px 18px 90px minmax(180px, 1fr) auto', gap: 8, alignItems: 'center' }}
                >
                  <input
                    className="input"
                    type="number"
                    min={0}
                    step={1}
                    disabled={!canManage}
                    aria-label={pt.minScore}
                    value={b.minScore < 0 ? '' : b.minScore}
                    onChange={(e) => {
                      const raw = e.target.value.trim();
                      if (!raw) {
                        updateBand(idx, { minScore: -1 });
                        return;
                      }
                      const n = parseInt(raw, 10);
                      if (!Number.isNaN(n)) updateBand(idx, { minScore: Math.max(0, n) });
                    }}
                    onBlur={() => {
                      if (b.minScore < 0) updateBand(idx, { minScore: 0 });
                    }}
                  />
                  <span className="muted" style={{ textAlign: 'center' }}>–</span>
                  <input
                    className="input"
                    type="number"
                    min={0}
                    step={1}
                    disabled={!canManage}
                    aria-label={pt.maxScore}
                    value={b.maxScore < 0 ? '' : b.maxScore}
                    onChange={(e) => {
                      const raw = e.target.value.trim();
                      if (!raw) {
                        updateBand(idx, { maxScore: -1 });
                        return;
                      }
                      const n = parseInt(raw, 10);
                      if (!Number.isNaN(n)) updateBand(idx, { maxScore: Math.max(0, n) });
                    }}
                    onBlur={() => {
                      if (b.maxScore < 0) updateBand(idx, { maxScore: 0 });
                    }}
                  />
                  <select
                    className="input"
                    disabled={!canManage}
                    aria-label={pt.bandsTitle}
                    value={b.courseId}
                    onChange={(e) => updateBand(idx, { courseId: e.target.value })}
                  >
                    <option value="">{tr.pickCourse}</option>
                    {renderInactiveFallbackOption(b.courseId, activeCourses, allCourses, pt.inactiveCourseTag)}
                    {activeCourses.map((c) => (
                      <option key={c.id} value={c.id}>{courseLabel(c)}</option>
                    ))}
                  </select>
                  {canManage ? (
                    <button
                      type="button"
                      className="btn btn-ghost btn-sm"
                      aria-label={tr.removeStep}
                      onClick={() => updateDraft((cur) => ({ ...cur, bands: cur.bands.filter((_, i) => i !== idx) }))}
                    >
                      <Trash2 size={14} aria-hidden="true" />
                    </button>
                  ) : <span />}
                </div>
              ))}
            </div>
          )}
        </div>
      </Card>

      {/* Questions list */}
      <div className="xbar">
        <h3 style={{ margin: 0 }}>{pt.questionsTitle(draft.questions.length)}</h3>
        {canManage && (
          <button
            type="button"
            className="btn btn-primary btn-sm"
            disabled={draft.questions.length >= 100}
            onClick={addQuestion}
          >
            <Plus size={14} aria-hidden="true" /> {pt.addQuestion}
          </button>
        )}
      </div>

      {draft.questions.length === 0 ? (
        <EmptyState title={pt.noQuestions} />
      ) : (
        <div className="stack">
          {draft.questions.map((q, qi) => {
            const isOpen = expandedIds.has(q.id);
            const courseCode = q.targetCourseId ? (allCourses.find((c) => c.id === q.targetCourseId)?.levelCode || '') : '';
            const summaryText = q.prompt.trim() || (q.passage || '').trim() || pt.emptyQuestionSummary;
            return (
            <div
              key={q.id}
              ref={(el) => {
                if (el) questionRefs.current.set(q.id, el);
                else questionRefs.current.delete(q.id);
              }}
            >
            <Card>
              <div className="stack">
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                  <button
                    type="button"
                    aria-expanded={isOpen}
                    onClick={() => toggleExpanded(q.id)}
                    style={{
                      display: 'flex', alignItems: 'center', gap: 8, flex: 1, minWidth: 0,
                      background: 'none', border: 0, padding: 0, cursor: 'pointer', textAlign: 'left', color: 'inherit',
                    }}
                  >
                    {isOpen ? <ChevronDown size={15} aria-hidden="true" /> : <ChevronRight size={15} aria-hidden="true" />}
                    <Badge tone="brand">#{qi + 1}</Badge>
                    <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', fontWeight: 600, fontSize: 13 }}>
                      {summaryText}
                    </span>
                    {courseCode && <Badge tone="neutral">{courseCode}</Badge>}
                    <span className="muted small" style={{ whiteSpace: 'nowrap' }}>{q.points} {pt.points.toLowerCase()}</span>
                    {q.imageUrl && <Badge tone="info">{pt.imageTag}</Badge>}
                    {q.audioUrl && <Badge tone="info">{pt.audioTag}</Badge>}
                  </button>
                  {canManage && (
                    <span className="row-actions">
                      <button type="button" className="btn btn-ghost btn-sm" disabled={qi === 0} onClick={() => moveQuestion(qi, -1)} aria-label={tr.moveUp}>
                        <ArrowUp size={13} aria-hidden="true" />
                      </button>
                      <button type="button" className="btn btn-ghost btn-sm" disabled={qi === draft.questions.length - 1} onClick={() => moveQuestion(qi, 1)} aria-label={tr.moveDown}>
                        <ArrowDown size={13} aria-hidden="true" />
                      </button>
                      <button type="button" className="btn btn-ghost btn-sm" onClick={() => duplicateQuestion(qi)} aria-label={pt.duplicate}>
                        <Copy size={13} aria-hidden="true" />
                      </button>
                      <button type="button" className="btn btn-ghost btn-sm" onClick={() => requestDeleteQuestion(q, qi)} aria-label={tr.removeStep}>
                        <Trash2 size={13} aria-hidden="true" />
                      </button>
                    </span>
                  )}
                </div>

                {isOpen && (
                <>
                <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                  <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 13 }}>
                    <span className="muted">{pt.points}:</span>
                    <input
                      className="input"
                      type="number"
                      min={1}
                      max={100}
                      step={1}
                      disabled={!canManage}
                      style={{ width: 68 }}
                      value={q.points === 0 ? '' : q.points}
                      onChange={(e) => {
                        const raw = e.target.value.trim();
                        if (!raw) {
                          updateQuestion(q.id, { points: 0 });
                          return;
                        }
                        const n = parseInt(raw, 10);
                        if (!Number.isNaN(n)) {
                          updateQuestion(q.id, { points: Math.max(1, Math.min(100, n)) });
                        }
                      }}
                      onBlur={() => {
                        if (!q.points || q.points < 1) updateQuestion(q.id, { points: 1 });
                      }}
                    />
                  </label>
                  <select
                    className="input"
                    style={{ width: 'auto', minWidth: 130 }}
                    disabled={!canManage}
                    aria-label={pt.levelTagNone}
                    value={q.targetCourseId || ''}
                    onChange={(e) => updateQuestion(q.id, { targetCourseId: e.target.value || null })}
                  >
                    <option value="">{pt.levelTagNone}</option>
                    {renderInactiveFallbackOption(q.targetCourseId, activeCourses, allCourses, pt.inactiveCourseTag)}
                    {activeCourses.map((c) => (
                      <option key={c.id} value={c.id}>{c.levelCode || c.title}</option>
                    ))}
                  </select>
                </div>

                <label className="form-row">
                  <span className="form-label">{pt.prompt}</span>
                  <input
                    className="input"
                    disabled={!canManage}
                    value={q.prompt}
                    placeholder={pt.promptPh}
                    onChange={(e) => updateQuestion(q.id, { prompt: e.target.value })}
                  />
                </label>

                <label className="form-row">
                  <span className="form-label">{pt.passage}</span>
                  <textarea
                    className="input"
                    rows={2}
                    disabled={!canManage}
                    value={q.passage || ''}
                    placeholder={pt.passagePh}
                    onChange={(e) => updateQuestion(q.id, { passage: e.target.value })}
                  />
                </label>

                {/* Question media: Image & Audio */}
                <div className="tr-grid-2">
                  <div style={{ padding: 10, border: '1px solid var(--border)', borderRadius: 8, display: 'flex', flexDirection: 'column', gap: 8 }}>
                    <span className="form-label" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                      <ImagePlus size={14} aria-hidden="true" /> {pt.imageLabel}
                    </span>
                    {q.imageUrl ? (
                      <div className="stack-sm">
                        <img src={q.imageUrl} alt={q.imageAlt || ''} style={{ maxHeight: 160, objectFit: 'contain', borderRadius: 6, background: 'var(--surface-2)' }} />
                        <input
                          className="input"
                          disabled={!canManage}
                          aria-label={pt.imageAltPh}
                          placeholder={pt.imageAltPh}
                          value={q.imageAlt || ''}
                          onChange={(e) => updateQuestion(q.id, { imageAlt: e.target.value })}
                        />
                        {canManage && (
                          <button
                            type="button"
                            className="btn btn-ghost btn-sm"
                            onClick={() => updateQuestion(q.id, { imageKey: null, imageUrl: null, imageAlt: '' })}
                          >
                            <X size={13} aria-hidden="true" /> {pt.removeMedia}
                          </button>
                        )}
                      </div>
                    ) : canManage ? (
                      <div style={{ alignSelf: 'flex-start' }}>
                        <FileUploadButton
                          accept="image/jpeg,image/png,image/webp"
                          disabled={!!uploadingKey}
                          className="btn btn-sm"
                          ariaLabel={pt.uploadImage}
                          label={uploadingKey === `${q.id}:img` ? pt.uploading : pt.uploadImage}
                          icon={<ImagePlus size={14} aria-hidden="true" />}
                          onFile={(file) =>
                            void handleUpload(`${q.id}:img`, file, 'image', (key, url) =>
                              updateQuestionById(q.id, (curQ) => ({ ...curQ, imageKey: key, imageUrl: url })))
                          }
                        />
                      </div>
                    ) : <small className="muted">—</small>}
                  </div>

                  <div style={{ padding: 10, border: '1px solid var(--border)', borderRadius: 8, display: 'flex', flexDirection: 'column', gap: 8 }}>
                    <span className="form-label" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                      <Volume2 size={14} aria-hidden="true" /> {pt.audioLabel}
                    </span>
                    {q.audioUrl ? (
                      <div className="stack-sm">
                        <audio controls src={q.audioUrl} style={{ width: '100%' }} />
                        <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                          <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 12 }}>
                            <span className="muted">{pt.maxPlays}:</span>
                            <select
                              className="input"
                              style={{ width: 'auto' }}
                              disabled={!canManage}
                              value={q.maxAudioPlays ?? ''}
                              onChange={(e) => updateQuestion(q.id, { maxAudioPlays: e.target.value ? Number(e.target.value) : null })}
                            >
                              <option value="">{pt.unlimitedPlays}</option>
                              <option value="1">1</option>
                              <option value="2">2</option>
                              <option value="3">3</option>
                            </select>
                          </label>
                          {canManage && (
                            <button
                              type="button"
                              className="btn btn-ghost btn-sm"
                              onClick={() => updateQuestion(q.id, { audioKey: null, audioUrl: null, maxAudioPlays: null })}
                            >
                              <X size={13} aria-hidden="true" /> {pt.removeMedia}
                            </button>
                          )}
                        </div>
                      </div>
                    ) : canManage ? (
                      <div style={{ alignSelf: 'flex-start' }}>
                        <FileUploadButton
                          accept="audio/mpeg,audio/mp4,audio/wav,.mp3,.m4a,.wav"
                          disabled={!!uploadingKey}
                          className="btn btn-sm"
                          ariaLabel={pt.uploadAudio}
                          label={uploadingKey === `${q.id}:audio` ? pt.uploading : pt.uploadAudio}
                          icon={<Volume2 size={14} aria-hidden="true" />}
                          onFile={(file) =>
                            void handleUpload(`${q.id}:audio`, file, 'audio', (key, url) =>
                              updateQuestionById(q.id, (curQ) => ({ ...curQ, audioKey: key, audioUrl: url })))
                          }
                        />
                      </div>
                    ) : <small className="muted">—</small>}
                  </div>
                </div>

                {/* Options */}
                <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                    <span className="form-label">{pt.optionsLabel}</span>
                    {canManage && q.options.length < 6 && (
                      <button
                        type="button"
                        className="btn btn-ghost btn-sm"
                        onClick={() => updateQuestionById(q.id, (curQ) => ({ ...curQ, options: [...curQ.options, makeEmptyOption(false)] }))}
                      >
                        <Plus size={13} aria-hidden="true" /> {pt.addOption}
                      </button>
                    )}
                  </div>
                  {q.options.map((opt, oi) => (
                    <div key={opt.id} style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                      <input
                        type="radio"
                        name={`correct-${q.id}`}
                        checked={opt.isCorrect}
                        disabled={!canManage}
                        aria-label={`${pt.markCorrect} ${oi + 1}`}
                        onChange={() => updateQuestionById(q.id, (curQ) => ({
                          ...curQ,
                          options: curQ.options.map((o) => ({ ...o, isCorrect: o.id === opt.id })),
                        }))}
                      />
                      <input
                        className="input"
                        style={{ flex: 1, minWidth: 160 }}
                        disabled={!canManage}
                        aria-label={`${pt.optionPh} ${oi + 1}`}
                        value={opt.text}
                        placeholder={`${pt.optionPh} ${oi + 1}`}
                        onChange={(e) => {
                          const val = e.target.value;
                          updateQuestionById(q.id, (curQ) => ({
                            ...curQ,
                            options: curQ.options.map((o) => (o.id === opt.id ? { ...o, text: val } : o)),
                          }));
                        }}
                      />
                      {opt.imageUrl && (
                        <span style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }}>
                          <img src={opt.imageUrl} alt="" style={{ height: 32, width: 32, objectFit: 'cover', borderRadius: 4 }} />
                          {canManage && (
                            <button
                              type="button"
                              className="btn btn-ghost btn-sm"
                              aria-label={pt.removeMedia}
                              onClick={() => updateQuestionById(q.id, (curQ) => ({
                                ...curQ,
                                options: curQ.options.map((o) => (o.id === opt.id ? { ...o, imageKey: null, imageUrl: null } : o)),
                              }))}
                            >
                              <X size={12} aria-hidden="true" />
                            </button>
                          )}
                        </span>
                      )}
                      {canManage && !opt.imageUrl && (
                        <FileUploadButton
                          accept="image/jpeg,image/png,image/webp"
                          disabled={!!uploadingKey}
                          className="btn btn-ghost btn-sm"
                          ariaLabel={pt.uploadImage}
                          icon={<ImagePlus size={13} aria-hidden="true" />}
                          onFile={(file) =>
                            void handleUpload(`${opt.id}:img`, file, 'image', (key, url) =>
                              updateQuestionById(q.id, (curQ) => ({
                                ...curQ,
                                options: curQ.options.map((o) => (o.id === opt.id ? { ...o, imageKey: key, imageUrl: url } : o)),
                              })))
                          }
                        />
                      )}
                      {canManage && q.options.length > 2 && (
                        <button
                          type="button"
                          className="btn btn-ghost btn-sm"
                          aria-label={tr.removeStep}
                          onClick={() => updateQuestionById(q.id, (curQ) => {
                            const removed = curQ.options.find((o) => o.id === opt.id);
                            const remaining = curQ.options.filter((o) => o.id !== opt.id);
                            if (removed?.isCorrect && remaining.length > 0 && !remaining.some((o) => o.isCorrect)) {
                              remaining[0] = { ...remaining[0], isCorrect: true };
                            }
                            return { ...curQ, options: remaining };
                          })}
                        >
                          <Trash2 size={13} aria-hidden="true" />
                        </button>
                      )}
                    </div>
                  ))}
                </div>
                </>
                )}
              </div>
            </Card>
            </div>
            );
          })}
        </div>
      )}

      {canManage && (
        <div>
          <button
            type="button"
            className="btn btn-sm"
            disabled={draft.questions.length >= 100}
            onClick={addQuestion}
          >
            <Plus size={14} aria-hidden="true" /> {pt.addQuestion}
          </button>
        </div>
      )}

      {showPreview && (
        <PlacementPreviewModal
          draft={draft}
          courses={allCourses}
          onClose={() => setShowPreview(false)}
        />
      )}

      <TrainingConfirmModal
        open={confirmPublish}
        message={pt.publishConfirm((serverData?.publishedVersion || 0) + 1)}
        busy={publishMut.isPending}
        onClose={() => setConfirmPublish(false)}
        onConfirm={() => {
          setConfirmPublish(false);
          publishMut.mutate({ d: draft, beginner: beginnerCourseId });
        }}
      />

      <TrainingConfirmModal
        open={!!confirmDeleteQ}
        message={confirmDeleteQ ? pt.deleteQuestionConfirm(confirmDeleteQ.index + 1) : ''}
        danger
        onClose={() => setConfirmDeleteQ(null)}
        onConfirm={() => {
          if (confirmDeleteQ) removeQuestion(confirmDeleteQ.id);
          setConfirmDeleteQ(null);
        }}
      />
    </div>
  );
}

/* ───────────── Interactive Student Preview Modal ───────────── */

function PlacementPreviewModal({ draft, courses, onClose }: {
  draft: PlacementTestDraft;
  courses: { id: string; levelCode: string | null; title: string; active?: boolean }[];
  onClose: () => void;
}) {
  const tr = useTrainingT();
  const pt = tr.placementTest;
  const [answers, setAnswers] = useState<Record<string, string>>({});
  const maxScore = draft.questions.reduce((s, q) => s + (Number(q.points) || 0), 0);
  const score = draft.questions.reduce((s, q) => {
    const picked = answers[q.id];
    return picked && q.options.some((o) => o.id === picked && o.isCorrect) ? s + (Number(q.points) || 0) : s;
  }, 0);
  const matchedBand = draft.bands.find((b) => score >= b.minScore && score <= b.maxScore);
  const matchedCourse = matchedBand ? courses.find((c) => c.id === matchedBand.courseId) : undefined;
  const matchedLabel = matchedCourse
    ? `${matchedCourse.levelCode ? `${matchedCourse.levelCode} · ` : ''}${matchedCourse.title}${matchedCourse.active === false ? ` (${pt.inactiveCourseTag})` : ''}`
    : '';

  return (
    <Modal title={`${pt.previewBtn} · ${draft.title || pt.testTitle}`} size="lg" onClose={onClose}
      footer={
        <div style={{ display: 'flex', alignItems: 'center', gap: 12, width: '100%', justifyContent: 'space-between' }}>
          <span className="small">
            <b>{score} / {maxScore}</b>
            {matchedLabel ? ` → ${matchedLabel}` : ''}
          </span>
          <button type="button" className="btn" onClick={onClose}>{pt.closePreview}</button>
        </div>
      }
    >
      <div className="stack">
        {draft.description && <p className="muted small" style={{ margin: 0 }}>{draft.description}</p>}
        {draft.questions.map((q, qi) => (
          <div key={q.id} style={{ padding: 12, border: '1px solid var(--border)', borderRadius: 8 }} className="stack-sm">
            <b>{qi + 1}. {q.prompt}</b>
            {q.passage && <p style={{ margin: 0, padding: 8, background: 'var(--surface-2)', borderRadius: 6, whiteSpace: 'pre-wrap' }}>{q.passage}</p>}
            {q.imageUrl && <img src={q.imageUrl} alt={q.imageAlt || ''} style={{ maxHeight: 180, objectFit: 'contain' }} />}
            {q.audioUrl && <audio controls src={q.audioUrl} style={{ width: '100%' }} />}
            <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              {q.options.map((opt, oi) => (
                <label key={opt.id} style={{ display: 'flex', alignItems: 'center', gap: 8, padding: '6px 8px', borderRadius: 6, border: '1px solid var(--border)', cursor: 'pointer' }}>
                  <input
                    type="radio"
                    name={`prev-${q.id}`}
                    checked={answers[q.id] === opt.id}
                    onChange={() => setAnswers((cur) => ({ ...cur, [q.id]: opt.id }))}
                  />
                  {opt.imageUrl && (
                    <img
                      src={opt.imageUrl}
                      alt={opt.text ? '' : `${pt.optionPh} ${oi + 1}`}
                      style={{ maxHeight: opt.text ? 36 : 72, maxWidth: 160, objectFit: 'contain', borderRadius: 4 }}
                    />
                  )}
                  {opt.text && <span>{opt.text}</span>}
                </label>
              ))}
            </div>
          </div>
        ))}
      </div>
    </Modal>
  );
}
