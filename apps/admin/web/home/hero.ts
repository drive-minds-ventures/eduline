// The home picture's settings, read defensively: an unknown value is the standard one.
import { useSyncExternalStore } from 'react';
import { useQuery } from '@tanstack/react-query';
import { api } from '../api';
import { usePrefs, usePrefsStore } from '../prefs/store';
import type { HeroSize, HolidayId, HomePrefs, PlaceId, ScenePart, SeasonId, Weather } from '../prefs/home';
import type { MePrefs } from '../prefs/me';
import { HOLIDAYS, isBirthday } from './holidays';

export const PARTS: ScenePart[] = ['morning', 'afternoon', 'sunset', 'night'];
export const SEASONS: SeasonId[] = ['spring', 'summer', 'autumn', 'winter'];
export const WEATHERS: Weather[] = ['none', 'snow', 'rain', 'petals', 'fog', 'aurora'];
const PLACE_IDS: PlaceId[] = ['seoul', 'ub', 'steppe', 'busan', 'jeju', 'gobi', 'campus'];
const SIZES: HeroSize[] = ['full', 'half', 'slim', 'off'];
const one = <T extends string>(v: unknown, all: readonly T[], other: T): T => (all.includes(v as T) ? (v as T) : other);
const line = (v: unknown, max: number) => (typeof v === 'string' ? v.trim().slice(0, max) : '');

export interface Hero {
  place: PlaceId; photos: string[]; time: ScenePart | 'auto'; season: SeasonId | 'auto'; moving: unknown; speed: 'still' | 'calm' | 'normal' | 'lively';
  weather: Weather | 'real'; city: 'seoul' | 'ulaanbaatar'; size: HeroSize; sizeSet: boolean; every: 'day' | 'visit'; zoom: boolean;
  nickname: string; quote: string; quotes: boolean; clocks: boolean; holidays: boolean; birthday?: string;
}
/** `me` is empty while the standard look is on: a nickname or own photo is part of a person's look too. */
export function heroOf(home: HomePrefs, me: MePrefs): Hero {
  const own = Array.isArray(me.photos) ? me.photos : [];
  const chosen = home.place === 'photo' && Array.isArray(me.homePhotos) ? me.homePhotos.filter((id) => own.includes(id)) : [];
  return {
    place: one(home.place, PLACE_IDS, 'seoul'), photos: chosen, time: one(home.time, [...PARTS, 'auto'], 'auto'), season: one(home.season, [...SEASONS, 'auto'], 'auto'),
    moving: home.moving, speed: one(home.speed, ['still', 'calm', 'normal', 'lively'], 'normal'), weather: one(home.weather, [...WEATHERS, 'real'], 'none'),
    city: one(home.weatherCity, ['seoul', 'ulaanbaatar'], 'seoul'), size: one(home.size, SIZES, 'full'), sizeSet: SIZES.includes(home.size as HeroSize),
    every: one(home.every, ['day', 'visit'], 'day'), zoom: home.photoZoom !== false, nickname: line(me.nickname, 40), quote: line(me.quote, 160), quotes: home.quotes !== false,
    clocks: home.clocks === true, holidays: home.holidays === true, birthday: isBirthday(me.birthday) ? me.birthday : undefined,
  };
}
export function useHero(): Hero {
  const { standard } = usePrefsStore();
  const [home] = usePrefs('home');
  const [me] = usePrefs('me');
  return heroOf(home, standard ? {} : me);
}

export interface WeatherNow { kind: '' | 'clear' | 'cloudy' | 'rain' | 'snow' | 'fog'; tempC: number | null }
/** The weather now in one of the two cities (our server asks MET Norway twice an hour). */
export const useWeather = (city: Hero['city'], enabled: boolean) => useQuery({
  queryKey: ['weather', city], enabled, staleTime: 20 * 60_000, refetchInterval: 30 * 60_000, retry: false,
  queryFn: () => api.get<WeatherNow>(`/api/weather?city=${city}`),
});

// "Preview" of a holiday from the panel: only on this screen, until the page is left or it is closed.
let shown: HolidayId | null = null;
const listeners = new Set<() => void>();
export function previewHoliday(h: HolidayId | null) { shown = h && HOLIDAYS.includes(h) ? h : null; listeners.forEach((f) => f()); }
export const useHolidayPreview = () => useSyncExternalStore((f) => { listeners.add(f); return () => { listeners.delete(f); }; }, () => shown);
