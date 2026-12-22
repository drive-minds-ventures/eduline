// "Make it yours", the Alerts and chat tab.
import { useState } from 'react';
import { Play, Plus, Trash2 } from 'lucide-react';
import { useMe } from '../../lib';
import { useAppAccess } from '../../components/AppPanel';
import { useFinMe } from '../../finance';
import { useKtMe } from '../../kt';
import { BUBBLES, PAPERS, useChatLook } from '../../shell/ChatTools';
import { strings } from '../../shell/order';
import { cleanRanges, isQuiet } from '../../shell/quiet';
import { cleanReplies, MAX_REPLIES } from '../../shell/replies';
import { playTone, TONES } from '../../shell/sound';
import { useShell } from '../../shell/text';
import { Group, More, Pick, Tiles, Toggle } from '../kit';
import type { AlertPrefs, ChatLook, QuietRange, Tone } from '../alerts';
import { usePrefs } from '../store';

const off = (o: object) => (Object.values(o).some((v) => v !== undefined && v !== false) ? o : undefined);
export function AlertsPanel() {
  const s = useShell().alerts;
  const me = useMe().data;
  const chat = !!useAppAccess().data?.chatInbox;
  const kt = !!useKtMe().data?.can.workspace;
  const fin = !!useFinMe().data;
  const [a, set] = usePrefs('alerts');
  const [permission, setPermission] = useState(() => ('Notification' in window ? Notification.permission : 'unsupported'));
  const [, tick] = useState(0);
  const tone = TONES.includes(a.tone as Tone) ? a.tone! : 'ding';
  const volume = typeof a.volume === 'number' ? Math.min(100, Math.max(0, a.volume)) : 60;
  const ranges = cleanRanges(a.quiet);
  const putRanges = (next: QuietRange[]) => set({ quiet: next.length ? next : undefined });
  const kinds = (['kt', 'finance', 'todos', 'quiet'] as const).filter((k) => (k === 'kt' ? kt : k === 'finance' ? fin : !!me?.persona.bitrixUserId));
  const muted = strings(a.muted);
  return (
    <>
      <Group title={s.popups} hint={s.popupsHint}>
        {permission === 'unsupported' ? <p className="muted">{s.unsupported}</p> : permission === 'denied' ? <p className="text-warning">{s.blocked}</p>
          : <Toggle label={s.popups} value={permission === 'granted' && localStorage.getItem('et_chat_alerts_off') !== '1'} onChange={(on) => {
            // The same switch as in the menu under the person's name (useChatAlerts.ts)
            if (on) localStorage.removeItem('et_chat_alerts_off'); else localStorage.setItem('et_chat_alerts_off', '1');
            localStorage.setItem('et_chat_alerts_asked', '1');
            window.dispatchEvent(new Event('et-alerts'));
            if (on && Notification.permission === 'default') void Notification.requestPermission().then((p) => { setPermission(p); window.dispatchEvent(new Event('et-alerts')); });
            else setPermission(Notification.permission);
            tick((x) => x + 1);
          }} />}
        <Toggle label={s.sound} value={a.sound === true} onChange={(v) => { set({ sound: v || undefined }); if (v) playTone(tone, volume); }} />
        {a.sound === true && <>
          <Pick<Tone> label={s.tone} value={tone} options={TONES.map((t) => ({ value: t, label: s.tones[t] }))} onChange={(v) => { set({ tone: v === 'ding' ? undefined : v }); playTone(v, volume); }} />
          <div className="cz-line"><label className="cz-line-text" htmlFor="cz-volume">{s.volume}</label><span className="cz-range"><input id="cz-volume" type="range" min={0} max={100} step={5} value={volume} onChange={(e) => set({ volume: Number(e.target.value) })} /><b className="tnum">{volume}%</b><button type="button" className="btn btn-sm" onClick={() => playTone(tone, volume)}><Play size={14} /> {s.test}</button></span></div>
        </>}
        <Toggle label={s.hideText} hint={s.hideTextHint} value={a.hideText === true} onChange={(v) => set({ hideText: v || undefined })} />
      </Group>
      <Group title={s.quiet} hint={s.quietHint}>
        {isQuiet(ranges) && <p className="cz-note">{s.quietNow}</p>}
        {ranges.map((r, i) => {
          const put = (patch: Partial<QuietRange>) => putRanges(ranges.map((x, j) => (j === i ? { ...x, ...patch } : x)));
          return (
            <div key={i} className="quiet-row">
              <label>{s.from}<input type="time" value={r.from} onChange={(e) => e.target.value && put({ from: e.target.value })} /></label>
              <label>{s.to}<input type="time" value={r.to} onChange={(e) => e.target.value && put({ to: e.target.value })} /></label>
              {r.from > r.to && <small className="muted">{s.night}</small>}
              <button type="button" className="icon-btn" title={s.remove} aria-label={`${s.remove}: ${r.from} ${r.to}`} onClick={() => putRanges(ranges.filter((_, j) => j !== i))}><Trash2 size={16} /></button>
              <span className="day-row" role="group">{[1, 2, 3, 4, 5, 6, 0].map((d) => <button key={d} type="button" aria-pressed={r.days.includes(d)} className={r.days.includes(d) ? 'on' : ''} onClick={() => put({ days: r.days.includes(d) ? r.days.filter((x) => x !== d) : [...r.days, d].sort() })}>{s.days[d]}</button>)}</span>
            </div>
          );
        })}
        {ranges.length < 10 && <button type="button" className="btn btn-sm cz-add" onClick={() => putRanges([...ranges, { from: '19:00', to: '09:00', days: [0, 1, 2, 3, 4, 5, 6] }])}><Plus size={15} /> {s.quietAdd}</button>}
      </Group>
      {kinds.length > 0 && <Group title={s.also} hint={s.alsoHint}>
        {kinds.map((k) => <Toggle key={k} label={s.kinds[k]} value={a.also?.[k] === true} onChange={(v) => set((now) => ({ also: off({ ...now.also, [k]: v || undefined }) }))} />)}
      </Group>}
      <Replies />
      {(chat || !!me) && <More label={s.look}><ChatLooks /></More>}
      {muted.length > 0 && <Group title={s.mutedN(muted.length)}><button type="button" className="btn btn-sm cz-add" onClick={() => set({ muted: undefined })}>{s.unmuteAll}</button></Group>}
    </>
  );
}

