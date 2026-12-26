// The inside of the messenger, the same in the corner window and on the full-size page: a tab per kind of chat, its
// list, and the open chat. A new kind adds a list and a thread to the two switches below.
import { MessageCircle } from 'lucide-react';
import { useKtMe } from '../../kt';
import type { ChatSource, SourceTab } from '../../messenger';
import { useMessengerT } from '../../messengerText';
import { KtChatList, KtThread } from '../../screens/KtChat';
import { StaffChatList, StaffThread } from '../../screens/TeamChat';
import { countLabel } from '../AppPanel';
import { EmptyState } from '../ui';
import { PageChatList, PageChatThread } from './PageChats';
import { StudentChatList, StudentFacts, StudentThread } from './StudentChats';

export function ChatTabs({ tabs, value, onPick }: { tabs: SourceTab[]; value: ChatSource; onPick: (s: ChatSource) => void }) {
  const t = useMessengerT();
  // KT's own agent has no other students: their chats are simply the students' ones
  const label = (id: ChatSource) => (id === 'kt' && !tabs.some((x) => x.id === 'students') ? t.tabs.students : t.tabs[id]);
  return (
    <div className="msgr-tabs" role="group" aria-label={t.title}>
      {tabs.map((x) => (
        <button key={x.id} type="button" aria-pressed={x.id === value} className={x.id === value ? 'on' : ''} onClick={() => onPick(x.id)}>
          {label(x.id)}{x.unread > 0 && <span className="app-unread" aria-label={t.tabUnread(x.unread)}>{countLabel(x.unread)}</span>}
        </button>
      ))}
    </div>
  );
}

function List({ source, picked, onPick }: { source: ChatSource; picked: string | null; onPick: (id: string) => void }) {
  const kt = useKtMe(source === 'kt').data;
  switch (source) {
    case 'students': return <StudentChatList picked={picked} onPick={onPick} />;
    case 'pages': return <PageChatList picked={picked} onPick={onPick} />;
    case 'kt': return kt ? <KtChatList me={kt} picked={picked} onPick={onPick} /> : null;
    case 'staff': return <StaffChatList picked={picked} onPick={onPick} />;
  }
}

function Thread({ source, id, onBack }: { source: ChatSource; id: string; onBack: () => void }) {
  const kt = useKtMe(source === 'kt').data;
  switch (source) {
    case 'students': return <StudentThread key={id} id={id} onBack={onBack} />;
    case 'pages': return <PageChatThread key={id} id={id} onBack={onBack} />;
    case 'kt': return kt ? <KtThread key={id} me={kt} id={id} onBack={onBack} /> : null;
    case 'staff': return <StaffThread key={id} id={id} onBack={onBack} />;
  }
}

/** `page`: list, chat and facts side by side; without it the chat lies over the list, which keeps its place. */
export function Chats({ source, chat, onChat, page = false }: { source: ChatSource; chat: string | null; onChat: (id: string | null) => void; page?: boolean }) {
  const t = useMessengerT();
  const facts = page && !!chat && source === 'students';
  return (
    <div className={`app-chat tc ${chat ? 'tc-open' : ''} ${page ? 'card card-flush' : 'msgr-stack'} ${facts ? 'msgr-three' : ''}`}>
      <div className="app-convs-col" inert={!page && !!chat}><List key={source} source={source} picked={chat} onPick={onChat} /></div>
      {chat ? <Thread source={source} id={chat} onBack={() => onChat(null)} />
        : page && <div className="app-chat-pane"><EmptyState icon={<MessageCircle size={22} />} title={t.pick}>{t.pickHint}</EmptyState></div>}
      {facts && <StudentFacts key={chat} id={chat} />}
    </div>
  );
}
