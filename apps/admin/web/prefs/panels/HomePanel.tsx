// "Make it yours", the Home tab: the picture at the top of the home page, how it feels, and the way into editing the
// page's blocks. The choices most people make come first; the rest is folded.
import { useMemo, useRef, useState, type ReactNode } from 'react';
import { useLocation, useNavigate } from 'react-router';
import { Check, ImagePlus, LayoutDashboard, Trash2 } from 'lucide-react';
import { useT } from '../../i18n';
import { useCustomize } from '../Customize';
import { Group, More, Pick, Tiles, Toggle } from '../kit';
import { deletePhoto, photoUrl, uploadPhoto } from '../photos';
import { usePrefs } from '../store';
import type { HolidayId, Mover, PlaceId } from '../home';
import { heroOf, PARTS, previewHoliday, SEASONS, useHolidayPreview, useWeather, WEATHERS } from '../../home/hero';
import { HOLIDAYS } from '../../home/holidays';
import { MOVERS, moversOf, PLACES, Scene } from '../../home/scenes';
import { useHomeText } from '../../home/text';
import { seasonOf } from '../../components/Art';
import { useZonedNow } from '../../components/Cheer';
import { timeZoneFor } from '../../../shared/milestones';

const HOME_PATHS = ['/', '/mine', '/team', '/overview'];
const NONE = {};
const pad = (n: number) => String(n).padStart(2, '0');

