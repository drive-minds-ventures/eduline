// The chat bubble in the bottom right corner of every page, with what is unread; a preview of a new message beside it;
// and the window it opens, a small messenger that stays open from page to page. On /messages the page is the messenger,
// so the corner is empty there.
import { useCallback, useEffect, useRef, useState } from 'react';
import { useLocation, useNavigate } from 'react-router';
import { ChevronDown, Maximize2, MessagesSquare, X } from 'lucide-react';
import type { Me } from '../lib';
import { chatLink, closePreview, lastSource, openChat, pickSource, setWindow, showChat, showSource, useMessenger, type Incoming } from '../messenger';
import { useMessengerT } from '../messengerText';
import { countLabel } from './AppPanel';
import { ChatTabs, Chats } from './chat/Messenger';
import { useChatSources } from './chat/sources';
import { useOpenRecord } from './RecordView';
import { Avatar } from './ui';

const MOVED = 'et_chat_moved';
const OFFERED = 'et_tour_offered'; // the first tour was offered, so this person knew the dashboard before (Tour.tsx)

export function ChatDock({ me }: { me: Me }) {
  const t = useMessengerT();
  const nav = useNavigate();
  const onPage = useLocation().pathname === '/messages';
  const openRecord = useOpenRecord();
  const tabs = useChatSources(me);
  const { open, asked, preview, chat, source: at } = useMessenger();
  const source = pickSource(tabs, at, lastSource());
  const unread = tabs.reduce((n, x) => n + x.unread, 0);
  const fab = useRef<HTMLButtonElement>(null);
  const win = useRef<HTMLElement>(null);
  const [moved, setMoved] = useState(() => {
    try {
      if (localStorage.getItem(MOVED)) return false;
      if (localStorage.getItem(OFFERED) === '1') return true;
      localStorage.setItem(MOVED, '1');
    } catch { /* private mode: say nothing */ }
    return false;
  });
  const gotIt = () => { setMoved(false); try { localStorage.setItem(MOVED, '1'); } catch { /* ignore */ } };

  // A chat asked for from a preview, a desktop notification or the bell
  const has = !!asked && tabs.some((x) => x.id === asked.source);
  useEffect(() => {
    if (!asked) return;
    if (has) {
      showChat(asked.source, asked.chatId);
      if (onPage) nav(chatLink(asked.source, asked.chatId)); else setWindow(true);
    } else if (asked.dealId) openRecord({ entityTypeId: 2, id: asked.dealId });
    openChat(null);
  }, [asked]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => { if (onPage) closePreview(); }, [onPage]);

  const show = open && !onPage && !!source;
  const close = useCallback(() => { setWindow(false); fab.current?.focus(); }, []);
  useEffect(() => {
    if (!show) return;
    win.current?.focus();
    const esc = (e: KeyboardEvent) => {
      // Someone typing on the page, or a dialog, menu or tour above the window, has Escape first
      if (e.key !== 'Escape' || e.defaultPrevented || document.querySelector('.overlay, .popover, .tour-layer')) return;
      const el = document.activeElement;
      if (el && el !== document.body && el !== fab.current && !win.current?.contains(el)) return;
      e.preventDefault();
      close();
    };
    window.addEventListener('keydown', esc);
    return () => window.removeEventListener('keydown', esc);
  }, [show, close]);

  if (!source || onPage) return null;
  const c = chat[source] ?? null;
  return (
    <>
      {show && (
        <section ref={win} className="msgr-win" role="dialog" aria-label={t.title} tabIndex={-1}>
          <header className="msgr-head">
            <ChatTabs tabs={tabs} value={source} onPick={showSource} />
            <button type="button" className="icon-btn msgr-full" aria-label={t.full} title={t.full} onClick={() => { setWindow(false); nav(chatLink(source, c)); }}><Maximize2 size={16} /></button>
            <button type="button" className="icon-btn" aria-label={t.closeWindow} title={t.closeWindow} onClick={close}><X size={18} /></button>
          </header>
          {preview && <Preview key={preview.id} m={preview} inside />}
          <Chats source={source} chat={c} onChat={(id) => showChat(source, id)} />
        </section>
      )}
      {!show && preview && <Preview key={preview.id} m={preview} />}
      {!show && !preview && moved && (
        <div className="msgr-pop msgr-moved" role="note">
          <b>{t.movedTitle}</b><p>{t.moved}</p>
          <button type="button" className="btn btn-sm btn-primary" onClick={gotIt}>{t.gotIt}</button>
        </div>
      )}
      <button ref={fab} type="button" className={`chat-fab ${show ? 'chat-fab-on' : ''}`} data-tour="teamchat" aria-expanded={show}
        aria-label={show ? t.closeWindow : t.open(unread)} title={show ? t.closeWindow : t.title}
        onClick={() => { if (show) close(); else { gotIt(); setWindow(true); } }}>
        {show ? <ChevronDown size={24} /> : <MessagesSquare size={22} />}
        {!show && unread > 0 && <span className="nav-count" aria-hidden>{countLabel(unread)}</span>}
      </button>
    </>
  );
}

const SHOWN_MS = 8000;

/** Who wrote, in which chat, and the first words. Goes away by itself, but not while someone is reaching for it. */
function Preview({ m, inside = false }: { m: Incoming; inside?: boolean }) {
  const t = useMessengerT();
  const [held, setHeld] = useState(false);
  useEffect(() => {
    if (held) return;
    const h = setTimeout(closePreview, SHOWN_MS);
    return () => clearTimeout(h);
  }, [held]);
  const where = m.where || { students: t.studentChat, kt: t.ktChat, staff: t.staffChat, pages: '' }[m.source];
  return (
    <div className={inside ? 'msgr-strip' : 'msgr-pop'} role="status" onMouseEnter={() => setHeld(true)} onMouseLeave={() => setHeld(false)} onFocus={() => setHeld(true)} onBlur={() => setHeld(false)}>
      <button type="button" className="msgr-pop-open" onClick={() => openChat(m)}>
        <Avatar name={m.who || '?'} size={36} />
        <span><b>{m.who}</b><small className="muted">{where}</small><span className="msgr-pop-text">{m.text}</span></span>
      </button>
      <button type="button" className="icon-btn icon-btn-xs" aria-label={t.closePreview} title={t.closePreview} onClick={closePreview}><X size={15} /></button>
    </div>
  );
}
