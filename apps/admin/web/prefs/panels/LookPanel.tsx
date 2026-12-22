// "Make it yours", the Look tab: colours, light or dark, text size and what is behind the page first; the rest folded.
import { useRef, useState } from 'react';
import { ImagePlus } from 'lucide-react';
import { coloursOf, FONTS, isHex, THEMES, tokensOf } from '../applyLook';
import { Group, More, Pick, Tiles, Toggle } from '../kit';
import type { LookPrefs, ThemeId } from '../look';
import { useLookText } from '../lookText';
import { photoUrl, uploadPhoto } from '../photos';
import { usePrefs } from '../store';

const keys = <T extends string>(o: Record<T, string>) => Object.keys(o) as T[];
const ACCENTS = ['#06284b', '#0b5c8a', '#1f7a6d', '#25663a', '#8a4b12', '#b3261e', '#a3295f', '#5a3ea6', '#3d4350'];
/** 'normal' is the standard, and standard is kept as "nothing chosen". */
const chosen = <T extends string>(v: T, std: string): T | undefined => (v === std ? undefined : v);

/** A tiny page in a look's own colours. */
export function MiniPage({ look }: { look: LookPrefs }) {
  const v = tokensOf(look), c = coloursOf(look);
  const page = v['--bg'] || c.page, card = v['--surface'] || c.card, side = v['--side'] || c.side, accent = v['--brand'] || c.accent, line = v['--border'] || '#e7dfcf', ink = v['--text'] || '#2a2721';
  return (
    <svg viewBox="0 0 116 62" preserveAspectRatio="xMidYMid slice" className="look-mini">
      <rect width="116" height="62" fill={page} /><rect width="27" height="62" fill={side} /><path d="M27 0v62" stroke={line} />
      <rect x="5" y="7" width="8" height="8" rx="2.5" fill={accent} />{[22, 30, 38].map((y, i) => <rect key={y} x="5" y={y} width={i ? 15 : 18} height="3.4" rx="1.7" fill={i ? ink : accent} opacity={i ? 0.35 : 1} />)}
      <rect x="35" y="9" width="72" height="44" rx="5" fill={card} stroke={line} /><rect x="42" y="16" width="34" height="4.4" rx="2" fill={ink} /><rect x="42" y="25" width="54" height="3" rx="1.5" fill={ink} opacity=".4" /><rect x="42" y="31" width="44" height="3" rx="1.5" fill={ink} opacity=".4" />
      <rect x="42" y="40" width="24" height="8" rx="4" fill={accent} />
    </svg>
  );
}

export function ThemeTiles() {
  const s = useLookText();
  const [look, set] = usePrefs('look');
  const own = look.custom && isHex(look.custom.accent) ? look.custom : null;
  const ids: (ThemeId | 'custom')[] = [...keys(THEMES as Record<ThemeId, any>), ...(own ? ['custom' as const] : [])];
  return (
    <Tiles label={s.theme} value={look.theme || 'eduline'} onChange={(v) => set({ theme: v === 'eduline' ? undefined : v, accent: undefined, seasonal: undefined })}
      options={ids.map((id) => ({ value: id, label: id === 'custom' && own?.name ? own.name : s.themes[id], art: <MiniPage look={{ theme: id, custom: look.custom, mode: look.mode }} /> }))} />
  );
}
export function TextSize() {
  const s = useLookText();
  const [look, set] = usePrefs('look');
  return <Pick label={s.text} value={look.text || 'normal'} options={keys(s.texts).map((v) => ({ value: v, label: s.texts[v] }))} onChange={(v) => set({ text: chosen(v, 'normal') })} />;
}
export function ModePick() {
  const s = useLookText();
  const [look, set] = usePrefs('look');
  return <Pick label={s.mode} hint={look.mode === 'evening' ? s.modeHint : undefined} value={look.mode || 'light'} options={keys(s.modes).map((v) => ({ value: v, label: s.modes[v] }))} onChange={(v) => set({ mode: chosen(v, 'light') })} />;
}

