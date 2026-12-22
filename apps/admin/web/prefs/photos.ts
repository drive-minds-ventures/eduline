// A person's own pictures: shrunk in the browser (a phone photo is 5-12 MB, the server takes 3), then kept by the
// server. Their ids are in me.photos.
import { api } from '../api';
import { goPath } from '../backend';

export const photoUrl = (id: string) => goPath(`/api/prefs/photos/${encodeURIComponent(id)}`);

export async function shrink(file: File, max: number): Promise<Blob> {
  const bmp = await createImageBitmap(file, { imageOrientation: 'from-image' });
  const k = Math.min(1, max / Math.max(bmp.width, bmp.height));
  const c = document.createElement('canvas');
  c.width = Math.max(1, Math.round(bmp.width * k)); c.height = Math.max(1, Math.round(bmp.height * k));
  c.getContext('2d')!.drawImage(bmp, 0, 0, c.width, c.height);
  bmp.close();
  return new Promise((ok, no) => c.toBlob((b) => (b ? ok(b) : no(new Error('picture'))), 'image/jpeg', 0.84));
}

export async function uploadPhoto(file: File, kind: 'background' | 'avatar'): Promise<string> {
  const form = new FormData();
  form.append('kind', kind);
  form.append('file', await shrink(file, kind === 'avatar' ? 256 : 2200), 'photo.jpg');
  return (await api.post<{ id: string }>('/api/prefs/photos', form)).id;
}
export const deletePhoto = (id: string) => api.del(`/api/prefs/photos/${encodeURIComponent(id)}`);
