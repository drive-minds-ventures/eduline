import AsyncStorage from '@react-native-async-storage/async-storage';
import Constants from 'expo-constants';
import { Platform } from 'react-native';

/**
 * Session tokens for the Eduline API (backend/, modules/authn).
 *  - access token: 15 min JWT sent as `Authorization: Bearer …`
 *  - refresh token: 30 days, single use — every refresh returns a new pair
 * Kept in AsyncStorage so students stay signed in after a restart.
 * TODO: move the refresh token to expo-secure-store (Keychain / Keystore) on native.
 */

/**
 * API base URL. EXPO_PUBLIC_API_URL wins. In development without it, use the machine running Metro
 * (so a phone on the same Wi-Fi reaches the API on port 8080 without editing .env).
 */
export const API_URL = (() => {
  const fromEnv = process.env.EXPO_PUBLIC_API_URL;
  if (fromEnv) return fromEnv.replace(/\/$/, '');
  const host = Constants.expoConfig?.hostUri?.split(':')[0];
  if (__DEV__ && host && Platform.OS !== 'web') return `http://${host}:8080`;
  return 'http://localhost:8080';
})();

export type Tokens = {
  accessToken: string;
  accessExpiresAt: string;
  refreshToken: string;
  refreshExpiresAt: string;
  accountId: string;
};

const STORAGE_KEY = 'eduline.auth.v1';
// AsyncStorage touches `window` during web static rendering; skip storage there.
const canStore = Platform.OS !== 'web' || typeof window !== 'undefined';

let tokens: Tokens | null = null;
let loaded = false;
let refreshing: Promise<Tokens | null> | null = null;
const signedOutListeners = new Set<() => void>();

async function load() {
  if (loaded) return;
  loaded = true;
  if (!canStore) return;
  try {
    const raw = await AsyncStorage.getItem(STORAGE_KEY);
    tokens = raw ? (JSON.parse(raw) as Tokens) : null;
  } catch {
    tokens = null;
  }
}

export async function setTokens(next: Tokens | null) {
  tokens = next;
  loaded = true;
  if (!canStore) return;
  if (next) await AsyncStorage.setItem(STORAGE_KEY, JSON.stringify(next));
  else await AsyncStorage.removeItem(STORAGE_KEY);
}

export async function hasSession() {
  await load();
  return tokens !== null;
}

/** Called when the session ends without the user asking (refresh token expired or revoked). */
export function onSignedOut(fn: () => void) {
  signedOutListeners.add(fn);
  return () => signedOutListeners.delete(fn);
}

/** A valid access token, refreshing it first if it expires within 30 s. Null = signed out. */
export async function getAccessToken(): Promise<string | null> {
  await load();
  if (!tokens) return null;
  if (new Date(tokens.accessExpiresAt).getTime() - Date.now() > 30_000) return tokens.accessToken;
  return (await refresh())?.accessToken ?? null;
}

/** Exchanges the refresh token for a new pair. One request at a time (tokens are single use). */
export function refresh(): Promise<Tokens | null> {
  if (!refreshing) {
    refreshing = (async () => {
      await load();
      const current = tokens;
      if (!current) return null;
      try {
        const res = await fetch(`${API_URL}/v1/auth/refresh`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ refreshToken: current.refreshToken }),
        });
        if (res.status === 401 || res.status === 400) {
          await setTokens(null);
          signedOutListeners.forEach((fn) => fn());
          return null;
        }
        if (!res.ok) return current; // server or network trouble: keep the session, try again later
        const next = (await res.json()) as Tokens;
        await setTokens(next);
        return next;
      } catch {
        return current; // offline
      } finally {
        refreshing = null;
      }
    })();
  }
  return refreshing;
}

/** Ends this device's session on the server (best effort) and forgets the tokens. */
export async function signOut() {
  await load();
  const current = tokens;
  await setTokens(null);
  if (current) {
    fetch(`${API_URL}/v1/auth/logout`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ refreshToken: current.refreshToken }),
    }).catch(() => {});
  }
}