export function LookPanel() {
  const s = useLookText();
  const [look, set] = usePrefs('look');
  const [me, setMe] = usePrefs('me');
  const photos = Array.isArray(me.photos) ? me.photos : [];
  const file = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const add = async (f?: File) => {
    if (!f) return;
    setBusy(true); setError(false);
    try {
      const id = await uploadPhoto(f, 'background');
      setMe((x) => ({ photos: [id, ...(x.photos || [])] }));
      set({ background: 'photo', photo: id });
    } catch { setError(true); }
    setBusy(false);
    if (file.current) file.current.value = '';
  };
  const usingPhoto = look.background === 'photo' && photos.includes(look.photo || '');
  const background = look.background === 'photo' && !usingPhoto ? 'plain' : look.background || 'plain';
  const c = coloursOf(look);
  const colour = (k: 'page' | 'card' | 'side' | 'accent', label: string) => (
    <label><input type="color" value={c[k]} onChange={(e) => {
      const v = e.target.value;
      set((now) => { const { page, card, side, accent } = coloursOf(now); return { theme: 'custom', custom: { ...now.custom, page, card, side, accent, [k]: v }, accent: undefined, seasonal: undefined }; });
    }} />{label}</label>
  );
  const line = <K extends 'side' | 'corners' | 'cards' | 'spacing' | 'rows' | 'width' | 'motion'>(k: K, label: string, words: Record<NonNullable<LookPrefs[K]>, string>, std = 'normal') => (
    <Pick label={label} value={(look[k] as string) || std} options={(Object.keys(words) as string[]).map((v) => ({ value: v, label: (words as Record<string, string>)[v] }))} onChange={(v) => set({ [k]: chosen(v, std) } as Partial<LookPrefs>)} />
  );
  return (
    <>
      <Group title={s.theme} hint={s.themeHint}><ThemeTiles /><ModePick /><TextSize /></Group>
      <Group title={s.background}>
        <Tiles label={s.background} value={background} min={104}
          onChange={(v) => {
            if (v !== 'photo') return set({ background: chosen(v, 'plain') });
            if (!photos.length) return file.current?.click();
            set({ background: 'photo', photo: photos.includes(look.photo || '') ? look.photo : photos[0] });
          }}
          options={keys(s.backgrounds).map((v) => ({ value: v, label: s.backgrounds[v], art: v === 'photo' && !photos.length ? <span className="look-font"><ImagePlus size={20} /></span> : v === 'photo' ? <img src={photoUrl(photos.includes(look.photo || '') ? look.photo! : photos[0])} alt="" /> : <span className={`look-bg look-bg-${v}`} /> }))} />
        {usingPhoto && (
          <>
            {photos.length > 1 && <div className="look-photos">{photos.map((id) => <button key={id} type="button" aria-pressed={id === look.photo} aria-label={s.photoOwn} className={id === look.photo ? 'on' : ''} onClick={() => set({ photo: id })}><img src={photoUrl(id)} alt="" loading="lazy" /></button>)}</div>}
            <div className="look-row"><button type="button" className="btn btn-sm" disabled={busy} onClick={() => file.current?.click()}><ImagePlus size={15} /> {busy ? s.adding : s.addPhoto}</button><span className="muted small">{s.photoHint}</span></div>
          </>
        )}
        <input ref={file} type="file" accept="image/*" hidden onChange={(e) => add(e.target.files?.[0])} />
        {error && <p className="text-danger small" role="alert">{s.photoFailed}</p>}
      </Group>

      <More label={s.more}>
        <div className="cz-line"><span className="cz-line-text">{s.accent}</span>
          <span className="look-accent">
            <button type="button" className={`swatch-none ${look.accent ? '' : 'on'}`} title={s.accentTheme} aria-label={s.accentTheme} aria-pressed={!look.accent} onClick={() => set({ accent: undefined })} />
            {ACCENTS.map((x) => <button key={x} type="button" style={{ background: x }} aria-label={x} aria-pressed={look.accent === x} className={look.accent === x ? 'on' : ''} onClick={() => set({ accent: x })} />)}
            <input type="color" aria-label={s.accentOwn} title={s.accentOwn} value={c.accent} onChange={(e) => set({ accent: e.target.value })} />
          </span>
        </div>
        <div className="cz-line-text">{s.builder}<small>{s.builderHint}</small></div>
        <div className="look-builder">{colour('page', s.page)}{colour('card', s.card)}{colour('side', s.sidebar)}{colour('accent', s.button)}</div>
        <Toggle label={s.seasonal} hint={s.seasonalHint} value={look.seasonal === true} onChange={(v) => set({ seasonal: v || undefined })} />
        {line('side', s.side, s.sides, 'theme')}
        {line('corners', s.corners, s.cornersList)}
        {line('cards', s.cards, s.cardsList)}
        <Toggle label={s.glass} hint={s.glassHint} value={look.glass === true} onChange={(v) => set({ glass: v || undefined })} />
        <Toggle label={s.safe} hint={s.safeHint} value={look.safeColours === true} onChange={(v) => set({ safeColours: v || undefined })} />
        <div className="cz-line-text">{s.font}</div>
        <Tiles label={s.font} min={104} value={look.font || 'inter'} onChange={(v) => set({ font: chosen(v, 'inter') })}
          options={keys(FONTS as Record<NonNullable<LookPrefs['font']>, string>).map((f) => ({ value: f, label: s.fonts[f], art: <span className="look-font" style={{ fontFamily: FONTS[f] || "'Inter Variable', sans-serif" }}>Аөү 가 Ag</span> }))} />
        <Toggle label={s.bold} value={look.bold === true} onChange={(v) => set({ bold: v || undefined })} />
        <Pick label={s.zoom} value={String(look.zoom || 100)} options={['90', '100', '110', '120', '130'].map((v) => ({ value: v, label: `${v}%` }))} onChange={(v) => set({ zoom: v === '100' ? undefined : (Number(v) as LookPrefs['zoom']) })} />
        {line('spacing', s.spacing, s.spacings)}
        {line('rows', s.rows, s.rowsList)}
        {line('width', s.width, s.widths)}
        {line('motion', s.motion, s.motions)}
      </More>
    </>
  );
}
