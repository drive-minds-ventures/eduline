import * as WebBrowser from 'expo-web-browser';
import { CardSim, ShoppingCart, Smartphone, type LucideIcon } from 'lucide-react-native';

import type { KtOfferIcon } from '@/data/partners/kt';
import { palette } from '@/theme';

/** Offer icon tiles on M42 / M43. */
export const ktOfferStyle: Record<KtOfferIcon, { icon: LucideIcon; bg: string; fg: string }> = {
  sim: { icon: CardSim, bg: palette.greenSoft, fg: palette.greenText },
  rental: { icon: Smartphone, bg: palette.blueSoft, fg: palette.navy },
  purchase: { icon: ShoppingCart, bg: palette.eggshell, fg: palette.eggshellText },
};

/**
 * Opens KT's own site in the in-app browser (Safari View Controller / Chrome Custom Tab).
 * Sign-up, contract and payment all happen there; Eduline only informs.
 */
export async function openKt(url: string) {
  try {
    await WebBrowser.openBrowserAsync(url, { dismissButtonStyle: 'close' });
  } catch (e) {
    console.warn('[kt] could not open browser', e);
  }
}
