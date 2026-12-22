import { useEffect, useId, useMemo, useRef, useState, type DragEvent } from 'react';
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  ChevronRight, Download, File, FileText, Film, Folder, FolderInput, FolderPlus,
  Image as ImageIcon, Loader2, MoreHorizontal, Music, Pencil, Pin, PinOff, Search, Share2, Table, Tag, Trash2, Upload,
} from 'lucide-react';
import type { FsListing, FsNode } from '@eduline/api';
import { api, qs } from '../api';
import { useFilesT } from '../filesText';
import { shortDate, type Me } from '../lib';
import { Badge, Card, EmptyState, ErrorBox, Modal, PageHeader, Popover, Segmented, Skeleton, useToast } from '../components/ui';
import { downloadFsFile, FilePreviewModal, formatBytes, nodeToPreview } from '../components/FilePreviewModal';
import { FileShareModal } from '../components/FileShareModal';
import { FileMetaModal } from '../components/FileMetaModal';
import { StudentFilesView } from '../components/StudentFilesView';
import { useKeptParams } from '../data/remember';
import { useDT } from '../data/text';
import { usePins } from '../prefs/mine';

const MAX_UPLOAD_BYTES = 50 * 1024 * 1024;
type Scope = 'mine' | 'shared' | 'all' | 'indexed';

function nodeIcon(node: FsNode) {
  if (node.kind === 'folder') return <Folder size={18} className="fs-ico fs-ico-folder" />;
  switch (node.previewKind) {
    case 'image': return <ImageIcon size={18} className="fs-ico fs-ico-img" />;
    case 'pdf': return <FileText size={18} className="fs-ico fs-ico-pdf" />;
    case 'csv': return <Table size={18} className="fs-ico fs-ico-csv" />;
    case 'video': return <Film size={18} className="fs-ico fs-ico-media" />;
    case 'audio': return <Music size={18} className="fs-ico fs-ico-media" />;
    case 'text':
    case 'markdown': return <FileText size={18} className="fs-ico" />;
    default: return <File size={18} className="fs-ico" />;
  }
}

