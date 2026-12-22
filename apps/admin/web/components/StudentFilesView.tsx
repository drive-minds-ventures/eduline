import { useEffect, useMemo, useState } from 'react';
import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { Download, ExternalLink, File, FileSignature, FileText, Folder, Image as ImageIcon, Loader2, User } from 'lucide-react';
import type { FsIndexedItem, FsIndexFilters, FsIndexListing } from '@eduline/api';
import { api, qs } from '../api';
import { useFilesT } from '../filesText';
import { shortDate, type Me } from '../lib';
import { useOpenRecord } from './RecordView';
import { downloadFsFile, FilePreviewModal, formatBytes, type PreviewItem } from './FilePreviewModal';
import { IndexFilterBar, type FilterFieldDef, type IndexFilterKey } from './IndexFilterBar';
import { obj } from '../data/clean';
import { KeptNote, useRemembered } from '../data/remember';
import { Badge, Callout, Card, EmptyState, ErrorBox, Segmented, Skeleton, useToast } from './ui';

type GroupMode = 'flat' | 'student' | 'school';

function toPreview(it: FsIndexedItem): PreviewItem {
  return {
    id: `${it.source}:${it.id}`,
    name: it.name,
    contentType: it.contentType,
    sizeBytes: it.sizeBytes,
    previewKind: it.previewKind,
    contentUrl: it.contentUrl,
    createdByName: it.ownerName,
    updatedAt: it.updatedAt,
  };
}

function itemIcon(it: FsIndexedItem) {
  if (it.source === 'contract') return <FileSignature size={17} className="fs-ico fs-ico-media" />;
  switch (it.previewKind) {
    case 'image': return <ImageIcon size={17} className="fs-ico fs-ico-img" />;
    case 'pdf': return <FileText size={17} className="fs-ico fs-ico-pdf" />;
    default: return <File size={17} className="fs-ico" />;
  }
}

