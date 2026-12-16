import { ApiError, type paths } from '@eduline/api';

export type ClientFailure = paths['/v1/me/diagnostics']['post']['requestBody']['content']['application/json'];
type Report = (operation: ClientFailure['operation']) => () => void;

let reporter: Report | undefined;

export function installCriticalFailureReporter(report: Report) {
  reporter = report;
}

export function criticalFailure(operation: ClientFailure['operation']) {
  const report = reporter?.(operation);
  return (error: unknown) => {
    // The backend already monitors API errors. Cancellations are expected.
    if (!report || error instanceof ApiError || (error instanceof Error && error.name === 'AbortError')) return;
    report();
  };
}
