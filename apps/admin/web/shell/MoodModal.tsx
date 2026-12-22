// "My status": an emoji, a few words and until when. Teammates see it.
import { useState } from 'react';
import { Modal } from '../components/ui';
import { oneEmoji } from './icons';
import { untilTime, useMine, useMyMood, type Until } from './mood';
import { useShell } from './text';

const EMOJI = ['🍜', '☕', '👥', '🎓', '🎧', '🏠', '🌴', '🤒', '🚗', '📞', '🔥', '😊'];
export default function MoodModal({ onClose }: { onClose: () => void }) {
  const s = useShell().mood;
  const now = useMyMood();
  const [, set] = useMine();
  const [emoji, setEmoji] = useState(now?.emoji || '');
  const [text, setText] = useState(now?.text || '');
  const [until, setUntil] = useState<Until>('today');
  const empty = !emoji && !text.trim();
  const save = () => { if (empty) return; set({ mood: { emoji, text: text.trim().slice(0, 60), until: untilTime(until) } }); onClose(); };
  return (
    <Modal title={s.title} onClose={onClose} size="sm" footer={<>
      {now && <button type="button" className="btn btn-ghost" onClick={() => { set({ mood: undefined }); onClose(); }}>{s.clear}</button>}
      <button type="button" className="btn btn-primary" disabled={empty} onClick={save}>{s.save}</button>
    </>}>
      <div className="mood-form">
        <p className="muted">{s.hint}</p>
        <div className="mood-ready">{s.ready.map(([e, x]) => <button key={e} type="button" className={`chip ${emoji === e && text === x ? 'chip-on' : ''}`} aria-pressed={emoji === e && text === x} onClick={() => { setEmoji(e); setText(x); }}>{e} {x}</button>)}</div>
        <label className="form-row"><span className="form-label">{s.text}</span><input value={text} maxLength={60} placeholder={s.textPh} onChange={(e) => setText(e.target.value)} onKeyDown={(e) => { if (e.key === 'Enter' && !e.nativeEvent.isComposing) save(); }} /></label>
        <div className="form-row"><span className="form-label">{s.emoji}</span>
          <div className="emoji-row" role="group" aria-label={s.emoji}>
            {EMOJI.map((e) => <button key={e} type="button" className={`emoji-pick ${emoji === e ? 'on' : ''}`} aria-pressed={emoji === e} onClick={() => setEmoji(emoji === e ? '' : e)}>{e}</button>)}
            {/* Win + . or the phone's keyboard types any other */}
            <input className="emoji-own" value={EMOJI.includes(emoji) ? '' : emoji} aria-label={s.emoji} placeholder="+" onChange={(e) => setEmoji(oneEmoji(e.target.value))} />
          </div>
        </div>
        <div className="form-row"><span className="form-label">{s.until}</span>
          <div className="cz-pick" role="radiogroup" aria-label={s.until}>{(['m30', 'h1', 'today', 'keep'] as const).map((u) => <button key={u} type="button" role="radio" aria-checked={until === u} className={until === u ? 'on' : ''} onClick={() => setUntil(u)}>{s.untils[u]}</button>)}</div>
        </div>
      </div>
    </Modal>
  );
}
