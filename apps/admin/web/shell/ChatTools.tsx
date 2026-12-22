// What a person adds to the chat for themselves: saved replies, muting, colours. Shared by the inbox and the student card.
import { useState } from 'react';
import { BellOff, BellRing, MessageSquareText, Pencil } from 'lucide-react';
import { Popover, useToast } from '../components/ui';
import { usePrefs } from '../prefs/store';
import { useCustomize } from '../prefs/Customize';
import { strings } from './order';
import { cleanReplies, fillReply } from './replies';
import { useShell } from './text';

/** Puts a saved reply in the box. Nothing is sent until the person presses Send. Not there for someone without replies. */
export function ReplyPicker({ name, disabled, onPick }: { name?: string; disabled?: boolean; onPick: (text: string) => void }) {
  const s = useShell().alerts;
  const [prefs] = usePrefs('alerts');
  const customize = useCustomize();
  const [open, setOpen] = useState(false);
  const list = cleanReplies(prefs.replies);
  if (!list.length) return null;
  return (
    <Popover open={open} setOpen={setOpen} width={320} portal
      trigger={<button type="button" className="btn btn-sm" disabled={disabled} aria-expanded={open} onClick={() => setOpen(!open)}><MessageSquareText size={14} aria-hidden /> {s.pickReply}</button>}>
      <div className="menu">
        {list.map((r) => <button key={r.id} type="button" className="menu-item reply-item" onClick={() => { onPick(fillReply(r.text, name)); setOpen(false); }}>{fillReply(r.text, name)}</button>)}
        <div className="menu-sep" />
        <button type="button" className="menu-item" onClick={() => { setOpen(false); customize('alerts'); }}><Pencil size={14} aria-hidden /> {s.manage}</button>
      </div>
    </Popover>
  );
}

export function useMuted() {
  const [prefs, set] = usePrefs('alerts');
  const muted = strings(prefs.muted);
  return { muted, isMuted: (id?: string) => !!id && muted.includes(id), flip: (id: string) => { const next = muted.includes(id) ? muted.filter((x) => x !== id) : [...muted, id].slice(-300); set({ muted: next.length ? next : undefined }); } };
}
export function MuteButton({ id }: { id: string }) {
  const s = useShell().alerts;
  const toast = useToast();
  const m = useMuted();
  const on = m.isMuted(id);
  return <button type="button" className={`icon-btn ${on ? 'is-muted' : ''}`} aria-pressed={on} title={on ? s.unmute : s.mute} aria-label={on ? s.unmute : s.mute} onClick={() => { m.flip(id); toast(on ? s.unmute : s.muted); }}>{on ? <BellOff size={17} /> : <BellRing size={17} />}</button>;
}

export const BUBBLES = ['ocean', 'forest', 'rose', 'violet', 'sun', 'ink'] as const;
export const PAPERS = ['dots', 'ulzii', 'planes', 'waves'] as const;
/** The chat's look as attributes for css/shell.css, and which key sends. */
export function useChatLook() {
  const c = usePrefs('alerts')[0].chat || {};
  const one = <T extends string>(v: unknown, all: readonly T[]) => all.find((x) => x === v);
  const attrs = { 'data-bubble': one(c.bubble, BUBBLES), 'data-paper': one(c.paper, PAPERS), 'data-chat-text': one(c.text, ['small', 'large'] as const) } as Record<string, string | undefined>;
  return { attrs, enterSends: c.enter !== 'line' };
}
/** Does this Enter send? Standard: Enter sends and Shift+Enter is a new line. "New line": the other way round. */
export const sendsNow = (e: { shiftKey: boolean; ctrlKey: boolean; metaKey: boolean }, enterSends: boolean) => (enterSends ? !e.shiftKey : e.shiftKey || e.ctrlKey || e.metaKey);
