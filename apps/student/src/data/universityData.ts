/**
 * University pages (University Finder data), read from the backend: GET /v1/universities (every page's summary),
 * /v1/study-fields and /v1/universities/{id} (one page's programmes, tuition, scholarships, dorms). Staff keep this
 * data in the database; the app keeps the last copy it read on the device, so the pages open offline and at once,
 * and refreshes it once per launch.
 *
 * Screens go through the hooks in ./hooks.ts. The plain functions below read what is loaded so far and start
 * loading what is missing; a component that calls them (rather than a hook) subscribes with
 * useUniversityDataVersion() so it renders again when the data arrives.
 */
import AsyncStorage from '@react-native-async-storage/async-storage';
import { useEffect } from 'react';
import { create } from 'zustand';

import { api, ApiError } from '@/lib/api';

import { banners, logos } from './universities/images';
import type { UniField, University, UniversityDetail, UniProgram } from './types';

type UniversityData = {
  /** idle → loading → ready (or error when nothing could be read, not even a saved copy). */
  status: 'idle' | 'loading' | 'ready' | 'error';
  universities: University[];
  byId: Map<string, University>;
  fields: Record<string, UniField>;
  details: Record<string, UniversityDetail>;
  /** Pages that couldn't be read: not_found (no such page, or hidden) or error (offline, server down). */
  detailErrors: Record<string, 'not_found' | 'error'>;
  /** When a page last changed ("2026-10-22"), or null before the list is read. */
  updated: string | null;
  /** Bumped on every change, for components that read through the plain functions. */
  version: number;
};

export const useUniversityData = create<UniversityData>(() => ({
  status: 'idle',
  universities: [],
  byId: new Map(),
  fields: {},
  details: {},
  detailErrors: {},
  updated: null,
  version: 0,
}));

const LIST_KEY = 'universities:list:v1';
const detailKey = (id: string) => `universities:detail:v1:${id}`;

type ListCopy = { universities: University[]; fields: Record<string, UniField>; updated: string | null };

function setList(copy: ListCopy) {
  useUniversityData.setState((s) => ({
    status: 'ready',
    universities: copy.universities,
    byId: new Map(copy.universities.map((u) => [u.id, u])),
    fields: copy.fields,
    updated: copy.updated,
    version: s.version + 1,
  }));
}

let listRequest: Promise<void> | null = null;
let listFailedAt = 0;
let listLoadedAt = 0;
/** Staff edit schools in the dashboard (MU-6): a screen that asks after this long reads the backend's copy again. */
const REFRESH_AFTER_MS = 15 * 60_000;
/** After a failure, screens ask again only after this long (or on retry), so an offline phone doesn't loop. */
const RETRY_AFTER_MS = 30_000;

/** Reads the saved copy, then the backend's (once per launch, then again after 15 minutes or a failure). force: retry now. */
export function loadUniversities(force = false): Promise<void> {
  if (listRequest && listLoadedAt && Date.now() - listLoadedAt > REFRESH_AFTER_MS) listRequest = null;
  if (listRequest) return listRequest;
  if (!force && Date.now() - listFailedAt < RETRY_AFTER_MS) return Promise.resolve();
  listRequest = (async () => {
    await null; // never update the store while a component renders (the getters below call this)
    if (useUniversityData.getState().status !== 'ready') useUniversityData.setState({ status: 'loading' });
    if (useUniversityData.getState().universities.length === 0) {
      const saved = await AsyncStorage.getItem(LIST_KEY).catch(() => null);
      if (saved) {
        try {
          setList(JSON.parse(saved) as ListCopy);
        } catch {
          // a broken copy: the backend's replaces it
        }
      }
    }
    try {
      const [list, fields] = await Promise.all([
        api<{ universities: University[]; updated: string | null }>('/v1/universities'),
        api<{ fields: Record<string, UniField> }>('/v1/study-fields'),
      ]);
      const copy: ListCopy = { universities: list.universities, fields: fields.fields, updated: list.updated };
      setList(copy);
      listLoadedAt = Date.now();
      AsyncStorage.setItem(LIST_KEY, JSON.stringify(copy)).catch(() => undefined);
    } catch (e) {
      listRequest = null; // try again when a screen asks after RETRY_AFTER_MS
      listFailedAt = Date.now();
      if (e instanceof ApiError && e.status === 401) {
        // not signed in yet: signing in clears the wait (clearUniversityRetryWait)
        if (useUniversityData.getState().status === 'loading') useUniversityData.setState({ status: 'idle' });
        return;
      }
      if (useUniversityData.getState().universities.length === 0) useUniversityData.setState({ status: 'error' });
      console.warn('[universities] could not load the list', e);
    }
  })();
  return listRequest;
}

