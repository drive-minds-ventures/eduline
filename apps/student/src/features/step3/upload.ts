import { fmtSize, pickFile, uploadFile, useAppLine, type DocumentLine } from '@/features/documents/box';
import { useSession } from '@/state/session';
import { useStep3, type DocState } from '@/state/step3';

const formatSize = (bytes?: number) => (bytes ? `${(bytes / 1024 / 1024).toFixed(1)}MB` : '');

/**
 * Pick a PDF/image for one of step 3/4's documents and send it to the document box (line "app:<docId>",
 * backend modules/documents), so the consultant gets it and the box shows it. Demo profiles (no account)
 * only simulate the upload. Returns an error message, or undefined.
 */
export async function pickAndAttach(docId: string) {
  const file = await pickFile();
  if (file == null) return;
  if (typeof file === 'string') return file;
  const store = useStep3.getState();
  if (!useSession.getState().user?.account) {
    store.attach(docId, file.name, formatSize(file.size));
    return;
  }
  useStep3.setState((s) => ({ docs: { ...s.docs, [docId]: { status: 'uploading', fileName: file.name, size: formatSize(file.size) } } }));
  const err = await uploadFile(`app:${docId}`, file);
  useStep3.setState((s) => {
    const docs = { ...s.docs };
    if (err) delete docs[docId];
    else docs[docId] = { status: 'reviewing', fileName: file.name, size: formatSize(file.size) };
    return { docs };
  });
  return err ?? undefined;
}

/**
 * One step 3/4 document's state: an upload in progress here, else what the document box says (staff ticked
 * it in Bitrix24 → verified, a file sent → reviewing), else the local (demo) state.
 */
export function resolveDocState(local: DocState | undefined, line: DocumentLine | undefined): DocState | undefined {
  if (local?.status === 'uploading' || !line) return local;
  const last = line.files[line.files.length - 1];
  if (line.received) return { status: 'verified', fileName: last?.filename, size: fmtSize(last?.sizeBytes) };
  if (last) return { status: 'reviewing', fileName: last.filename, size: fmtSize(last.sizeBytes) };
  return local?.status === 'reviewing' ? undefined : local;
}

export function useDocState(docId: string): DocState | undefined {
  return resolveDocState(
    useStep3((s) => s.docs[docId]),
    useAppLine(docId),
  );
}
