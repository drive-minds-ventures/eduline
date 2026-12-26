// The lines of a search result, for the box in the top bar and the search page, and what opening one does.
import { useState, type ReactNode } from 'react';
import { useNavigate } from 'react-router';
import { CheckSquare, FileText, Folder, GraduationCap, Smartphone, type LucideIcon } from 'lucide-react';
import type { TeamChat } from '@eduline/api';
import { api } from '../api';
import { stageInfo, usePortal, type Me } from '../lib';
import type { Team } from '../../shared/teams';
import { addRecent } from '../search';
import { digitMarks, marks, type Query } from '../searchMatch';
import type { CatalogItem, Hit } from '../searchCatalog';
import type { GroupId } from '../searchText';
import { TC } from '../teamChat';
import { FilePreviewModal, type PreviewItem } from './FilePreviewModal';
import { NewStudentForm, useNewStudentOptions } from './NewStudent';
import { useOpenRecord } from './RecordView';
import { TaskModal } from './TaskModal';
import { startTour } from './Tour';
import { useOpenTraining } from './TrainingDrawerHost';
import { Avatar, StageBadge, useToast } from './ui';

/** A text with the letters that were found marked. */
export function Marked({ text, query, typed }: { text: string; query: Query; typed: string }) {
  const found = digitMarks(typed, text);
  const at = found.length ? found : marks(query, text);
  if (!at.length) return <>{text}</>;
  const out: ReactNode[] = [];
  let i = 0;
  for (const [a, b] of at) { out.push(text.slice(i, a), <mark key={a}>{text.slice(a, b)}</mark>); i = b; }
  return <>{out}{text.slice(i)}</>;
}

const ICONS: Partial<Record<GroupId, LucideIcon>> = { academy: GraduationCap, accounts: Smartphone, tasks: CheckSquare, files: FileText };

export function HitLine({ hit, query, typed }: { hit: Hit & Pick<CatalogItem, 'icon'>; query: Query; typed: string }) {
  const portal = usePortal().data;
  const person = hit.group === 'students' || hit.group === 'people' || hit.group === 'academy';
  const Icon = hit.group === 'files' && 'to' in hit.go ? Folder : hit.icon ?? ICONS[hit.group] ?? FileText;
  return (
    <>
      {person ? <Avatar name={hit.title} size={30} /> : <span className="find-icon" aria-hidden><Icon size={16} /></span>}
      <span className="find-main">
        <b><Marked text={hit.title} query={query} typed={typed} /></b>
        {hit.sub && <small><Marked text={hit.sub} query={query} typed={typed} /></small>}
      </span>
      {hit.stageId && <StageBadge info={stageInfo(portal, hit.stageId)} />}
    </>
  );
}

/** Opens what was found. windows: the dialogs some of it opens in, to put on the page. */
export function useOpenHit(me: Me, team?: Team): { open: (hit: Hit) => void; windows: ReactNode } {
  const nav = useNavigate();
  const toast = useToast();
  const openRecord = useOpenRecord();
  const { openClass, openStudent } = useOpenTraining();
  const [file, setFile] = useState<PreviewItem | null>(null);
  const [adding, setAdding] = useState<'new-student' | 'new-task' | null>(null);
  const options = useNewStudentOptions(me, adding === 'new-student').data;

  const open = (hit: Hit) => {
    addRecent(me, hit);
    const { go } = hit;
    if ('to' in go) nav(go.to);
    else if ('record' in go) openRecord({ entityTypeId: go.record[0], id: go.record[1] });
    else if ('academyStudent' in go) openStudent(go.academyStudent, go.classId);
    else if ('academyClass' in go) openClass(go.academyClass);
    else if ('file' in go) setFile(go.file);
    else if ('run' in go) setAdding(go.run);
    else if ('tour' in go) startTour(go.tour);
    else api.post<TeamChat>(`${TC}/chats`, { kind: 'direct', people: [go.person] }).then((c) => nav(`/team-chat?c=${encodeURIComponent(c.id)}`)).catch((e: Error) => toast(e.message, 'error'));
  };
  const windows = (
    <>
      {file && <FilePreviewModal file={file} files={[file]} onSelect={setFile} onClose={() => setFile(null)} />}
      {adding === 'new-task' && <TaskModal onClose={() => setAdding(null)} />}
      {adding === 'new-student' && options && team && <NewStudentForm options={options} me={me} team={team} onClose={() => setAdding(null)} />}
    </>
  );
  return { open, windows };
}
