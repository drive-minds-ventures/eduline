// The messenger's full-size page (/messages?tab=students&c=<chat>): the list, the open chat and the student's facts side
// by side. The corner window (components/ChatDock.tsx) shows the same chats on every other page.
import { useEffect } from 'react';
import { Navigate, useSearchParams } from 'react-router';
import { ChatTabs, Chats } from '../components/chat/Messenger';
import { useChatSources } from '../components/chat/sources';
import { EmptyState, PageHeader } from '../components/ui';
import type { Me } from '../lib';
import { chatLink, lastSource, pickSource, showSource, type ChatSource } from '../messenger';
import { useMessengerT } from '../messengerText';

export function MessagesScreen({ me }: { me: Me }) {
  const t = useMessengerT();
  const [params, setParams] = useSearchParams();
  const tabs = useChatSources(me);
  const source = pickSource(tabs, params.get('tab'), lastSource());
  const asked = params.get('tab');
  // The tabs come one by one as the server answers: a link's chat waits for its own tab
  const chat = !asked || asked === source ? params.get('c') : null;
  const go = (tab: ChatSource, c: string | null) => {
    showSource(tab);
    setParams((p) => { p.set('tab', tab); if (c) p.set('c', c); else p.delete('c'); return p; }, { replace: tab === source && !!chat });
  };
  useEffect(() => { if (source && source === asked) showSource(source); }, [source, asked]);
  if (!source) return <div className="page"><EmptyState title={t.nobody} /></div>;
  return (
    <div className="page tc-page msgr-page">
      <PageHeader title={t.title} help={t.sub} actions={<ChatTabs tabs={tabs} value={source} onPick={(s) => go(s, null)} />} />
      <Chats page source={source} chat={chat} onChat={(c) => go(source, c)} />
    </div>
  );
}

/** The chats' old addresses (/team-chat, /app/chat, /kt/chat), also with ?c=: bookmarks and links in old messages. */
export function OldChatLink({ source }: { source: ChatSource }) {
  const [params] = useSearchParams();
  return <Navigate replace to={chatLink(source, params.get('c'))} />;
}
