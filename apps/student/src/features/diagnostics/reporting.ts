import * as Sentry from '@sentry/react-native';
import AsyncStorage from '@react-native-async-storage/async-storage';
import { Platform } from 'react-native';
import { create } from 'zustand';

import { api } from '@/lib/api';
import { API_URL, client } from '@/lib/auth';
import { useSession } from '@/state/session';

import { installCriticalFailureReporter, type ClientFailure } from './criticalFailure';

const kind = 'diagnostics';
const version = '1';
const dsn = process.env.EXPO_PUBLIC_SENTRY_DSN;
let initialized = false;
let currentArea = 'other';
const criticalAreas = {
  document_upload: 'documents',
  contract_sign: 'contracts',
  guardian_contract_sign: 'contracts',
  chat_send: 'chat',
  chat_attachment: 'chat',
  push_registration: 'notifications',
  guardian_reload: 'guardian',
} satisfies Record<ClientFailure['operation'], string>;
const criticalOperations = Object.keys(criticalAreas) as ClientFailure['operation'][];
const lastReport = new Map<ClientFailure['operation'], number>();
let lastAccount: string | null = null;

function activeAccount() {
  const { accountId, granted } = useDiagnostics.getState();
  return granted && accountId === eligibleAccount(useSession.getState()) ? accountId : null;
}

async function countFailure(accountId: string, operation: ClientFailure['operation']) {
  const platform = Platform.OS;
  if (platform !== 'ios' && platform !== 'android' && platform !== 'web') return;
  const token = client.getCachedAccessToken(accountId);
  if (!token) return;
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 3000);
  try {
    const body: ClientFailure = { operation, platform };
    await fetch(`${API_URL}/v1/me/diagnostics`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
      body: JSON.stringify(body),
      signal: controller.signal,
    });
  } finally {
    clearTimeout(timeout);
  }
}

export function setDiagnosticsArea(segments: readonly string[]) {
  const segment = segments.find((part) => !part.startsWith('('));
  switch (segment) {
    case 'login':
    case 'sign-up':
    case 'choose-group': currentArea = 'intake'; break;
    case 'journey':
    case 'universities':
    case 'schools': currentArea = 'applications'; break;
    case 'contract': currentArea = 'contracts'; break;
    case 'guardian': currentArea = segments.includes('contract') ? 'contracts' : 'guardian'; break;
    case 'notifications':
    case 'chat':
    case 'documents':
    case 'training': currentArea = segment; break;
    default: currentArea = 'other';
  }
}

export const diagnosticsAvailable = !!dsn;

// Unknown ages and under-18 accounts stay off. A guardian's choice covers their own session.
export function eligibleAccount({ user, guardian }: ReturnType<typeof useSession.getState>) {
  if (guardian) return guardian.id;
  return user?.diagnosticsEligible ? user.id : null;
}

export const useDiagnostics = create<{ accountId: string | null; granted: boolean }>(() => ({
  accountId: null,
  granted: false,
}));

function enable(accountId: string) {
  if (accountId !== eligibleAccount(useSession.getState())) return;
  useDiagnostics.setState({ accountId, granted: true });
  if (initialized || !dsn) return;
  try {
    initSentry(dsn);
    initialized = true;
  } catch {
    // A diagnostics SDK failure must not break preferences or disable aggregate reporting.
  }
}

function initSentry(dsn: string) {
  Sentry.init({
    dsn,
    enableNative: false,
    enableAutoSessionTracking: false,
    sendDefaultPii: false,
    integrations: (defaults) => defaults.filter(({ name }) =>
      !['BrowserSession', 'Breadcrumbs', 'Console', 'HttpContext', 'ReactNativeInfo', 'DeviceContext'].includes(name)),
    beforeBreadcrumb: () => null,
    beforeSend(event) {
      if (!activeAccount() || !event.exception?.values?.length) return null;
      const operation = criticalOperations.find((key) => key === event.tags?.operation);
      return {
        type: event.type,
        event_id: event.event_id,
        timestamp: event.timestamp,
        environment: event.environment,
        platform: event.platform,
        tags: operation ? { area: criticalAreas[operation], operation } : { area: currentArea },
        fingerprint: operation ? ['eduline-client-failure', operation] : undefined,
        debug_meta: {
          images: event.debug_meta?.images?.flatMap((image) => image.type === 'sourcemap' ? [{
            type: image.type, debug_id: image.debug_id, code_file: image.code_file.split(/[?#]/, 1)[0],
          }] : []),
        },
        exception: {
          values: event.exception.values.map(({ stacktrace }) => ({
            type: 'Eduline app error',
            stacktrace: {
              frames: stacktrace?.frames?.map(({ filename, abs_path, lineno, colno, in_app }) => ({
                filename: filename?.split(/[?#]/, 1)[0],
                abs_path: abs_path?.split(/[?#]/, 1)[0],
                lineno,
                colno,
                in_app,
              })),
            },
          })),
        },
      };
    },
  });
}

if (dsn) {
  installCriticalFailureReporter((operation) => {
    const accountId = activeAccount();
    return () => {
      if (!accountId || accountId !== activeAccount()) return;
      if (lastAccount !== accountId) {
        lastReport.clear();
        lastAccount = accountId;
      }
      const now = Date.now();
      if (now - (lastReport.get(operation) ?? 0) < 60_000) return;
      lastReport.set(operation, now);
      try {
        // Capture a fixed message and the catch-site stack. The original error can contain private data.
        if (initialized) Sentry.captureException(new Error(operation), { tags: { operation } });
      } catch {
        // Diagnostics must never interrupt the app's error handler.
      }
      void countFailure(accountId, operation).catch(() => undefined);
    };
  });
}

export async function setDiagnostics(accountId: string, granted: boolean) {
  if (accountId !== eligibleAccount(useSession.getState())) return;
  const localOptOut = `eduline.diagnostics.disabled.${accountId}`;
  if (!granted) {
    useDiagnostics.setState({ accountId, granted: false });
    await AsyncStorage.setItem(localOptOut, '1');
  }
  if (accountId !== eligibleAccount(useSession.getState())) return;
  await api('/v1/me/consents', { method: 'POST', body: { kind, version, granted } });
  if (granted) {
    await AsyncStorage.removeItem(localOptOut);
    enable(accountId);
  }
}

export function observeDiagnosticsConsent() {
  if (!dsn) return;
  let generation = 0;
  async function load(accountId: string | null) {
    const sequence = ++generation;
    useDiagnostics.setState({ accountId: null, granted: false });
    if (!accountId) return;
    try {
      const [consents, localOptOut] = await Promise.all([
        api<{ kind: string; version: string; granted: boolean }[]>('/v1/me/consents'),
        AsyncStorage.getItem(`eduline.diagnostics.disabled.${accountId}`),
      ]);
      if (sequence !== generation || accountId !== eligibleAccount(useSession.getState())) return;
      useDiagnostics.setState({ accountId, granted: false });
      if (!localOptOut && consents.some((consent) => consent.kind === kind && consent.version === version && consent.granted)) enable(accountId);
    } catch {
      // An unreadable preference leaves reporting off.
    }
  }
  void load(eligibleAccount(useSession.getState()));
  const unsubscribe = useSession.subscribe((state, previous) => {
    const accountId = eligibleAccount(state);
    if (accountId !== eligibleAccount(previous)) void load(accountId);
  });
  return () => {
    generation++;
    unsubscribe();
    useDiagnostics.setState({ accountId: null, granted: false });
  };
}