function Replies() {
  const s = useShell().alerts;
  const [a, set] = usePrefs('alerts');
  const list = cleanReplies(a.replies);
  const put = (next: AlertPrefs['replies']) => set({ replies: next?.length ? next : undefined });
  return (
    <Group title={s.replies} hint={s.repliesHint}>
      {!list.length && <p className="muted">{s.noReplies}</p>}
      {list.map((r) => (
        <div key={r.id} className="reply-edit">
          <textarea rows={2} maxLength={1500} aria-label={s.replyLabel} placeholder={s.replyPh} value={r.text} onChange={(e) => put(list.map((x) => (x.id === r.id ? { ...x, text: e.target.value } : x)))} />
          <button type="button" className="btn btn-sm" title={s.putName} onClick={() => put(list.map((x) => (x.id === r.id ? { ...x, text: `${x.text}${x.text && !x.text.endsWith(' ') ? ' ' : ''}{name}` } : x)))}>{'{name}'}</button>
          <button type="button" className="icon-btn" title={s.remove} aria-label={`${s.remove}: ${r.text.slice(0, 30)}`} onClick={() => put(list.filter((x) => x.id !== r.id))}><Trash2 size={16} /></button>
        </div>
      ))}
      {list.length < MAX_REPLIES && <button type="button" className="btn btn-sm cz-add" onClick={() => put([...list, { id: Date.now().toString(36), text: list.length ? '' : s.replyPh }])}><Plus size={15} /> {s.replyAdd}</button>}
    </Group>
  );
}

function ChatLooks() {
  const s = useShell().alerts;
  const [a, set] = usePrefs('alerts');
  const look = useChatLook();
  const c = a.chat || {};
  const put = (patch: ChatLook) => set((now) => ({ chat: off({ ...now.chat, ...patch }) as ChatLook | undefined }));
  const bubble = BUBBLES.find((x) => x === c.bubble); const paper = PAPERS.find((x) => x === c.paper);
  return (
    <>
      <div className="app-thread chat-sample" {...look.attrs} aria-hidden>
        <div className="app-msgs"><div className="app-msg them"><div className="app-bubble">{s.sample[0]}</div></div><div className="app-msg us"><div className="app-bubble">{s.sample[1]}</div></div></div>
      </div>
      <div className="cz-line"><span className="cz-line-text">{s.bubble}</span>
        <span className="swatches" role="radiogroup" aria-label={s.bubble}>{([undefined, ...BUBBLES] as const).map((b) => <button key={b || 'usual'} type="button" role="radio" aria-checked={bubble === b} data-bubble={b} className={`bubble-swatch ${bubble === b ? 'on' : ''}`} title={s.bubbles[b || 'standard']} aria-label={s.bubbles[b || 'standard']} onClick={() => put({ bubble: b })} />)}</span></div>
      <Tiles label={s.paper} min={92} value={paper || 'none'} onChange={(v) => put({ paper: v === 'none' ? undefined : (v as ChatLook['paper']) })} options={(['none', ...PAPERS] as const).map((x) => ({ value: x, label: s.papers[x], art: <span className="paper-art" data-paper={x} /> }))} />
      <Pick label={s.text} value={c.text === 'small' || c.text === 'large' ? c.text : 'normal'} options={(['small', 'normal', 'large'] as const).map((x) => ({ value: x, label: s.texts[x] }))} onChange={(v) => put({ text: v === 'normal' ? undefined : v })} />
      <Pick label={s.enter} hint={s.enterHint} value={c.enter === 'line' ? 'line' : 'send'} options={(['send', 'line'] as const).map((x) => ({ value: x, label: s.enters[x] }))} onChange={(v) => put({ enter: v === 'line' ? 'line' : undefined })} />
    </>
  );
}