export function FilesScreen({ me }: { me: Me }) {
  const ft = useFilesT();
  const qc = useQueryClient();
  const toast = useToast();
  const [params, setParams] = useKeptParams('files', ['scope']);
  const pins = usePins();
  const dt = useDT();
  const isAdmin = me.actual.role === 'admin' || me.actual.appRole === 'admin';
  const isViewer = me.actual.appRole === 'viewer';

  const rawScope = params.get('scope');
  const scope: Scope = rawScope === 'shared' ? 'shared' : rawScope === 'indexed' ? 'indexed' : rawScope === 'all' && isAdmin ? 'all' : 'mine';
  const folderId = scope === 'indexed' ? '' : (params.get('folder') || '');

  const [searchInput, setSearchInput] = useState('');
  const [q, setQ] = useState('');
  useEffect(() => {
    const h = setTimeout(() => setQ(searchInput.trim()), 250);
    return () => clearTimeout(h);
  }, [searchInput]);

  const listQ = useInfiniteQuery({
    queryKey: ['files', 'list', scope, folderId, q],
    enabled: scope !== 'indexed',
    initialPageParam: '',
    queryFn: ({ pageParam }) => api.get<FsListing>(`/api/files?${qs({ scope, folderId, q, limit: 100, cursor: pageParam })}`),
    getNextPageParam: (last) => last.nextCursor || undefined,
  });

  const firstPage = listQ.data?.pages[0];
  const items = useMemo(() => {
    const seen = new Set<string>();
    const out: FsNode[] = [];
    for (const page of listQ.data?.pages || []) {
      for (const it of page.items) {
        if (seen.has(it.id)) continue;
        seen.add(it.id);
        out.push(it);
      }
    }
    return out;
  }, [listQ.data]);

  const filesOnly = useMemo(() => items.filter((n) => n.kind === 'file'), [items]);
  const listingAccess = firstPage?.access || 'view';
  const canWriteHere = !isViewer && (
    folderId
      ? listingAccess === 'edit' || listingAccess === 'owner'
      : scope === 'mine'
  );

  const [dragging, setDragging] = useState(false);
  const [uploadingCount, setUploadingCount] = useState(0);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const [openMenu, setOpenMenu] = useState<string | null>(null);
  const [newFolderOpen, setNewFolderOpen] = useState(false);
  const [renameNode, setRenameNode] = useState<FsNode | null>(null);
  const [moveNode, setMoveNode] = useState<FsNode | null>(null);
  const [metaNode, setMetaNode] = useState<FsNode | null>(null);
  const [deleteNode, setDeleteNode] = useState<FsNode | null>(null);
  const [shareNode, setShareNode] = useState<FsNode | null>(null);
  const [previewNode, setPreviewNode] = useState<FsNode | null>(null);

  const navigateScope = (nextScope: Scope) => {
    setSearchInput('');
    setQ('');
    setParams(nextScope === 'mine' ? {} : { scope: nextScope });
  };
  const navigateFolder = (id: string) => {
    setSearchInput('');
    setQ('');
    const next: Record<string, string> = {};
    if (scope !== 'mine') next.scope = scope;
    if (id) next.folder = id;
    setParams(next);
  };

  const pinPath = `/files?${qs({ scope: scope === 'mine' ? undefined : scope, folder: folderId })}`;

  const refresh = () => qc.invalidateQueries({ queryKey: ['files'] });

  const uploadFiles = async (fileList: FileList | File[]) => {
    const arr = Array.from(fileList);
    if (arr.length === 0 || !canWriteHere) return;
    const valid: File[] = [];
    for (const f of arr) {
      if (f.size > MAX_UPLOAD_BYTES) toast(ft.fileTooLarge(f.name), 'error');
      else valid.push(f);
    }
    if (valid.length === 0) return;

    setUploadingCount((c) => c + valid.length);
    let ok = 0;
    for (const f of valid) {
      const fd = new FormData();
      if (folderId) fd.append('folderId', folderId);
      fd.append('file', f);
      try {
        await api.post<FsNode>('/api/files/upload', fd);
        ok++;
      } catch (e) {
        toast(`${f.name}: ${(e as Error).message}`, 'error');
      } finally {
        setUploadingCount((c) => Math.max(0, c - 1));
      }
    }
    if (ok > 0) {
      toast(ft.uploaded(ok));
      void refresh();
    }
  };

  const onDrop = (e: DragEvent) => {
    e.preventDefault();
    setDragging(false);
    if (canWriteHere && e.dataTransfer.files?.length) void uploadFiles(e.dataTransfer.files);
  };

  const scopeOptions = [
    { value: 'mine' as Scope, label: ft.scopeMine },
    { value: 'shared' as Scope, label: ft.scopeShared },
    { value: 'indexed' as Scope, label: ft.scopeIndexed },
    ...(isAdmin ? [{ value: 'all' as Scope, label: ft.scopeAll }] : []),
  ];
  const scopeLabel = scope === 'shared' ? ft.scopeShared : scope === 'all' ? ft.scopeAll : scope === 'indexed' ? ft.scopeIndexed : ft.scopeMine;

  const canMutateRow = (n: FsNode) => !isViewer && (n.access === 'owner' || (!!folderId && listingAccess === 'edit'));
  const canShareRow = (n: FsNode) => n.access === 'owner' || isAdmin;

  return (
    <div
      className={`page fs-page ${dragging ? 'fs-dragging' : ''}`}
      onDragOver={(e) => { if (canWriteHere) { e.preventDefault(); setDragging(true); } }}
      onDragLeave={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setDragging(false); }}
      onDrop={onDrop}
    >
      <PageHeader
        title={ft.title}
        subtitle={ft.sub}
        actions={scope !== 'indexed' ? (
          <>
            {listQ.data && !canWriteHere && <Badge tone="neutral">{ft.readOnlyHint}</Badge>}
            {canWriteHere && (
              <>
                <button type="button" className="btn" onClick={() => setNewFolderOpen(true)}>
                  <FolderPlus size={16} /> {ft.newFolder}
                </button>
                <button type="button" className="btn btn-primary" disabled={uploadingCount > 0} onClick={() => fileInputRef.current?.click()}>
                  {uploadingCount > 0 ? <Loader2 size={16} className="spin" /> : <Upload size={16} />}
                  {uploadingCount > 0 ? ft.uploading(uploadingCount) : ft.upload}
                </button>
                <input
                  ref={fileInputRef}
                  type="file"
                  multiple
                  hidden
                  onChange={(e) => { if (e.target.files) void uploadFiles(e.target.files); e.target.value = ''; }}
                />
              </>
            )}
          </>
        ) : undefined}
      />

      {dragging && canWriteHere && scope !== 'indexed' && <div className="fs-drop-banner">{ft.dropHint}</div>}

      <div className="fs-toolbar">
        <Segmented value={scope} options={scopeOptions} onChange={navigateScope} />
        {scope !== 'indexed' && (
          <div className="fs-search">
            <Search size={15} />
            <input value={searchInput} onChange={(e) => setSearchInput(e.target.value)} placeholder={ft.searchPh} aria-label={ft.searchPh} />
          </div>
        )}
      </div>

      {scope === 'indexed' ? <StudentFilesView /> : (
      <>
      <nav className="fs-crumbs" aria-label="Breadcrumb">
        <button type="button" className={`fs-crumb ${!folderId ? 'on' : ''}`} onClick={() => navigateFolder('')}>
          {scopeLabel}
        </button>
        {(firstPage?.breadcrumbs || []).map((bc, i, arr) => (
          <span key={bc.id} className="fs-crumb-wrap">
            <ChevronRight size={14} className="muted" />
            <button
              type="button"
              className={`fs-crumb ${i === arr.length - 1 ? 'on' : ''}`}
              onClick={() => navigateFolder(bc.id)}
            >
              {bc.name}
            </button>
          </span>
        ))}
        {firstPage?.folder && canShareRow(firstPage.folder) && (
          <button type="button" className="btn btn-sm fs-crumb-share" onClick={() => setShareNode(firstPage.folder)}>
            <Share2 size={14} /> {ft.share}
          </button>
        )}
        {firstPage?.folder && (
          <button type="button" className="btn btn-sm btn-ghost" aria-pressed={pins.has(pinPath)} onClick={() => pins.toggle({ path: pinPath, label: firstPage.folder!.name.slice(0, 60), kind: 'folder' })}>
            {pins.has(pinPath) ? <PinOff size={14} /> : <Pin size={14} />} {pins.has(pinPath) ? dt.unpinSide : dt.pinSide}
          </button>
        )}
      </nav>

      <Card flush>
        {listQ.isLoading && <div style={{ padding: 16 }}><Skeleton lines={5} height={44} /></div>}
        {listQ.error && <div style={{ padding: 16 }}><ErrorBox error={listQ.error} onRetry={() => void listQ.refetch()} /></div>}
        {!listQ.isLoading && !listQ.error && items.length === 0 && (
          <EmptyState
            icon={<Folder size={24} />}
            title={q ? ft.emptyIndexed : ft.emptyTitle}
            action={canWriteHere && !q ? (
              <div className="fs-empty-actions">
                <button type="button" className="btn btn-sm" onClick={() => setNewFolderOpen(true)}><FolderPlus size={15} /> {ft.newFolder}</button>
                <button type="button" className="btn btn-primary btn-sm" onClick={() => fileInputRef.current?.click()}><Upload size={15} /> {ft.upload}</button>
              </div>
            ) : undefined}
          >
            {q ? undefined : scope === 'shared' && !folderId ? ft.emptyShared : canWriteHere ? ft.emptyMine : undefined}
          </EmptyState>
        )}
        {!listQ.isLoading && !listQ.error && items.length > 0 && (
          <div className="fs-table-scroll">
            <table className="table fs-table">
              <thead>
                <tr>
                  <th>{ft.colName}</th>
                  <th>{ft.colOwner}</th>
                  <th>{ft.colSize}</th>
                  <th>{ft.colUpdated}</th>
                  <th className="fs-col-act" />
                </tr>
              </thead>
              <tbody>
                {items.map((node) => {
                  const mutateOk = canMutateRow(node);
                  const shareOk = canShareRow(node);
                  return (
                    <tr key={node.id} className="fs-row">
                      <td>
                        <button
                          type="button"
                          className="fs-name-btn"
                          onClick={() => node.kind === 'folder' ? navigateFolder(node.id) : setPreviewNode(node)}
                        >
                          {nodeIcon(node)}
                          <span className="fs-name">{node.name}</span>
                          {node.shared && <Badge tone="brand">{ft.shared}</Badge>}
                          {node.schoolName && <Badge tone="neutral">{node.schoolName}</Badge>}
                        </button>
                      </td>
                      <td className="muted small">{node.ownerName}</td>
                      <td className="muted small">{node.kind === 'folder' ? '-' : formatBytes(node.sizeBytes)}</td>
                      <td className="muted small">{shortDate(node.updatedAt)}</td>
                      <td className="fs-col-act">
                        <Popover
                          align="right"
                          width={180}
                          portal
                          open={openMenu === node.id}
                          setOpen={(v) => setOpenMenu(v ? node.id : null)}
                          trigger={
                            <button
                              type="button"
                              className="icon-btn"
                              aria-label={ft.moreActions(node.name)}
                              aria-expanded={openMenu === node.id}
                              aria-haspopup="menu"
                              onClick={() => setOpenMenu(openMenu === node.id ? null : node.id)}
                            >
                              <MoreHorizontal size={17} />
                            </button>
                          }
                        >
                          <div className="menu" role="menu">
                            {node.kind === 'file' && (
                              <>
                                <button type="button" role="menuitem" className="menu-item" onClick={() => { setOpenMenu(null); setPreviewNode(node); }}>
                                  <FileText size={15} /> {ft.preview}
                                </button>
                                <button type="button" role="menuitem" className="menu-item" onClick={() => { setOpenMenu(null); void downloadFsFile(nodeToPreview(node), (m) => toast(m, 'error')); }}>
                                  <Download size={15} /> {ft.download}
                                </button>
                              </>
                            )}
                            {shareOk && (
                              <button type="button" role="menuitem" className="menu-item" onClick={() => { setOpenMenu(null); setShareNode(node); }}>
                                <Share2 size={15} /> {ft.share}
                              </button>
                            )}
                            {mutateOk && (
                              <>
                                <button type="button" role="menuitem" className="menu-item" onClick={() => { setOpenMenu(null); setRenameNode(node); }}>
                                  <Pencil size={15} /> {ft.rename}
                                </button>
                                <button type="button" role="menuitem" className="menu-item" onClick={() => { setOpenMenu(null); setMoveNode(node); }}>
                                  <FolderInput size={15} /> {ft.move}
                                </button>
                                <button type="button" role="menuitem" className="menu-item" onClick={() => { setOpenMenu(null); setMetaNode(node); }}>
                                  <Tag size={15} /> {ft.tags}
                                </button>
                                <div className="menu-sep" />
                                <button type="button" role="menuitem" className="menu-item menu-danger" onClick={() => { setOpenMenu(null); setDeleteNode(node); }}>
                                  <Trash2 size={15} /> {ft.del}
                                </button>
                              </>
                            )}
                          </div>
                        </Popover>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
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
      </>
      )}

      {newFolderOpen && (
        <NameModal
          title={ft.newFolder}
          label={ft.folderName}
          submitLabel={ft.create}
          initial=""
          onClose={() => setNewFolderOpen(false)}
          onSubmit={async (name) => {
            await api.post('/api/files/folders', { parentId: folderId || null, name });
            toast(ft.folderCreated);
            void refresh();
          }}
        />
      )}

      {renameNode && (
        <NameModal
          title={ft.rename}
          label={ft.newName}
          submitLabel={ft.save}
          initial={renameNode.name}
          onClose={() => setRenameNode(null)}
          onSubmit={async (name) => {
            await api.patch(`/api/files/nodes/${encodeURIComponent(renameNode.id)}`, { name });
            toast(ft.saved);
            void refresh();
          }}
        />
      )}

      {moveNode && (
        <MoveModal
          node={moveNode}
          isAdmin={isAdmin}
          onClose={() => setMoveNode(null)}
          onMoved={() => { setMoveNode(null); toast(ft.saved); void refresh(); }}
        />
      )}

      {deleteNode && (
        <DeleteModal
          node={deleteNode}
          onClose={() => setDeleteNode(null)}
          onDeleted={() => { setDeleteNode(null); toast(ft.deleted); void refresh(); }}
        />
      )}

      {shareNode && <FileShareModal node={shareNode} onClose={() => setShareNode(null)} />}

      {metaNode && <FileMetaModal node={metaNode} onClose={() => setMetaNode(null)} />}

      {previewNode && (
        <FilePreviewModal
          file={nodeToPreview(previewNode)}
          files={filesOnly.map(nodeToPreview)}
          onSelect={(f) => {
            const found = filesOnly.find((x) => x.id === f.id);
            if (found) setPreviewNode(found);
          }}
          onClose={() => setPreviewNode(null)}
        />
      )}
    </div>
  );
}

function NameModal({ title, label, submitLabel, initial, onClose, onSubmit }: {
  title: string; label: string; submitLabel: string; initial: string;
  onClose: () => void; onSubmit: (name: string) => Promise<void>;
}) {
  const ft = useFilesT();
  const toast = useToast();
  const inputId = useId();
  const [name, setName] = useState(initial);
  const [busy, setBusy] = useState(false);

  const submit = async () => {
    const trimmed = name.trim();
    if (!trimmed || busy) return;
    setBusy(true);
    try {
      await onSubmit(trimmed);
      onClose();
    } catch (e) {
      toast((e as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      size="sm"
      title={title}
      onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>{ft.cancel}</button>
          <button type="button" className="btn btn-primary" disabled={!name.trim() || busy} onClick={() => void submit()}>
            {submitLabel}
          </button>
        </>
      }
    >
      <div className="form-row">
        <label className="form-label" htmlFor={inputId}>{label}</label>
        <input
          id={inputId}
          autoFocus
          value={name}
          onChange={(e) => setName(e.target.value)}
          onKeyDown={(e) => { if (e.key === 'Enter') void submit(); }}
        />
      </div>
    </Modal>
  );
}

function MoveModal({ node, isAdmin, onClose, onMoved }: { node: FsNode; isAdmin: boolean; onClose: () => void; onMoved: () => void }) {
  const ft = useFilesT();
  const toast = useToast();
  const [browseId, setBrowseId] = useState<string>('');
  const canMoveToRoot = node.access === 'owner';
  const rootScope: Scope = !canMoveToRoot ? 'shared' : isAdmin ? 'all' : 'mine';

  const q = useQuery({
    queryKey: ['files', 'move-list', rootScope, browseId, node.ownerId],
    queryFn: () => api.get<FsListing>(`/api/files?${qs({ scope: rootScope, folderId: browseId, limit: 200 })}`),
  });

  const moveM = useMutation({
    mutationFn: () => api.patch(`/api/files/nodes/${encodeURIComponent(node.id)}`, { parentId: browseId || null }),
    onSuccess: onMoved,
    onError: (e) => toast((e as Error).message, 'error'),
  });

  const folders = (q.data?.items || []).filter((x) => x.kind === 'folder' && x.id !== node.id && x.ownerId === node.ownerId);
  const canPickCurrent = browseId ? (q.data?.access === 'edit' || q.data?.access === 'owner') : canMoveToRoot;

  return (
    <Modal
      size="sm"
      title={ft.moveTitle}
      onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>{ft.cancel}</button>
          <button type="button" className="btn btn-primary" disabled={!canPickCurrent || moveM.isPending} onClick={() => moveM.mutate()}>
            {ft.moveHere}
          </button>
        </>
      }
    >
      <div className="fs-move-crumbs">
        <button type="button" className={`fs-crumb ${!browseId ? 'on' : ''}`} onClick={() => setBrowseId('')}>{ft.root}</button>
        {(q.data?.breadcrumbs || []).map((bc) => (
          <span key={bc.id} className="fs-crumb-wrap">
            <ChevronRight size={13} className="muted" />
            <button type="button" className="fs-crumb" onClick={() => setBrowseId(bc.id)}>{bc.name}</button>
          </span>
        ))}
      </div>
      {q.isLoading && <Skeleton lines={3} height={36} />}
      {q.error && <ErrorBox error={q.error} onRetry={() => void q.refetch()} />}
      {!q.isLoading && !q.error && folders.length === 0 && <div className="muted small">{ft.emptyTitle}</div>}
      {!q.isLoading && !q.error && folders.length > 0 && (
        <ul className="fs-move-list">
          {folders.map((f) => (
            <li key={f.id}>
              <button type="button" className="fs-move-item" onClick={() => setBrowseId(f.id)}>
                <Folder size={16} className="fs-ico-folder" /> <span>{f.name}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </Modal>
  );
}

function DeleteModal({ node, onClose, onDeleted }: { node: FsNode; onClose: () => void; onDeleted: () => void }) {
  const ft = useFilesT();
  const toast = useToast();
  const delM = useMutation({
    mutationFn: () => api.del(`/api/files/nodes/${encodeURIComponent(node.id)}`),
    onSuccess: onDeleted,
    onError: (e) => toast((e as Error).message, 'error'),
  });
  return (
    <Modal
      size="sm"
      title={ft.deleteTitle}
      onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>{ft.cancel}</button>
          <button type="button" className="btn btn-danger" disabled={delM.isPending} onClick={() => delM.mutate()}>
            {ft.del}
          </button>
        </>
      }
    >
      <p>{node.kind === 'folder' ? ft.deleteFolderBody(node.name) : ft.deleteFileBody(node.name)}</p>
    </Modal>
  );
}
