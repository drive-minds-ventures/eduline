import { getDocumentAsync } from 'expo-document-picker';
import * as ImagePicker from 'expo-image-picker';
import { Alert, Platform } from 'react-native';

import type { PickedFile } from './formFile';

export type Picked = PickedFile & { mimeType?: string; size?: number };

type Source = 'camera' | 'photos' | 'files';

/** Shown when the student turned the camera off for the app. */
const NO_CAMERA = 'Камер ашиглах зөвшөөрөл алга. Утасныхаа тохиргооноос Eduline-д камерыг зөвшөөрнө үү.';

/** Android shows at most three buttons; there a tap outside the question cancels it. */
function askSource(): Promise<Source | null> {
  return new Promise((resolve) => {
    Alert.alert(
      'Файл нэмэх',
      'Хаанаас авах вэ?',
      [
        { text: 'Зураг дарах', onPress: () => resolve('camera') },
        { text: 'Зургийн сангаас', onPress: () => resolve('photos') },
        { text: 'Файлаас (PDF)', onPress: () => resolve('files') },
        ...(Platform.OS === 'ios' ? [{ text: 'Болих', style: 'cancel' as const, onPress: () => resolve(null) }] : []),
      ],
      { cancelable: true, onDismiss: () => resolve(null) },
    );
  });
}

/**
 * Lets the student add a file: take a photo, pick one from the phone's photos, or pick a file. On iPhone the file
 * picker alone doesn't show Photos. The browser's own file window offers all of these, so the web goes straight to it.
 *
 * Resolves to the file, null when the student closed it, or a message to show. `types` limits the file picker only:
 * photos always arrive as JPEG or PNG. Throws when the picker can't be opened.
 */
export async function pickFrom(types: string[]): Promise<Picked | string | null> {
  const source = Platform.OS === 'web' ? 'files' : await askSource();
  if (!source) return null;
  if (source === 'files') {
    const res = await getDocumentAsync({ type: types, copyToCacheDirectory: true });
    return res.canceled ? null : (res.assets[0] ?? null);
  }
  if (source === 'camera' && !(await ImagePicker.requestCameraPermissionsAsync()).granted) return NO_CAMERA;
  const options: ImagePicker.ImagePickerOptions = {
    mediaTypes: ['images'],
    quality: 0.8, // still sharp enough to read a passport, and well under the 10 MB limit
    // iPhone photos are HEIC; staff and the text reader need JPEG.
    preferredAssetRepresentationMode: ImagePicker.UIImagePickerPreferredAssetRepresentationMode.Compatible,
  };
  const res = source === 'camera' ? await ImagePicker.launchCameraAsync(options) : await ImagePicker.launchImageLibraryAsync(options);
  const photo = res.canceled ? undefined : res.assets[0];
  if (!photo) return null;
  const mimeType = photo.mimeType ?? 'image/jpeg';
  return {
    uri: photo.uri,
    name: photo.fileName ?? `photo-${Date.now()}.${mimeType === 'image/png' ? 'png' : 'jpg'}`,
    mimeType,
    size: photo.fileSize,
  };
}