export function StudentFilesView() {
  const ft = useFilesT();
  const toast = useToast();
  const openRecord = useOpenRecord();

  // The filters are remembered together; the chips on the bar are the ones with a value or just added
  const [picked, setPicked] = useRemembered<Partial<Record<IndexFilterKey, string>>>('studentfiles', {});
  const [added, setAdded] = useState<IndexFilterKey[]>([]);
  const at = (k: IndexFilterKey) => (typeof picked[k] === 'string' ? picked[k]! : '');
  const put = (k: IndexFilterKey, v: string) => setPicked((now) => { const { [k]: _was, ...rest } = obj(now); return v ? { ...rest, [k]: v } : rest; });
  const [school, pipeline, stage, source, docType, assignedBy] = (['school', 'pipeline', 'stage', 'source', 'docType', 'assignedBy'] as const).map(at);
  const setStage = (v: string) => put('stage', v);
  const activeKeys = [...new Set([...(Object.keys(picked) as IndexFilterKey[]).filter(at), ...added])];
  const [searchInput, setSearchInput] = useState('');
  const [q, setQ] = useState('');
  const [groupBy, setGroupBy] = useRemembered<GroupMode>('studentfiles/group', 'flat', { valid: (v) => ['student', 'school'].includes(v) });

  useEffect(() => {
    const h = setTimeout(() => setQ(searchInput.trim()), 250);
    return () => clearTimeout(h);
  }, [searchInput]);

  const filtersQ = useQuery({
    queryKey: ['files', 'index', 'filters'],
    queryFn: () => api.get<FsIndexFilters>('/api/files/index/filters'),
    staleTime: 60_000,
  });

  const fields = useMemo<FilterFieldDef[]>(() => {
    const data = filtersQ.data;
    const pipelines = data?.pipelines || [];
    const activePipe = pipelines.find((p) => p.key === pipeline);
    const stageOptions = activePipe
      ? activePipe.stages.map((st) => ({ value: st.id, label: st.name }))
      : pipelines.flatMap((p) => p.stages.map((st) => ({ value: st.id, label: st.name, group: p.name })));

    const list: FilterFieldDef[] = [
      {
        key: 'school',
        label: ft.school,
        color: 'var(--hue-blue)',
        options: (data?.schools || []).map((s) => ({ value: s.key, label: s.name, count: s.count })),
      },
      {
        key: 'pipeline',
        label: ft.pipeline,
        color: 'var(--hue-teal)',
        options: pipelines.map((p) => ({ value: p.key, label: p.name })),
      },
    ];

    if (stageOptions.length > 0) {
      list.push({
        key: 'stage',
        label: ft.stage,
        color: 'var(--hue-purple)',
        options: stageOptions,
      });
    }

    list.push({
      key: 'source',
      label: ft.source,
      color: 'var(--hue-yellow)',
      options: [
        { value: 'student_doc', label: ft.srcStudentDoc },
        { value: 'staff_file', label: ft.srcStaffFile },
        { value: 'contract', label: ft.srcContract },
      ],
    });

    if ((data?.docTypes.length || 0) > 0) {
      list.push({
        key: 'docType',
        label: ft.docType,
        color: 'var(--hue-cyan)',
        options: data!.docTypes.map((dt) => ({ value: dt, label: dt })),
      });
    }

    if (data?.canFilterConsultant) {
      list.push({
        key: 'assignedBy',
        label: ft.consultant,
        color: 'var(--cal-meeting)',
        options: data.consultants.map((c) => ({ value: String(c.id), label: c.name })),
      });
    }

    return list;
  }, [filtersQ.data, pipeline, ft]);

  const filterValues: Record<IndexFilterKey, string> = {
    school,
    pipeline,
    stage,
    source,
    docType,
    assignedBy,
  };

  const handleAddField = (key: IndexFilterKey) => {
    setAdded((cur) => (cur.includes(key) ? cur : [...cur, key]));
  };

  const handleChangeValue = (key: IndexFilterKey, value: string) => {
    switch (key) {
      case 'pipeline': {
        put('pipeline', value);
        if (stage) {
          const nextPipe = filtersQ.data?.pipelines.find((p) => p.key === value);
          if (!nextPipe || !nextPipe.stages.some((st) => st.id === stage)) {
            setStage('');
          }
        }
        break;
      }
      default: put(key, value);
    }
  };

  const handleRemoveField = (key: IndexFilterKey) => {
    setAdded((cur) => cur.filter((k) => k !== key));
    put(key, '');
  };

  const queryParams = { school, pipeline, stage, source, docType, assignedBy, q, limit: 50 };
  const listQ = useInfiniteQuery({
    queryKey: ['files', 'index', queryParams],
    initialPageParam: '',
    queryFn: ({ pageParam }) => api.get<FsIndexListing>(`/api/files/index?${qs({ ...queryParams, cursor: pageParam })}`),
    getNextPageParam: (last) => last.nextCursor || undefined,
  });

  const items = useMemo(() => {
    const seen = new Set<string>();
    const out: FsIndexedItem[] = [];
    for (const page of listQ.data?.pages || []) {
      for (const it of page.items) {
        const key = `${it.source}:${it.id}`;
        if (seen.has(key)) continue;
        seen.add(key);
        out.push(it);
      }
    }
    return out;
  }, [listQ.data]);

  const previewItems = useMemo(() => items.map(toPreview), [items]);
  const [previewItem, setPreviewItem] = useState<PreviewItem | null>(null);

  const clearFilters = () => {
    setAdded([]); setPicked({});
  };

  const groups = useMemo(() => {
    if (groupBy === 'flat') return [{ key: 'all', title: '', items }];
    const map = new Map<string, { key: string; title: string; items: FsIndexedItem[] }>();
    for (const it of items) {
      if (groupBy === 'student') {
        const key = it.studentId || (it.bitrixContactId ? `bx:${it.bitrixContactId}` : 'none');
        const title = it.studentName || ft.unassignedGroup;
        const g = map.get(key) || { key, title, items: [] };
        g.items.push(it);
        map.set(key, g);
      } else {
        const targets = it.schools.length > 0 ? it.schools : [{ key: 'none', name: ft.unassignedGroup }];
        for (const s of targets) {
          const g = map.get(s.key) || { key: s.key, title: s.name, items: [] };
          g.items.push(it);
          map.set(s.key, g);
        }
      }
    }
    return [...map.values()].sort((a, b) => a.title.localeCompare(b.title));
  }, [groupBy, items, ft.unassignedGroup]);

  const sourceLabel = (src: FsIndexedItem['source']) =>
    src === 'student_doc' ? ft.srcStudentDoc : src === 'contract' ? ft.srcContract : ft.srcStaffFile;

  return (
    <div className="fs-index-wrap">
      {filtersQ.data && !filtersQ.data.mirrorReady && (
        <Callout tone="info">{ft.mirrorNotReady}</Callout>
      )}
      {filtersQ.data && filtersQ.data.mirrorReady && filtersQ.data.mirrorStale && (
        <Callout tone="warning">{ft.mirrorStale}</Callout>
      )}

      <IndexFilterBar
        fields={fields}
        activeKeys={activeKeys}
        values={filterValues}
        searchInput={searchInput}
        onSearchChange={setSearchInput}
        onAddField={handleAddField}
        onChangeValue={handleChangeValue}
        onRemoveField={handleRemoveField}
        onClearAll={clearFilters}
        rightSlot={
          <Segmented
            size="sm"
            value={groupBy}
            onChange={setGroupBy}
            options={[
              { value: 'flat', label: ft.groupFlat },
              { value: 'student', label: ft.groupStudent },
              { value: 'school', label: ft.groupSchool },
            ]}
          />
        }
      />

      <KeptNote on={[school, pipeline, stage, source, docType, assignedBy].filter(Boolean).join()} onClear={clearFilters} />

      <Card flush>
        {listQ.isLoading && <div style={{ padding: 16 }}><Skeleton lines={5} height={44} /></div>}
        {listQ.error && <div style={{ padding: 16 }}><ErrorBox error={listQ.error} onRetry={() => void listQ.refetch()} /></div>}
        {!listQ.isLoading && !listQ.error && items.length === 0 && (
          <EmptyState icon={<Folder size={24} />} title={ft.emptyIndexed} />
        )}
        {!listQ.isLoading && !listQ.error && items.length > 0 && (
          <div className="fs-index-groups">
            {groups.map((g) => (
              <div key={g.key} className="fs-index-group">
                {groupBy !== 'flat' && (
                  <div className="fs-index-group-head">
                    {groupBy === 'student' ? <User size={15} /> : <Folder size={15} className="fs-ico-folder" />}
                    <b>{g.title}</b>
                    <span className="count">{g.items.length}</span>
                  </div>
                )}
                <div className="fs-table-scroll">
                  <table className="table fs-table">
                    <thead>
                      <tr>
                        <th>{ft.colName}</th>
                        <th>{ft.student}</th>
                        <th>{ft.school}</th>
                        <th>{ft.source}</th>
                        <th>{ft.colSize}</th>
                        <th>{ft.colUpdated}</th>
                        <th className="fs-col-act" />
                      </tr>
                    </thead>
                    <tbody>
                      {g.items.map((it) => {
                        const pv = toPreview(it);
                        return (
                          <tr key={`${g.key}:${it.source}:${it.id}`} className="fs-row">
                            <td>
                              <button type="button" className="fs-name-btn" onClick={() => setPreviewItem(pv)}>
                                {itemIcon(it)}
                                <span className="fs-name-stack">
                                  <span className="fs-name">{it.name}</span>
                                  {it.docType && <small className="muted">{it.docType}</small>}
                                </span>
                              </button>
                            </td>
                            <td className="small">
                              {it.record ? (
                                <button
                                  type="button"
                                  className="fs-link-pill"
                                  onClick={() => openRecord({ entityTypeId: it.record!.entityTypeId, id: it.record!.recordId })}
                                >
                                  <span>{it.studentName || it.record.title}</span>
                                  <ExternalLink size={12} />
                                </button>
                              ) : (
                                <span className="muted">{it.studentName || '-'}</span>
                              )}
                            </td>
                            <td className="small">
                              {it.schools.length === 0 ? <span className="muted">-</span> : (
                                <div className="fs-school-pills">
                                  {it.schools.slice(0, 2).map((s) => <Badge key={s.key} tone="neutral">{s.name}</Badge>)}
                                  {it.schools.length > 2 && <Badge tone="neutral">+{it.schools.length - 2}</Badge>}
                                </div>
                              )}
                            </td>
                            <td className="small"><Badge tone={it.source === 'student_doc' ? 'brand' : it.source === 'contract' ? 'violet' : 'neutral'}>{sourceLabel(it.source)}</Badge></td>
                            <td className="muted small">{formatBytes(it.sizeBytes)}</td>
                            <td className="muted small">{shortDate(it.updatedAt)}</td>
                            <td className="fs-col-act">
                              <button type="button" className="icon-btn" aria-label={ft.download} onClick={() => void downloadFsFile(pv, (m) => toast(m, 'error'))}>
                                <Download size={16} />
                              </button>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              </div>
            ))}
          </div>
        )}
        {listQ.hasNextPage && (
          <div className="fs-load-more">
            <button type="button" className="btn btn-sm" disabled={listQ.isFetchingNextPage} onClick={() => void listQ.fetchNextPage()}>
              {listQ.isFetchingNextPage && <Loader2 size={14} className="spin" />} {ft.loadMore}
            </button>
          </div>
        )}
      </Card>

      {previewItem && (
        <FilePreviewModal
          file={previewItem}
          files={previewItems}
          onSelect={setPreviewItem}
          onClose={() => setPreviewItem(null)}
        />
      )}
    </div>
  );
}
