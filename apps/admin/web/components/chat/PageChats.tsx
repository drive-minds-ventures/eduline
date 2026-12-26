// The Facebook and Instagram chats of the person's own students, in the messenger. New people are answered on Харилцагч;
// their chat comes here once the customer centre has handed them over.
import { useEffect } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, IdCard } from 'lucide-react';
import { useT } from '../../i18n';
import { useMessengerT } from '../../messengerText';
import { useOnScreen } from '../../messenger';
import { shortTime } from '../../screens/TeamChat';
import { useSocialThread, useSocialThreads } from '../../social';
import { useSocialText } from '../../socialText';
import { useOpenRecord } from '../RecordView';
import { SocialThread } from '../social/SocialThread';
import { Avatar } from '../ui';

export function PageChatList({ picked, onPick }: { picked: string | null; onPick: (id: string) => void }) {
  const { lang } = useT();
  const x = useSocialText();
  const items = useSocialThreads(true).data?.items || [];
  return (
    <ul className="app-convs">
      {items.map((c) => (
        <li key={c.id}>
          <button type="button" className={`app-conv ${String(c.id) === picked ? 'on' : ''} ${c.unread ? 'app-conv-unread' : ''}`} aria-current={String(c.id) === picked || undefined} onClick={() => onPick(String(c.id))}>
            <Avatar name={c.name || x.channel[c.channel]} size={34} />
            <span className="app-conv-main"><b>{c.name || x.channel[c.channel]}<span className="xtag">{x.channel[c.channel]}</span></b><small>{c.lastText}</small></span>
            <span className="app-conv-side">
              <small className="muted">{shortTime(c.lastAt, lang)}</small>
              {c.unread && <span className="app-unread" role="img" aria-label={x.unread} />}
            </span>
          </button>
        </li>
      ))}
    </ul>
  );
}

export function PageChatThread({ id, onBack }: { id: string; onBack: () => void }) {
  const t = useMessengerT();
  const x = useSocialText();
  const open = useOpenRecord();
  useOnScreen('pages', id);
  const line = useSocialThreads(true).data?.items.find((c) => String(c.id) === id);
  const thread = useSocialThread(Number(id)).data?.thread;
  // Opening a chat reads it, so the counts change
  const qc = useQueryClient();
  const loaded = !!thread;
  useEffect(() => { if (loaded) void qc.invalidateQueries({ queryKey: ['social', 'threads'] }); }, [qc, loaded, id]);
  const channel = line?.channel ?? thread?.channel;
  const name = line?.name || thread?.name || (channel ? x.channel[channel] : '…');
  return (
    <div className="app-chat-pane">
      <div className="app-chat-head">
        <button type="button" className="icon-btn tc-back" onClick={onBack} aria-label={t.back}><ArrowLeft size={18} /></button>
        <Avatar name={name} size={38} />
        <div className="app-chat-who"><b>{name}</b>{channel && <small className="msgr-sub">{x.channel[channel]}</small>}</div>
        {!!line?.dealId && <button type="button" className="btn btn-sm" title={t.openCard} onClick={() => open({ entityTypeId: 2, id: line.dealId! })}><IdCard size={15} /> {t.card}</button>}
      </div>
      <SocialThread id={Number(id)} onDeleted={onBack} />
    </div>
  );
}
