import * as Sentry from '@sentry/react';

function dashboardArea() {
  const path = window.location.pathname.replace(/^\/admin(?:\/|$)/, '').split('/');
  switch (path[0]) {
    case 'finance': return 'payments';
    case 'students': return 'intake';
    case 'r':
    case 'sheet':
    case 'flow': return 'bitrix';
    case 'app':
      switch (path[1]) {
        case 'chat': return 'chat';
        case 'schools': return 'applications';
        case 'training': return 'training';
        case 'announcements': return 'notifications';
        default: return 'other';
      }
    default: return 'other';
  }
}

export function initErrorReporting() {
  const dsn = import.meta.env.VITE_SENTRY_DSN;
  if (!dsn) return;
  Sentry.init({
    dsn,
    dataCollection: { userInfo: false, cookies: false, httpHeaders: false, httpBodies: [], urlQueryParams: false },
    integrations: (defaults) => defaults.filter(({ name }) => ['GlobalHandlers', 'BrowserApiErrors', 'Dedupe', 'InboundFilters', 'EventFilters'].includes(name)),
    beforeBreadcrumb: () => null,
    beforeSend(event) {
      if (!event.exception?.values?.length) return null;
      return {
        type: event.type,
        event_id: event.event_id,
        timestamp: event.timestamp,
        platform: event.platform,
        environment: event.environment,
        tags: { area: dashboardArea() },
        exception: {
          values: event.exception.values.map(({ stacktrace }) => ({
            type: 'Dashboard error',
            stacktrace: {
              frames: stacktrace?.frames?.map(({ filename, lineno, colno, in_app }) => ({
                filename: filename?.split(/[?#]/, 1)[0],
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
