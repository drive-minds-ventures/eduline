import { Platform } from 'react-native';

/** A file the student picked: `file` on the web, a local `uri` on a phone. */
export type PickedFile = { uri: string; name: string; file?: File };

/**
 * Adds a picked file to a multipart form. On a phone the file is read into a Blob first: Expo's fetch refuses React
 * Native's usual `{ uri, name, type }` part ("Unsupported FormDataPart implementation"), so nothing would be sent.
 */
export async function appendFile(form: FormData, field: string, file: PickedFile): Promise<void> {
  if (Platform.OS === 'web' && file.file) return form.append(field, file.file, file.name);
  form.append(field, await (await fetch(file.uri)).blob(), file.name);
}
