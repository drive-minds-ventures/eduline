import {
  Inter_400Regular,
  Inter_500Medium,
  Inter_600SemiBold,
  Inter_700Bold,
} from '@expo-google-fonts/inter';
import { Montserrat_700Bold, Montserrat_800ExtraBold } from '@expo-google-fonts/montserrat';

export * from './colors';
export * from './groups';
export * from './layout';
export * from './typography';

/** Pass to `useFonts(fontAssets)` in the root layout. */
export const fontAssets = {
  Inter_400Regular,
  Inter_500Medium,
  Inter_600SemiBold,
  Inter_700Bold,
  Montserrat_700Bold,
  Montserrat_800ExtraBold,
};
