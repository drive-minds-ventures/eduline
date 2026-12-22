// Four small animals seen from the side, facing right. css/shell.css moves the parts: legs (la, lb), tail, head, body.
import type { ReactNode } from 'react';
import type { PetKind } from '../prefs/fun';

const Eye = ({ x, y, r = 1.7 }: { x: number; y: number; r?: number }) => <>
  <g className="pet-awake"><circle cx={x} cy={y} r={r} fill="#231c19" /><circle cx={x + 0.6} cy={y - 0.6} r={r * 0.35} fill="#fff" /></g>
  <path className="pet-asleep" d={`M${x - 2} ${y}q2 1.8 4 0`} fill="none" stroke="#231c19" strokeWidth="1.2" strokeLinecap="round" />
</>;
const Leg = ({ x, y, h, c, w = 4.5, foot, k }: { x: number; y: number; h: number; c: string; w?: number; foot?: string; k: 'a' | 'b' }) => (
  <g className={`pet-leg pet-l${k}`} style={{ transformOrigin: `${x}px ${y}px` }}><path d={`M${x} ${y}v${h}`} stroke={c} strokeWidth={w} strokeLinecap="round" /><path d={`M${x} ${y + h}h1.2`} stroke={foot || c} strokeWidth={w} strokeLinecap="round" /></g>
);

