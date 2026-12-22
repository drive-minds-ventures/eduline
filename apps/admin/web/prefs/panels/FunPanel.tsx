// "Make it yours", the Fun tab: my picture, the pet and the garden first; celebrations, sound and pointer below.
import { useRef, useState } from 'react';
import { ImagePlus, Play, Square } from 'lucide-react';
import { useMe } from '../../lib';
import { Avatar, useToast } from '../../components/ui';
import { tryCheer } from '../../celebrate';
import { AMBIENTS, ambientVolume, playAmbient, stopAmbient, useAmbient } from '../../shell/ambient';
import { AvatarArt, FACES, goodAvatar, MyAvatar, RINGS } from '../../shell/faces';
import { GardenView, useGarden } from '../../shell/Garden';
import { oneEmoji } from '../../shell/icons';
import { useMine } from '../../shell/mood';
import { isPet, PetArt, PETS } from '../../shell/PetArt';
import { useShell } from '../../shell/text';
import type { CheerStyle, FunPrefs, PetKind } from '../fun';
import { Group, More, Pick, Tiles, Toggle } from '../kit';
import type { MePrefs } from '../me';
import { deletePhoto, uploadPhoto } from '../photos';
import { usePrefs } from '../store';

const CHEERS: CheerStyle[] = ['confetti', 'fireworks', 'hats', 'plane', 'none'];
const EMOJI = ['😀', '😎', '🥳', '🤓', '🦊', '🐼', '🐱', '🦄', '🐎', '🦅', '🌸', '🌵', '⭐', '🔥', '🍀', '☕'];
export function FunPanel() {
  const s = useShell().fun;
  const [f, set] = usePrefs('fun');
  const n = useGarden();
  const playing = useAmbient();
  const pet = isPet(f.pet?.kind) ? f.pet : undefined;
  const volume = typeof f.ambientVolume === 'number' ? Math.min(100, Math.max(0, f.ambientVolume)) : 40;
  const cheer = CHEERS.find((c) => c === f.cheer) || 'confetti';
  return (
    <>
      <AvatarGroup />
      <Group title={s.pet} hint={s.petHint}>
        <Tiles<PetKind | 'none'> label={s.pet} min={92} value={pet?.kind || 'none'} onChange={(v) => set((now) => ({ pet: v === 'none' ? undefined : { ...now.pet, kind: v } }))} options={[{ value: 'none', label: s.pets.none, art: <span className="art-none" /> }, ...PETS.map((k) => ({ value: k, label: s.pets[k], art: <span className="art-pet"><PetArt kind={k} /></span> }))]} />
        {pet && <>
          <label className="cz-line"><span className="cz-line-text">{s.petName}</span><input className="cz-input" value={pet.name || ''} maxLength={20} placeholder={s.pets[pet.kind]} onChange={(e) => set({ pet: { ...pet, name: e.target.value || undefined } })} /></label>
          <Pick label={s.petPlace} value={pet.place === 'corner' ? 'corner' : 'side'} options={(['side', 'corner'] as const).map((x) => ({ value: x, label: s.petPlaces[x] }))} onChange={(v) => set({ pet: { ...pet, place: v === 'corner' ? 'corner' : undefined } })} />
        </>}
      </Group>
      <Group title={s.garden} hint={s.gardenHint}>
        <GardenView n={n} />
        <p className="muted small">{n ? s.grown(n) : s.seed}</p>
        <Toggle label={s.gardenSide} value={f.gardenInSide === true} onChange={(v) => set({ gardenInSide: v || undefined })} />
      </Group>
      <Group title={s.cheer} hint={s.cheerHint}>
        <Pick<CheerStyle> label={s.cheerStyle} value={cheer} options={CHEERS.map((c) => ({ value: c, label: s.cheers[c] }))} onChange={(v) => { set({ cheer: v === 'confetti' ? undefined : v }); tryCheer(v); }} />
        {cheer !== 'none' && <button type="button" className="btn btn-sm cz-add" onClick={() => tryCheer(cheer)}><Play size={14} /> {s.tryIt}</button>}
      </Group>
      <More label={s.ambient}>
        <p className="muted small">{s.ambientHint}</p>
        <div className="cz-line"><span className="cz-pick icon-pick">{AMBIENTS.map((k) => <button key={k} type="button" aria-pressed={playing === k} className={playing === k ? 'on' : ''} onClick={() => (playing === k ? stopAmbient() : playAmbient(k, volume))}>{playing === k ? <Square size={11} fill="currentColor" aria-hidden /> : <Play size={13} aria-hidden />} {s.ambients[k]}</button>)}</span>
          <span className="cz-range"><input type="range" min={0} max={100} step={5} value={volume} aria-label={s.ambient} onChange={(e) => { const v = Number(e.target.value); set({ ambientVolume: v }); ambientVolume(v); }} /><b className="tnum">{volume}%</b></span></div>
      </More>
      <More label={`${s.pointer}, ${s.feel}`}>
        <Pick label={s.pointer} value={(['big', 'paw', 'star', 'feather'] as const).find((x) => x === f.pointer) || 'normal'} options={(['normal', 'big', 'paw', 'star', 'feather'] as const).map((x) => ({ value: x, label: s.pointers[x] }))} onChange={(v) => set({ pointer: v === 'normal' ? undefined : (v as FunPrefs['pointer']) })} />
        <Pick label={s.feel} value={f.feel === 'calm' || f.feel === 'bouncy' ? f.feel : 'normal'} options={(['calm', 'normal', 'bouncy'] as const).map((x) => ({ value: x, label: s.feels[x] }))} onChange={(v) => set({ feel: v === 'normal' ? undefined : v })} />
      </More>
    </>
  );
}