const detailRequests = new Map<string, Promise<void>>();
const detailFailedAt = new Map<string, number>();
const detailLoadedAt = new Map<string, number>();

/** Reads one page's saved copy, then the backend's (once per launch, then again after 15 minutes). */
export function loadDetail(id: string): Promise<void> {
  if (Date.now() - (detailLoadedAt.get(id) ?? Date.now()) > REFRESH_AFTER_MS) detailRequests.delete(id);
  const pending = detailRequests.get(id);
  if (pending) return pending;
  if (Date.now() - (detailFailedAt.get(id) ?? 0) < RETRY_AFTER_MS) return Promise.resolve();
  const request = (async () => {
    await null; // never update the store while a component renders
    const set = (d: UniversityDetail) =>
      useUniversityData.setState((s) => {
        const detailErrors = { ...s.detailErrors };
        delete detailErrors[id];
        return { details: { ...s.details, [id]: d }, detailErrors, version: s.version + 1 };
      });
    if (!useUniversityData.getState().details[id]) {
      const saved = await AsyncStorage.getItem(detailKey(id)).catch(() => null);
      if (saved) {
        try {
          set(JSON.parse(saved) as UniversityDetail);
        } catch {
          // replaced below
        }
      }
    }
    try {
      const d = await api<UniversityDetail>(`/v1/universities/${encodeURIComponent(id)}`);
      set(d);
      detailLoadedAt.set(id, Date.now());
      AsyncStorage.setItem(detailKey(id), JSON.stringify(d)).catch(() => undefined);
    } catch (e) {
      detailRequests.delete(id);
      detailFailedAt.set(id, Date.now());
      const notFound = e instanceof ApiError && e.status === 404;
      if (notFound || !useUniversityData.getState().details[id]) {
        useUniversityData.setState((s) => ({
          detailErrors: { ...s.detailErrors, [id]: notFound ? 'not_found' : 'error' },
          version: s.version + 1,
        }));
      }
      if (!notFound) console.warn('[universities] could not load', id, e);
    }
  })();
  detailRequests.set(id, request);
  return request;
}

/** Called when the account changes: read again at once rather than after RETRY_AFTER_MS (the pages themselves are
 * the same for every account, so the loaded copy stays). */
export function clearUniversityRetryWait() {
  listFailedAt = 0;
  detailFailedAt.clear();
}

/** Every page loaded so far (starts loading them). */
export function getUniversities(): University[] {
  void loadUniversities();
  return useUniversityData.getState().universities;
}

/** Fields of study by key (starts loading them). */
export function getUniFields(): Record<string, UniField> {
  void loadUniversities();
  return useUniversityData.getState().fields;
}

export function findUniversity(id: string | undefined): University | null {
  if (!id) return null;
  void loadUniversities();
  return useUniversityData.getState().byId.get(id) ?? null;
}

/** A page's detail if loaded; otherwise null, and it starts loading. */
export function loadUniversityDetail(id: string | undefined): UniversityDetail | null {
  if (!id) return null;
  const hit = useUniversityData.getState().details[id];
  if (!hit) void loadDetail(id);
  return hit ?? null;
}

/** Program ids are `${universityId}~${index}`. */
export function findProgram(programId: string | undefined): { program: UniProgram; university: University } | null {
  if (!programId) return null;
  const [uid, i] = programId.split('~');
  const university = findUniversity(uid);
  const program = loadUniversityDetail(uid)?.programs[Number(i)];
  return university && program ? { program, university } : null;
}

/** For components that read through the functions above: renders again when the data changes. */
export function useUniversityDataVersion(): number {
  useEffect(() => {
    void loadUniversities();
  }, []);
  return useUniversityData((s) => s.version);
}

/** Logos and banners ship with the app, by the page's slug; a university added later has none until a release. */
export const universityLogo = (slug: string): number | undefined => logos[slug];
export const universityBanner = (slug: string): number | undefined => banners[slug];
