import * as DocumentPicker from 'expo-document-picker';

import { useStep3 } from '@/state/step3';

const formatSize = (bytes?: number) => (bytes ? `${(bytes / 1024 / 1024).toFixed(1)}MB` : '');

/**
 * Pick a PDF/image and attach it to a document slot. No backend yet: the store simulates the upload
 * progress, then marks the file "Шалгаж байна" (being reviewed by the advisor).
 */
export async function pickAndAttach(docId: string) {
  const res = await DocumentPicker.getDocumentAsync({ type: ['application/pdf', 'image/*'], copyToCacheDirectory: false });
  if (res.canceled || !res.assets?.[0]) return;
  const file = res.assets[0];
  if (file.size && file.size > 10 * 1024 * 1024) return 'Файл 10MB-аас их байна.';
  useStep3.getState().attach(docId, file.name, formatSize(file.size));
}