type Kind = 'none' | 'photo' | 'emoji' | 'face';
function AvatarGroup() {
  const s = useShell().fun;
  const toast = useToast();
  const name = useMe().data?.actual.name || '';
  const [me, set] = useMine();
  const now = goodAvatar(me.avatar);
  const [open, setOpen] = useState<Kind>(now?.kind || 'none');
  const [busy, setBusy] = useState(false);
  const file = useRef<HTMLInputElement>(null);
  // An avatar photo isn't in me.photos (those are backgrounds): the old one is deleted when another takes its place
  const put = (avatar: MePrefs['avatar']) => {
    const old = now?.kind === 'photo' && avatar?.value !== now.value ? now.value : '';
    set({ avatar });
    if (old) void deletePhoto(old).catch(() => undefined);
  };
  const ring = now?.ring;
  const upload = async (f?: File) => {
    if (!f) return;
    setBusy(true);
    try { put({ kind: 'photo', value: await uploadPhoto(f, 'avatar'), ring }); } catch { toast(s.photoFailed, 'error'); } finally { setBusy(false); }
  };
  return (
    <Group title={s.avatar} hint={s.avatarHint}>
      <div className="avatar-now"><MyAvatar size={56} usual={<Avatar name={name} size={56} />} />
        <span className="cz-pick" role="radiogroup" aria-label={s.avatar}>{(['none', 'face', 'emoji', 'photo'] as const).map((k) => <button key={k} type="button" role="radio" aria-checked={open === k} className={open === k ? 'on' : ''} onClick={() => { setOpen(k); if (k === 'none') put(undefined); }}>{s.kinds[k]}</button>)}</span></div>
      {open === 'face' && <div className="face-row" role="radiogroup" aria-label={s.kinds.face}>{Object.keys(FACES).map((k) => <button key={k} type="button" role="radio" aria-checked={now?.kind === 'face' && now.value === k} title={s.faces[k]} aria-label={s.faces[k]} className={now?.kind === 'face' && now.value === k ? 'on' : ''} onClick={() => put({ kind: 'face', value: k, ring })}><AvatarArt avatar={{ kind: 'face', value: k }} size={48} /></button>)}</div>}
      {open === 'emoji' && <div className="emoji-row" role="group" aria-label={s.kinds.emoji}>{EMOJI.map((e) => <button key={e} type="button" className={`emoji-pick ${now?.kind === 'emoji' && now.value === e ? 'on' : ''}`} aria-pressed={now?.kind === 'emoji' && now.value === e} onClick={() => put({ kind: 'emoji', value: e, ring })}>{e}</button>)}
        <input className="emoji-own" placeholder="+" aria-label={s.kinds.emoji} value={now?.kind === 'emoji' && !EMOJI.includes(now.value) ? now.value : ''} onChange={(ev) => { const e = oneEmoji(ev.target.value); if (e) put({ kind: 'emoji', value: e, ring }); }} /></div>}
      {open === 'photo' && <><button type="button" className="btn btn-sm cz-add" disabled={busy} onClick={() => file.current?.click()}><ImagePlus size={15} /> {now?.kind === 'photo' ? s.change : s.upload}</button><input ref={file} type="file" hidden accept="image/jpeg,image/png,image/webp" onChange={(e) => { void upload(e.target.files?.[0]); e.target.value = ''; }} /></>}
      {now && <div className="cz-line"><span className="cz-line-text">{s.ring}</span><span className="swatches" role="radiogroup" aria-label={s.ring}><button type="button" role="radio" aria-checked={!ring} className={`swatch-none ${!ring ? 'on' : ''}`} title={s.noRing} aria-label={s.noRing} onClick={() => put({ ...now, ring: undefined })} />{RINGS.map((c) => <button key={c} type="button" role="radio" aria-checked={ring === c} className={ring === c ? 'on' : ''} aria-label={c} style={{ background: c }} onClick={() => put({ ...now, ring: c })} />)}</span></div>}
    </Group>
  );
}
