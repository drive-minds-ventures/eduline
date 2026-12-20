import type { AppVersionStatus, UpdateRequired } from '@eduline/api';
import { AppState, Linking } from 'react-native';
import { create } from 'zustand';

import { api } from '@/lib/api';
import { onUpdateRequired } from '@/lib/auth';

/**
 * Is this build still served by the API, and is there a newer one in the store?
 *
 * The API keeps serving older builds for months, but not for ever: below its minimum every request is answered
 * 426 `update_required` and the app shows UpdateRequiredScreen instead of its screens (the session is kept, so the
 * student is still signed in after updating). Below the store's latest build, Home shows UpdateBanner.
 * Backend: platform/appversion, GET /v1/app/version. See "Old app versions" in the root AGENTS.md.
 */
type State = {
  /** Set when the API refuses this build: the whole app is replaced by the update screen. */
  required: UpdateRequired | null;
  /** The store link, when a newer build exists (and this one still works). */
  availableUrl: string | null;
  /** The banner was closed; it stays closed until the app restarts. */
  dismissed: boolean;
  checking: boolean;
  /** Asks the API about this build. Offline or an API without the route: nothing changes. */
  check: () => Promise<void>;
  dismiss: () => void;
};

export const useAppUpdate = create<State>((set, get) => ({
  required: null,
  availableUrl: null,
  dismissed: false,
  checking: false,

  check: async () => {
    if (get().checking) return;
    set({ checking: true });
    try {
      const s = await api<AppVersionStatus>('/v1/app/version', { auth: false });
      set({
        required: s.updateRequired ? { minVersion: s.minVersion, storeUrl: s.storeUrl } : null,
        availableUrl: s.updateAvailable && !s.updateRequired ? s.storeUrl : null,
      });
    } catch {
      // Not reachable right now: keep what we know.
    } finally {
      set({ checking: false });
    }
  },
  dismiss: () => set({ dismissed: true }),
}));

/**
 * Call once on launch: checks this build now and each time the app comes back to the front (students leave it
 * open for days; coming back from the store after updating clears the screen), and follows refusals from any
 * other request.
 */
export function watchAppUpdate() {
  const off = onUpdateRequired((required) => useAppUpdate.setState({ required }));
  const { check } = useAppUpdate.getState();
  void check();
  const sub = AppState.addEventListener('change', (state) => {
    if (state === 'active') void check();
  });
  return () => {
    off();
    sub.remove();
  };
}

export function openStore(url: string | null) {
  if (url) Linking.openURL(url).catch(() => {});
}
