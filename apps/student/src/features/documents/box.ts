import * as DocumentPicker from 'expo-document-picker';
import { useFocusEffect } from 'expo-router';
import { useCallback } from 'react';
import { Linking } from 'react-native';
import { create } from 'zustand';

import type { DocumentBox, DocumentLine } from '@eduline/api';

import type { User } from '@/data/types';
import { criticalFailure } from '@/features/diagnostics/criticalFailure';
import { api, ApiError } from '@/lib/api';

export type { DocumentBox, DocumentLine };

export const MAX_BYTES = 10 * 1024 * 1024;
const STALE_MS = 15_000;

type State = {
  userId: string | null;
  data: DocumentBox | null;
  error: boolean;
  loading: boolean;
  fetchedAt: number;
  /** line id → file name being sent right now */
  sending: Record<string, string>;
  load: (userId: string, force?: boolean) => Promise<void>;
};

/**
 * The document box (GET /v1/documents): the documents the student's current Bitrix24 stage still needs,
 * read live from the checklist staff tick in Bitrix24, plus the files already sent. Shared by the header
 * icon (its dot) and the box screen.
 */
export const useDocumentBox = create<State>((set, get) => ({
  userId: null,
  data: null,
  error: false,
  loading: false,
  fetchedAt: 0,
  sending: {},

  load: async (userId, force) => {
    const s = get();
    const same = s.userId === userId;
    if (same && s.loading) return;
    if (same && !force && Date.now() - s.fetchedAt < STALE_MS) return;
    set(same ? { loading: true } : { userId, data: null, error: false, loading: true, fetchedAt: 0, sending: {} });
    try {
      const data = await api<DocumentBox>('/v1/documents');
      if (get().userId === userId) set({ data, error: false, loading: false, fetchedAt: Date.now() });
    } catch (e) {
      if (get().userId !== userId) return;
      // 403/404: this account has no document box (not a student account). Nothing is asked of it: show the
      // calm empty state, not an error.
      if (e instanceof ApiError && (e.status === 403 || e.status === 404)) {
        set({ data: { linked: false, groups: [], outstanding: 0 }, error: false, loading: false, fetchedAt: Date.now() });
        return;
      }
      console.warn('[documents] load failed', e instanceof Error ? e.message : e);
      set({ error: true, loading: false, fetchedAt: Date.now() });
    }
  },
}));

/** Loads the box when the screen comes into focus (if stale). Returns a pull-to-refresh handler. */
export function useDocumentBoxOnFocus(user: User | null) {
  const load = useDocumentBox((s) => s.load);
  const userId = user?.account ? user.id : null;
  useFocusEffect(
    useCallback(() => {
      if (userId) load(userId);
    }, [userId, load]),
  );
  const refreshing = useDocumentBox((s) => s.loading && s.data !== null);
  const refresh = useCallback(() => {
    if (userId) load(userId, true);
  }, [userId, load]);
  return { refresh: userId ? refresh : undefined, refreshing };
}

const reload = () => {
  const { userId, load } = useDocumentBox.getState();
  if (userId) return load(userId, true);
};

const setSending = (lineId: string, name: string | null) =>
  useDocumentBox.setState((s) => {
    const sending = { ...s.sending };
    if (name == null) delete sending[lineId];
    else sending[lineId] = name;
    return { sending };
  });

/** Open the picker for a PDF or photo. null = cancelled; a string = why it can't be sent. */
export async function pickFile(): Promise<DocumentPicker.DocumentPickerAsset | string | null> {
  const res = await DocumentPicker.getDocumentAsync({ type: ['application/pdf', 'image/*'], copyToCacheDirectory: true });
  if (res.canceled || !res.assets?.[0]) return null;
  const file = res.assets[0];
  if (file.size && file.size > MAX_BYTES) return 'Файл 10MB-аас их байна.';
  return file;
}

/**
 * Send one picked file for checklist line `lineId`: the API hands out a presigned URL, the file goes straight
 * to storage, then the API checks it arrived. Returns an error message, or null.
 */
export async function uploadFile(lineId: string, file: DocumentPicker.DocumentPickerAsset): Promise<string | null> {
  const reportFailure = criticalFailure('document_upload');
  setSending(lineId, file.name);
  try {
    const up = await api<{ id: string; url: string }>('/v1/documents/uploads', {
      method: 'POST',
      body: { requirement: lineId, filename: file.name, contentType: file.mimeType ?? '', sizeBytes: file.size ?? 0 },
    });
    const blob = await (await fetch(file.uri)).blob();
    const put = await fetch(up.url, { method: 'PUT', body: blob, headers: file.mimeType ? { 'Content-Type': file.mimeType } : undefined });
    if (!put.ok) throw new Error(`storage ${put.status}`);
    await api(`/v1/documents/${up.id}/complete`, { method: 'POST' });
    await reload();
    return null;
  } catch (e) {
    reportFailure(e);
    console.warn('[documents] upload failed');
    return 'Илгээж чадсангүй. Интернэтээ шалгаад дахин оролдоно уу.';
  } finally {
    setSending(lineId, null);
  }
}

/** Picker + upload for one line of the box. */
export async function pickAndUpload(line: DocumentLine): Promise<string | null> {
  const file = await pickFile();
  if (file == null || typeof file === 'string') return file;
  return uploadFile(line.id, file);
}

/** The box line for one of the app's own step 3/4 documents ("app:passport"), if the box has it. */
export function useAppLine(docId: string): DocumentLine | undefined {
  return useDocumentBox((s) => s.data?.groups.flatMap((g) => g.items).find((l) => l.id === `app:${docId}`));
}

export async function openFile(fileId: string) {
  try {
    const { url } = await api<{ url: string }>(`/v1/documents/${fileId}/file`);
    await Linking.openURL(url);
  } catch (e) {
    console.warn('[documents] open failed', e instanceof Error ? e.message : e);
  }
}

export async function removeFile(fileId: string) {
  try {
    await api(`/v1/documents/${fileId}`, { method: 'DELETE' });
  } finally {
    await reload();
  }
}

export const fmtSize = (bytes?: number | null) => {
  if (!bytes) return '';
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))}KB`;
  return `${(bytes / 1024 / 1024).toFixed(1)}MB`;
};