export function HomePanel() {
  const h = useHomeText();
  const { lang } = useT();
  const [home, set] = usePrefs('home');
  const [me, setMe] = usePrefs('me');
  const hero = heroOf(home, me);
  const customize = useCustomize();
  const nav = useNavigate();
  const loc = useLocation();
  const now = useZonedNow(timeZoneFor(undefined));
  const tilePart = hero.time === 'auto' ? 'afternoon' : hero.time;
  const season = hero.season === 'auto' ? seasonOf(now.local.getMonth() + 1) : hero.season;
  const preview = useHolidayPreview();
  const sky = useWeather(hero.city, hero.weather === 'real');

  // ---------- my photos
  const photos = Array.isArray(me.photos) ? me.photos : [];
  const picked = (Array.isArray(me.homePhotos) ? me.homePhotos : []).filter((id) => photos.includes(id));
  const usingPhoto = home.place === 'photo' && picked.length > 0;
  const file = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [sure, setSure] = useState('');
  const add = async (files: FileList | null) => {
    if (!files?.length) return;
    setBusy(true); setError('');
    try {
      for (const f of [...files].slice(0, 6)) {
        const id = await uploadPhoto(f, 'background');
        setMe((x) => ({ photos: [id, ...(x.photos || [])], homePhotos: [...(x.homePhotos || []), id] }));
        set({ place: 'photo' });
      }
    } catch { setError(h.photoFailed); }
    setBusy(false);
    if (file.current) file.current.value = '';
  };
  const togglePhoto = (id: string) => {
    const on = picked.includes(id) && usingPhoto;
    const next = on ? picked.filter((x) => x !== id) : usingPhoto ? [...picked, id] : [id];
    setMe({ homePhotos: next.length ? next : undefined });
    set({ place: next.length ? 'photo' : undefined });
  };
  const remove = async (id: string) => {
    setSure(''); setError('');
    try {
      await deletePhoto(id);
      setMe((x) => { const left = (x.homePhotos || []).filter((y) => y !== id); return { photos: (x.photos || []).filter((y) => y !== id), homePhotos: left.length ? left : undefined }; });
    } catch { setError(h.deleteFailed); }
  };

  const place = usingPhoto ? 'photo' : hero.place;
  // The little pictures: by day unless a time is chosen, since at night the places look alike
  const tiles = useMemo(() => PLACES.map((p) => ({ value: p as PlaceId | 'photo', label: h.places[p], art: <Scene place={p} part={tilePart} season={season} on={NONE} still half /> })), [h, tilePart, season]);
  const pickPlace = (v: PlaceId | 'photo') => {
    if (v !== 'photo') return set({ place: v === 'seoul' ? undefined : v });
    if (!photos.length) return file.current?.click();
    setMe({ homePhotos: picked.length ? picked : [photos[0]] });
    set({ place: 'photo' });
  };
  const moves = moversOf(hero.place, hero.moving);
  const moverName = (m: Mover) => (m === 'walkers' && hero.place === 'gobi' ? h.camels : m === 'train' && hero.place === 'busan' ? h.ktx : h.movers[m]);

  // ---------- birthday, "MM-DD"
  const [bm, bd] = (hero.birthday || '-').split('-').map(Number);
  const [month, setMonth] = useState(bm || 0);
  const birth = (m: number, d: number) => { setMonth(m); setMe({ birthday: m && d ? `${pad(m)}-${pad(Math.min(d, new Date(2024, m, 0).getDate()))}` : undefined }); };
  const monthName = (m: number) => (lang === 'mn' ? `${m}-р сар` : new Date(2024, m - 1, 1).toLocaleDateString(lang === 'ko' ? 'ko-KR' : 'en-GB', { month: 'long' }));

  const edit = () => { customize(null); nav({ pathname: HOME_PATHS.includes(loc.pathname) ? loc.pathname : '/', search: '?edit=home' }); };

  return (
    <>
      <section className="cz-group home-panel-edit">
        <span className="cz-line-text">{h.page}<small>{h.pageHint}</small></span>
        <button type="button" className="btn" onClick={edit}><LayoutDashboard size={16} /> {h.editHome}</button>
      </section>
      <Group title={h.picture} hint={h.pictureHint}>
        <Tiles label={h.picture} min={128} value={place} onChange={pickPlace} options={[...tiles, { value: 'photo', label: h.places.photo, art: photos.length ? <img src={photoUrl(picked[0] || photos[0])} alt="" /> : <span className="home-panel-add"><ImagePlus size={22} /></span> }]} />
        <Pick label={h.size} value={hero.size} options={(['full', 'half', 'slim', 'off'] as const).map((v) => ({ value: v, label: h.sizes[v] }))} onChange={(v) => set({ size: v })} />
      </Group>

      <Group title={h.myPhotos} hint={h.myPhotosHint}>
        {photos.length > 0 && (
          <div className="home-photos">
            {photos.map((id) => {
              const on = usingPhoto && picked.includes(id);
              return (
                <div key={id} className={`home-photo ${on ? 'on' : ''}`}>
                  <button type="button" aria-pressed={on} aria-label={h.usePhoto} title={h.usePhoto} onClick={() => togglePhoto(id)}><img src={photoUrl(id)} alt={h.photoOwn} loading="lazy" />{on && <Check size={14} className="cz-tick" aria-hidden />}</button>
                  {sure === id ? <span className="home-sure">{h.deleteSure}<button type="button" className="btn btn-sm" onClick={() => remove(id)}>{h.yes}</button><button type="button" className="btn btn-sm btn-ghost" onClick={() => setSure('')}>{h.no}</button></span>
                    : <button type="button" className="icon-btn icon-btn-xs home-photo-del" title={h.removePhoto} aria-label={h.removePhoto} onClick={() => setSure(id)}><Trash2 size={14} /></button>}
                </div>
              );
            })}
          </div>
        )}
        <input ref={file} type="file" accept="image/*" multiple hidden onChange={(e) => add(e.target.files)} />
        <div><button type="button" className="btn btn-sm" disabled={busy} onClick={() => file.current?.click()}><ImagePlus size={15} /> {busy ? h.adding : h.addPhoto}</button></div>
        {error && <p className="text-danger small" role="alert">{error}</p>}
        {usingPhoto && <Toggle label={h.zoom} value={hero.zoom} onChange={(v) => set({ photoZoom: v ? undefined : false })} />}
      </Group>

      <Group title={h.mood}>
        <Pick label={h.time} value={hero.time} options={[{ value: 'auto', label: h.auto }, ...PARTS.map((v) => ({ value: v, label: h.parts[v] }))]} onChange={(v) => set({ time: v === 'auto' ? undefined : v })} />
        <Pick label={h.season} value={hero.season} options={[{ value: 'auto', label: h.auto }, ...SEASONS.map((v) => ({ value: v, label: h.seasons[v] }))]} onChange={(v) => set({ season: v === 'auto' ? undefined : v })} />
        <Pick label={h.weather} value={hero.weather} options={[...WEATHERS, 'real' as const].map((v) => ({ value: v, label: h.weathers[v] }))} onChange={(v) => set({ weather: v === 'none' ? undefined : v })} />
        {hero.weather === 'real' && (
          <>
            <Pick label={h.weatherCity} value={hero.city} options={[{ value: 'seoul', label: h.places.seoul }, { value: 'ulaanbaatar', label: { mn: 'Улаанбаатар', en: 'Ulaanbaatar', ko: '울란바토르' }[lang] }]} onChange={(v) => set({ weatherCity: v === 'seoul' ? undefined : v })} />
            <p className="muted small">{(sky.error || (sky.data && !sky.data.kind)) ? `${h.weatherNone} ` : ''}{h.weatherCredit}</p>
          </>
        )}
      </Group>

      <Group title={h.greeting}>
        <Text label={h.nickname} hint={h.nicknameHint} max={40} value={typeof me.nickname === 'string' ? me.nickname : ''} onChange={(v) => setMe({ nickname: v || undefined })} />
        <Text label={h.quote} hint={h.quoteHint} max={160} value={typeof me.quote === 'string' ? me.quote : ''} onChange={(v) => setMe({ quote: v || undefined })} />
      </Group>

      <More label={{ mn: 'Бусад тохиргоо', en: 'More options', ko: '더 많은 설정' }[lang]}>
        <Pick label={h.every} value={hero.every} options={[{ value: 'day', label: h.everyDay }, { value: 'visit', label: h.everyVisit }]} onChange={(v) => set({ every: v === 'day' ? undefined : v })} />
        {!usingPhoto && (
          <div className="cz-line"><span className="cz-line-text" id="cz-moves">{h.moves}</span>
            <span className="cz-pick" role="group" aria-labelledby="cz-moves">{[...MOVERS[hero.place].on, ...MOVERS[hero.place].can].map((m) => <button key={m} type="button" aria-pressed={!!moves[m]} className={moves[m] ? 'on' : ''} onClick={() => set((x) => ({ moving: { ...(x.moving || {}), [m]: !moves[m] } }))}>{moverName(m)}</button>)}</span>
          </div>
        )}
        <Pick label={h.speed} value={hero.speed} options={(['still', 'calm', 'normal', 'lively'] as const).map((v) => ({ value: v, label: h.speeds[v] }))} onChange={(v) => set({ speed: v === 'normal' ? undefined : v })} />
        <Toggle label={h.quotes} value={hero.quotes} onChange={(v) => set({ quotes: v ? undefined : false })} />
        <Toggle label={h.clocks} value={hero.clocks} onChange={(v) => set({ clocks: v || undefined })} />
        <Toggle label={h.holidaysOn} hint={h.holidaysHint} value={hero.holidays} onChange={(v) => set({ holidays: v || undefined })} />
        <div className="cz-line"><span className="cz-line-text">{h.birthday}</span>
          <span className="home-birth">
            <select aria-label={h.month} value={month || ''} onChange={(e) => birth(Number(e.target.value), Number(e.target.value) ? bd || 1 : 0)}><option value="">{h.none}</option>{Array.from({ length: 12 }, (_, i) => <option key={i} value={i + 1}>{monthName(i + 1)}</option>)}</select>
            {month > 0 && <select aria-label={h.day} value={bd || 1} onChange={(e) => birth(month, Number(e.target.value))}>{Array.from({ length: new Date(2024, month, 0).getDate() }, (_, i) => <option key={i} value={i + 1}>{i + 1}</option>)}</select>}
          </span>
        </div>
        <div className="cz-line"><span className="cz-line-text" id="cz-preview">{h.previewLabel}</span>
          <span className="cz-pick" role="group" aria-labelledby="cz-preview">{HOLIDAYS.map((x: HolidayId) => <button key={x} type="button" aria-pressed={preview === x} className={preview === x ? 'on' : ''} onClick={() => previewHoliday(preview === x ? null : x)}>{h.holidayNames[x]}</button>)}</span>
        </div>
      </More>
    </>
  );
}

/** One line of the person's own text. Kept while typing, saved as they go (the store waits before sending). */
function Text({ label, hint, value, max, onChange }: { label: ReactNode; hint: string; value: string; max: number; onChange: (v: string) => void }) {
  return <label className="home-text"><span className="cz-line-text">{label}</span><input value={value} maxLength={max} onChange={(e) => onChange(e.target.value)} /><small>{hint}</small></label>;
}