const ART: Record<PetKind, ReactNode> = {
  cat: <>
    <g className="pet-tail" style={{ transformOrigin: '15px 32px' }}><path d="M16 32C6 31 5 22 9 15" fill="none" stroke="#e08a3c" strokeWidth="4.5" strokeLinecap="round" /><path d="M8.6 16.5L9 15" stroke="#fff3e2" strokeWidth="4.5" strokeLinecap="round" /></g>
    <Leg x={22} y={36} h={9} c="#c9752c" k="b" /><Leg x={43} y={36} h={9} c="#c9752c" k="b" />
    <g className="pet-body"><path d="M14 33c0-8 6-11 16-11s18 3 18 11c0 6-4 8-17 8s-17-2-17-8z" fill="#ee9b4b" /><path d="M23 22.5v6M29 22v6.5M35 22.3v6" stroke="#cf7b30" strokeWidth="2.4" strokeLinecap="round" /><path d="M20 39.5c5 1.8 18 1.8 24-.5-2-2.5-21-2.5-24 .5z" fill="#fff3e2" /></g>
    <Leg x={18} y={36} h={9} c="#ee9b4b" foot="#fff3e2" k="a" /><Leg x={39} y={36} h={9} c="#ee9b4b" foot="#fff3e2" k="a" />
    <g className="pet-head" style={{ transformOrigin: '47px 28px' }}><path d="M41 15l1.5-9 7 5zM60 15l-1.5-9-7 5z" fill="#ee9b4b" /><path d="M43 11.5l.7-3.5 2.8 2.2zM58 11.5l-.7-3.5-2.8 2.2z" fill="#f6b3b3" /><ellipse cx="50.5" cy="19" rx="11" ry="9.5" fill="#f2a558" /><ellipse cx="53" cy="23" rx="6" ry="4" fill="#fff3e2" /><path d="M48.5 10v4M52.5 10v4" stroke="#cf7b30" strokeWidth="1.8" strokeLinecap="round" /><Eye x={47.5} y={18.5} /><Eye x={56.5} y={18.5} /><path d="M52 21.5h2.6l-1.3 1.5z" fill="#e2747f" /></g>
  </>,
  corgi: <>
    <g className="pet-tail" style={{ transformOrigin: '12px 28px' }}><path d="M13 28c-4-1-6-4-5-7 3 0 6 2 7 5z" fill="#fff" /></g>
    <Leg x={21} y={38} h={7} c="#d98a35" foot="#fff" w={5} k="b" /><Leg x={45} y={38} h={7} c="#eee4d6" w={5} k="b" />
    <g className="pet-body"><path d="M11 32c0-7 6-9 19-9s21 2 21 9c0 7-5 9-20 9s-20-2-20-9z" fill="#eda04a" /><path d="M41 24c6 0 10 2 10 8 0 6-3 8-9 9-3-4-4-13-1-17z" fill="#fff" /><path d="M16 39c6 2.5 19 2.5 27 1.8-3-3-24-4-27-1.8z" fill="#fff" /></g>
    <Leg x={17} y={38} h={7} c="#eda04a" foot="#fff" w={5} k="a" /><Leg x={41} y={38} h={7} c="#fff" w={5} k="a" />
    <g className="pet-head" style={{ transformOrigin: '48px 28px' }}><path d="M43 16l-2-13 9 8zM60 16l3-13-9 8z" fill="#eda04a" /><path d="M44 11.5l-.8-5 3.8 3.6zM60 11.5l.8-5-3.8 3.6z" fill="#f7c4b4" /><ellipse cx="52" cy="19.5" rx="11" ry="9" fill="#f0a751" /><path d="M52 10.5c1.5 3 2 5 4 7.5 4 1 6 3 5.5 5.5-1 3.5-6 5-10 5s-7.5-1.5-8.5-4c-.5-3 2-5 5-6.5 2-2.5 2.5-4.5 4-7.5z" fill="#fff" /><Eye x={47.5} y={18.5} /><Eye x={57.5} y={18.5} /><ellipse cx="53" cy="22.5" rx="2" ry="1.5" fill="#231c19" /><path className="pet-tongue" d="M51.8 25.5h2.6v2a1.3 1.3 0 0 1-2.6 0z" fill="#f0808d" /></g>
  </>,
  horse: <>
    <g className="pet-tail" style={{ transformOrigin: '12px 23px' }}><path d="M13 23C5 24 4 33 7 41c1-5 3-9 7-11z" fill="#3c2a20" /></g>
    <Leg x={20} y={33} h={12} c="#a8703d" foot="#33251d" w={4.2} k="b" /><Leg x={42} y={33} h={12} c="#a8703d" foot="#33251d" w={4.2} k="b" />
    <g className="pet-body"><path d="M11 28c0-6 5-8 17-8s20 1 20 8-5 9-18 9-19-2-19-9z" fill="#c98b50" /><path d="M23 19.5h13c1 5 .5 8-1 10.5H24c-1.5-3-2-6-1-10.5z" fill="#c0392f" /><path d="M23 27.5h12.5M23 22h13" stroke="#f3c14b" strokeWidth="1.3" /><path d="M23.5 20c1-3 3-3 4-1.5 2 1 4 0 5-2 1.5-1 3 1 3 3.5z" fill="#7b4a26" /></g>
    <Leg x={16} y={33} h={12} c="#c98b50" foot="#33251d" w={4.2} k="a" /><Leg x={38} y={33} h={12} c="#c98b50" foot="#33251d" w={4.2} k="a" />
    <g className="pet-head" style={{ transformOrigin: '43px 27px' }}><path d="M38 24c1-7 5-13 11-16l5 5c-4 5-5 9-5 16-4 3-10 1-11-5z" fill="#c98b50" /><path d="M36.5 23c-.5-8 3-14.5 11-18l3 3.5c-7 3-10 8-10 15z" fill="#3c2a20" /><path d="M48 5.5l1.5-4 2.5 4.5z" fill="#c98b50" /><path d="M48 7c6-3 9 1 13 6 2.5 3 1 6.5-2.5 6-4-.5-9-2-11-5z" fill="#d59a60" /><path d="M58 12.5c3 1.5 4 3.5 3 5.5-1.5 1.5-4 1-6-.5.5-2 1.5-3.5 3-5z" fill="#f1dcc1" /><Eye x={53.5} y={9.8} /><circle cx="60" cy="15" r=".7" fill="#7b4a26" /><path d="M50 14.5l7-3.5M51 7.5l3.5 9.5" stroke="#c0392f" strokeWidth="1" /></g>
  </>,
  eagle: <>
    <g className="pet-tail" style={{ transformOrigin: '20px 34px' }}><path d="M22 33L8 38l4 1.5-2 2.5 4 0 10-4z" fill="#5a4332" /></g>
    <Leg x={29} y={41} h={5} c="#e5a823" w={2.8} k="b" /><Leg x={36} y={41} h={5} c="#e5a823" w={2.8} k="a" />
    <g className="pet-body"><path d="M18 33c0-9 5-14 14-14s14 6 14 13-6 11-14 11-14-4-14-10z" fill="#8a6a50" /><path d="M30 25c8-3 15 1 15 7.5S39 43 33 43c-4-4-5-12-3-18z" fill="#f0e2ce" /><path d="M35 29.5q1.5 1.5 3 0M38.5 34q1.5 1.5 3 0M34 37q1.5 1.5 3 0" fill="none" stroke="#c9ae8f" strokeWidth="1.2" strokeLinecap="round" /></g>
    <g className="pet-wing" style={{ transformOrigin: '30px 25px' }}><path d="M31 24c-9-1-14 5-15 14 3 0 4-1 5-2 0 2-.5 3 0 4 4-1 12-6 10-16z" fill="#6b4f3b" /></g>
    <g className="pet-head" style={{ transformOrigin: '38px 24px' }}><circle cx="39" cy="16" r="10" fill="#f6efe4" /><path d="M31 9.5c0-4 3-5 4-7 .5 2 2 2 3-.5.5 2.5 2 2.5 4 1-.5 2 1 3 1 4z" fill="#f6efe4" /><path d="M48 13c4 0 7 2 6.5 6.5-2 .5-3-1.5-6.5-1z" fill="#f2b632" /><path d="M48 16.8l4 .7" stroke="#b97f12" strokeWidth=".9" /><Eye x={43.5} y={14.5} r={2} /><path d="M40.5 11.2l5 .8" stroke="#9c8a74" strokeWidth="1.3" strokeLinecap="round" /><ellipse cx="42" cy="19.5" rx="2" ry="1.3" fill="#ff9c8f" opacity=".6" /></g>
  </>,
};
export const PETS = Object.keys(ART) as PetKind[];
export const isPet = (k: unknown): k is PetKind => typeof k === 'string' && Object.hasOwn(ART, k);
export const PetArt = ({ kind }: { kind: PetKind }) => <svg viewBox="0 0 72 52" className={`pet-art pet-${kind}`} aria-hidden>{ART[kind]}</svg>;
